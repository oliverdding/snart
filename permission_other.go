//go:build !darwin || ios

package main

func (a *App) setupPermissionHooks() {
	a.permSupported = false
	a.permCheck = func() permState { return permUnsupported }
	a.permRequest = func(done func(permState)) { done(permUnsupported) }
	a.permGuide = func(done func(permState)) { done(permUnsupported) }
}
