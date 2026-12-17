//go:build linux

package selection

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

type linuxSim struct{}

// NewSimulator returns the X11 XTest copy/paste simulator. Under Wayland,
// key injection needs the RemoteDesktop portal which MyGo does not expose;
// this simulator reports ErrUnavailable there so callers fall back to the
// primary selection or clipboard.
func NewSimulator() Simulator { return &linuxSim{} }

func isWaylandSession() bool {
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
}

// NewPrimarySelectionReader reads Wayland's primary selection through
// wl-clipboard. It returns nil on X11, where simulated copy is used instead.
func NewPrimarySelectionReader() PrimarySelectionReader {
	if !isWaylandSession() {
		return nil
	}
	return readPrimarySelection
}

func readPrimarySelection(ctx context.Context) (string, error) {
	path, err := exec.LookPath("wl-paste")
	if err != nil {
		return "", fmt.Errorf("%w: install wl-clipboard for Wayland selection capture: %v", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--primary", "--type", "text/plain", "--no-newline")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("read Wayland primary selection: %s", detail)
	}
	return string(out), nil
}

var (
	linuxLoadOnce sync.Once
	linuxLoadErr  error

	xOpenDisplay      func(name uintptr) uintptr
	xCloseDisplay     func(display uintptr) int32
	xStringToKeysym   func(name uintptr) uintptr
	xKeysymToKeycode  func(display, keysym uintptr) uint8
	xSync             func(display uintptr, discard int32) int32
	xTestFakeKeyEvent func(display uintptr, keycode uint32, isPress int32, delay uintptr) int32
)

func loadLinux() error {
	linuxLoadOnce.Do(func() {
		if isWaylandSession() {
			linuxLoadErr = fmt.Errorf("Wayland session does not allow simulated key input; use primary selection or clipboard fallback")
			return
		}
		if os.Getenv("DISPLAY") == "" {
			linuxLoadErr = fmt.Errorf("no X11 DISPLAY")
			return
		}
		libX11, err := dlopenFirst("libX11.so.6", "libX11.so")
		if err != nil {
			linuxLoadErr = fmt.Errorf("libX11: %w", err)
			return
		}
		libXtst, err := dlopenFirst("libXtst.so.6", "libXtst.so")
		if err != nil {
			linuxLoadErr = fmt.Errorf("libXtst: %w", err)
			return
		}
		purego.RegisterLibFunc(&xOpenDisplay, libX11, "XOpenDisplay")
		purego.RegisterLibFunc(&xCloseDisplay, libX11, "XCloseDisplay")
		purego.RegisterLibFunc(&xStringToKeysym, libX11, "XStringToKeysym")
		purego.RegisterLibFunc(&xKeysymToKeycode, libX11, "XKeysymToKeycode")
		purego.RegisterLibFunc(&xSync, libX11, "XSync")
		purego.RegisterLibFunc(&xTestFakeKeyEvent, libXtst, "XTestFakeKeyEvent")
	})
	if linuxLoadErr != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, linuxLoadErr)
	}
	return nil
}

func dlopenFirst(names ...string) (uintptr, error) {
	var last error
	for _, n := range names {
		if h, err := purego.Dlopen(n, purego.RTLD_GLOBAL|purego.RTLD_NOW); err == nil {
			return h, nil
		} else {
			last = err
		}
	}
	return 0, last
}

func linuxKeycode(d uintptr, name string) (uint32, error) {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return 0, err
	}
	ks := xStringToKeysym(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	if ks == 0 {
		return 0, fmt.Errorf("keysym %q not found", name)
	}
	kc := xKeysymToKeycode(d, ks)
	if kc == 0 {
		return 0, fmt.Errorf("keycode for %q not found", name)
	}
	return uint32(kc), nil
}

func (l *linuxSim) press(key string) error {
	if err := loadLinux(); err != nil {
		return err
	}
	d := xOpenDisplay(0)
	if d == 0 {
		return fmt.Errorf("%w: cannot open X display", ErrUnavailable)
	}
	defer xCloseDisplay(d)
	ctrl, err := linuxKeycode(d, "Control_L")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	kc, err := linuxKeycode(d, key)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	ok := xTestFakeKeyEvent(d, ctrl, 1, 0) != 0 &&
		xTestFakeKeyEvent(d, kc, 1, 0) != 0 &&
		xTestFakeKeyEvent(d, kc, 0, 12) != 0 &&
		xTestFakeKeyEvent(d, ctrl, 0, 0) != 0
	xSync(d, 0)
	if !ok {
		return fmt.Errorf("%w: XTestFakeKeyEvent failed", ErrUnavailable)
	}
	return nil
}

func (l *linuxSim) Copy() error  { return l.press("c") }
func (l *linuxSim) Paste() error { return l.press("v") }
