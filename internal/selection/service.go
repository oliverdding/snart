// Package selection reads text selected in other applications by simulating
// copy, with a clipboard fallback, and can paste results back by simulating
// paste.
package selection

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Clipboard is the subset of the system clipboard Snart uses.
type Clipboard interface {
	ReadText() string
	WriteText(string)
}

// Simulator injects the platform's copy and paste shortcuts into the
// foreground application.
type Simulator interface {
	Copy() error
	Paste() error
}

var (
	// ErrUnavailable means simulated keyboard input is not supported here,
	// such as on Wayland, or SendInput was refused.
	ErrUnavailable = errors.New("selection: simulated keyboard input is unavailable")
	// ErrPermission means the OS requires a permission (macOS Accessibility)
	// before simulated input is allowed.
	ErrPermission = errors.New("selection: accessibility permission is required")
	// ErrNoSelection means no selected text could be read.
	ErrNoSelection = errors.New("selection: no selected text")
)

const (
	SourceSelection        = "selection"
	SourcePrimarySelection = "primary-selection"
	SourceClipboard        = "clipboard"
)

// PrimarySelectionReader reads the desktop's primary selection without
// injecting keys. It is used on compositors that expose this protocol.
type PrimarySelectionReader func(context.Context) (string, error)

// CaptureResult is the text to process and where it came from.
type CaptureResult struct {
	Text              string
	Source            string
	PreviousClipboard string
	// FallbackReason explains why the clipboard was used: "permission",
	// "unavailable", "timeout", "error" or "" when the selection was read.
	FallbackReason string
}

// Service captures selections and pastes results through a Clipboard and a
// Simulator. Durations and Sleep are injectable for tests.
type Service struct {
	Clip                Clipboard
	Sim                 Simulator
	Primary             PrimarySelectionReader
	FallbackToClipboard bool
	RestoreClipboard    bool
	CopyTimeout         time.Duration
	PollInterval        time.Duration
	SentinelDelay       time.Duration
	PasteSettleDelay    time.Duration
	RestoreDelay        time.Duration
	Sleep               func(time.Duration)
}

func orDefault(v, def time.Duration) time.Duration {
	if v <= 0 {
		return def
	}
	return v
}

func (s *Service) sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	if s.Sleep != nil {
		s.Sleep(d)
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *Service) restore(text string) {
	if s.Clip != nil {
		s.Clip.WriteText(text)
	}
}

func newSentinel() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("snart-probe-%d", time.Now().UnixNano())
	}
	return "snart-probe-" + hex.EncodeToString(b[:])
}

// Capture reads the primary selection when the platform exposes it. Otherwise
// it writes a sentinel to the clipboard, simulates copy, polls for the copied
// text and restores the previous clipboard. When simulation fails or nothing
// arrives, it falls back to the previous clipboard text if FallbackToClipboard
// is set.
func (s *Service) Capture(ctx context.Context) (CaptureResult, error) {
	if s.Clip == nil {
		return CaptureResult{}, errors.New("selection: no clipboard")
	}
	if err := ctx.Err(); err != nil {
		return CaptureResult{}, err
	}
	orig := s.Clip.ReadText()
	if s.Primary != nil {
		text, err := s.Primary(ctx)
		if err == nil && strings.TrimSpace(text) != "" {
			return CaptureResult{
				Text:              text,
				Source:            SourcePrimarySelection,
				PreviousClipboard: orig,
			}, nil
		}
		if ctx.Err() != nil {
			return CaptureResult{}, ctx.Err()
		}
	}
	var simErr error
	if s.Sim != nil {
		sentinel := newSentinel()
		s.Clip.WriteText(sentinel)
		if err := s.sleep(ctx, orDefault(s.SentinelDelay, 35*time.Millisecond)); err != nil {
			s.restore(orig)
			return CaptureResult{}, err
		}
		simErr = s.Sim.Copy()
		if simErr == nil {
			timeout := orDefault(s.CopyTimeout, 700*time.Millisecond)
			poll := orDefault(s.PollInterval, 25*time.Millisecond)
			deadline := time.Now().Add(timeout)
			for {
				if err := s.sleep(ctx, poll); err != nil {
					s.restore(orig)
					return CaptureResult{}, err
				}
				t := s.Clip.ReadText()
				if t != sentinel && strings.TrimSpace(t) != "" {
					s.restore(orig)
					return CaptureResult{
						Text:              t,
						Source:            SourceSelection,
						PreviousClipboard: orig,
					}, nil
				}
				if time.Now().After(deadline) {
					simErr = fmt.Errorf("%w: timed out waiting for copied text", ErrNoSelection)
					break
				}
			}
		}
		s.restore(orig)
	} else {
		simErr = fmt.Errorf("%w: no simulator for this platform", ErrUnavailable)
	}
	reason := ""
	switch {
	case simErr == nil:
	case errors.Is(simErr, ErrPermission):
		reason = "permission"
	case errors.Is(simErr, ErrUnavailable):
		reason = "unavailable"
	case errors.Is(simErr, ErrNoSelection):
		reason = "timeout"
	default:
		reason = "error"
	}
	if s.FallbackToClipboard && strings.TrimSpace(orig) != "" {
		return CaptureResult{
			Text:              orig,
			Source:            SourceClipboard,
			PreviousClipboard: orig,
			FallbackReason:    reason,
		}, nil
	}
	if reason == "permission" {
		return CaptureResult{}, fmt.Errorf("%w: %v", ErrPermission, simErr)
	}
	if reason == "error" && simErr != nil && !s.FallbackToClipboard {
		return CaptureResult{}, fmt.Errorf("selection: simulated copy failed: %w", simErr)
	}
	if s.FallbackToClipboard && reason == "error" && simErr != nil {
		return CaptureResult{}, fmt.Errorf("%w: %v", ErrNoSelection, simErr)
	}
	return CaptureResult{}, ErrNoSelection
}

// Paste puts text on the clipboard and, after giving focus time to return to
// the previous application, simulates paste. On success it optionally
// restores previousClipboard once the paste has had time to land. When
// simulated paste is unavailable, text stays on the clipboard and the error
// wraps ErrUnavailable or ErrPermission.
func (s *Service) Paste(ctx context.Context, text, previousClipboard string) error {
	if s.Clip == nil {
		return errors.New("selection: no clipboard")
	}
	s.Clip.WriteText(text)
	if s.Sim == nil {
		return fmt.Errorf("%w: no simulator for this platform", ErrUnavailable)
	}
	if err := s.sleep(ctx, orDefault(s.PasteSettleDelay, 120*time.Millisecond)); err != nil {
		return err
	}
	if err := s.Sim.Paste(); err != nil {
		if errors.Is(err, ErrPermission) {
			return fmt.Errorf("%w: %v", ErrPermission, err)
		}
		if errors.Is(err, ErrUnavailable) {
			return fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		return err
	}
	if s.RestoreClipboard {
		delay := orDefault(s.RestoreDelay, 220*time.Millisecond)
		if s.Sleep != nil {
			s.Sleep(delay)
		} else {
			time.Sleep(delay)
		}
		s.Clip.WriteText(previousClipboard)
	}
	return nil
}
