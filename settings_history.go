package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
)

func (a *App) historyPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(settingsInlineStyle, s.Width(s.Fill)).Children(func() {
			ui.Text(T("history.limit", a.cfg.HistoryLimit)).Style(settingsHintStyle)
			ui.Spacer()
			ui.Button(func() string {
				if a.armDelete.Get() == "history:clear" {
					return T("common.confirmClear")
				}
				return T("history.clear")
			}).Disabled(func() bool { return len(a.historySig.Get()) == 0 }).OnClick(a.clearHistory)
		})
		ui.Show(func() bool { return len(a.historySig.Get()) == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconHistory).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
				ui.Text(T("history.empty")).Style(settingsMutedStyle)
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.For(func() []history.Entry { return a.historySig.Get() }, func(e history.Entry) string { return e.ID }, func(e history.Entry) {
					a.historyCard(lang, e)
				})
			})
		})
	})
}

func (a *App) historyCard(lang string, e history.Entry) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	expanded := func() bool { return a.expandedHistory.Get() == e.ID }
	ui.Column().Style(settingsCardStyle, s.Padding(14), s.Gap(8)).Children(func() {
		ui.Row().Style(settingsInlineStyle, s.Width(s.Fill)).Children(func() {
			ui.Text(e.SkillName).Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Text(e.Time.Local().Format("2006-01-02 15:04:05")).Style(settingsHintStyle)
			if e.Provider != "" {
				ui.Text(e.Provider).Style(settingsHintStyle, s.Grow(1), s.SingleLine(true))
			} else {
				ui.Spacer()
			}
			ui.Button(func() string {
				if expanded() {
					return T("history.close")
				}
				return T("history.view")
			}).OnClick(func() { a.toggleHistoryExpand(e.ID) })
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.PaddingY(2)).Children(func() {
			a.historyLine(T("history.source"), func() string {
				if expanded() {
					return e.Input
				}
				return truncateRunes(e.Input, 140)
			}, false)
			if e.Result != "" {
				a.historyLine(T("history.result"), func() string {
					if expanded() {
						return e.Result
					}
					return truncateRunes(e.Result, 180)
				}, false)
			}
		})
		if e.Delivery != "" {
			a.historyLine(T("history.delivery"), func() string { return e.Delivery }, false)
		}
		if e.DeliveryError != "" {
			a.historyLine(T("history.delivery"), func() string { return e.DeliveryError }, true)
		}
		if e.Error != "" {
			a.historyLine(T("history.error"), func() string { return e.Error }, true)
		}
		ui.Row().Style(settingsInlineStyle, s.Width(s.Fill)).Children(func() {
			ui.Button(T("history.copyResult")).Disabled(e.Result == "" && e.Input == "").OnClick(func() { a.copyHistoryResult(e) })
			ui.Spacer()
			ui.Button(func() string { return a.deleteButtonLabel(lang, "history", e.ID) }).OnClick(func() { a.deleteHistory(e.ID) })
		})
	})
}

func (a *App) historyLine(label string, value func() string, danger bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Text(label).Style(settingsHintStyle, s.NoShrink(true), s.Width(56))
		ui.Text(value).Style(s.FontSize(12), s.Grow(1), s.LineHeight(1.4), s.Dynamic(func() s.Attr {
			if danger {
				return s.TextColor(s.Palette.Danger)
			}
			return s.Attr{}
		}))
	})
}
