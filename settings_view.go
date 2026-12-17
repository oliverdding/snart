package main

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"snart/internal/config"
	"snart/internal/history"
	"snart/internal/i18n"
)

var (
	settingsRootStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(16), s.Gap(12))
	settingsPaneStyle    = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	settingsScrollStyle  = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	settingsHintStyle    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	settingsMutedStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	settingsRowStyle     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(16), s.Padding(4, 0))
	settingsCardStyle    = s.Of(s.Width(s.Fill), s.Padding(12), s.Background(s.Palette.Surface), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Gap(8))
	settingsFieldStyle   = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
	settingsColStyle     = s.Of(s.Width(s.Fill), s.Gap(4))
	settingsRowWrapStyle = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	settingsStatusStyle  = s.Of(s.Width(s.Fill), s.Padding(6, 0))
	sideListRow          = s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Gap(2))
	sideListSelected     = s.Of(s.Background(s.Palette.Selection), s.Hover(s.Background(s.Palette.Selection)))
	sideBadgeStyle       = s.Of(s.Padding(1, 6), s.Radius(5), s.Background(s.Palette.Surface), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	historyCardStyle     = s.Of(s.Width(s.Fill), s.Padding(12), s.Background(s.Palette.Surface), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Gap(6))
)

func settingRow(lang, titleKey, descKey string, control func()) {
	ui.Row().Style(settingsRowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
			ui.Text(i18n.T(lang, titleKey)).Style(s.FontSize(13))
			if descKey != "" {
				ui.Text(i18n.T(lang, descKey)).Style(settingsHintStyle)
			}
		})
		control()
	})
}

func labeledField(lang, label string, hint string, control func()) {
	ui.Column().Style(settingsColStyle).Children(func() {
		ui.Text(label).Style(settingsFieldStyle)
		control()
		if hint != "" {
			ui.Text(hint).Style(settingsHintStyle)
		}
	})
}

// settingsView is the interface of the settings window. It rebuilds when the
// interface language changes; all state lives in the App's signals and config.
func (a *App) settingsView() {
	ui.Dynamic(func() {
		lang := a.lang.Get()
		T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
		ui.Column().Style(settingsRootStyle).Children(func() {
			ui.Tabs(a.tab,
				T("tab.general"), T("tab.providers"), T("tab.skills"), T("tab.history"), T("tab.about"),
			)
			ui.TabPanels(a.tab,
				func() { a.generalPane(lang) },
				func() { a.providersPane(lang) },
				func() { a.skillsPane(lang) },
				func() { a.historyPane(lang) },
				func() { a.aboutPane(lang) },
			)
			ui.Show(func() bool { return a.statusText.Get() != "" }, func() {
				ui.Row().Style(settingsStatusStyle).Children(func() {
					ui.Text(func() string { return a.statusText.Get() }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
						switch a.statusKind.Get() {
						case "err":
							return s.TextColor(s.Palette.Danger)
						case "ok":
							return s.TextColor(s.Palette.Success)
						default:
							return s.TextColor(s.Palette.TextMuted)
						}
					}))
				})
			})
		})
	})
}

// ---- General ----

