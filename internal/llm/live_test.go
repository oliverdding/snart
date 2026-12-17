package llm

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveOpenAIChat calls a real OpenAI-compatible endpoint when
// SNART_LIVE_TEST=1 and LLM_API, API_KEY and LLM_MODEL are set.
func TestLiveOpenAIChat(t *testing.T) {
	if os.Getenv("SNART_LIVE_TEST") == "" {
		t.Skip("set SNART_LIVE_TEST=1 to run live API tests")
	}
	base, key, model := os.Getenv("LLM_API"), os.Getenv("API_KEY"), os.Getenv("LLM_MODEL")
	if base == "" || key == "" || model == "" {
		t.Skip("LLM_API, API_KEY and LLM_MODEL are needed")
	}
	hc, err := NewHTTPClient(ProxyConfig{Mode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	start := time.Now()
	var deltas, reasoning []string
	res, err := NewClient(hc).Stream(ctx, Provider{
		Protocol: ProtocolOpenAIChat, BaseURL: base, APIKey: key, Model: model,
	}, Request{
		System: "You are a concise assistant. Answer in one short sentence.",
		Prompt: "Translate to Chinese: Hello, world!",
	}, Callbacks{
		Delta:     func(s string) { deltas = append(deltas, s) },
		Reasoning: func(s string) { reasoning = append(reasoning, s) },
	})
	if err != nil {
		t.Fatalf("live stream failed: %v", err)
	}
	t.Logf("protocol=openai-chat model=%s took=%s reasoning_chunks=%d content_chunks=%d result=%q",
		model, time.Since(start).Round(time.Millisecond), len(reasoning), len(deltas), res.Text)
	if strings.TrimSpace(res.Text) == "" {
		t.Fatalf("empty reply; finish=%q", res.FinishReason)
	}
	if strings.Join(deltas, "") != res.Text {
		t.Errorf("deltas %q differ from result %q", strings.Join(deltas, ""), res.Text)
	}
}
