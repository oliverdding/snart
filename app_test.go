package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
	"github.com/oliverdding/snart/internal/selection"
)

type testClip struct {
	text   string
	writes []string
}

func (c *testClip) ReadText() string { return c.text }
func (c *testClip) WriteText(s string) {
	c.text = s
	c.writes = append(c.writes, s)
}

type testSim struct {
	clip       *testClip
	copyText   string
	copyErr    error
	pasteErr   error
	pasteCalls int
	pastedClip string
	copyCalls  int
}

func (s *testSim) Copy() error {
	s.copyCalls++
	if s.copyErr != nil {
		return s.copyErr
	}
	if s.copyText != "" {
		s.clip.text = s.copyText
	}
	return nil
}

func (s *testSim) Paste() error {
	s.pasteCalls++
	s.pastedClip = s.clip.text
	return s.pasteErr
}

type testEnv struct {
	regs     map[string]string
	handlers map[string]func()
	taken    map[string]bool
}

// testEnv doubles as the shortcut backend: Set replaces all registered
// shortcuts and refuses any accelerator listed in taken, like a native
// shortcut the OS reports as owned by another app.
func (e *testEnv) Set(bindings []shortcutBinding) error {
	for _, b := range bindings {
		if e.taken[b.Accelerator] {
			return &shortcutTakenError{Accelerator: b.Accelerator, Err: fmt.Errorf("taken")}
		}
	}
	for id := range e.regs {
		delete(e.regs, id)
		delete(e.handlers, id)
	}
	for _, b := range bindings {
		e.regs[b.ID] = b.Accelerator
		e.handlers[b.ID] = b.Run
	}
	return nil
}

func (e *testEnv) Close() error {
	for id := range e.regs {
		delete(e.regs, id)
		delete(e.handlers, id)
	}
	return nil
}

func newTestApp(t *testing.T, cfg *config.Config) (*App, *testClip, *testSim, *testEnv) {
	t.Helper()
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	cfg.Proxy.Mode = config.ProxyNone
	dir := t.TempDir()
	clip := &testClip{}
	sim := &testSim{clip: clip}
	a := newApp(&appOptions{
		cfgPath: filepath.Join(dir, "config.json"),
		cfg:     cfg,
		hist:    history.NewMemory(100),
		clip:    clip,
		sim:     sim,
	})
	a.goAsync = func(fn func()) { fn() }
	a.postHook = func(fn func()) { fn() }
	a.primary = nil
	a.setOpenAtLogin = func(bool) error { return nil }
	a.openURL = func(string) error { return nil }
	a.checkUpdates = nil
	env := &testEnv{regs: map[string]string{}, handlers: map[string]func(){}, taken: map[string]bool{}}
	a.shortcuts = env
	return a, clip, sim, env
}

func skillIndex(t *testing.T, a *App, id string) int {
	t.Helper()
	for i, s := range a.enabledSkills() {
		if s.ID == id {
			return i
		}
	}
	t.Fatalf("skill %q not found in enabled skills", id)
	return -1
}

