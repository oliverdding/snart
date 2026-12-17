package selection

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeClip struct {
	text   string
	writes []string
}

func (c *fakeClip) ReadText() string { return c.text }
func (c *fakeClip) WriteText(s string) {
	c.text = s
	c.writes = append(c.writes, s)
}

type fakeSim struct {
	clip        *fakeClip
	copyText    string
	copyErr     error
	pasteErr    error
	copyCalls   int
	pasteCalls  int
	clipAtPaste string
}

func (s *fakeSim) Copy() error {
	s.copyCalls++
	if s.copyErr != nil {
		return s.copyErr
	}
	if s.copyText != "" {
		s.clip.text = s.copyText
	}
	return nil
}

func (s *fakeSim) Paste() error {
	s.pasteCalls++
	s.clipAtPaste = s.clip.text
	return s.pasteErr
}

func newSvc(clip *fakeClip, sim Simulator) *Service {
	return &Service{
		Clip: clip, Sim: sim,
		FallbackToClipboard: true, RestoreClipboard: true,
		CopyTimeout: 5 * time.Millisecond, PollInterval: time.Millisecond,
		SentinelDelay: 0, PasteSettleDelay: 0, RestoreDelay: 0,
		Sleep: func(time.Duration) {},
	}
}

func TestCaptureSimulatedCopyAndRestore(t *testing.T) {
	clip := &fakeClip{text: "original clipboard"}
	sim := &fakeSim{clip: clip, copyText: "selected words"}
	svc := newSvc(clip, sim)
	res, err := svc.Capture(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "selected words" || res.Source != SourceSelection || res.FallbackReason != "" || res.PreviousClipboard != "original clipboard" {
		t.Fatalf("result = %+v", res)
	}
	if sim.copyCalls != 1 {
		t.Errorf("copy calls = %d", sim.copyCalls)
	}
	if clip.text != "original clipboard" {
		t.Errorf("clipboard not restored: %q", clip.text)
	}
	if len(clip.writes) < 2 || !strings.HasPrefix(clip.writes[0], "snart-probe-") {
		t.Errorf("writes = %v", clip.writes)
	}
}

func TestCapturePrefersPrimarySelection(t *testing.T) {
	clip := &fakeClip{text: "original clipboard"}
	sim := &fakeSim{clip: clip, copyText: "copied text"}
	svc := newSvc(clip, sim)
	svc.FallbackToClipboard = false
	calls := 0
	svc.Primary = func(context.Context) (string, error) {
		calls++
		return "primary text", nil
	}
	res, err := svc.Capture(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "primary text" || res.Source != SourcePrimarySelection || res.PreviousClipboard != "original clipboard" || res.FallbackReason != "" {
		t.Fatalf("result = %+v", res)
	}
	if calls != 1 || sim.copyCalls != 0 || len(clip.writes) != 0 {
		t.Errorf("primary calls=%d copy calls=%d clipboard writes=%v", calls, sim.copyCalls, clip.writes)
	}
}

func TestCapturePrimaryFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(context.Context) (string, error)
	}{
		{"empty", func(context.Context) (string, error) { return " \n", nil }},
		{"error", func(context.Context) (string, error) { return "", errors.New("no primary selection") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clip := &fakeClip{text: "clipboard text"}
			sim := &fakeSim{clip: clip, copyErr: ErrUnavailable}
			svc := newSvc(clip, sim)
			svc.Primary = tc.read
			res, err := svc.Capture(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if res.Text != "clipboard text" || res.Source != SourceClipboard || res.FallbackReason != "unavailable" {
				t.Fatalf("result = %+v", res)
			}
		})
	}
}

func TestCaptureTimeoutFallsBackToClipboard(t *testing.T) {
	clip := &fakeClip{text: "previous text"}
	sim := &fakeSim{clip: clip} // copy does nothing: text stays the sentinel
	svc := newSvc(clip, sim)
	svc.Sleep = func(d time.Duration) { time.Sleep(d) }
	res, err := svc.Capture(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "previous text" || res.Source != SourceClipboard || res.FallbackReason != "timeout" {
		t.Fatalf("result = %+v", res)
	}
	if clip.text != "previous text" {
		t.Errorf("clipboard not restored: %q", clip.text)
	}

	// Fallback disabled: timeout is reported as no selection.
	clip2 := &fakeClip{text: "previous"}
	sim2 := &fakeSim{clip: clip2}
	svc2 := newSvc(clip2, sim2)
	svc2.FallbackToClipboard = false
	svc2.Sleep = func(d time.Duration) { time.Sleep(d) }
	if _, err := svc2.Capture(context.Background()); !errors.Is(err, ErrNoSelection) {
		t.Fatalf("err = %v, want ErrNoSelection", err)
	}
	if clip2.text != "previous" {
		t.Errorf("clipboard not restored after failure: %q", clip2.text)
	}
}

func TestCapturePermissionAndUnavailable(t *testing.T) {
	for _, tc := range []struct {
		err    error
		reason string
	}{
		{ErrPermission, "permission"},
		{ErrUnavailable, "unavailable"},
		{errors.New("boom"), "error"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			clip := &fakeClip{text: "from clipboard"}
			sim := &fakeSim{clip: clip, copyErr: tc.err}
			svc := newSvc(clip, sim)
			res, err := svc.Capture(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if res.Source != SourceClipboard || res.Text != "from clipboard" || res.FallbackReason != tc.reason {
				t.Errorf("result = %+v", res)
			}
			if clip.text != "from clipboard" {
				t.Errorf("clipboard not restored: %q", clip.text)
			}

			// With nothing on the clipboard, permission errors surface.
			empty := &fakeClip{}
			simEmpty := &fakeSim{clip: empty, copyErr: tc.err}
			svcEmpty := newSvc(empty, simEmpty)
			_, err = svcEmpty.Capture(context.Background())
			if tc.reason == "permission" {
				if !errors.Is(err, ErrPermission) {
					t.Errorf("err = %v, want ErrPermission", err)
				}
			} else if !errors.Is(err, ErrNoSelection) {
				t.Errorf("err = %v, want ErrNoSelection", err)
			}

			// Fallback disabled: errors are reported.
			svcNo := newSvc(&fakeClip{text: "from clipboard"}, &fakeSim{clip: clip, copyErr: tc.err})
			svcNo.FallbackToClipboard = false
			if _, err := svcNo.Capture(context.Background()); err == nil {
				t.Error("expected error with fallback disabled")
			}
		})
	}
}

func TestCaptureNilSimulatorUsesFallback(t *testing.T) {
	clip := &fakeClip{text: "clip text"}
	svc := newSvc(clip, nil)
	svc.Sim = nil
	res, err := svc.Capture(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceClipboard || res.Text != "clip text" || res.FallbackReason != "unavailable" {
		t.Fatalf("result = %+v", res)
	}
	// Empty clipboard: no selection.
	svc2 := newSvc(&fakeClip{}, nil)
	if _, err := svc2.Capture(context.Background()); !errors.Is(err, ErrNoSelection) {
		t.Fatalf("err = %v", err)
	}
}

func TestCaptureContextCancelled(t *testing.T) {
	clip := &fakeClip{text: "x"}
	sim := &fakeSim{clip: clip}
	svc := newSvc(clip, sim)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Capture(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestPasteSuccessAndRestore(t *testing.T) {
	clip := &fakeClip{text: "old clipboard"}
	sim := &fakeSim{clip: clip}
	svc := newSvc(clip, sim)
	svc.RestoreClipboard = true
	if err := svc.Paste(context.Background(), "new result", "old clipboard"); err != nil {
		t.Fatal(err)
	}
	if sim.pasteCalls != 1 || sim.clipAtPaste != "new result" {
		t.Errorf("paste calls=%d clipboard at paste=%q", sim.pasteCalls, sim.clipAtPaste)
	}
	if clip.text != "old clipboard" {
		t.Errorf("clipboard after restore = %q", clip.text)
	}

	// Restore disabled keeps the result on the clipboard.
	clip2 := &fakeClip{text: "old"}
	sim2 := &fakeSim{clip: clip2}
	svc2 := newSvc(clip2, sim2)
	svc2.RestoreClipboard = false
	if err := svc2.Paste(context.Background(), "result", "old"); err != nil {
		t.Fatal(err)
	}
	if clip2.text != "result" {
		t.Errorf("clipboard = %q, want result", clip2.text)
	}
}

func TestPasteFailureKeepsResultOnClipboard(t *testing.T) {
	clip := &fakeClip{text: "old"}
	sim := &fakeSim{clip: clip, pasteErr: fmtErr{ErrUnavailable, "no simulator"}}
	svc := newSvc(clip, sim)
	err := svc.Paste(context.Background(), "result", "old")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if clip.text != "result" {
		t.Errorf("clipboard = %q, want result kept for manual paste", clip.text)
	}

	clip2 := &fakeClip{}
	svcNil := newSvc(clip2, nil)
	svcNil.Sim = nil
	if err := svcNil.Paste(context.Background(), "result2", "old"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil sim err = %v", err)
	}
	if clip2.text != "result2" {
		t.Errorf("clipboard = %q", clip2.text)
	}
}

type fmtErr struct {
	base error
	msg  string
}

func (e fmtErr) Error() string { return e.msg }
func (e fmtErr) Unwrap() error { return e.base }
