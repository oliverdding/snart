package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/oliverdding/snart/internal/config"
)

func TestRenderPlaceholders(t *testing.T) {
	v := Vars{Text: "a\"b\n<&", Result: "R & S", Skill: "润色"}
	tpl := "raw={{text}} | missing={{nope}} | skill={{ skill }} | json={{textJSON}} | rjson={{resultJSON}} | url={{textURL}} | rurl={{resultURL}}"
	got := Render(tpl, v)
	if !strings.Contains(got, `raw=a"b`+"\n"+`<&`) {
		t.Errorf("raw text missing: %q", got)
	}
	if !strings.Contains(got, "missing={{nope}}") {
		t.Errorf("unknown placeholder changed: %q", got)
	}
	if !strings.Contains(got, "skill=润色") {
		t.Errorf("skill placeholder: %q", got)
	}
	if !strings.Contains(got, `json=a\"b\n\u003c\u0026`) {
		t.Errorf("json escaping: %q", got)
	}
	if !strings.Contains(got, "url=a%22b%0A%3C%26") {
		t.Errorf("url escaping: %q", got)
	}
	// Result must be valid when embedded in JSON string quotes.
	var decoded map[string]string
	body := "{\"r\":\"{{resultJSON}}\"}"
	if err := json.Unmarshal([]byte(Render(body, v)), &decoded); err != nil {
		t.Fatalf("rendered JSON invalid: %v", err)
	}
	if decoded["r"] != v.Result {
		t.Errorf("json round trip = %q, want %q", decoded["r"], v.Result)
	}
	if got := Render("{{unclosed", v); got != "{{unclosed" {
		t.Errorf("unclosed placeholder = %q", got)
	}
}

func TestBuildMessages(t *testing.T) {
	sk := config.Skill{Name: "翻译", SystemPrompt: "Translate {{text}} as {{skill}}", Prompt: "用户文本：{{text}}"}
	sys, prompt := BuildMessages(sk, "hello")
	if sys != "Translate hello as 翻译" || prompt != "用户文本：hello" {
		t.Errorf("sys=%q prompt=%q", sys, prompt)
	}
	sk.Prompt = "  "
	sys, prompt = BuildMessages(sk, "raw text")
	if prompt != "raw text" || sys != "Translate raw text as 翻译" {
		t.Errorf("empty prompt fallback: sys=%q prompt=%q", sys, prompt)
	}
}

func TestWebhookDelivery(t *testing.T) {
	var gotMethod, gotPath, gotHeader, gotContentType, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotHeader = r.Header.Get("X-Token")
		gotContentType = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	d := &Deliverer{HTTP: srv.Client()}
	dl := config.Delivery{
		Type:    config.DeliveryWebhook,
		URL:     srv.URL + "/hook/{{skill}}",
		Headers: map[string]string{"X-Token": "tok-{{skill}}"},
		Body:    `{"text":"{{textJSON}}","result":"{{resultJSON}}"}`,
	}
	detail, err := d.Deliver(context.Background(), dl, Vars{Text: "line1\n\"q\"", Result: "done", Skill: "润色"})
	if err != nil {
		t.Fatal(err)
	}
	if detail != "HTTP 200" {
		t.Errorf("detail = %q", detail)
	}
	if gotMethod != "POST" || gotPath != "/hook/润色" || gotHeader != "tok-润色" || gotContentType != "application/json" {
		t.Errorf("request method=%q path=%q header=%q ct=%q", gotMethod, gotPath, gotHeader, gotContentType)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatalf("body %q: %v", gotBody, err)
	}
	if body["text"] != "line1\n\"q\"" || body["result"] != "done" {
		t.Errorf("body = %v", body)
	}

	// GET with explicit method sends no body.
	gotMethod, gotBody = "", "unset"
	if detail, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryWebhook, Method: "GET", URL: srv.URL + "/get"}, Vars{}); err != nil || detail != "HTTP 200" {
		t.Fatalf("GET delivery: %q %v", detail, err)
	}
	if gotMethod != "GET" || gotBody != "" {
		t.Errorf("GET sent method=%q body=%q", gotMethod, gotBody)
	}
}

func TestWebhookErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"message":"server exploded"}`)
	}))
	defer srv.Close()
	d := &Deliverer{HTTP: srv.Client()}
	_, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryWebhook, URL: srv.URL}, Vars{})
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") || !strings.Contains(err.Error(), "server exploded") {
		t.Fatalf("error = %v", err)
	}
	if _, err := (&Deliverer{HTTP: srv.Client()}).Deliver(context.Background(), config.Delivery{Type: config.DeliveryWebhook, URL: "ftp://x"}, Vars{}); err == nil {
		t.Error("invalid scheme should fail")
	}
	if _, err := (&Deliverer{HTTP: srv.Client()}).Deliver(context.Background(), config.Delivery{Type: "bogus"}, Vars{}); err == nil {
		t.Error("unknown type should fail")
	}
}

func TestOpenURLDelivery(t *testing.T) {
	var opened string
	d := &Deliverer{OpenURL: func(u string) error { opened = u; return nil }}
	detail, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryOpenURL, URL: "https://www.bing.com/search?q={{textURL}}"}, Vars{Text: "你好 world"})
	if err != nil {
		t.Fatal(err)
	}
	if opened != "https://www.bing.com/search?q=%E4%BD%A0%E5%A5%BD+world" {
		t.Errorf("opened %q", opened)
	}
	if detail != "www.bing.com" {
		t.Errorf("detail = %q", detail)
	}
	// Custom URL schemes are allowed for local apps.
	opened = ""
	if _, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryOpenURL, URL: "snart-note://new?title={{textURL}}"}, Vars{Text: "hi"}); err != nil || !strings.HasPrefix(opened, "snart-note://new") {
		t.Errorf("scheme delivery: %q %v", opened, err)
	}
	if _, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryOpenURL, URL: "no-scheme"}, Vars{}); err == nil {
		t.Error("missing scheme should fail")
	}
	fail := &Deliverer{OpenURL: func(string) error { return errors.New("no browser") }}
	if _, err := fail.Deliver(context.Background(), config.Delivery{Type: config.DeliveryOpenURL, URL: "https://x.test"}, Vars{}); err == nil || !strings.Contains(err.Error(), "no browser") {
		t.Errorf("open error = %v", err)
	}
}

func TestCommandDelivery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shell test")
	}
	d := &Deliverer{}
	// Direct executable with rendered args and environment.
	detail, err := d.Deliver(context.Background(), config.Delivery{
		Type: config.DeliveryCommand, Command: "/bin/echo", Args: []string{"got-{{text}}"},
	}, Vars{Text: "hello", Result: "res", Skill: "s"})
	if err != nil || detail != "got-hello" {
		t.Fatalf("direct command: %q %v", detail, err)
	}
	// Shell mode receives the template variables through the environment.
	detail, err = d.Deliver(context.Background(), config.Delivery{
		Type: config.DeliveryCommand, Shell: true, Command: `printf '%s|%s|%s' "$SNART_TEXT" "$SNART_RESULT" "$SNART_SKILL"`,
	}, Vars{Text: "orig", Result: "out", Skill: "润色"})
	if err != nil || detail != "orig|out|润色" {
		t.Fatalf("shell command: %q %v", detail, err)
	}
	// Args-only command.
	detail, err = d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryCommand, Args: []string{"/bin/echo", "{{text}}"}}, Vars{Text: "args"})
	if err != nil || detail != "args" {
		t.Fatalf("args-only command: %q %v", detail, err)
	}
	// Non-zero exit includes stderr.
	if _, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryCommand, Shell: true, Command: "echo boom >&2; exit 3"}, Vars{}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("failing command error = %v", err)
	}
	// Empty command fails without running anything.
	if _, err := d.Deliver(context.Background(), config.Delivery{Type: config.DeliveryCommand}, Vars{}); err == nil {
		t.Error("empty command should fail")
	}
	// Timeout is reported.
	d2 := &Deliverer{Timeout: 30_000_000}
	if _, err := d2.Deliver(context.Background(), config.Delivery{Type: config.DeliveryCommand, Shell: true, Command: "sleep 1"}, Vars{}); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout error = %v", err)
	}
}
