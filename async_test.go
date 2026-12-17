package main

import (
	"strings"
	"testing"
	"time"

	"github.com/oliverdding/snart/internal/config"
)

// TestAsyncCaptureAndStreamingQueue exercises the same goroutine + main-thread
// queue path the real windows use: capture on a worker, then stream on a
// worker, with all signal writes posted to the main thread.
func TestAsyncCaptureAndStreamingQueue(t *testing.T) {
	srv := openAIServer(t, "async ok", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	q := &postQueue{}
	a.postHook = q.post
	a.goAsync = func(fn func()) { go fn() }
	sim.copyText = "hello async"

	a.onMainShortcut()
	waitFor(t, q, "actions panel", func() bool { return a.stage.Peek() == stageActions })
	if a.capturedText.Peek() != "hello async" {
		t.Fatalf("captured = %q", a.capturedText.Peek())
	}
	a.chooseAction(skillIndex(t, a, "translate"))
	waitFor(t, q, "stream result", func() bool {
		return a.resDone.Peek() && a.resPhase.Peek() == phaseDone
	})
	if strings.TrimSpace(a.resText.Peek()) != "async ok" {
		t.Fatalf("result = %q err=%q", a.resText.Peek(), a.resError.Peek())
	}
	waitFor(t, q, "history", func() bool { return len(a.historySig.Peek()) == 1 })
	if a.historySig.Peek()[0].Result != "async ok" {
		t.Errorf("history = %+v", a.historySig.Peek())
	}
	_ = time.Second
}