func (a *App) generalPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.ScrollView().Style(settingsPaneStyle, s.Gap(12)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 0, 12, 0)).Children(func() {
			ui.Column().Style(settingsColStyle, s.Gap(6)).Children(func() {
				ui.Text(T("general.shortcut")).Style(settingsFieldStyle)
				ui.ShortcutRecorder(a.mainKey).
					Label(T("general.shortcut")).
					OnRecording(a.mainRecorderOnRecording)
				ui.Text(T("general.shortcutHint")).Style(settingsHintStyle)
				if runtime.GOOS == "darwin" {
					ui.Text(T("general.macTip")).Style(settingsHintStyle)
				}
				if runtime.GOOS == "linux" {
					ui.Text(T("general.linuxTip")).Style(settingsHintStyle)
				}
			})
			ui.Divider()
			settingRow(lang, "general.autoPaste", "general.autoPasteDesc", func() {
				ui.Switch(a.autoPaste, "").Label(T("general.autoPaste"))
			})
			settingRow(lang, "general.restore", "", func() {
				ui.Switch(a.restoreClipboard, "").Label(T("general.restore"))
			})
			settingRow(lang, "general.fallback", "general.fallbackDesc", func() {
				ui.Switch(a.fallbackClipboard, "").Label(T("general.fallback"))
			})
			settingRow(lang, "general.language", "", func() {
				ui.SelectNamed(a.lang, []string{config.LanguageZH, config.LanguageEN}, func(v string) string {
					return i18n.T(lang, "language."+v)
				}).Label(T("general.language"))
			})
			settingRow(lang, "general.openAtLogin", "general.openAtLoginDesc", func() {
				ui.Switch(a.openAtLogin, "").Label(T("general.openAtLogin"))
			})
			ui.Divider()
			ui.Text(T("general.proxy")).Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Column().Style(settingsColStyle, s.Gap(6)).Children(func() {
				labeledField(lang, T("general.proxyMode"), "", func() {
					ui.SelectNamed(a.proxyMode, []string{config.ProxySystem, config.ProxyNone, config.ProxyCustom}, func(v string) string {
						return i18n.T(lang, "proxy."+v)
					}).Label(T("general.proxyMode"))
				})
				labeledField(lang, T("general.proxyURL"), T("general.proxyHint"), func() {
					ui.TextInput(a.proxyURL).
						Placeholder(T("general.proxyPlaceholder")).
						Disabled(func() bool { return a.proxyMode.Get() != config.ProxyCustom }).
						Label(T("general.proxyURL"))
				})
			})

			// Persist general settings as they change.
			ui.Watch(a.autoPaste.Get, func(v, _ bool) {
				if a.cfg.AutoPaste == v {
					return
				}
				c := a.cfg.Clone()
				c.AutoPaste = v
				a.commitSetting(c, "status.saved")
			})
			ui.Watch(a.restoreClipboard.Get, func(v, _ bool) {
				if a.cfg.RestoreClipboard == v {
					return
				}
				c := a.cfg.Clone()
				c.RestoreClipboard = v
				a.commitSetting(c, "status.saved")
			})
			ui.Watch(a.fallbackClipboard.Get, func(v, _ bool) {
				if a.cfg.FallbackClipboard == v {
					return
				}
				c := a.cfg.Clone()
				c.FallbackClipboard = v
				a.commitSetting(c, "status.saved")
			})
			ui.Watch(a.proxyMode.Get, func(v, _ string) {
				if a.cfg.Proxy.Mode == v {
					return
				}
				c := a.cfg.Clone()
				c.Proxy.Mode = v
				a.commitSetting(c, "status.saved")
			})
			ui.Watch(a.proxyURL.Get, func(v, _ string) {
				trimmed := strings.TrimSpace(v)
				if a.cfg.Proxy.URL == trimmed {
					return
				}
				c := a.cfg.Clone()
				c.Proxy.URL = trimmed
				a.commitSetting(c, "status.saved")
			})
			ui.Watch(a.lang.Get, func(v, _ string) {
				if a.cfg.Language == v {
					return
				}
				a.changeLanguage(v)
			})
			ui.Watch(a.openAtLogin.Get, func(v, _ bool) {
				a.startOpenAtLogin(v)
			})
		})
	})
}

// ---- Providers ----

func protocolOptions() []string {
	return []string{
		config.ProtocolOpenAIChat,
		config.ProtocolOpenAIResponses,
		config.ProtocolAnthropic,
		config.ProtocolGemini,
	}
}

