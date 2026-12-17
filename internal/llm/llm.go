// Package llm speaks the mainstream LLM HTTP APIs with streaming: OpenAI
// Chat Completions compatible endpoints, the OpenAI Responses API, Anthropic
// Messages and Google Gemini.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

const (
	ProtocolOpenAIChat      = "openai-chat"
	ProtocolOpenAIResponses = "openai-responses"
	ProtocolAnthropic       = "anthropic"
	ProtocolGemini          = "gemini"
)

// Provider is one endpoint to call.
type Provider struct {
	Protocol string
	BaseURL  string
	APIKey   string
	Model    string
}

// Request is a single-turn system + user conversation.
type Request struct {
	System      string
	Prompt      string
	MaxTokens   int
	Temperature *float64
	// Thinking nil leaves the provider default unchanged. A non-nil value
	// explicitly enables or disables reasoning for protocols that support it.
	Thinking *bool
}

// Callbacks receive streamed text. Delta is the visible reply; Reasoning is
// thinking/reasoning tokens some models stream before the reply.
type Callbacks struct {
	Delta     func(text string)
	Reasoning func(text string)
}

// Result is the accumulated streamed reply.
type Result struct {
	Text         string
	FinishReason string
}

// APIError is an HTTP or in-stream error returned by a provider.
type APIError struct {
	StatusCode int
	Message    string
	Body       string
}

func (e *APIError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Message)
	}
	return e.Message
}

// Client sends LLM requests over its HTTP client.
type Client struct {
	HTTP *http.Client
}

// NewClient wraps an HTTP client. A nil client uses http.DefaultClient.
func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{HTTP: hc}
}

// ProxyConfig selects the network route for HTTP requests.
type ProxyConfig struct {
	Mode string // "system", "none" or "custom"
	URL  string
}

// NewHTTPClient builds an HTTP client for the given proxy settings. System
// mode honours HTTP_PROXY, HTTPS_PROXY and NO_PROXY.
func NewHTTPClient(pc ProxyConfig) (*http.Client, error) {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: time.Second,
		ResponseHeaderTimeout: 120 * time.Second,
		// Keep the ClientHello to classic ECDHE curves. Go's default
		// post-quantum (ML-KEM) key share makes it large, which some TLS
		// middleboxes and corporate gateways answer with a plaintext HTTP
		// error ("server gave HTTP response to HTTPS client").
		TLSClientConfig: &tls.Config{
			MinVersion:       tls.VersionTLS12,
			CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
		},
	}
	switch pc.Mode {
	case "", "system":
		// ProxyFromEnvironment is already set.
	case "none":
		tr.Proxy = nil
	case "custom":
		raw := strings.TrimSpace(pc.URL)
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("invalid proxy URL %q", raw)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			tr.Proxy = http.ProxyURL(u)
		case "socks5", "socks5h":
			var auth *proxy.Auth
			if u.User != nil {
				pw, _ := u.User.Password()
				auth = &proxy.Auth{User: u.User.Username(), Password: pw}
			}
			d, err := proxy.SOCKS5("tcp", u.Host, auth, &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second})
			if err != nil {
				return nil, fmt.Errorf("socks5 proxy: %w", err)
			}
			tr.Proxy = nil
			if cd, ok := d.(proxy.ContextDialer); ok {
				tr.DialContext = cd.DialContext
			} else {
				tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					type res struct {
						c   net.Conn
						err error
					}
					ch := make(chan res, 1)
					go func() {
						c, err := d.Dial(network, addr)
						ch <- res{c, err}
					}()
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case r := <-ch:
						return r.c, r.err
					}
				}
			}
		default:
			return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
		}
	default:
		return nil, fmt.Errorf("unsupported proxy mode %q", pc.Mode)
	}
	return &http.Client{Transport: tr}, nil
}

// Stream sends req to p and calls cb as text arrives, returning the whole
// reply. Cancel ctx to stop the request.
func (c *Client) Stream(ctx context.Context, p Provider, req Request, cb Callbacks) (Result, error) {
	if c == nil || c.HTTP == nil {
		return Result{}, errors.New("llm: nil client")
	}
	p.Model = strings.TrimSpace(p.Model)
	if p.Model == "" {
		return Result{}, errors.New("llm: model is empty")
	}
	if p.Protocol == "" {
		p.Protocol = ProtocolOpenAIChat
	}
	switch p.Protocol {
	case ProtocolOpenAIChat:
		return c.streamOpenAIChat(ctx, p, req, cb)
	case ProtocolOpenAIResponses:
		return c.streamOpenAIResponses(ctx, p, req, cb)
	case ProtocolAnthropic:
		return c.streamAnthropic(ctx, p, req, cb)
	case ProtocolGemini:
		return c.streamGemini(ctx, p, req, cb)
	default:
		return Result{}, fmt.Errorf("llm: unsupported protocol %q", p.Protocol)
	}
}

