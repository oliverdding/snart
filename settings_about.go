package main

import (
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/i18n"
)

func (a *App) permLabel() string {
	lang := a.lang.Get()
	switch a.permSig.Get() {
	case permGranted:
		return i18n.T(lang, "about.permGranted")
	case permDenied:
		return i18n.T(lang, "about.permDenied")
	default:
		return i18n.T(lang, "about.permNa")
	}
}

func (a *App) permColor() s.Attr {
	switch a.permSig.Get() {
	case permGranted:
		return s.TextColor(s.Palette.Success)
	case permDenied:
		return s.TextColor(s.Palette.Danger)
	default:
		return s.TextColor(s.Palette.TextMuted)
	}
}

func (a *App) aboutPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	version := mygo.App.Version()
	if version == "" {
		version = "0.1.0"
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Box().Style(
				s.Width(48), s.Height(48), s.Radius(12),
				s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(iconSparkle).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.AccentText))
			})
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Snart").Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(T("about.version", version)).Style(settingsHintStyle)
			})
		})
		ui.Text(T("about.tagline")).Style(s.FontSize(13), s.LineHeight(1.45))

		settingsSection(T("about.permission"), func() {
			ui.Column().Style(settingsCardPadStyle).Children(func() {
				ui.Row().Style(settingsInlineStyle).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Dynamic(func() s.Attr {
						switch a.permSig.Get() {
						case permGranted:
							return s.Background(s.Palette.Success)
						case permDenied:
							return s.Background(s.Palette.Danger)
						default:
							return s.Background(s.Palette.TextMuted)
						}
					}))
					ui.Text(func() string { return a.permLabel() }).Style(s.FontSize(13), s.Dynamic(func() s.Attr {
						return a.permColor()
					}))
				})
				if a.permSupported {
					ui.Row().Style(settingsInlineStyle).Children(func() {
						ui.Button(T("about.requestPerm")).
							Disabled(func() bool { return a.permSig.Get() == permGranted }).
							OnClick(a.requestPermission)
						ui.Button(T("about.openSettings")).OnClick(a.guidePermission)
						ui.Button(T("about.refreshPerm")).OnClick(func() {
							a.refreshPermission()
							a.setStatusKey("status.saved", "ok")
						})
					})
				}
			})
		})

		ui.Column().Style(settingsCardPadStyle).Children(func() {
			ui.Text(func() string {
				acc := a.mainKey.Get().String()
				if a.mainKey.Get().IsZero() {
					acc = i18n.T(a.lang.Get(), "common.notSet")
				}
				return i18n.T(a.lang.Get(), "about.shortcuts", acc)
			}).Style(s.FontSize(13))
			ui.Text(T("about.configDir") + ": " + filepath.Dir(a.cfgPath)).Style(settingsHintStyle)
			ui.Row().Style(settingsInlineStyle).Children(func() {
				ui.Button(T("common.export")).OnClick(a.exportConfig)
				ui.Button(T("common.import")).OnClick(a.importConfig)
			})
		})

		ui.Column().Style(settingsCardPadStyle).Children(func() {
			ui.Text(T("about.updateNote")).Style(settingsHintStyle)
			ui.Row().Style(settingsInlineStyle).Children(func() {
				ui.Button(T("about.checkUpdates")).OnClick(a.checkForUpdates)
			})
		})
	})
}
