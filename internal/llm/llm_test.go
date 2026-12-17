package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedReq struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   map[string]any
}

func sseServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, rec *recordedReq, wrote *bool)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recordedReq{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone()}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			rec.Body = body
		}
		wrote := false
		w.Header().Set("Content-Type", "text/event-stream")
		handler(w, r, rec, &wrote)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func writeSSE(w http.ResponseWriter, chunks ...string) {
	for _, c := range chunks {
		fmt.Fprintf(w, "data: %s\n\n", c)
	}
}

func TestOpenAIChatStreamingAndRequest(t *testing.T) {
	var got recordedReq
	srv := sseServer(t, func(w http.ResponseWriter, r *http.Request, rec *recordedReq, _ *bool) {
		got = *rec
		writeSSE(w,
			`{"choices":[{"delta":{"role":"assistant","reasoning_content":"think"}}]}`,
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	})
	hc, err := NewHTTPClient(ProxyConfig{Mode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(hc)
	var deltas, reasoning []string
	res, err := client.Stream(context.Background(), Provider{
		Protocol: ProtocolOpenAIChat,
		BaseURL:  srv.URL + "/openapi/v1",
		APIKey:   "sk-test",
		Model:    "hy4",
	}, Request{System: "sys", Prompt: "hi"}, Callbacks{
		Delta:     func(s string) { deltas = append(deltas, s) },
		Reasoning: func(s string) { reasoning = append(reasoning, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" || res.FinishReason != "stop" {
		t.Errorf("result = %+v", res)
	}
	if strings.Join(deltas, "|") != "Hel|lo" {
		t.Errorf("deltas = %v", deltas)
	}
	if strings.Join(reasoning, "|") != "think" {
		t.Errorf("reasoning = %v", reasoning)
	}
	if got.Method != http.MethodPost || got.Path != "/openapi/v1/chat/completions" {
		t.Errorf("request = %s %s", got.Method, got.Path)
	}
	if got.Header.Get("Authorization") != "Bearer sk-test" {
		t.Errorf("authorization = %q", got.Header.Get("Authorization"))
	}
	if got.Body["model"] != "hy4" || got.Body["stream"] != true {
		t.Errorf("body = %v", got.Body)
	}
	msgs, _ := got.Body["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" || msgs[1].(map[string]any)["content"] != "hi" {
		t.Errorf("messages = %v", got.Body["messages"])
	}
	if _, has := got.Body["max_tokens"]; has {
		t.Errorf("max_tokens sent though unset: %v", got.Body)
	}
}

func TestOpenAIChatNonStreamJSONFallback(t *testing.T) {
	var got recordedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = recordedReq{Path: r.URL.Path, Body: body}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"plain answer"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	client := NewClient(srv.Client())
	thinking := false
	temperature := 0.2
	res, err := client.Stream(context.Background(), Provider{Protocol: ProtocolOpenAIChat, BaseURL: srv.URL, Model: "m"}, Request{Prompt: "q", Thinking: &thinking, Temperature: &temperature}, Callbacks{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "plain answer" || got.Body["stream"] != true || got.Path != "/v1/chat/completions" {
		t.Fatalf("res=%+v req=%+v", res, got)
	}
	if got.Body["temperature"] != temperature || got.Body["thinking"].(map[string]any)["type"] != "disabled" {
		t.Errorf("model options missing from chat request: %v", got.Body)
	}
}

func TestOpenAIResponsesStreaming(t *testing.T) {
	var got recordedReq
	var mu sync.Mutex
	srv := sseServer(t, func(w http.ResponseWriter, r *http.Request, rec *recordedReq, _ *bool) {
		mu.Lock()
		got = *rec
		mu.Unlock()
		// Anthropic/OpenAI SSE streams carry event: lines too.
		fmt.Fprint(w, "event: response.output_text.delta\n")
		writeSSE(w,
			`{"type":"response.reasoning_summary_text.delta","delta":"why"}`,
			`{"type":"response.output_text.delta","delta":"Hi "}`,
			`{"type":"response.output_text.delta","delta":"there"}`,
			`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hi there"}]}]}}`,
			`[DONE]`,
		)
	})
	var deltas, reasoning []string
	thinking := true
	temperature := 0.4
	res, err := NewClient(srv.Client()).Stream(context.Background(), Provider{
		Protocol: ProtocolOpenAIResponses, BaseURL: srv.URL, APIKey: "k", Model: "gpt-5",
	}, Request{System: "be brief", Prompt: "hello", MaxTokens: 100, Thinking: &thinking, Temperature: &temperature}, Callbacks{
		Delta:     func(s string) { deltas = append(deltas, s) },
		Reasoning: func(s string) { reasoning = append(reasoning, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hi there" || strings.Join(deltas, "") != "Hi there" || len(reasoning) != 1 {
		t.Fatalf("res=%+v deltas=%v reasoning=%v", res, deltas, reasoning)
	}
	if got.Path != "/v1/responses" || got.Body["instructions"] != "be brief" || got.Body["input"] != "hello" || got.Body["stream"] != true {
		t.Fatalf("request = %+v body=%v", got, got.Body)
	}
	if got.Body["max_output_tokens"].(float64) != 100 {
		t.Errorf("max_output_tokens = %v", got.Body["max_output_tokens"])
	}
	if got.Body["temperature"] != temperature || got.Body["reasoning"].(map[string]any)["effort"] != "medium" {
		t.Errorf("model options missing from responses request: %v", got.Body)
	}
}

func TestAnthropicStreaming(t *testing.T) {
	var got recordedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = recordedReq{Path: r.URL.Path, Header: r.Header.Clone(), Body: body}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hmm\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Bonjour\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n")
		fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()
	var deltas, reasoning []string
	thinking := true
	temperature := 0.3
	res, err := NewClient(srv.Client()).Stream(context.Background(), Provider{
		Protocol: ProtocolAnthropic, BaseURL: srv.URL, APIKey: "ak", Model: "claude-sonnet-4-5",
	}, Request{System: "sys", Prompt: "hi", Thinking: &thinking, Temperature: &temperature}, Callbacks{
		Delta:     func(s string) { deltas = append(deltas, s) },
		Reasoning: func(s string) { reasoning = append(reasoning, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Bonjour" || res.FinishReason != "end_turn" || strings.Join(deltas, "") != "Bonjour" || strings.Join(reasoning, "") != "hmm" {
		t.Fatalf("res=%+v deltas=%v reasoning=%v", res, deltas, reasoning)
	}
	if got.Path != "/v1/messages" || got.Header.Get("x-api-key") != "ak" || got.Header.Get("anthropic-version") == "" {
		t.Errorf("headers/path wrong: %+v", got)
	}
	if got.Body["model"] != "claude-sonnet-4-5" || got.Body["system"] != "sys" || got.Body["stream"] != true || got.Body["max_tokens"].(float64) != 4096 {
		t.Errorf("body = %v", got.Body)
	}
	if msgs, _ := got.Body["messages"].([]any); len(msgs) != 1 || msgs[0].(map[string]any)["content"] != "hi" {
		t.Errorf("messages = %v", got.Body["messages"])
	}
	if got.Body["temperature"] != temperature || got.Body["thinking"].(map[string]any)["type"] != "enabled" {
		t.Errorf("model options missing from anthropic request: %v", got.Body)
	}
}

func TestGeminiStreaming(t *testing.T) {
	var got recordedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = recordedReq{Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body}
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(w,
			`{"candidates":[{"content":{"parts":[{"text":"thinking","thought":true}]}}]}`,
			`{"candidates":[{"content":{"parts":[{"text":"Hola"}]},"finishReason":"STOP"}]}`,
		)
	}))
	defer srv.Close()
	var deltas, reasoning []string
	thinking := false
	temperature := 0.5
	res, err := NewClient(srv.Client()).Stream(context.Background(), Provider{
		Protocol: ProtocolGemini, BaseURL: srv.URL, APIKey: "gk", Model: "gemini-2.5-flash",
	}, Request{System: "sys", Prompt: "hi", MaxTokens: 50, Thinking: &thinking, Temperature: &temperature}, Callbacks{
		Delta:     func(s string) { deltas = append(deltas, s) },
		Reasoning: func(s string) { reasoning = append(reasoning, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hola" || res.FinishReason != "STOP" || strings.Join(deltas, "") != "Hola" || strings.Join(reasoning, "") != "thinking" {
		t.Fatalf("res=%+v deltas=%v reasoning=%v", res, deltas, reasoning)
	}
	if got.Path != "/v1beta/models/gemini-2.5-flash:streamGenerateContent" || !strings.Contains(got.Query, "alt=sse") {
		t.Errorf("path/query = %s?%s", got.Path, got.Query)
	}
	if got.Header.Get("x-goog-api-key") != "gk" {
		t.Errorf("x-goog-api-key = %q", got.Header.Get("x-goog-api-key"))
	}
	if got.Body["systemInstruction"] == nil || got.Body["contents"] == nil || got.Body["generationConfig"] == nil {
		t.Errorf("body = %v", got.Body)
	}
	generation := got.Body["generationConfig"].(map[string]any)
	if generation["temperature"] != temperature || generation["thinkingConfig"].(map[string]any)["thinkingBudget"] != float64(0) {
		t.Errorf("model options missing from gemini request: %v", got.Body)
	}

	// A custom base that already names the model keeps its path.
	u, err := geminiEndpoint(Provider{BaseURL: "https://proxy.example/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse", Model: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "https://proxy.example/v1beta/models/gemini-2.5-flash:streamGenerateContent?") {
		t.Errorf("custom gemini endpoint = %q", u)
	}
}

func TestEndpointJoining(t *testing.T) {
	cases := []struct {
		proto string
		base  string
		want  string
	}{
		{ProtocolOpenAIChat, "", "https://api.openai.com/v1/chat/completions"},
		{ProtocolOpenAIChat, "https://api.openai.com", "https://api.openai.com/v1/chat/completions"},
		{ProtocolOpenAIChat, "https://x.test/openapi/v1", "https://x.test/openapi/v1/chat/completions"},
		{ProtocolOpenAIChat, "https://x.test/v1/", "https://x.test/v1/chat/completions"},
		{ProtocolOpenAIChat, "https://x.test/v1/chat/completions", "https://x.test/v1/chat/completions"},
		{ProtocolOpenAIResponses, "", "https://api.openai.com/v1/responses"},
		{ProtocolOpenAIResponses, "https://x.test/api", "https://x.test/api/responses"},
		{ProtocolAnthropic, "", "https://api.anthropic.com/v1/messages"},
		{ProtocolAnthropic, "https://x.test", "https://x.test/v1/messages"},
	}
	for _, tc := range cases {
		def := "https://api.openai.com/v1"
		suffix := "/chat/completions"
		switch tc.proto {
		case ProtocolOpenAIResponses:
			suffix = "/responses"
		case ProtocolAnthropic:
			def, suffix = "https://api.anthropic.com/v1", "/messages"
		}
		got, err := endpoint(Provider{BaseURL: tc.base}, def, suffix)
		if err != nil || got != tc.want {
			t.Errorf("%s %q = %q, %v; want %q", tc.proto, tc.base, got, err, tc.want)
		}
	}
	if _, err := endpoint(Provider{BaseURL: "not-a-url"}, "https://api.openai.com/v1", "/chat/completions"); err == nil {
		t.Error("expected invalid base URL error")
	}
	if got, err := geminiEndpoint(Provider{BaseURL: "https://proxy.test", Model: "models/gemini-x"}); err != nil || got != "https://proxy.test/v1beta/models/gemini-x:streamGenerateContent?alt=sse" {
		t.Errorf("gemini custom = %q, %v", got, err)
	}
}

func TestHTTPErrorAndInStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"Incorrect API key provided","type":"invalid_request_error"}}`)
	}))
	defer srv.Close()
	_, err := NewClient(srv.Client()).Stream(context.Background(), Provider{Protocol: ProtocolOpenAIChat, BaseURL: srv.URL, Model: "m"}, Request{Prompt: "x"}, Callbacks{})
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 401 || !strings.Contains(ae.Message, "Incorrect API key") {
		t.Fatalf("error = %#v", err)
	}

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(w,
			`{"choices":[{"delta":{"content":"partial"}}]}`,
			`{"error":{"message":"quota exceeded","code":429}}`,
		)
	}))
	defer srv2.Close()
	var got string
	_, err = NewClient(srv2.Client()).Stream(context.Background(), Provider{Protocol: ProtocolOpenAIChat, BaseURL: srv2.URL, Model: "m"}, Request{Prompt: "x"}, Callbacks{Delta: func(s string) { got += s }})
	if err == nil || !strings.Contains(err.Error(), "quota exceeded") {
		t.Fatalf("in-stream error = %v", err)
	}
	if got != "partial" {
		t.Errorf("partial delta = %q", got)
	}

	// Anthropic's error event is reported too.
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n")
	}))
	defer srv3.Close()
	_, err = NewClient(srv3.Client()).Stream(context.Background(), Provider{Protocol: ProtocolAnthropic, BaseURL: srv3.URL, Model: "c"}, Request{Prompt: "x"}, Callbacks{})
	if err == nil || !strings.Contains(err.Error(), "Overloaded") {
		t.Fatalf("anthropic error = %v", err)
	}
}

func TestStreamCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		writeSSE(w, `{"choices":[{"delta":{"content":"first"}}]}`)
		if fl != nil {
			fl.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := NewClient(srv.Client()).Stream(ctx, Provider{Protocol: ProtocolOpenAIChat, BaseURL: srv.URL, Model: "m"}, Request{Prompt: "x"}, Callbacks{
		Delta: func(s string) { cancel() },
	})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if ctx.Err() != context.Canceled && !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v ctx = %v", err, ctx.Err())
	}
}

func TestValidationAndProxyClients(t *testing.T) {
	client := NewClient(nil)
	if _, err := client.Stream(context.Background(), Provider{Protocol: ProtocolOpenAIChat, Model: " "}, Request{Prompt: "x"}, Callbacks{}); err == nil {
		t.Error("empty model should fail before any request")
	}
	if _, err := client.Stream(context.Background(), Provider{Protocol: "nope", Model: "m"}, Request{Prompt: "x"}, Callbacks{}); err == nil {
		t.Error("unknown protocol should fail")
	}

	for _, mode := range []string{"", "system", "none"} {
		hc, err := NewHTTPClient(ProxyConfig{Mode: mode})
		if err != nil || hc == nil || hc.Transport == nil {
			t.Errorf("mode %q: %v", mode, err)
		}
	}
	for _, raw := range []string{"http://127.0.0.1:7890", "https://user:pass@proxy.test:443", "socks5://127.0.0.1:1080", "socks5://u:p@127.0.0.1:1080"} {
		hc, err := NewHTTPClient(ProxyConfig{Mode: "custom", URL: raw})
		if err != nil || hc == nil {
			t.Errorf("custom proxy %q: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "not a url", "ftp://proxy.test:21"} {
		if _, err := NewHTTPClient(ProxyConfig{Mode: "custom", URL: raw}); err == nil {
			t.Errorf("custom proxy %q should fail", raw)
		}
	}
	if _, err := NewHTTPClient(ProxyConfig{Mode: "weird"}); err == nil {
		t.Error("unknown proxy mode should fail")
	}
}

func TestProxyNoneIgnoresEnvironment(t *testing.T) {
	// With Proxy=nil, requests to an httptest server must bypass HTTP_PROXY.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("http_proxy", "http://127.0.0.1:1")
	hc, err := NewHTTPClient(ProxyConfig{Mode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	hc.Timeout = 2 * time.Second
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	res, err := NewClient(hc).Stream(context.Background(), Provider{Protocol: ProtocolOpenAIChat, BaseURL: srv.URL, Model: "m"}, Request{Prompt: "x"}, Callbacks{})
	if err != nil || res.Text != "ok" {
		t.Fatalf("mode none still used proxy? res=%+v err=%v", res, err)
	}
}
