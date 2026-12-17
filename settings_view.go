package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

const (
	sectionGeneral   = "general"
	sectionProviders = "providers"
	sectionSkills    = "skills"
	sectionHistory   = "history"
	sectionAbout     = "about"
)

type settingsSectionItem struct {
	id       string
	titleKey string
	icon     *ui.SVG
}

var settingsSections = []settingsSectionItem{
	{sectionGeneral, "tab.general", iconGeneral},
	{sectionProviders, "tab.providers", iconProviders},
	{sectionSkills, "tab.skills", iconSkills},
	{sectionHistory, "tab.history", iconHistory},
	{sectionAbout, "tab.about", iconAbout},
}

var (
	settingsRootStyle         = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	settingsSidebarStyle      = s.Of(s.Width(212), s.NoShrink(true))
	settingsSidebarListStyle  = s.Of(s.Grow(1), s.Padding(8), s.Gap(6))
	settingsPaneStyle         = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	settingsHeaderStyle       = s.Of(s.Width(s.Fill), s.Padding(22, 28, 10, 28), s.Gap(2))
	settingsTitleStyle        = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	settingsSubtitleStyle     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	settingsScrollStyle       = s.Of(s.Grow(1), s.MinHeight(0))
	settingsContentStyle      = s.Of(s.Width(s.Fill), s.MaxWidth(720), s.Padding(18, 28), s.Gap(16))
	settingsStatusBarStyle    = s.Of(s.Width(s.Fill), s.Padding(10, 28), s.Align(s.Center))
	settingsSectionTitleStyle = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
	settingsCardStyle         = s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	settingsCardPadStyle      = s.Of(settingsCardStyle, s.Padding(14), s.Gap(10))
	settingsRowStyle          = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(16), s.Padding(8, 14))
	settingsHintStyle         = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.4))
	settingsMutedStyle        = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	settingsBadgeStyle        = s.Of(s.Padding(1, 6), s.Radius(5), s.Background(s.Palette.Background), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	settingsSplitStyle        = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch))
	settingsMasterStyle       = s.Of(s.Width(232), s.NoShrink(true), s.Padding(20, 16, 16, 20), s.Gap(8), s.MinHeight(0))
	settingsColumnDivider     = s.Of(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
	settingsEditorStyle       = s.Of(s.Width(s.Fill), s.MaxWidth(700), s.Padding(20, 28, 28, 24), s.Gap(16))
	settingsEditorTitleStyle  = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	settingsActionRowStyle    = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.PaddingTop(4))
	settingsInlineStyle       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
)

func settingsSection(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(settingsSectionTitleStyle)
		body()
	})
}

func settingsToggleRow(title, desc string, control func()) {
	ui.Row().Style(settingsRowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(13))
			if desc != "" {
				ui.Text(desc).Style(settingsHintStyle)
			}
		})
		control()
	})
}

func statusColor(kind string) s.Attr {
	switch kind {
	case "err":
		return s.TextColor(s.Palette.Danger)
	case "ok":
		return s.TextColor(s.Palette.Success)
	default:
		return s.TextColor(s.Palette.TextMuted)
	}
}

func (a *App) deleteButtonLabel(lang, kind, id string) string {
	if id != "" && a.armDelete.Get() == kind+":"+id {
		return i18n.T(lang, "common.confirmDelete")
	}
	return i18n.T(lang, "common.delete")
}

// watchSettings persists the general settings as they change. Registered once
// at the root of the settings view, so switching sections does not affect it.
func (a *App) watchSettings() {
	commit := func(change func(*config.Config)) {
		c := a.cfg.Clone()
		change(c)
		a.commitSetting(c, "status.saved")
	}
	ui.Watch(a.autoPaste.Get, func(v, _ bool) {
		if a.cfg.AutoPaste != v {
			commit(func(c *config.Config) { c.AutoPaste = v })
		}
	})
	ui.Watch(a.restoreClipboard.Get, func(v, _ bool) {
		if a.cfg.RestoreClipboard != v {
			commit(func(c *config.Config) { c.RestoreClipboard = v })
		}
	})
	ui.Watch(a.fallbackClipboard.Get, func(v, _ bool) {
		if a.cfg.FallbackClipboard != v {
			commit(func(c *config.Config) { c.FallbackClipboard = v })
		}
	})
	ui.Watch(a.proxyMode.Get, func(v, _ string) {
		if a.cfg.Proxy.Mode != v {
			commit(func(c *config.Config) { c.Proxy.Mode = v })
		}
	})
	ui.Watch(a.proxyURL.Get, func(v, _ string) {
		trimmed := strings.TrimSpace(v)
		if a.cfg.Proxy.URL != trimmed {
			commit(func(c *config.Config) { c.Proxy.URL = trimmed })
		}
	})
	ui.Watch(a.lang.Get, func(v, _ string) {
		if a.cfg.Language != v {
			a.changeLanguage(v)
		}
	})
	ui.Watch(a.openAtLogin.Get, func(v, _ bool) {
		a.startOpenAtLogin(v)
	})
}

