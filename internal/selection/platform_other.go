//go:build (!darwin && !windows && !linux) || ios

package selection

// NewSimulator returns nil where Snart has no keyboard simulator: clipboard
// fallback still works.
func NewSimulator() Simulator { return nil }

// Trusted reports false where there is no Accessibility permission concept.
func Trusted() bool { return true }
