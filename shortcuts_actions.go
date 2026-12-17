package main

// mainRecorderOnRecording pauses the registered main shortcut while the
// recorder listens for keys, and applies the newly recorded shortcut when
// recording stops.
func (a *App) mainRecorderOnRecording(on bool) {
	if on {
		if err := a.applyBindingsWithout("main"); err != nil {
			a.setStatus(err.Error(), "err")
		}
		return
	}
	ks := a.mainKey.Peek()
	if ks.IsZero() {
		a.setStatusKey("skills.shortcutEmpty", "err")
		a.mainKey.Set(parseKeyOrZero(a.cfg.MainShortcut))
		if err := a.resumeBindings(); err != nil {
			a.setStatus(err.Error(), "err")
		}
		return
	}
	c := a.cfg.Clone()
	c.MainShortcut = normalizeShortcut(ks.Accelerator())
	if err := a.commitConfig(c); err != nil {
		a.setStatus(err.Error(), "err")
		a.mainKey.Set(parseKeyOrZero(a.cfg.MainShortcut))
		if rerr := a.resumeBindings(); rerr != nil {
			a.setStatus(rerr.Error(), "err")
		}
		return
	}
	a.setStatusKey("status.saved", "ok")
}