// endpoint resolves the HTTP URL for p, applying official defaults and
// accepting base URLs that already include the endpoint path.
func endpoint(p Provider, defaultBase, suffix string) (string, error) {
	base := strings.TrimSpace(p.BaseURL)
	if base == "" {
		base = defaultBase
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid Base URL %q", base)
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, suffix) {
		if path == "" {
			path = "/v1"
		}
		path += suffix
	}
	u.Path = path
	u.RawPath = ""
	return u.String(), nil
}

func geminiEndpoint(p Provider) (string, error) {
	base := strings.TrimSpace(p.BaseURL)
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid Base URL %q", base)
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.Contains(path, ":streamGenerateContent") && !strings.Contains(path, ":generateContent") {
		if path == "" {
			path = "/v1beta"
		}
		path += "/models/" + strings.TrimPrefix(p.Model, "models/") + ":streamGenerateContent"
	}
	u.Path = path
	u.RawPath = ""
	q := u.Query()
	if !strings.Contains(path, ":generateContent") {
		q.Set("alt", "sse")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func doJSON(ctx context.Context, hc *http.Client, method, rawURL string, headers map[string]string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v != "" {
			httpReq.Header.Set(k, v)
		}
	}
	return hc.Do(httpReq)
}

// streamResponse reads an SSE stream (or a plain JSON body when the server
// ignores stream: true), calling parseData for each data payload. parseJSON
// handles a non-streaming JSON response.
func streamResponse(resp *http.Response, protocol string, parseData func(data []byte) error, parseJSON func(body []byte) error) error {
	defer resp.Body.Close()
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return err
		}
		return parseJSON(body)
	}
	br := bufio.NewReaderSize(resp.Body, 64<<10)
	first := true
	sawSSE := false
	for {
		line, err := br.ReadString('\n')
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed != "" {
			if first && strings.HasPrefix(strings.TrimSpace(trimmed), "{") && !strings.HasPrefix(trimmed, "data:") && !strings.HasPrefix(trimmed, "event:") {
				rest, rerr := io.ReadAll(io.LimitReader(br, 8<<20))
				body := append([]byte(trimmed), rest...)
				if rerr != nil && !errors.Is(rerr, io.EOF) {
					return rerr
				}
				return parseJSON(body)
			}
			first = false
			sawSSE = true
			if strings.HasPrefix(trimmed, "data:") {
				data := strings.TrimSpace(trimmed[len("data:"):])
				if data != "" && data != "[DONE]" {
					if perr := parseData([]byte(data)); perr != nil {
						return perr
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
	}
	_ = sawSSE
	return nil
}

// errorFromBody extracts a human message from a provider error response.
func errorFromBody(status int, body []byte) *APIError {
	trimmed := bytes.TrimSpace(body)
	msg := ""
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  string          `json:"detail"`
	}
	if len(trimmed) > 0 && json.Unmarshal(trimmed, &env) == nil {
		if len(env.Error) > 0 {
			var s string
			if json.Unmarshal(env.Error, &s) == nil {
				msg = s
			} else {
				var obj struct {
					Message string `json:"message"`
					Code    any    `json:"code"`
					Type    string `json:"type"`
					Status  string `json:"status"`
				}
				if json.Unmarshal(env.Error, &obj) == nil {
					msg = obj.Message
					if msg == "" {
						msg = obj.Status
					}
					if msg == "" && obj.Type != "" {
						msg = obj.Type
					}
					if msg == "" && obj.Code != nil {
						msg = fmt.Sprint(obj.Code)
					}
				} else {
					msg = string(env.Error)
				}
			}
		}
		if msg == "" {
			msg = env.Message
		}
		if msg == "" {
			msg = env.Detail
		}
	}
	if msg == "" {
		snip := string(trimmed)
		if len(snip) > 400 {
			snip = snip[:400] + "…"
		}
		msg = snip
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	return &APIError{StatusCode: status, Message: msg, Body: string(trimmed)}
}

func readError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return errorFromBody(resp.StatusCode, b)
}

func checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return readError(resp)
}

func ifaceError(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil
	}
	return errorFromBody(0, []byte(`{"error":`+string(trimmed)+`}`))
}
