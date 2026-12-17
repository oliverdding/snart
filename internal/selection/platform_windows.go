//go:build windows

package selection

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type winSim struct{}

// NewSimulator returns the Windows SendInput copy/paste simulator.
func NewSimulator() Simulator { return &winSim{} }

// NewPrimarySelectionReader returns nil on Windows, where simulated copy is
// used instead.
func NewPrimarySelectionReader() PrimarySelectionReader { return nil }

var (
	winUser32        = syscall.NewLazyDLL("user32.dll")
	procWinSendInput = winUser32.NewProc("SendInput")
)

// winKeybdInput matches KEYBDINPUT with its union slot padded to 32 bytes so
// the enclosing winInput matches INPUT's 40-byte size on 64-bit Windows.
type winKeybdInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	_         uint32
	ExtraInfo uintptr
	_         [8]byte
}

type winInput struct {
	Type uint32
	_    uint32
	Ki   winKeybdInput
}

func (w *winSim) send(key uint16, ctrl bool) error {
	if err := procWinSendInput.Find(); err != nil {
		return fmt.Errorf("%w: SendInput unavailable: %v", ErrUnavailable, err)
	}
	mk := func(vk uint16, up bool) winKeybdInput {
		var flags uint32
		if up {
			flags = 0x0002 // KEYEVENTF_KEYUP
		}
		return winKeybdInput{Vk: vk, Flags: flags}
	}
	inputs := [4]winInput{
		{Type: 1, Ki: mk(0x11, false)}, // VK_CONTROL down
		{Type: 1, Ki: mk(key, false)},
		{Type: 1, Ki: mk(key, true)},
		{Type: 1, Ki: mk(0x11, true)}, // VK_CONTROL up
	}
	r1, _, e1 := procWinSendInput.Call(4, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	runtime.KeepAlive(inputs)
	time.Sleep(10 * time.Millisecond)
	if r1 != 4 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return fmt.Errorf("%w: SendInput failed: %v", ErrUnavailable, e1)
		}
		return fmt.Errorf("%w: SendInput injected %d of 4 events", ErrUnavailable, r1)
	}
	return nil
}

func (w *winSim) Copy() error  { return w.send(0x43, true) } // 'C'
func (w *winSim) Paste() error { return w.send(0x56, true) } // 'V'