func openAIServer(t *testing.T, content string, gotBody *map[string]any) *httptest.Server {
	t.Helper()
	parts := []string{content}
	if r := []rune(content); len(r) > 2 {
		parts = []string{string(r[:len(r)/2]), string(r[len(r)/2:])}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		if gotBody != nil {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			*gotBody = body
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		for _, p := range parts {
			b, _ := json.Marshal(p)
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\n", b)
			if fl != nil {
				fl.Flush()
			}
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMainShortcutCapturesAndOpensActions(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = false
	a, clip, sim, _ := newTestApp(t, cfg)
	clip.text = "old clipboard"
	sim.copyText = "Hello selected"

	a.onMainShortcut()
	if a.stage.Peek() != stageActions {
		t.Fatalf("stage = %q, want actions", a.stage.Peek())
	}
	if a.capturedText.Peek() != "Hello selected" || a.captureSource.Peek() != selection.SourceSelection {
		t.Errorf("captured=%q source=%q", a.capturedText.Peek(), a.captureSource.Peek())
	}
	if clip.text != "old clipboard" {
		t.Errorf("clipboard not restored: %q", clip.text)
	}
	if a.choice.Peek() != 0 {
		t.Errorf("choice = %d", a.choice.Peek())
	}
}

func TestMainShortcutFallsBackToClipboard(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = true
	a, clip, sim, _ := newTestApp(t, cfg)
	clip.text = "text already on clipboard"
	sim.copyErr = fmt.Errorf("%w: wayland", selection.ErrUnavailable)

	a.onMainShortcut()
	if a.stage.Peek() != stageActions || a.capturedText.Peek() != "text already on clipboard" {
		t.Fatalf("stage=%q text=%q", a.stage.Peek(), a.capturedText.Peek())
	}
	if a.captureSource.Peek() != selection.SourceClipboard {
		t.Errorf("source = %q", a.captureSource.Peek())
	}
	if len(clip.writes) == 0 || clip.writes[len(clip.writes)-1] != "text already on clipboard" {
		t.Errorf("clipboard was not restored after probing: %v", clip.writes)
	}
}

func TestCaptureUsesPrimarySelection(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = false
	a, clip, sim, _ := newTestApp(t, cfg)
	a.primary = func(context.Context) (string, error) { return "primary selection", nil }
	a.onMainShortcut()
	if a.stage.Peek() != stageActions || a.capturedText.Peek() != "primary selection" || a.captureSource.Peek() != selection.SourcePrimarySelection {
		t.Fatalf("stage=%q text=%q source=%q", a.stage.Peek(), a.capturedText.Peek(), a.captureSource.Peek())
	}
	if sim.copyCalls != 0 || len(clip.writes) != 0 {
		t.Errorf("primary capture should not simulate copy: calls=%d writes=%v", sim.copyCalls, clip.writes)
	}
}

func TestCapturePermissionShowsNotice(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = true
	a, clip, sim, _ := newTestApp(t, cfg)
	clip.text = ""
	sim.copyErr = fmt.Errorf("%w: denied", selection.ErrPermission)

	a.onMainShortcut()
	if a.stage.Peek() != stageNotice {
		t.Fatalf("stage = %q, want notice", a.stage.Peek())
	}
	if got, want := a.noticeTitle.Peek(), i18n.T("zh", "capture.permission"); got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if !strings.Contains(a.noticeBody.Peek(), "辅助功能") {
		t.Errorf("notice body = %q", a.noticeBody.Peek())
	}
}

func TestCaptureNoSelectionShowsNotice(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyErr = fmt.Errorf("%w: no simulator", selection.ErrUnavailable)
	a.onMainShortcut()
	if a.stage.Peek() != stageNotice {
		t.Fatalf("stage = %q, want notice", a.stage.Peek())
	}
	if a.noticeTitle.Peek() != i18n.T("zh", "capture.noText") {
		t.Errorf("title = %q", a.noticeTitle.Peek())
	}
}

func TestChooseActionStreamsLLMResult(t *testing.T) {
	var gotBody map[string]any
	srv := openAIServer(t, "Hello world", &gotBody)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/openapi/v1"
	cfg.Providers[0].Model = "test-model"
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "原始文本"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "translate"))

	if a.stage.Peek() != stageResult || a.resSkillName.Peek() != "翻译" {
		t.Fatalf("stage=%q skill=%q", a.stage.Peek(), a.resSkillName.Peek())
	}
	if a.resPhase.Peek() != phaseDone || !a.resDone.Peek() || a.resText.Peek() != "Hello world" {
		t.Errorf("phase=%q done=%v text=%q err=%q", a.resPhase.Peek(), a.resDone.Peek(), a.resText.Peek(), a.resError.Peek())
	}
	if a.resNoticeKey.Peek() != "" || a.resNoticeKind.Peek() != "" {
		t.Errorf("unexpected notice %q %q", a.resNoticeKey.Peek(), a.resNoticeKind.Peek())
	}
	if !strings.Contains(a.resProvider.Peek(), "test-model") {
		t.Errorf("provider label = %q", a.resProvider.Peek())
	}
	// The request used the configured protocol, model and prompt template.
	if gotBody["model"] != "test-model" || gotBody["stream"] != true {
		t.Errorf("request body = %v", gotBody)
	}
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 2 || !strings.Contains(fmt.Sprint(msgs[1].(map[string]any)["content"]), "原始文本") {
		t.Errorf("messages = %v", gotBody["messages"])
	}
	entries := a.hist.List()
	if len(entries) != 1 {
		t.Fatalf("history entries = %d", len(entries))
	}
	e := entries[0]
	if e.SkillID != "translate" || e.Input != "原始文本" || e.Result != "Hello world" || e.Error != "" || e.Output != config.OutputPopup {
		t.Errorf("history entry = %+v", e)
	}
	if len(a.historySig.Peek()) != 1 {
		t.Errorf("history signal not refreshed")
	}
}

func TestPolishAutoPastesAndRestoresClipboard(t *testing.T) {
	srv := openAIServer(t, "polished text", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.AutoPaste = true
	cfg.RestoreClipboard = true
	cfg.FallbackClipboard = false
	a, clip, sim, _ := newTestApp(t, cfg)
	clip.text = "original clipboard"
	sim.copyText = "rough draft"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "polish"))

	if sim.pasteCalls != 1 {
		t.Fatalf("paste calls = %d, want 1", sim.pasteCalls)
	}
	if sim.pastedClip != "polished text" {
		t.Errorf("clipboard at paste = %q", sim.pastedClip)
	}
	if clip.text != "original clipboard" {
		t.Errorf("clipboard after paste = %q, want original restored", clip.text)
	}
	if a.resPhase.Peek() != phaseDone || a.resNoticeKey.Peek() != "panel.pasted" || a.resNoticeKind.Peek() != "ok" {
		t.Errorf("phase=%q notice=%q/%q", a.resPhase.Peek(), a.resNoticeKey.Peek(), a.resNoticeKind.Peek())
	}
	e := a.hist.List()[0]
	if e.SkillID != "polish" || e.Result != "polished text" || e.Output != config.OutputPaste {
		t.Errorf("history = %+v", e)
	}
}

func TestPolishAutoPasteDisabledCopiesToClipboard(t *testing.T) {
	srv := openAIServer(t, "polished", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.AutoPaste = false
	cfg.FallbackClipboard = false
	a, clip, sim, _ := newTestApp(t, cfg)
	sim.copyText = "draft"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "polish"))
	if sim.pasteCalls != 0 {
		t.Errorf("automatic paste ran with AutoPaste off")
	}
	if clip.text != "polished" {
		t.Errorf("clipboard = %q, want result", clip.text)
	}
	if a.resNoticeKey.Peek() != "panel.copied" || a.resNoticeKind.Peek() != "ok" {
		t.Errorf("notice = %q/%q", a.resNoticeKey.Peek(), a.resNoticeKind.Peek())
	}
}

