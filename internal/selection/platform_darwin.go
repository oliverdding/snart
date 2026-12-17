//go:build darwin && !ios

package selection

import (
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

type darwinSim struct{}

// NewSimulator returns the macOS copy/paste simulator, which posts Cmd+C and
// Cmd+V through CoreGraphics and needs Accessibility permission.
func NewSimulator() Simulator { return &darwinSim{} }

// NewPrimarySelectionReader returns nil on macOS, where simulated copy is
// used instead.
func NewPrimarySelectionReader() PrimarySelectionReader { return nil }

const (
	darwinKeyC       = 0x08 // kVK_ANSI_C
	darwinKeyV       = 0x09 // kVK_ANSI_V
	darwinCmdFlag    = 1 << 20
	cgEventSourceHID = 1 // kCGEventSourceStateHIDSystemState
	cgHIDEventTap    = 0
)

var (
	darwinLoadOnce sync.Once
	darwinLoadErr  error

	cgEventSourceCreate func(state uint32) uintptr
	cgEventCreateKey    func(source uintptr, key uint16, keyDown bool) uintptr
	cgEventSetFlags     func(event uintptr, flags uint64)
	cgEventPost         func(tap uint32, event uintptr)
	axIsProcessTrusted  func() bool
	cfReleaseFn         func(obj uintptr)
)

func loadDarwin() error {
	darwinLoadOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			darwinLoadErr = fmt.Errorf("CoreFoundation: %w", err)
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			darwinLoadErr = fmt.Errorf("CoreGraphics: %w", err)
			return
		}
		as, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			darwinLoadErr = fmt.Errorf("ApplicationServices: %w", err)
			return
		}
		purego.RegisterLibFunc(&cfReleaseFn, cf, "CFRelease")
		purego.RegisterLibFunc(&cgEventSourceCreate, cg, "CGEventSourceCreate")
		purego.RegisterLibFunc(&cgEventCreateKey, cg, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlags, cg, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventPost, cg, "CGEventPost")
		purego.RegisterLibFunc(&axIsProcessTrusted, as, "AXIsProcessTrusted")
	})
	return darwinLoadErr
}

// Trusted reports whether the process has macOS Accessibility permission for
// posting keyboard events.
func Trusted() bool {
	if err := loadDarwin(); err != nil || axIsProcessTrusted == nil {
		return false
	}
	return axIsProcessTrusted()
}

func (d *darwinSim) press(key uint16, flags uint64) error {
	if err := loadDarwin(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if axIsProcessTrusted != nil && !axIsProcessTrusted() {
		return fmt.Errorf("%w: enable Snart in System Settings > Privacy & Security > Accessibility", ErrPermission)
	}
	source := cgEventSourceCreate(cgEventSourceHID)
	if source == 0 {
		return fmt.Errorf("%w: CGEventSourceCreate failed", ErrUnavailable)
	}
	defer cfReleaseFn(source)
	post := func(down bool) error {
		ev := cgEventCreateKey(source, key, down)
		if ev == 0 {
			return fmt.Errorf("%w: CGEventCreateKeyboardEvent failed", ErrUnavailable)
		}
		defer cfReleaseFn(ev)
		cgEventSetFlags(ev, flags)
		cgEventPost(cgHIDEventTap, ev)
		return nil
	}
	if err := post(true); err != nil {
		return err
	}
	time.Sleep(15 * time.Millisecond)
	return post(false)
}

func (d *darwinSim) Copy() error  { return d.press(darwinKeyC, darwinCmdFlag) }
func (d *darwinSim) Paste() error { return d.press(darwinKeyV, darwinCmdFlag) }