func (a *App) providersPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14)).Children(func() {
		ui.Column().Style(s.Width(250), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.Button(T("providers.new")).OnClick(a.newProvider)
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
				ui.For(func() []config.Provider { return a.providersSig.Get() }, func(p config.Provider) string { return p.ID }, func(p config.Provider) {
					ui.Column().Focusable().
						Style(sideListRow, s.Dynamic(func() s.Attr {
							if a.selProvider.Get() == p.ID {
								return sideListSelected
							}
							return sideListRow
						})).
						OnClick(func() { a.selectProvider(p.ID) }).Children(func() {
						ui.Row().Style(settingsRowWrapStyle).Children(func() {
							name := p.Name
							if name == "" {
								name = T("common.unnamed")
							}
							ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
							ui.Show(func() bool {
								return a.defaultProviderSig.Get() == p.ID
							}, func() {
								ui.Text(T("providers.default")).Style(sideBadgeStyle)
							})
						})
						model := p.Model
						if model == "" {
							model = T("common.notSet")
						}
						ui.Text(p.Protocol+" · "+model).Style(settingsHintStyle, s.SingleLine(true))
					})
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.ScrollView().Style(settingsScrollStyle, s.Gap(10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 0, 12, 0)).Children(func() {
					labeledField(lang, T("providers.name"), "", func() {
						ui.TextInput(a.pName).Placeholder(T("providers.name")).Label(T("providers.name"))
					})
					labeledField(lang, T("providers.protocol"), "", func() {
						ui.SelectNamed(a.pProtocol, protocolOptions(), func(v string) string {
							return i18n.T(lang, "protocol."+v)
						}).Label(T("providers.protocol"))
					})
					labeledField(lang, T("providers.baseURL"), T("providers.baseHint"), func() {
						ui.TextInput(a.pBaseURL).Placeholder("https://api.openai.com/v1").Label(T("providers.baseURL"))
					})
					labeledField(lang, T("providers.apiKey"), T("providers.apiKeyHint"), func() {
						ui.TextInput(a.pAPIKey).Placeholder(T("providers.apiKeyHint")).Label(T("providers.apiKey"))
					})
					labeledField(lang, T("providers.model"), T("providers.modelHint"), func() {
						ui.TextInput(a.pModel).Placeholder(T("providers.modelHint")).Label(T("providers.model"))
					})
					ui.Row().Style(settingsRowWrapStyle).Children(func() {
						ui.PrimaryButton(T("common.save")).OnClick(a.saveProvider)
						ui.Button(func() string {
							if a.testingProvider.Get() {
								return i18n.T(a.lang.Get(), "providers.testing")
							}
							return i18n.T(a.lang.Get(), "providers.test")
						}).Disabled(func() bool { return a.testingProvider.Get() }).OnClick(a.testProvider)
						ui.Button(T("providers.setDefault")).
							Disabled(func() bool {
								id := a.pID.Get()
								return id == "" || a.defaultProviderSig.Get() == id
							}).
							OnClick(a.setDefaultProvider)
						ui.Show(func() bool {
							id := a.pID.Get()
							return id != "" && a.defaultProviderSig.Get() == id
						}, func() {
							ui.Text(T("providers.isDefault")).Style(settingsHintStyle)
						})
						ui.Spacer()
						ui.Button(func() string {
							if a.selProvider.Peek() != "" && a.armDelete.Get() == "provider:"+a.selProvider.Peek() {
								return i18n.T(a.lang.Get(), "common.confirmDelete")
							}
							return i18n.T(a.lang.Get(), "common.delete")
						}).Disabled(func() bool { return a.selProvider.Get() == "" }).OnClick(a.deleteProvider)
					})
				})
			})
		})
	})
}

// ---- Skills ----