func TestPasteFailureFallsBackWithNotice(t *testing.T) {
	srv := openAIServer(t, "polished", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.AutoPaste = true
	cfg.FallbackClipboard = false
	a, clip, sim, _ := newTestApp(t, cfg)
	sim.copyText = "draft"
	sim.pasteErr = fmt.Errorf("%w: no simulator", selection.ErrUnavailable)

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "polish"))
	if clip.text != "polished" {
		t.Errorf("clipboard = %q, want result kept", clip.text)
	}
	if a.resNoticeKey.Peek() != "panel.pasteFailed" || a.resNoticeKind.Peek() != "err" {
		t.Errorf("notice = %q/%q", a.resNoticeKey.Peek(), a.resNoticeKind.Peek())
	}
	if !strings.Contains(a.resultNoticeText(), "已复制到剪贴板") {
		t.Errorf("notice text = %q", a.resultNoticeText())
	}
	if a.hist.List()[0].Result != "polished" {
		t.Errorf("history not recorded after paste failure")
	}
}

func TestRetryAndManualCopyPaste(t *testing.T) {
	srv := openAIServer(t, "answer", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.FallbackClipboard = false
	cfg.RestoreClipboard = true
	a, clip, sim, _ := newTestApp(t, cfg)
	clip.text = "orig clip"
	sim.copyText = "question"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "translate"))
	a.copyResultFromPanel()
	if clip.text != "answer" || a.resNoticeKey.Peek() != "panel.copied" {
		t.Errorf("copy: clipboard=%q notice=%q", clip.text, a.resNoticeKey.Peek())
	}

	a.retryActive()
	if len(a.hist.List()) != 2 || a.resText.Peek() != "answer" {
		t.Errorf("retry: history=%d text=%q", len(a.hist.List()), a.resText.Peek())
	}

	// Manual paste writes the result, simulates paste and restores previous clipboard.
	clip.text = "something before paste"
	a.pasteResultFromPanel()
	if sim.pasteCalls != 1 || sim.pastedClip != "answer" {
		t.Errorf("paste calls=%d clip at paste=%q", sim.pasteCalls, sim.pastedClip)
	}
	if clip.text != "orig clip" {
		t.Errorf("clipboard after manual paste = %q, want previous capture clipboard", clip.text)
	}
	if a.resNoticeKey.Peek() != "panel.pasted" {
		t.Errorf("notice = %q", a.resNoticeKey.Peek())
	}
}

