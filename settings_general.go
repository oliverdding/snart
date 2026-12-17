package main

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

func (a *App) generalPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	settingsSection(T("general.shortcutSection"), func() {
		ui.Column().Style(settingsCardPadStyle).Children(func() {
			ui.Field(T("general.shortcut"), func() {
				ui.ShortcutRecorder(a.mainKey).
					Label(T("general.shortcut")).
					OnRecording(a.mainRecorderOnRecording)
			}).Description(T("general.shortcutHint"))
			if runtime.GOOS == "darwin" {
				ui.Text(T("general.macTip")).Style(settingsHintStyle)
			}
			if runtime.GOOS == "linux" {
				ui.Text(T("general.linuxTip")).Style(settingsHintStyle)
			}
		})
	})
	settingsSection(T("general.behavior"), func() {
		ui.Column().Style(settingsCardStyle).Children(func() {
			settingsToggleRow(T("general.autoPaste"), T("general.autoPasteDesc"), func() {
				ui.Switch(a.autoPaste, "").Label(T("general.autoPaste"))
			})
			ui.Divider()
			settingsToggleRow(T("general.restore"), "", func() {
				ui.Switch(a.restoreClipboard, "").Label(T("general.restore"))
			})
			ui.Divider()
			settingsToggleRow(T("general.fallback"), T("general.fallbackDesc"), func() {
				ui.Switch(a.fallbackClipboard, "").Label(T("general.fallback"))
			})
			ui.Divider()
			settingsToggleRow(T("general.language"), "", func() {
				ui.SelectNamed(a.lang, []string{config.LanguageZH, config.LanguageEN}, func(v string) string {
					return i18n.T(lang, "language."+v)
				}).Label(T("general.language"))
			})
			ui.Divider()
			settingsToggleRow(T("general.openAtLogin"), T("general.openAtLoginDesc"), func() {
				ui.Switch(a.openAtLogin, "").Label(T("general.openAtLogin"))
			})
		})
	})
	settingsSection(T("general.proxy"), func() {
		ui.Column().Style(settingsCardPadStyle).Children(func() {
			ui.Form(func() {
				ui.Field(T("general.proxyMode"), func() {
					ui.SelectNamed(a.proxyMode, []string{config.ProxySystem, config.ProxyNone, config.ProxyCustom}, func(v string) string {
						return i18n.T(lang, "proxy."+v)
					}).Label(T("general.proxyMode"))
				})
				ui.Field(T("general.proxyURL"), func() {
					ui.TextInput(a.proxyURL).
						Placeholder(T("general.proxyPlaceholder")).
						Disabled(func() bool { return a.proxyMode.Get() != config.ProxyCustom }).
						Label(T("general.proxyURL"))
				}).Description(T("general.proxyHint"))
			}).Style(s.Width(s.Fill))
		})
	})
}
