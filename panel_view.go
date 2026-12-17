package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

var (
	panelRootStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(16), s.Gap(10),
	)
	panelHeaderStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill))
	panelMarkStyle   = s.Of(
		s.Width(22), s.Height(22), s.Radius(6), s.NoShrink(true),
		s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center),
	)
	panelTitleStyle = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	panelMutedStyle = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	panelHintStyle  = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	panelPreviewBox = s.Of(
		s.Width(s.Fill), s.Padding(10, 12),
		s.Radius(10), s.BorderWidth(1), s.Gap(4),
	)
	panelBadgeStyle = s.Of(
		s.Padding(2, 6), s.Radius(6),
		s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
	)
	panelRowBase = s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Focused(s.BorderWidth(1), s.BorderColor(s.Palette.Focus)),
	)
	panelNumBadge = s.Of(
		s.Width(22), s.Height(22), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center), s.FontSize(11),
		s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
	)
	panelRowText    = s.Of(s.Grow(1), s.Gap(1), s.MinWidth(0))
	panelNoticeText = s.Of(s.FontSize(12))
)

// The panel uses a popover material on macOS and a Windows 11 backdrop
// where available. Its cards turn translucent over the material and stay
// opaque where the window falls back to the theme background.
func panelSurface(v ui.Reader[bool]) s.Attr {
	return s.Dynamic(func() s.Attr {
		if v.Get() {
			return s.Background(s.Palette.Surface.Alpha(0.72))
		}
		return s.Background(s.Palette.Surface)
	})
}

func panelBorder(v ui.Reader[bool]) s.Attr {
	return s.Dynamic(func() s.Attr {
		if v.Get() {
			return s.BorderColor(s.Palette.Border.Alpha(0.65))
		}
		return s.BorderColor(s.Palette.Border)
	})
}

func panelSelectedRow(v ui.Reader[bool], selected func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if !selected() {
			return s.Attr{}
		}
		bg := s.Palette.Selection
		if v.Get() {
			bg = bg.Alpha(0.85)
		}
		return s.Of(s.Background(bg), s.Hover(s.Background(bg)))
	})
}

func panelMark() ui.Element {
	return ui.Box().Style(panelMarkStyle).Children(func() {
		ui.Icon(iconSparkle).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.AccentText))
	})
}

type panelSkillItem struct {
	Skill config.Skill
	Index int
}