func TestLLMErrorShowsErrorAndRecordsHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"Incorrect API key"}}`)
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "hello"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "translate"))
	if a.resPhase.Peek() != phaseError || !a.resDone.Peek() || a.resText.Peek() != "" {
		t.Errorf("phase=%q done=%v text=%q", a.resPhase.Peek(), a.resDone.Peek(), a.resText.Peek())
	}
	if !strings.Contains(a.resError.Peek(), "HTTP 401") || !strings.Contains(a.resError.Peek(), "Incorrect API key") {
		t.Errorf("resError = %q", a.resError.Peek())
	}
	e := a.hist.List()[0]
	if e.Error == "" || e.Result != "" || e.SkillID != "translate" {
		t.Errorf("history entry = %+v", e)
	}
}

func TestMissingProviderShowsNotice(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Providers = []config.Provider{}
	cfg.DefaultProvider = ""
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "hello"
	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "translate"))
	if a.stage.Peek() != stageNotice || !strings.Contains(a.noticeBody.Peek(), "模型服务") {
		t.Errorf("stage=%q body=%q", a.stage.Peek(), a.noticeBody.Peek())
	}
}

func TestDirectWebhookDelivery(t *testing.T) {
	var gotBody map[string]any
	var gotHeader, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Token")
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Skills = append(cfg.Skills, config.Skill{
		ID: "send", Name: "发送到系统", Enabled: true, Kind: config.KindDirect, Output: config.OutputPopup,
		Delivery: &config.Delivery{
			Type:    config.DeliveryWebhook,
			URL:     srv.URL + "/hook/{{skill}}",
			Headers: map[string]string{"X-Token": "t-{{skill}}"},
			Body:    `{"text":"{{textJSON}}","result":"{{resultJSON}}"}`,
		},
	})
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "hello \"世界\""

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "send"))
	if gotPath != "/hook/发送到系统" || gotHeader != "t-发送到系统" {
		t.Errorf("webhook path=%q header=%q", gotPath, gotHeader)
	}
	if gotBody["text"] != "hello \"世界\"" || gotBody["result"] != "" {
		t.Errorf("webhook body = %v", gotBody)
	}
	if a.resPhase.Peek() != phaseDone || a.resNoticeKey.Peek() != "panel.sent" || a.resNoticeKind.Peek() != "ok" {
		t.Errorf("phase=%q notice=%q/%q err=%q", a.resPhase.Peek(), a.resNoticeKey.Peek(), a.resNoticeKind.Peek(), a.resError.Peek())
	}
	if a.resNoticeDetail.Peek() != "HTTP 200" {
		t.Errorf("delivery detail = %q", a.resNoticeDetail.Peek())
	}
	e := a.hist.List()[0]
	if e.SkillID != "send" || e.Delivery != "HTTP 200" || e.DeliveryError != "" || e.Error != "" {
		t.Errorf("history = %+v", e)
	}
}

func TestDirectWebhookFailureShowsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, "upstream down")
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Skills = append(cfg.Skills, config.Skill{
		ID: "send", Name: "Send", Enabled: true, Kind: config.KindDirect, Output: config.OutputNone,
		Delivery: &config.Delivery{Type: config.DeliveryWebhook, URL: srv.URL},
	})
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "payload"
	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "send"))
	if a.resPhase.Peek() != phaseError || !strings.Contains(a.resError.Peek(), "HTTP 502") || !strings.Contains(a.resError.Peek(), "upstream down") {
		t.Errorf("phase=%q err=%q", a.resPhase.Peek(), a.resError.Peek())
	}
	e := a.hist.List()[0]
	if e.DeliveryError == "" || e.Error == "" {
		t.Errorf("history = %+v", e)
	}
}

func TestDirectOpenURLBuiltin(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	var opened string
	a.openURL = func(u string) error { opened = u; return nil }
	sim.copyText = "go lang"

	a.onMainShortcut()
	a.chooseAction(skillIndex(t, a, "web-search"))
	if opened != "https://www.bing.com/search?q=go+lang" {
		t.Errorf("opened = %q", opened)
	}
	if a.resPhase.Peek() != phaseDone || !a.resDone.Peek() || a.resNoticeKey.Peek() != "" {
		t.Errorf("phase=%q done=%v notice=%q", a.resPhase.Peek(), a.resDone.Peek(), a.resNoticeKey.Peek())
	}
	if !strings.Contains(a.resText.Peek(), "www.bing.com") {
		t.Errorf("summary text = %q", a.resText.Peek())
	}
	e := a.hist.List()[0]
	if e.SkillID != "web-search" || e.Delivery != "www.bing.com" {
		t.Errorf("history = %+v", e)
	}
}

func TestDedicatedSkillShortcutRunsDirectly(t *testing.T) {
	srv := openAIServer(t, "shortcut answer", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.FallbackClipboard = false
	cfg.Skills[2].Shortcut = "CmdOrCtrl+Alt+P"
	a, _, sim, env := newTestApp(t, cfg)
	a.registerInitialShortcuts()
	fn, ok := env.handlers["polish"]
	if !ok {
		t.Fatalf("dedicated shortcut not registered: %v", env.regs)
	}
	sim.copyText = "draft text"
	fn() // simulates pressing the polish shortcut
	if a.resSkillName.Peek() != "润色" || a.resText.Peek() != "shortcut answer" || a.resPhase.Peek() != phaseDone {
		t.Errorf("skill=%q text=%q phase=%q", a.resSkillName.Peek(), a.resText.Peek(), a.resPhase.Peek())
	}
	if sim.pasteCalls != 1 {
		t.Errorf("paste calls = %d", sim.pasteCalls)
	}
}

func TestShortcutRegistrationConflictsAndRecorders(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Skills[0].Shortcut = "CmdOrCtrl+Alt+T"
	cfg.Skills[2].Shortcut = "CmdOrCtrl+Alt+P"
	a, _, sim, env := newTestApp(t, cfg)
	a.registerInitialShortcuts()
	if env.regs["main"] != config.DefaultMainShortcut {
		t.Errorf("main shortcut = %q", env.regs["main"])
	}
	if env.regs["translate"] != "CmdOrCtrl+Alt+T" || env.regs["polish"] != "CmdOrCtrl+Alt+P" {
		t.Errorf("skill shortcuts = %v", env.regs)
	}
	// The main handler captures and opens the actions panel.
	sim.copyText = "x"
	env.handlers["main"]()
	if a.stage.Peek() != stageActions {
		t.Errorf("main handler stage = %q", a.stage.Peek())
	}

	// A skill shortcut that collides with the main shortcut is refused and the
	// previous registrations stay in place.
	c := a.cfg.Clone()
	c.Skills[0].Shortcut = config.DefaultMainShortcut
	err := a.commitConfig(c)
	if err == nil || !strings.Contains(err.Error(), "快捷键冲突") {
		t.Fatalf("conflict error = %v", err)
	}
	if a.cfg.Skills[0].Shortcut != "CmdOrCtrl+Alt+T" {
		t.Errorf("config changed after failed commit")
	}
	if env.regs["translate"] != "CmdOrCtrl+Alt+T" || env.regs["main"] != config.DefaultMainShortcut {
		t.Errorf("registrations after rollback = %v", env.regs)
	}

	// Editing the main shortcut pauses and then applies the new recorder value.
	newKey, err := ui.ParseKeyShortcut("CmdOrCtrl+Alt+K")
	if err != nil {
		t.Fatal(err)
	}
	a.mainKey.Set(newKey)
	a.mainRecorderOnRecording(true)
	if _, still := env.regs["main"]; still {
		t.Errorf("main shortcut still registered while recording: %v", env.regs)
	}
	a.mainRecorderOnRecording(false)
	wantMain := normalizeShortcut(newKey.Accelerator())
	if a.cfg.MainShortcut != wantMain || env.regs["main"] != wantMain {
		t.Errorf("main shortcut after recording = %q regs=%v want=%q", a.cfg.MainShortcut, env.regs, wantMain)
	}

	// A skill's saved shortcut is paused while its recorder edits and restored
	// when recording stops.
	a.selectSkill("translate")
	a.skillRecorderOnRecording(true)
	if _, still := env.regs["translate"]; still {
		t.Errorf("skill shortcut still registered while recording: %v", env.regs)
	}
	a.skillRecorderOnRecording(false)
	if env.regs["translate"] != "CmdOrCtrl+Alt+T" {
		t.Errorf("skill shortcut not restored: %v", env.regs)
	}

	// Saving a skill through the editor drafts commits its shortcut.
	a.newSkill()
	a.sName.Set("Test Skill")
	a.sSystem.Set("Reply: {{text}}")
	a.sOutput.Set(config.OutputPopup)
	recKey, _ := ui.ParseKeyShortcut("CmdOrCtrl+Alt+U")
	a.sKey.Set(recKey)
	a.saveSkill()
	wantSkillAcc := normalizeShortcut(recKey.Accelerator())
	if got := a.cfg.FindSkill(a.sID.Peek()); got == nil || got.Name != "Test Skill" || got.Shortcut != wantSkillAcc {
		t.Errorf("saved skill = %+v want acc %q", got, wantSkillAcc)
	}
	if env.regs[a.sID.Peek()] != wantSkillAcc {
		t.Errorf("new skill shortcut not registered: %v", env.regs)
	}
}

func TestNormalizeShortcutKeepsLinuxModifiersDistinct(t *testing.T) {
	cases := []struct{ acc, want string }{
		{"Super+s", "Super+s"},
		{"Ctrl+s", "Ctrl+s"},
		{"Super+Shift+s", "Super+Shift+s"},
	}
	for _, tc := range cases {
		if got := normalizeShortcutForOS(tc.acc, "linux"); got != tc.want {
			t.Errorf("normalizeShortcutForOS(%q, linux) = %q, want %q", tc.acc, got, tc.want)
		}
	}
	if got := normalizeShortcutForOS("Super+s", "darwin"); got != "CmdOrCtrl+s" {
		t.Errorf("macOS Super shortcut = %q", got)
	}
}

func TestBuildJobModelOptionsAndTranslationThinkingOverride(t *testing.T) {
	cfg := config.DefaultConfig()
	temp := 0.6
	cfg.Providers[0].Thinking = true
	cfg.Providers[0].MaxTokens = 2048
	cfg.Providers[0].Temperature = &temp
	a, _, _, _ := newTestApp(t, cfg)

	translate := *cfg.FindSkill("translate")
	job, err := a.buildJob(translate, selection.CaptureResult{Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if job.thinking || job.maxTokens != 2048 || job.temperature == nil || *job.temperature != 0.6 {
		t.Errorf("translation model options = %+v", job)
	}

	explain := *cfg.FindSkill("explain")
	job, err = a.buildJob(explain, selection.CaptureResult{Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if !job.thinking {
		t.Errorf("explain should inherit provider thinking setting")
	}
}

func TestHistoryActions(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	a.hist.Add(history.Entry{ID: "a", Input: "one", Result: "first"})
	a.hist.Add(history.Entry{ID: "b", Input: "two", Result: "second"})
	a.refreshHistory()
	a.toggleHistoryExpand("a")
	if a.expandedHistory.Peek() != "a" {
		t.Errorf("expanded = %q", a.expandedHistory.Peek())
	}
	a.copyHistoryResult(a.hist.List()[0])
	if a.clip.ReadText() != "second" {
		t.Errorf("copied history result = %q", a.clip.ReadText())
	}
	// First click arms delete, second deletes.
	a.deleteHistory("a")
	if len(a.hist.List()) != 2 || a.expandedHistory.Peek() != "a" {
		t.Fatalf("first delete click should only arm")
	}
	a.deleteHistory("a")
	if len(a.hist.List()) != 1 || a.hist.List()[0].ID != "b" || a.expandedHistory.Peek() != "" {
		t.Errorf("after delete: %+v expanded=%q", a.hist.List(), a.expandedHistory.Peek())
	}
	a.clearHistory()
	if len(a.hist.List()) != 1 {
		t.Fatalf("first clear click should only arm")
	}
	a.clearHistory()
	if len(a.hist.List()) != 0 || len(a.historySig.Peek()) != 0 {
		t.Errorf("history not cleared: %+v", a.hist.List())
	}
}

func TestCommitLitePersistsGeneralSettings(t *testing.T) {
	cfg := config.DefaultConfig()
	a, _, _, _ := newTestApp(t, cfg)
	c := a.cfg.Clone()
	c.AutoPaste = false
	c.RestoreClipboard = false
	c.FallbackClipboard = false
	c.Proxy = config.Proxy{Mode: config.ProxyCustom, URL: "socks5://127.0.0.1:1080"}
	a.commitSetting(c, "status.saved")
	if a.cfg.AutoPaste || a.cfg.RestoreClipboard || a.cfg.FallbackClipboard {
		t.Errorf("toggles not saved: %+v", a.cfg)
	}
	if a.cfg.Proxy.Mode != config.ProxyCustom || a.cfg.Proxy.URL != "socks5://127.0.0.1:1080" {
		t.Errorf("proxy not saved: %+v", a.cfg.Proxy)
	}
	if a.statusKind.Peek() != "ok" {
		t.Errorf("status = %q/%q", a.statusText.Peek(), a.statusKind.Peek())
	}
	a.changeLanguage(config.LanguageEN)
	if a.cfg.Language != config.LanguageEN || a.lang.Peek() != config.LanguageEN {
		t.Errorf("language not saved: %q", a.cfg.Language)
	}
	// Persisted to disk.
	loaded, _, err := config.LoadOrCreate(a.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Language != config.LanguageEN || loaded.Proxy.Mode != config.ProxyCustom || loaded.AutoPaste {
		t.Errorf("persisted config = %+v", loaded)
	}
}

func TestPermissionRequestHookUpdatesSignal(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	a.permSupported = true
	a.permCheck = func() permState { return permDenied }
	a.permRequest = func(done func(permState)) { done(permGranted) }
	a.permGuide = func(done func(permState)) { done(permGranted) }
	a.refreshPermission()
	if a.permSig.Peek() != permDenied {
		t.Fatalf("perm = %v", a.permSig.Peek())
	}
	a.requestPermission()
	if a.permSig.Peek() != permGranted {
		t.Errorf("perm after request = %v", a.permSig.Peek())
	}
	a.permSig.Set(permDenied)
	a.guidePermission()
	if a.permSig.Peek() != permGranted {
		t.Errorf("perm after guide = %v", a.permSig.Peek())
	}
}

func TestExportImportActions(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	cfg := a.cfg.Clone()
	cfg.Providers[0].APIKey = "sk-secret"
	if err := config.Save(a.cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	a.cfg = cfg
	exportPath := filepath.Join(t.TempDir(), "export.json")
	var savedDefault string
	a.saveFile = func(name string) (string, error) { savedDefault = name; return exportPath, nil }
	a.exportConfig()
	if savedDefault == "" || a.statusKind.Peek() != "ok" || !strings.Contains(a.statusText.Peek(), "已导出") {
		t.Fatalf("export status=%q kind=%q", a.statusText.Peek(), a.statusKind.Peek())
	}
	data, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-secret") {
		t.Fatalf("export contains API key")
	}

	// Modify exported config and import it.
	imported := strings.Replace(string(data), `"language": "zh"`, `"language": "en"`, 1)
	if err := os.WriteFile(exportPath, []byte(imported), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile = func() (string, error) { return exportPath, nil }
	a.importConfig()
	if a.cfg.Language != config.LanguageEN || a.lang.Peek() != config.LanguageEN {
		t.Fatalf("import did not apply language: %+v status=%q", a.cfg.Language, a.statusText.Peek())
	}
	if a.cfg.Providers[0].APIKey != "sk-secret" {
		t.Errorf("import dropped existing API key: %q", a.cfg.Providers[0].APIKey)
	}
	if a.statusKind.Peek() != "ok" {
		t.Errorf("import status = %q / %q", a.statusText.Peek(), a.statusKind.Peek())
	}
	// Invalid import reports an error and keeps the config.
	os.WriteFile(exportPath, []byte(`{"providers":[{"id":"p","protocol":"grpc"}]}`), 0o600)
	a.importConfig()
	if a.statusKind.Peek() != "err" || !strings.Contains(a.statusText.Peek(), "protocol") {
		t.Errorf("invalid import status = %q / %q", a.statusText.Peek(), a.statusKind.Peek())
	}
}

func TestOnPanelBlurHidesOnlyTransientStages(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	a.stage.Set(stageActions)
	a.runSeq = 5
	a.onPanelBlur()
	if a.runSeq != 6 {
		t.Errorf("blur in actions stage did not dismiss: runSeq=%d", a.runSeq)
	}
	a.stage.Set(stageResult)
	a.runSeq = 10
	a.onPanelBlur()
	if a.runSeq != 10 {
		t.Errorf("blur in result stage dismissed the result: runSeq=%d", a.runSeq)
	}
}

type postQueue struct {
	mu  sync.Mutex
	fns []func()
}

func (q *postQueue) post(fn func()) {
	q.mu.Lock()
	q.fns = append(q.fns, fn)
	q.mu.Unlock()
}

func (q *postQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.fns) == 0 {
			q.mu.Unlock()
			return
		}
		fn := q.fns[0]
		q.fns = q.fns[1:]
		q.mu.Unlock()
		fn()
	}
}

func waitFor(t *testing.T, q *postQueue, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if q != nil {
			q.drain()
		}
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestStopStreamingCancelsRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	q := &postQueue{}
	a.postHook = q.post
	a.goAsync = func(fn func()) { go fn() }
	sim.copyText = "long text"

	a.onMainShortcut()
	waitFor(t, q, "actions panel", func() bool { return a.stage.Peek() == stageActions })
	a.chooseAction(skillIndex(t, a, "translate"))
	waitFor(t, q, "first delta", func() bool { return a.resText.Peek() == "partial" })
	a.stopStreaming()
	waitFor(t, q, "cancelled phase", func() bool { return a.resPhase.Peek() == phaseCancelled })
	if a.resPhase.Peek() != phaseCancelled || !a.resDone.Peek() || a.resNoticeKey.Peek() != "panel.cancelled" {
		t.Errorf("phase=%q done=%v notice=%q text=%q", a.resPhase.Peek(), a.resDone.Peek(), a.resNoticeKey.Peek(), a.resText.Peek())
	}
	if len(a.hist.List()) != 0 {
		t.Errorf("cancelled run should not record history: %+v", a.hist.List())
	}
}

func TestTakenShortcutRollsBackConfigAndRecordedKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Skills[0].Shortcut = "CmdOrCtrl+Alt+T"
	a, _, _, env := newTestApp(t, cfg)
	a.registerInitialShortcuts()
	if env.regs["main"] != config.DefaultMainShortcut || env.regs["translate"] != "CmdOrCtrl+Alt+T" {
		t.Fatalf("initial registrations = %v", env.regs)
	}
	// An accelerator the OS reports as taken is refused and the old set stays.
	env.taken["CmdOrCtrl+Alt+X"] = true
	env.taken["Ctrl+Alt+X"] = true
	env.taken["Ctrl+Alt+x"] = true // the recorder stores letter keys lower-case
	c := a.cfg.Clone()
	c.MainShortcut = "CmdOrCtrl+Alt+X"
	err := a.commitConfig(c)
	if err == nil || !strings.Contains(err.Error(), "已被其他应用占用") {
		t.Fatalf("taken shortcut error = %v", err)
	}
	if a.cfg.MainShortcut != config.DefaultMainShortcut {
		t.Errorf("config changed to %q after failed commit", a.cfg.MainShortcut)
	}
	if env.regs["main"] != config.DefaultMainShortcut || env.regs["translate"] != "CmdOrCtrl+Alt+T" {
		t.Errorf("registrations after failed commit = %v", env.regs)
	}
	// Recording the same taken key through the shortcut recorder reverts the
	// field and keeps the previous shortcut active.
	ks, err := ui.ParseKeyShortcut("CmdOrCtrl+Alt+X")
	if err != nil {
		t.Fatal(err)
	}
	a.mainKey.Set(ks)
	a.mainRecorderOnRecording(true)
	if _, ok := env.regs["main"]; ok {
		t.Errorf("main shortcut not paused while recording: %v", env.regs)
	}
	if env.regs["translate"] != "CmdOrCtrl+Alt+T" {
		t.Errorf("skill shortcut lost while recording main: %v", env.regs)
	}
	a.mainRecorderOnRecording(false)
	if a.cfg.MainShortcut != config.DefaultMainShortcut || env.regs["main"] != config.DefaultMainShortcut {
		t.Errorf("after failed recording: cfg=%q regs=%v", a.cfg.MainShortcut, env.regs)
	}
	if a.mainKey.Peek() != parseKeyOrZero(config.DefaultMainShortcut) {
		t.Errorf("main key field not reverted: %+v", a.mainKey.Peek())
	}
	if a.statusKind.Peek() != "err" {
		t.Errorf("status kind = %q (%q)", a.statusKind.Peek(), a.statusText.Peek())
	}
}