func (a *App) skillsPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14)).Children(func() {
		ui.Column().Style(s.Width(270), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.Row().Style(settingsRowWrapStyle).Children(func() {
				ui.Button(T("skills.new")).OnClick(a.newSkill)
				ui.Button(T("skills.restore")).OnClick(a.restoreBuiltins)
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
				ui.For(func() []config.Skill { return a.skillsSig.Get() }, func(sk config.Skill) string { return sk.ID }, func(sk config.Skill) {
					ui.Column().Focusable().
						Style(sideListRow, s.Dynamic(func() s.Attr {
							if a.selSkill.Get() == sk.ID {
								return sideListSelected
							}
							return sideListRow
						}), s.Dynamic(func() s.Attr {
							if !sk.Enabled {
								return s.Opacity(0.55)
							}
							return s.Attr{}
						})).
						OnClick(func() { a.selectSkill(sk.ID) }).Children(func() {
						ui.Row().Style(settingsRowWrapStyle).Children(func() {
							name := sk.Name
							if name == "" {
								name = T("common.unnamed")
							}
							ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
							if sk.Shortcut != "" {
								ui.Text(parseKeyOrZero(sk.Shortcut).String()).Style(sideBadgeStyle)
							}
						})
						sub := outputLabel(lang, sk.Output)
						if sk.Kind == config.KindDirect {
							sub = T("kind.direct") + " · " + sub
						}
						ui.Text(sub).Style(settingsHintStyle, s.SingleLine(true))
					})
				})
			})
			ui.Text(T("settings.unsavedHint")).Style(settingsHintStyle)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.ScrollView().Style(settingsScrollStyle, s.Gap(10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 0, 12, 0)).Children(func() {
					labeledField(lang, T("skills.name"), "", func() {
						ui.TextInput(a.sName).Placeholder(T("common.unnamed")).Label(T("skills.name"))
					})
					labeledField(lang, T("skills.description"), "", func() {
						ui.TextInput(a.sDesc).Label(T("skills.description"))
					})
					ui.Row().Style(settingsRowWrapStyle, s.Align(s.End)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
							ui.Text(T("skills.kind")).Style(settingsFieldStyle)
							ui.SelectNamed(a.sKind, []string{config.KindLLM, config.KindDirect}, func(v string) string {
								return i18n.T(lang, "kind."+v)
							}).Label(T("skills.kind"))
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(T("skills.enabled")).Style(s.FontSize(13))
							ui.Switch(a.sEnabled, "").Label(T("skills.enabled"))
						})
					})
					ui.Show(func() bool { return a.sKind.Get() == config.KindLLM }, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							labeledField(lang, T("skills.systemPrompt"), "", func() {
								ui.TextArea(a.sSystem).Lines(3, 8).Style(s.Width(s.Fill)).Label(T("skills.systemPrompt"))
							})
							labeledField(lang, T("skills.prompt"), T("skills.promptHint"), func() {
								ui.TextArea(a.sPrompt).Lines(2, 6).Placeholder("{{text}}").Style(s.Width(s.Fill)).Label(T("skills.prompt"))
							})
							ui.Row().Style(settingsRowWrapStyle, s.Align(s.End)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
									ui.Text(T("skills.provider")).Style(settingsFieldStyle)
									ui.SelectNamed(a.sProvider, func() []string {
										out := []string{""}
										for _, p := range a.cfg.Providers {
											out = append(out, p.ID)
										}
										return out
									}(), func(v string) string {
										if v == "" {
											return i18n.T(lang, "skills.providerDef")
										}
										if p := a.cfg.FindProvider(v); p != nil && p.Name != "" {
											return p.Name
										}
										return v
									}).Label(T("skills.provider"))
								})
								ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
									ui.Text(T("skills.modelOverride")).Style(settingsFieldStyle)
									ui.TextInput(a.sModel).Placeholder(T("skills.modelOverride")).Label(T("skills.modelOverride"))
								})
							})
						})
					})
					ui.Row().Style(settingsRowWrapStyle, s.Align(s.End)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
							ui.Text(T("skills.output")).Style(settingsFieldStyle)
							ui.SelectNamed(a.sOutput, []string{config.OutputPopup, config.OutputPaste, config.OutputClipboard, config.OutputNone}, func(v string) string {
								return outputLabel(lang, v)
							}).Label(T("skills.output"))
							ui.Text(T("skills.outputHint")).Style(settingsHintStyle)
						})
						ui.Column().Style(s.Width(220), s.Gap(4)).Children(func() {
							ui.Text(T("skills.shortcut")).Style(settingsFieldStyle)
							ui.ShortcutRecorder(a.sKey).
								Label(T("skills.shortcut")).
								OnRecording(a.skillRecorderOnRecording)
						})
					})
					ui.Divider()
					ui.Column().Style(settingsColStyle, s.Gap(6)).Children(func() {
						ui.Text(T("skills.delivery")).Style(s.FontSize(13), s.FontWeight(s.Bold))
						labeledField(lang, T("skills.deliveryType"), "", func() {
							ui.SelectNamed(a.dType, []string{"none", config.DeliveryWebhook, config.DeliveryOpenURL, config.DeliveryCommand}, func(v string) string {
								return i18n.T(lang, "delivery."+v)
							}).Label(T("skills.deliveryType"))
						})
						ui.Show(func() bool { return a.dType.Get() == config.DeliveryWebhook }, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Row().Style(settingsRowWrapStyle, s.Align(s.End)).Children(func() {
									ui.Column().Style(s.Width(130), s.Gap(4)).Children(func() {
										ui.Text(T("skills.webhookMethod")).Style(settingsFieldStyle)
										ui.SelectNamed(a.dMethod, []string{"POST", "GET", "PUT", "PATCH", "DELETE"}, func(v string) string { return v }).Label(T("skills.webhookMethod"))
									})
									ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
										ui.Text(T("skills.webhookURL")).Style(settingsFieldStyle)
										ui.TextInput(a.dURL).Placeholder("https://example.com/webhook").Label(T("skills.webhookURL"))
									})
								})
								labeledField(lang, T("skills.webhookHeaders"), "", func() {
									ui.TextArea(a.dHeaders).Lines(2, 5).Placeholder("Authorization: Bearer {{resultJSON}}").Style(s.Width(s.Fill)).Label(T("skills.webhookHeaders"))
								})
								labeledField(lang, T("skills.webhookBody"), "", func() {
									ui.TextArea(a.dBody).Lines(3, 8).Placeholder("{\"text\": \"{{textJSON}}\", \"result\": \"{{resultJSON}}\"}").Style(s.Width(s.Fill)).Label(T("skills.webhookBody"))
								})
							})
						})
						ui.Show(func() bool { return a.dType.Get() == config.DeliveryOpenURL }, func() {
							labeledField(lang, T("skills.openURL"), "", func() {
								ui.TextInput(a.dURL).Placeholder("https://www.bing.com/search?q={{textURL}}").Label(T("skills.openURL"))
							})
						})
						ui.Show(func() bool { return a.dType.Get() == config.DeliveryCommand }, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								labeledField(lang, T("skills.command"), "", func() {
									ui.TextInput(a.dCommand).Placeholder("/usr/bin/say").Label(T("skills.command"))
								})
								labeledField(lang, T("skills.commandArgs"), "", func() {
									ui.TextArea(a.dArgs).Lines(2, 5).Placeholder("{{text}}").Style(s.Width(s.Fill)).Label(T("skills.commandArgs"))
								})
								ui.Row().Style(settingsRowWrapStyle).Children(func() {
									ui.Switch(a.dShell, "").Label(T("skills.shell"))
									ui.Text(T("skills.shell")).Style(s.FontSize(13))
								})
							})
						})
						ui.Text(T("skills.templateHint")).Style(settingsHintStyle)
					})
					ui.Row().Style(settingsRowWrapStyle).Children(func() {
						ui.PrimaryButton(T("common.save")).OnClick(a.saveSkill)
						ui.Button(func() string {
							id := a.sID.Peek()
							if id != "" && a.armDelete.Get() == "skill:"+id {
								return i18n.T(a.lang.Get(), "common.confirmDelete")
							}
							return i18n.T(a.lang.Get(), "common.delete")
						}).OnClick(a.deleteSkill)
					})
				})
			})
		})
	})
}