// watchSettingsStatus makes successful saves brief feedback instead of a
// permanent green status bar. Errors stay visible until the next action.
func (a *App) watchSettingsStatus() {
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(a.statusText.Get, func(text, _ string) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if text == "" || a.statusKind.Peek() != "ok" {
			return
		}
		c := ui.Current()
		cancel = c.After(3*time.Second, func() {
			cancel = nil
			if a.statusText.Peek() == text && a.statusKind.Peek() == "ok" {
				a.setStatus("", "")
			}
		})
	})
}

// settingsView is the settings window: a native source-list sidebar on the
// left and a scrollable pane on the right. It rebuilds as the language or
// chosen section changes; all state lives in the App's signals and config.
func (a *App) settingsView() {
	a.watchSettings()
	a.watchSettingsStatus()
	c := ui.Current()
	bar := c.TitleBar()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	ui.Dynamic(func() {
		lang := a.lang.Get()
		section := a.section.Get()
		T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
		ui.Row().Style(settingsRootStyle).Children(func() {
			a.settingsSidebar(T, bar, vibrant)
			ui.Box().Style(settingsColumnDivider)
			// The sidebar shows the window material; the pane stays opaque so
			// controls keep their contrast, as in System Settings.
			ui.Column().Style(settingsPaneStyle, s.Background(s.Palette.Background)).Children(func() {
				ui.Column().Style(s.Dynamic(func() s.Attr {
					b := bar.Get()
					return s.Of(settingsHeaderStyle, s.PaddingTop(b.Bottom+12), s.PaddingRight(max(b.Right, 28)))
				})).DragWindow().Children(func() {
					ui.Text(T("tab." + section)).Style(settingsTitleStyle)
					ui.Text(T("tab." + section + "Desc")).Style(settingsSubtitleStyle)
				})
				ui.Divider()
				ui.ScrollView().Style(settingsScrollStyle).Children(func() {
					ui.Column().Style(settingsContentStyle).Children(func() {
						a.settingsPane(section, lang)
					})
				})
				a.settingsStatus()
			})
		})
	})
}

func (a *App) settingsSidebar(T func(string, ...any) string, bar ui.Reader[ui.TitleBar], vibrant ui.Reader[bool]) {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		st := settingsSidebarStyle
		if !vibrant.Get() {
			st = s.Of(st, s.Background(s.Palette.Surface))
		}
		return st
	})).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Width(s.Fill), s.Height(bar.Get().Bottom), s.NoShrink(true))
		})).DragWindow()
		ui.Column().Style(settingsSidebarListStyle).Children(func() {
			ui.Sidebar(a.section, func() {
				for _, sec := range settingsSections {
					ui.SidebarItem(sec.id, sec.icon, T(sec.titleKey))
				}
			}).Label(T("settings.title")).Style(s.Grow(1))
		})
	})
}

func (a *App) settingsStatus() {
	ui.Show(func() bool { return a.statusText.Get() != "" }, func() {
		ui.Divider()
		ui.Row().Style(settingsStatusBarStyle).Children(func() {
			ui.Text(func() string { return a.statusText.Get() }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
				return statusColor(a.statusKind.Get())
			}))
		})
	})
}

func (a *App) settingsPane(section, lang string) {
	switch section {
	case sectionProviders:
		a.providersPane(lang)
	case sectionSkills:
		a.skillsPane(lang)
	case sectionHistory:
		a.historyPane(lang)
	case sectionAbout:
		a.aboutPane(lang)
	default:
		a.generalPane(lang)
	}
}
