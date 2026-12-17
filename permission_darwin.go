//go:build darwin && !ios

package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/permissionflow"
)

func permissionStateOf(st permissionflow.Status, err error) permState {
	if err != nil {
		return permUnsupported
	}
	if st == permissionflow.Granted {
		return permGranted
	}
	return permDenied
}

func (a *App) setupPermissionHooks() {
	a.permSupported = true
	a.permCheck = func() permState {
		st, err := permissionflow.Check(permissionflow.Accessibility)
		return permissionStateOf(st, err)
	}
	a.permRequest = func(done func(permState)) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			st, err := permissionflow.Request(ctx, permissionflow.Accessibility)
			done(permissionStateOf(st, err))
		}()
	}
	a.permGuide = func(done func(permState)) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			st, err := permissionflow.Guide(ctx, permissionflow.Accessibility, permissionflow.GuideOptions{})
			done(permissionStateOf(st, err))
		}()
	}
}
