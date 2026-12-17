package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

func (c *Client) streamOpenAIChat(ctx context.Context, p Provider, req Request, cb Callbacks) (Result, error) {
	u, err := endpoint(p, "https://api.openai.com/v1", "/chat/completions")
	if err != nil {
		return Result{}, err
	}
	msgs := make([]map[string]any, 0, 2)
	if req.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": req.System})
	}
	msgs = append(msgs, map[string]any{"role": "user", "content": req.Prompt})
	body := map[string]any{
		"model":    p.Model,
		"messages": msgs,
		"stream":   true,
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.Thinking != nil {
		kind := "disabled"
		if *req.Thinking {
			kind = "enabled"
		}
		body["thinking"] = map[string]any{"type": kind}
	}
	headers := map[string]string{"Accept": "text/event-stream"}
	if p.APIKey != "" {
		headers["Authorization"] = "Bearer " + p.APIKey
	}
	resp, err := doJSON(ctx, c.HTTP, http.MethodPost, u, headers, body)
	if err != nil {
		return Result{}, err
	}
	if err := checkStatus(resp); err != nil {
		return Result{}, err
	}
	var res Result
	type chatChunk struct {
		Choices []struct {
			Delta struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
			} `json:"delta"`
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Error json.RawMessage `json:"error"`
	}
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
		if s == "" {
			return
		}
		if cb.Reasoning != nil {
			cb.Reasoning(s)
		}
	}
	parseData := func(data []byte) error {
		var ch chatChunk
		if err := json.Unmarshal(data, &ch); err != nil {
			return fmt.Errorf("openai-chat: invalid stream event: %w", err)
		}
		if err := ifaceError(ch.Error); err != nil {
			return err
		}
		for _, choice := range ch.Choices {
			if choice.Delta.ReasoningContent != "" {
				emitReasoning(choice.Delta.ReasoningContent)
			} else if choice.Delta.Reasoning != "" {
				emitReasoning(choice.Delta.Reasoning)
			}
			if choice.Delta.Content != "" {
				emit(choice.Delta.Content)
			}
			if choice.FinishReason != "" {
				res.FinishReason = choice.FinishReason
			}
		}
		return nil
	}
	parseJSON := func(b []byte) error {
		var full struct {
			Choices []struct {
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(b, &full); err != nil {
			return fmt.Errorf("openai-chat: invalid response: %w", err)
		}
		if err := ifaceError(full.Error); err != nil {
			return err
		}
		if len(full.Choices) == 0 {
			return fmt.Errorf("openai-chat: response has no choices")
		}
		ch := full.Choices[0]
		emitReasoning(ch.Message.ReasoningContent)
		emit(ch.Message.Content)
		res.FinishReason = ch.FinishReason
		return nil
	}
	if err := streamResponse(resp, "openai-chat", parseData, parseJSON); err != nil {
		return Result{}, err
	}
	return res, nil
}

func (c *Client) streamOpenAIResponses(ctx context.Context, p Provider, req Request, cb Callbacks) (Result, error) {
	u, err := endpoint(p, "https://api.openai.com/v1", "/responses")
	if err != nil {
		return Result{}, err
	}
	body := map[string]any{
		"model":  p.Model,
		"input":  req.Prompt,
		"stream": true,
	}
	if req.System != "" {
		body["instructions"] = req.System
	}
	if req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.Thinking != nil && *req.Thinking {
		body["reasoning"] = map[string]any{"effort": "medium"}
	}
	headers := map[string]string{"Accept": "text/event-stream"}
	if p.APIKey != "" {
		headers["Authorization"] = "Bearer " + p.APIKey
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
	type respOutputPart struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	type respOutputItem struct {
		Type    string           `json:"type"`
		Content []respOutputPart `json:"content"`
	}
	type respError struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	}
	type responseObj struct {
		Output     []respOutputItem `json:"output"`
		OutputText string           `json:"output_text"`
		Error      *respError       `json:"error"`
		Status     string           `json:"status"`
	}
	extractOutput := func(r responseObj) {
		if r.OutputText != "" {
			emit(r.OutputText)
			return
		}
		for _, item := range r.Output {
			if item.Type != "message" {
				continue
			}
			for _, part := range item.Content {
				if part.Type == "output_text" || part.Type == "text" {
					emit(part.Text)
				}
			}
		}
	}
	parseData := func(data []byte) error {
		var ev struct {
			Type     string          `json:"type"`
			Delta    string          `json:"delta"`
			Text     string          `json:"text"`
			Message  string          `json:"message"`
			Error    json.RawMessage `json:"error"`
			Response *responseObj    `json:"response"`
		}
		if err := json.Unmarshal(data, &ev); err != nil {
			return fmt.Errorf("openai-responses: invalid stream event: %w", err)
		}
		switch ev.Type {
		case "response.output_text.delta":
			emit(ev.Delta)
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta", "response.reasoning.delta":
			emitReasoning(ev.Delta)
		case "response.completed", "response.incomplete":
			if ev.Response != nil {
				if ev.Response.Error != nil && ev.Response.Error.Message != "" {
					return fmt.Errorf("openai-responses: %s", ev.Response.Error.Message)
				}
				if res.Text == "" {
					extractOutput(*ev.Response)
				}
				if ev.Response.Status != "" {
					res.FinishReason = ev.Response.Status
				}
			}
		case "response.failed", "error":
			if ev.Response != nil && ev.Response.Error != nil && ev.Response.Error.Message != "" {
				return fmt.Errorf("openai-responses: %s", ev.Response.Error.Message)
			}
			if err := ifaceError(ev.Error); err != nil {
				return err
			}
			if ev.Message != "" {
				return fmt.Errorf("openai-responses: %s", ev.Message)
			}
			return fmt.Errorf("openai-responses: request failed")
		default:
			if err := ifaceError(ev.Error); err != nil {
				return err
			}
		}
		return nil
	}
	parseJSON := func(b []byte) error {
		var full responseObj
		if err := json.Unmarshal(b, &full); err != nil {
			return fmt.Errorf("openai-responses: invalid response: %w", err)
		}
		if full.Error != nil && full.Error.Message != "" {
			return fmt.Errorf("openai-responses: %s", full.Error.Message)
		}
		extractOutput(full)
		res.FinishReason = full.Status
		return nil
	}
	if err := streamResponse(resp, "openai-responses", parseData, parseJSON); err != nil {
		return Result{}, err
	}
	return res, nil
}
