package main

import (
	"github.com/egoist/mygo/plugins/updater"
)

// defaultCheckUpdates opens the MyGo updater window, which checks the feed
// configured in mygo.json and explains when updates are unavailable in this
// build.
func defaultCheckUpdates() error {
	updater.CheckForUpdates()
	return nil
}
