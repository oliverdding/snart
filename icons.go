package main

import "github.com/egoist/mygo/ui"

// lineIcon builds a 16pt line icon in the current text color, following the
// system's SF Symbols-like stroke weight on every platform.
func lineIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconSparkle   = lineIcon(`<path d="M6.5 2.2l1.2 3.1 3.1 1.2-3.1 1.2-1.2 3.1-1.2-3.1-3.1-1.2 3.1-1.2z"/><path d="M12.1 9.4l.6 1.5 1.5.6-1.5.6-.6 1.5-.6-1.5-1.5-.6 1.5-.6z"/>`)
	iconGeneral   = lineIcon(`<path d="M2 4h6M12 4h2M2 8h2M8 8h6M2 12h5M11 12h3"/><circle cx="10" cy="4" r="1.5"/><circle cx="6" cy="8" r="1.5"/><circle cx="9" cy="12" r="1.5"/>`)
	iconProviders = lineIcon(`<rect x="2" y="2.5" width="12" height="4.5" rx="1.5"/><rect x="2" y="9" width="12" height="4.5" rx="1.5"/><path d="M4.5 4.75h.01M4.5 11.25h.01"/>`)
	iconSkills    = lineIcon(`<path d="M2.5 5.5h2l1-2.3L7.5 8l1-3.6 1.1 2.6h3.9"/><path d="M2.5 11h3.7l1.1 2.3 1.8-4.5 1.3 2.2h3.1"/><path d="M2.5 2.5v11" opacity=".45"/>`)
	iconHistory   = lineIcon(`<circle cx="8" cy="8" r="6"/><path d="M8 4.5V8l2.3 1.5"/>`)
	iconAbout     = lineIcon(`<circle cx="8" cy="8" r="6"/><path d="M8 7.2v4M8 5.1v.01"/>`)
)