// ---- History ----

func (a *App) historyPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.Column().Style(settingsPaneStyle, s.Gap(10)).Children(func() {
		ui.Row().Style(settingsRowWrapStyle).Children(func() {
			ui.Text(T("history.limit", a.cfg.HistoryLimit)).Style(settingsHintStyle)
			ui.Spacer()
			ui.Button(func() string {
				if a.armDelete.Get() == "history:clear" {
					return i18n.T(a.lang.Get(), "common.confirmClear")
				}
				return i18n.T(a.lang.Get(), "history.clear")
			}).Disabled(func() bool { return len(a.historySig.Get()) == 0 }).OnClick(a.clearHistory)
		})
		ui.Show(func() bool { return len(a.historySig.Get()) == 0 }, func() {
			ui.Text(T("history.empty")).Style(settingsMutedStyle)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.For(func() []history.Entry { return a.historySig.Get() }, func(e history.Entry) string { return e.ID }, func(e history.Entry) {
				ui.Column().Style(historyCardStyle).Children(func() {
					ui.Row().Style(settingsRowWrapStyle).Children(func() {
						ui.Text(e.SkillName).Style(s.FontSize(13), s.FontWeight(s.Bold))
						ui.Text(e.Time.Local().Format("2006-01-02 15:04:05")).Style(settingsHintStyle)
						if e.Provider != "" {
							ui.Text(e.Provider).Style(settingsHintStyle, s.Grow(1), s.SingleLine(true))
						} else {
							ui.Spacer()
						}
						ui.Button(func() string {
							if a.expandedHistory.Get() == e.ID {
								return i18n.T(a.lang.Get(), "history.close")
							}
							return i18n.T(a.lang.Get(), "history.view")
						}).OnClick(func() { a.toggleHistoryExpand(e.ID) })
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.Text(func() string {
							label := i18n.T(a.lang.Get(), "history.source")
							text := e.Input
							if a.expandedHistory.Get() != e.ID {
								text = truncateRunes(text, 140)
							}
							return label + "：" + text
						}).Style(s.FontSize(12))
						if e.Result != "" {
							ui.Text(func() string {
								label := i18n.T(a.lang.Get(), "history.result")
								text := e.Result
								if a.expandedHistory.Get() != e.ID {
									text = truncateRunes(text, 180)
								}
								return label + "：" + text
							}).Style(s.FontSize(12))
						}
					})
					if e.Delivery != "" {
						ui.Text(T("history.delivery") + "：" + e.Delivery).Style(settingsHintStyle)
					}
					if e.DeliveryError != "" {
						ui.Text(T("history.delivery")+"："+e.DeliveryError).Style(settingsHintStyle, s.TextColor(s.Palette.Danger))
					}
					if e.Error != "" {
						ui.Text(T("history.error")+"："+e.Error).Style(settingsHintStyle, s.TextColor(s.Palette.Danger))
					}
					ui.Row().Style(settingsRowWrapStyle).Children(func() {
						ui.Button(T("history.copyResult")).Disabled(e.Result == "" && e.Input == "").OnClick(func() { a.copyHistoryResult(e) })
						ui.Spacer()
						ui.Button(func() string {
							if a.armDelete.Get() == "history:"+e.ID {
								return i18n.T(a.lang.Get(), "common.confirmDelete")
							}
							return i18n.T(a.lang.Get(), "common.delete")
						}).OnClick(func() { a.deleteHistory(e.ID) })
					})
				})
			})
		})
	})
}

