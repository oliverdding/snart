package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

func (c *Client) streamAnthropic(ctx context.Context, p Provider, req Request, cb Callbacks) (Result, error) {
	u, err := endpoint(p, "https://api.anthropic.com/v1", "/messages")
	if err != nil {
		return Result{}, err
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	body := map[string]any{
		"model":      p.Model,
		"max_tokens": maxTokens,
		"stream":     true,
		"messages": []map[string]any{{
			"role":    "user",
			"content": req.Prompt,
		}},
	}
	if req.System != "" {
		body["system"] = req.System
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.Thinking != nil && *req.Thinking {
		budget := maxTokens / 2
		if budget < 1024 {
			if maxTokens <= 1024 {
				maxTokens = 1025
				body["max_tokens"] = maxTokens
			}
			budget = 1024
		}
		body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	}
	headers := map[string]string{
		"Accept":            "text/event-stream",
		"anthropic-version": "2023-06-01",
	}
	if p.APIKey != "" {
		headers["x-api-key"] = p.APIKey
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
	type anthEvent struct {
		Type  string `json:"type"`
		Delta struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
			Stop     string `json:"stop_reason"`
		} `json:"delta"`
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Error      *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	parseData := func(data []byte) error {
		var ev anthEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return fmt.Errorf("anthropic: invalid stream event: %w", err)
		}
		if ev.Type == "error" || ev.Error != nil {
			msg := ev.Message
			if ev.Error != nil {
				if ev.Error.Message != "" {
					msg = ev.Error.Message
				} else {
					msg = ev.Error.Type
				}
			}
			if msg == "" {
				msg = "request failed"
			}
			return fmt.Errorf("anthropic: %s", msg)
		}
		switch ev.Type {
		case "content_block_delta":
			switch ev.Delta.Type {
			case "thinking_delta":
				emitReasoning(ev.Delta.Thinking)
			default:
				if ev.Delta.Thinking != "" {
					emitReasoning(ev.Delta.Thinking)
				}
				emit(ev.Delta.Text)
			}
		case "message_delta":
			if ev.Delta.Stop != "" {
				res.FinishReason = ev.Delta.Stop
			}
		}
		return nil
	}
	parseJSON := func(b []byte) error {
		var full anthEvent
		if err := json.Unmarshal(b, &full); err != nil {
			return fmt.Errorf("anthropic: invalid response: %w", err)
		}
		if full.Error != nil {
			return fmt.Errorf("anthropic: %s", full.Error.Message)
		}
		for _, block := range full.Content {
			switch block.Type {
			case "text":
				emit(block.Text)
			case "thinking":
				emitReasoning(block.Thinking)
			default:
				if block.Text != "" {
					emit(block.Text)
				}
			}
		}
		res.FinishReason = full.StopReason
		return nil
	}
	if err := streamResponse(resp, "anthropic", parseData, parseJSON); err != nil {
		return Result{}, err
	}
	return res, nil
}
