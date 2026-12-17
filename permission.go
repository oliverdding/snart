package main

// permState is the app's view of a system permission needed for simulated
// copy/paste (macOS Accessibility).
type permState int

const (
	permUnsupported permState = iota
	permGranted
	permDenied
)