// ---- About ----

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
	ui.ScrollView().Style(settingsPaneStyle, s.Gap(12)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 0, 12, 0)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("Snart").Style(s.FontSize(22), s.FontWeight(s.Bold))
				ui.Text(T("about.version", version)).Style(settingsMutedStyle)
				ui.Text(T("about.tagline")).Style(s.FontSize(13))
			})
			ui.Column().Style(settingsCardStyle).Children(func() {
				ui.Text(T("about.permission")).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Text(func() string { return a.permLabel() }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
					return a.permColor()
				}))
				if a.permSupported {
					ui.Row().Style(settingsRowWrapStyle).Children(func() {
						ui.Button(T("about.requestPerm")).
							Disabled(func() bool { return a.permSig.Get() == permGranted }).
							OnClick(a.requestPermission)
						ui.Button(T("about.openSettings")).OnClick(a.guidePermission)
						ui.Button(T("about.refreshPerm")).OnClick(func() { a.refreshPermission(); a.setStatusKey("status.saved", "ok") })
					})
				}
			})
			ui.Column().Style(settingsCardStyle).Children(func() {
				ui.Text(func() string {
					acc := a.mainKey.Get().String()
					if a.mainKey.Get().IsZero() {
						acc = i18n.T(a.lang.Get(), "common.notSet")
					}
					return i18n.T(a.lang.Get(), "about.shortcuts", acc)
				}).Style(s.FontSize(13))
				ui.Text(func() string {
					return i18n.T(a.lang.Get(), "about.configDir") + "：" + filepath.Dir(a.cfgPath)
				}).Style(settingsHintStyle)
				ui.Row().Style(settingsRowWrapStyle).Children(func() {
					ui.Button(T("common.export")).OnClick(a.exportConfig)
					ui.Button(T("common.import")).OnClick(a.importConfig)
				})
			})
			ui.Column().Style(settingsCardStyle).Children(func() {
				ui.Text(T("about.updateNote")).Style(settingsHintStyle)
				ui.Row().Style(settingsRowWrapStyle).Children(func() {
					ui.Button(T("about.checkUpdates")).OnClick(a.checkForUpdates)
				})
			})
		})
	})
}
