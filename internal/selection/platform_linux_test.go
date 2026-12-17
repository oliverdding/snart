//go:build linux

package selection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrimarySelectionReaderUsesWlPaste(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$SNART_TEST_ARGS\"\nprintf 'selected primary text'\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-paste"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SNART_TEST_ARGS", argsPath)

	got, err := readPrimarySelection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != "selected primary text" {
		t.Errorf("primary text = %q", got)
	}
	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--primary\n--type\ntext/plain\n--no-newline\n"; string(args) != want {
		t.Errorf("wl-paste args = %q, want %q", args, want)
	}
}

func TestPrimarySelectionReaderRequiresWlPaste(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := readPrimarySelection(context.Background()); err == nil || !strings.Contains(err.Error(), "wl-clipboard") {
		t.Errorf("err = %v, want missing wl-clipboard error", err)
	}
}

func TestPrimarySelectionReaderOnlyOnWayland(t *testing.T) {
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	if NewPrimarySelectionReader() == nil {
		t.Fatal("Wayland should have a primary-selection reader")
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("WAYLAND_DISPLAY", "")
	if NewPrimarySelectionReader() != nil {
		t.Fatal("X11 should use simulated copy instead")
	}
}
