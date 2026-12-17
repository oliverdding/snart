package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

func (c *Client) streamGemini(ctx context.Context, p Provider, req Request, cb Callbacks) (Result, error) {
	u, err := geminiEndpoint(p)
	if err != nil {
		return Result{}, err
	}
	body := map[string]any{
		"contents": []map[string]any{{
			"role":  "user",
			"parts": []map[string]any{{"text": req.Prompt}},
		}},
	}
	if req.System != "" {
		body["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": req.System}},
		}
	}
	generationConfig := map[string]any{}
	if req.MaxTokens > 0 {
		generationConfig["maxOutputTokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		generationConfig["temperature"] = *req.Temperature
	}
	if req.Thinking != nil {
		budget := 0
		if *req.Thinking {
			budget = -1
		}
		generationConfig["thinkingConfig"] = map[string]any{"thinkingBudget": budget}
	}
	if len(generationConfig) > 0 {
		body["generationConfig"] = generationConfig
	}
	headers := map[string]string{"Accept": "text/event-stream"}
	if p.APIKey != "" {
		headers["x-goog-api-key"] = p.APIKey
	}
	resp, err := doJSON(ctx, c.HTTP, http.MethodPost, u, headers, body)
	if err != nil {
		return Result{}, err
	}
	if err := checkStatus(resp); err != nil {
		return Result{}, err
	}
	var res Result
	emit := func(s string) {
		if s == "" {
			return
		}
		res.Text += s
		if cb.Delta != nil {
			cb.Delta(s)
		}
	}
	emitReasoning := func(s string) {
		if s != "" && cb.Reasoning != nil {
			cb.Reasoning(s)
		}
	}
	type gemResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback *struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		Error json.RawMessage `json:"error"`
	}
	handle := func(g gemResp) error {
		if err := ifaceError(g.Error); err != nil {
			return err
		}
		if g.PromptFeedback != nil && g.PromptFeedback.BlockReason != "" && len(g.Candidates) == 0 {
			return fmt.Errorf("gemini: prompt blocked (%s)", g.PromptFeedback.BlockReason)
		}
		for _, cand := range g.Candidates {
			for _, part := range cand.Content.Parts {
				if part.Thought {
					emitReasoning(part.Text)
				} else {
					emit(part.Text)
				}
			}
			if cand.FinishReason != "" {
				res.FinishReason = cand.FinishReason
			}
		}
		return nil
	}
	parseData := func(data []byte) error {
		var g gemResp
		if err := json.Unmarshal(data, &g); err != nil {
			return fmt.Errorf("gemini: invalid stream event: %w", err)
		}
		return handle(g)
	}
	parseJSON := func(b []byte) error {
		trimmed := bytesTrimSpace(b)
		if len(trimmed) > 0 && trimmed[0] == '[' {
			var arr []gemResp
			if err := json.Unmarshal(trimmed, &arr); err != nil {
				return fmt.Errorf("gemini: invalid response: %w", err)
			}
			for _, g := range arr {
				if err := handle(g); err != nil {
					return err
				}
			}
			return nil
		}
		var g gemResp
		if err := json.Unmarshal(trimmed, &g); err != nil {
			return fmt.Errorf("gemini: invalid response: %w", err)
		}
		return handle(g)
	}
	if err := streamResponse(resp, "gemini", parseData, parseJSON); err != nil {
		return Result{}, err
	}
	return res, nil
}

func bytesTrimSpace(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\t' || b[j-1] == '\n' || b[j-1] == '\r') {
		j--
	}
	return b[i:j]
}