func enabledPanelItems(skills []config.Skill) []panelSkillItem {
	out := make([]panelSkillItem, 0, len(skills))
	for _, sk := range skills {
		if sk.Enabled {
			out = append(out, panelSkillItem{Skill: sk, Index: len(out)})
		}
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func outputLabel(lang, output string) string {
	switch output {
	case config.OutputPaste:
		return i18n.T(lang, "output.paste")
	case config.OutputClipboard:
		return i18n.T(lang, "output.clipboard")
	case config.OutputNone:
		return i18n.T(lang, "output.none")
	default:
		return i18n.T(lang, "output.popup")
	}
}

// panelView is the interface of the floating panel: an action chooser, a
// streaming result view, or a short notice.
func (a *App) panelView() {
	c := ui.Current()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	ui.Dynamic(func() {
		lang := a.lang.Get()
		ui.Column().Style(panelRootStyle, s.Dynamic(func() s.Attr {
			if vibrant.Get() {
				return s.Background(s.Transparent)
			}
			return s.Background(s.Palette.Background)
		})).Children(func() {
			ui.Shortcut(0, ui.KeyEscape, a.handleEscape)
			ui.Shortcut(0, ui.KeyUp, func() { a.moveChoice(-1) })
			ui.Shortcut(0, ui.KeyDown, func() { a.moveChoice(1) })
			ui.Shortcut(0, ui.KeyEnter, func() {
				if a.stage.Peek() == stageActions {
					a.chooseAction(a.choice.Peek())
				}
			})
			for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
				n := i + 1
				ui.Shortcut(0, k, func() { a.chooseDigit(n) })
			}
			ui.Show(func() bool { return a.stage.Get() == stageActions }, func() {
				a.actionsPane(lang, vibrant)
			}, func() {
				ui.Show(func() bool { return a.stage.Get() == stageResult }, func() {
					a.resultPane(lang, vibrant)
				}, func() {
					a.noticePane(lang)
				})
			})
		})
	})
}

func (a *App) actionsPane(lang string, vibrant ui.Reader[bool]) {
	ui.Row().Style(panelHeaderStyle).Children(func() {
		panelMark()
		ui.Text("Snart").Style(panelTitleStyle)
		ui.Spacer()
		ui.Text(i18n.T(lang, "panel.choose")).Style(panelMutedStyle)
	})
	ui.Column().Style(panelPreviewBox, panelSurface(vibrant), panelBorder(vibrant)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T(lang, "panel.captured")).Style(panelHintStyle)
			ui.Spacer()
			ui.Text(func() string {
				if a.captureSource.Get() == "clipboard" {
					return i18n.T(a.lang.Get(), "panel.fromClipboard")
				}
				return i18n.T(a.lang.Get(), "panel.fromSelection")
			}).Style(panelHintStyle)
		})
		ui.Text(func() string { return truncateRunes(a.capturedText.Get(), 260) }).Style(s.FontSize(13), s.LineHeight(1.4))
	})
	ui.Show(func() bool { return len(enabledPanelItems(a.skillsSig.Get())) == 0 }, func() {
		ui.Text(i18n.T(lang, "panel.actionsEmpty")).Style(panelMutedStyle)
	})
	ui.ScrollView().Style(s.Grow(1), s.Gap(4), s.MinHeight(0)).Children(func() {
		ui.For(
			func() []panelSkillItem { return enabledPanelItems(a.skillsSig.Get()) },
			func(item panelSkillItem) string { return item.Skill.ID },
			func(item panelSkillItem) {
				ui.Row().Focusable().
					Style(panelRowBase, panelSelectedRow(vibrant, func() bool { return a.choice.Get() == item.Index })).
					OnClick(func() { a.chooseAction(item.Index) }).
					Children(func() {
						ui.Text(fmt.Sprintf("%d", item.Index+1)).Style(panelNumBadge, s.Dynamic(func() s.Attr {
							if a.choice.Get() == item.Index {
								return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
							}
							if vibrant.Get() {
								return s.Background(s.Palette.Surface.Alpha(0.72))
							}
							return s.Background(s.Palette.Surface)
						}))
						ui.Column().Style(panelRowText).Children(func() {
							ui.Text(item.Skill.Name).Style(s.FontSize(13), s.FontWeight(s.Bold))
							if item.Skill.Description != "" {
								ui.Text(truncateRunes(item.Skill.Description, 72)).Style(panelHintStyle)
							}
						})
						if item.Skill.Shortcut != "" {
							ui.Text(parseKeyOrZero(item.Skill.Shortcut).String()).Style(panelBadgeStyle, panelSurface(vibrant))
						}
						ui.Text(outputLabel(lang, item.Skill.Output)).Style(panelBadgeStyle, panelSurface(vibrant))
					})
			},
		)
	})
	ui.Text(i18n.T(lang, "panel.hint")).Style(panelHintStyle)
}

func (a *App) resultNoticeText() string {
	key := a.resNoticeKey.Get()
	if key == "" {
		return ""
	}
	lang := a.lang.Get()
	detail := a.resNoticeDetail.Get()
	switch key {
	case "panel.pasteFailed":
		if detail != "" {
			return i18n.T(lang, "panel.pasteFailedR", detail)
		}
		return i18n.T(lang, "panel.pasteFailed")
	case "panel.sent":
		return i18n.T(lang, "panel.sent", detail)
	case "panel.deliveryFail":
		return i18n.T(lang, "panel.deliveryFail", detail)
	default:
		return i18n.T(lang, key)
	}
}

