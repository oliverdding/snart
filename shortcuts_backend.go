package main

import (
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo"
)

// shortcutBinding is one global shortcut to register: a stable ID (also the
// portal shortcut ID), the accelerator in Snart's stored syntax, a human
// description for compositor settings and the callback run on activation.
type shortcutBinding struct {
	ID          string
	Accelerator string
	Description string
	Run         func()
}

// shortcutBackend owns the set of registered global shortcuts.
type shortcutBackend interface {
	// Set replaces the registered set with bindings. On failure the previous
	// set stays registered (best effort).
	Set(bindings []shortcutBinding) error
	// Close unregisters everything and releases backend resources.
	Close() error
}

// shortcutTakenError reports that the OS refused an accelerator, usually
// because another application owns it.
type shortcutTakenError struct {
	Accelerator string
	Err         error
}

func (e *shortcutTakenError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Accelerator, e.Err)
	}
	return e.Accelerator
}

func (e *shortcutTakenError) Unwrap() error { return e.Err }

func sameShortcutSet(a, b []shortcutBinding) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Accelerator != b[i].Accelerator {
			return false
		}
	}
	return true
}

func cloneBindings(b []shortcutBinding) []shortcutBinding {
	return append([]shortcutBinding(nil), b...)
}

// mygoShortcutBackend registers shortcuts through MyGo's GlobalShortcut
// module (Carbon hot keys on macOS, RegisterHotKey on Windows). Linux uses the
// GlobalShortcuts portal backend instead.
type mygoShortcutBackend struct {
	mu         sync.Mutex
	register   func(id, acc, desc string, fn func()) error
	unregister func(acc string)
	current    []shortcutBinding
}

func newMygoShortcutBackend(register func(id, acc, desc string, fn func()) error, unregister func(acc string)) *mygoShortcutBackend {
	return &mygoShortcutBackend{register: register, unregister: unregister}
}

func (b *mygoShortcutBackend) unregisterAll() {
	for _, bd := range b.current {
		b.unregister(bd.Accelerator)
	}
}

func (b *mygoShortcutBackend) registerAll(bindings []shortcutBinding) error {
	for _, bd := range bindings {
		if err := b.register(bd.ID, bd.Accelerator, bd.Description, bd.Run); err != nil {
			return &shortcutTakenError{Accelerator: bd.Accelerator, Err: err}
		}
	}
	return nil
}

func (b *mygoShortcutBackend) Set(bindings []shortcutBinding) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if sameShortcutSet(b.current, bindings) {
		// Same keys and IDs: keep the native registrations but remember the
		// fresh descriptions and callbacks.
		b.current = cloneBindings(bindings)
		return nil
	}
	old := b.current
	b.unregisterAll()
	b.current = nil
	if err := b.registerAll(bindings); err != nil {
		for _, bd := range bindings {
			b.unregister(bd.Accelerator)
		}
		b.current = old
		_ = b.registerAll(old)
		return err
	}
	b.current = cloneBindings(bindings)
	return nil
}

func (b *mygoShortcutBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.unregisterAll()
	b.current = nil
	return nil
}

// newMygoPlatformShortcutBackend registers global shortcuts with MyGo's
// GlobalShortcut module on every desktop. On Linux MyGo uses the
// GlobalShortcuts portal under Wayland (and XWayland when available) and
// X11 grabs on X11; macOS uses Carbon hot keys and Windows RegisterHotKey.
func newMygoPlatformShortcutBackend() shortcutBackend {
	return newMygoShortcutBackend(
		func(id, acc, desc string, fn func()) error {
			return mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{
				ID:          id,
				Description: desc,
				OnKeys: func(keys string) {
					if keys == "" {
						log.Printf("snart: desktop bound no keys for shortcut %s (%s)", id, acc)
					} else {
						log.Printf("snart: shortcut %s (%s) bound to %s", id, acc, keys)
					}
				},
			}, fn)
		},
		mygo.GlobalShortcut.Unregister,
	)
}
