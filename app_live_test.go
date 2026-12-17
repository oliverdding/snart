package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oliverdding/snart/internal/config"
)

// TestLiveAppTranslate drives the whole capture -> panel -> streaming ->
// history flow against a real OpenAI-compatible endpoint. Enable with
// SNART_LIVE_TEST=1 and LLM_API, API_KEY, LLM_MODEL.
func TestLiveAppTranslate(t *testing.T) {
	if os.Getenv("SNART_LIVE_TEST") == "" {
		t.Skip("set SNART_LIVE_TEST=1 to run live API tests")
	}
	base, key, model := os.Getenv("LLM_API"), os.Getenv("API_KEY"), os.Getenv("LLM_MODEL")
	if base == "" || key == "" || model == "" {
		t.Skip("LLM_API, API_KEY and LLM_MODEL are needed")
	}
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = base
	cfg.Providers[0].APIKey = key
	cfg.Providers[0].Model = model
	cfg.FallbackClipboard = false
	cfg.AutoPaste = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "Hello, world!"
	start := time.Now()
	// Capture synchronously with the test defaults, then stream asynchronously
	// through a main-thread queue as the real app does.
	a.onMainShortcut()
	if a.stage.Peek() != stageActions {
		t.Fatalf("stage = %q, want actions", a.stage.Peek())
	}
	q := &postQueue{}
	a.postHook = q.post
	a.goAsync = func(fn func()) { go fn() }
	a.chooseAction(skillIndex(t, a, "translate"))
	waitFor(t, q, "live result", func() bool { return a.resDone.Peek() && a.resPhase.Peek() != phaseStreaming })
	t.Logf("live app result after %s: phase=%s text=%q error=%q", time.Since(start).Round(time.Millisecond), a.resPhase.Peek(), a.resText.Peek(), a.resError.Peek())
	if a.resPhase.Peek() != phaseDone {
		t.Fatalf("phase = %q, error = %q", a.resPhase.Peek(), a.resError.Peek())
	}
	if strings.TrimSpace(a.resText.Peek()) == "" {
		t.Fatal("empty translation")
	}
	entries := a.hist.List()
	if len(entries) != 1 || entries[0].Result != a.resText.Peek() || entries[0].Error != "" {
		t.Errorf("history = %+v", entries)
	}
}