func noticeColor(kind string) s.Attr {
	switch kind {
	case "err":
		return s.TextColor(s.Palette.Danger)
	case "ok":
		return s.TextColor(s.Palette.Success)
	default:
		return s.TextColor(s.Palette.TextMuted)
	}
}

func (a *App) resultPane(lang string, vibrant ui.Reader[bool]) {
	ui.Row().Style(panelHeaderStyle).Children(func() {
		panelMark()
		ui.Text(func() string { return a.resSkillName.Get() }).Style(panelTitleStyle)
		ui.Text(func() string { return a.resProvider.Get() }).Style(panelMutedStyle, s.SingleLine(true), s.Grow(1))
	})
	ui.ScrollView().Style(s.Grow(1), s.Gap(8), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return a.resText.Get() != "" }, func() {
			markdown.Stream(a.resText, a.resDone, &a.mdOpts)
		})
		ui.Show(func() bool {
			return a.resPhase.Get() == phaseStreaming && a.resText.Get() == ""
		}, func() {
			ui.Text(func() string {
				if a.resThinking.Get() {
					return i18n.T(a.lang.Get(), "panel.thinking")
				}
				return i18n.T(a.lang.Get(), "panel.generating")
			}).Style(panelMutedStyle)
		})
		ui.Show(func() bool { return a.resPhase.Get() == phaseDelivering }, func() {
			ui.Text(func() string { return i18n.T(a.lang.Get(), "panel.delivering") }).Style(panelMutedStyle)
		})
		ui.Show(func() bool { return a.resPhase.Get() == phaseError }, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(func() string { return i18n.T(a.lang.Get(), "panel.error") }).Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
				ui.Text(func() string { return a.resError.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
		})
	})
	ui.Show(func() bool { return a.resNoticeKey.Get() != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
			s.BorderWidth(1),
		).Style(panelSurface(vibrant), panelBorder(vibrant)).Children(func() {
			ui.Text(func() string { return a.resultNoticeText() }).Style(panelNoticeText, s.Dynamic(func() s.Attr {
				return noticeColor(a.resNoticeKind.Get())
			}))
		})
	})
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Show(func() bool { return a.resPhase.Get() == phaseStreaming }, func() {
			ui.Spacer()
			ui.Button(func() string { return i18n.T(a.lang.Get(), "panel.stop") }).OnClick(a.stopStreaming)
		}, func() {
			ui.Spacer()
			ui.Button(func() string { return i18n.T(a.lang.Get(), "panel.copy") }).
				Disabled(func() bool { return a.resText.Get() == "" }).
				OnClick(a.copyResultFromPanel)
			ui.Button(func() string { return i18n.T(a.lang.Get(), "panel.paste") }).
				Disabled(func() bool {
					return a.resText.Get() == "" || a.resPhase.Get() == phaseDelivering
				}).
				OnClick(a.pasteResultFromPanel)
			ui.Button(func() string { return i18n.T(a.lang.Get(), "panel.retry") }).
				Disabled(func() bool {
					p := a.resPhase.Get()
					return p == phaseStreaming || p == phaseDelivering
				}).
				OnClick(a.retryActive)
			ui.PrimaryButton(func() string { return i18n.T(a.lang.Get(), "panel.close") }).OnClick(a.dismissPanel)
		})
	})
}

func (a *App) noticePane(lang string) {
	ui.Row().Style(panelHeaderStyle).Children(func() {
		panelMark()
		ui.Text(i18n.T(lang, "panel.notice")).Style(panelTitleStyle)
		ui.Spacer()
	})
	ui.Column().Style(s.Grow(1), s.Gap(8), s.MinWidth(0)).Children(func() {
		ui.Text(func() string { return a.noticeTitle.Get() }).Style(s.FontSize(14), s.FontWeight(s.Bold))
		ui.Text(func() string { return a.noticeBody.Get() }).Style(panelMutedStyle)
	})
	ui.Row().Style(s.Direction(s.Horizontal), s.Justify(s.End)).Children(func() {
		ui.PrimaryButton(i18n.T(lang, "panel.close")).OnClick(a.dismissPanel)
	})
}
