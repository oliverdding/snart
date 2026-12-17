package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

func (a *App) skillsPane(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ui.Watch(a.selSkill.Get, func(id string, _ string) {
		if id != a.sID.Peek() {
			a.selectSkill(id)
		}
	})
	ui.Row().Style(settingsSplitStyle).Children(func() {
		ui.Column().Style(settingsMasterStyle).Children(func() {
			ui.Button(T("skills.new")).Style(s.Width(s.Fill)).OnClick(a.newSkill)
			ui.List(func() []config.Skill { return a.skillsSig.Get() }, func(sk config.Skill) string { return sk.ID }, func(sk config.Skill, _ ui.ListRow) {
				ui.Column().Style(s.Dynamic(func() s.Attr {
					if !sk.Enabled {
						return s.Opacity(0.55)
					}
					return s.Attr{}
				}), s.Gap(2)).Children(func() {
					ui.Row().Style(settingsInlineStyle).Children(func() {
						ui.Text(func() string {
							if sk.Name != "" {
								return sk.Name
							}
							return T("common.unnamed")
						}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
						if sk.Shortcut != "" {
							ui.Text(parseKeyOrZero(sk.Shortcut).String()).Style(settingsBadgeStyle)
						}
					})
					ui.Text(func() string {
						sub := outputLabel(lang, sk.Output)
						if sk.Kind == config.KindDirect {
							sub = T("kind.direct") + " · " + sub
						}
						return sub
					}).Style(settingsHintStyle, s.SingleLine(true))
				})
			}).Select(a.selSkill).
				RowLabel(func(sk config.Skill) string {
					if sk.Name != "" {
						return sk.Name
					}
					return T("common.unnamed")
				}).
				RowStyle(s.Of(s.Padding(8, 10), s.Gap(2), s.Radius(8))).
				Label(T("tab.skills")).
				Style(s.Grow(1), s.MinHeight(0))
			ui.Text(T("settings.unsavedHint")).Style(settingsHintStyle)
			ui.Button(T("skills.restore")).Style(s.Width(s.Fill)).OnClick(a.restoreBuiltins)
		})
		ui.Box().Style(settingsColumnDivider)
		a.skillEditor(lang)
	})
}

func (a *App) skillEditor(lang string) {
	T := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	providerOptions := func() []string {
		out := []string{""}
		for _, p := range a.cfg.Providers {
			out = append(out, p.ID)
		}
		return out
	}
	ui.ScrollView().Style(settingsScrollStyle).Children(func() {
		ui.Column().Style(settingsEditorStyle).Children(func() {
			ui.Text(func() string {
				if a.sID.Get() == "" {
					return T("skills.new")
				}
				if name := a.sName.Get(); name != "" {
					return name
				}
				return T("common.unnamed")
			}).Style(settingsEditorTitleStyle)
			ui.Form(func() {
				ui.Field(T("skills.name"), func() {
					ui.TextInput(a.sName).Placeholder(T("common.unnamed")).Label(T("skills.name"))
				})
				ui.Field(T("skills.description"), func() {
					ui.TextInput(a.sDesc).Label(T("skills.description"))
				})
				ui.Field(T("skills.kind"), func() {
					ui.SelectNamed(a.sKind, []string{config.KindLLM, config.KindDirect}, func(v string) string {
						return i18n.T(lang, "kind."+v)
					}).Label(T("skills.kind"))
				})
				ui.Field(T("skills.enabled"), func() {
					ui.Switch(a.sEnabled, "").Label(T("skills.enabled"))
				})
				ui.Show(func() bool { return a.sKind.Get() == config.KindLLM }, func() {
					ui.Field(T("skills.systemPrompt"), func() {
						ui.TextArea(a.sSystem).Lines(3, 8).Style(s.Width(s.Fill)).Label(T("skills.systemPrompt"))
					})
					ui.Field(T("skills.prompt"), func() {
						ui.TextArea(a.sPrompt).Lines(2, 6).Placeholder("{{text}}").Style(s.Width(s.Fill)).Label(T("skills.prompt"))
					}).Description(T("skills.promptHint"))
					ui.Field(T("skills.provider"), func() {
						ui.SelectNamed(a.sProvider, providerOptions, func(v string) string {
							if v == "" {
								return T("skills.providerDef")
							}
							if p := a.cfg.FindProvider(v); p != nil && p.Name != "" {
								return p.Name
							}
							return v
						}).Label(T("skills.provider"))
					})
					ui.Field(T("skills.modelOverride"), func() {
						ui.TextInput(a.sModel).Placeholder(T("skills.modelOverride")).Label(T("skills.modelOverride"))
					})
					ui.Field(T("skills.thinking"), func() {
						ui.SelectNamed(a.sThinking, []string{"default", "on", "off"}, func(v string) string {
							return i18n.T(lang, "thinking."+v)
						}).Style(s.Width(s.Fill)).Label(T("skills.thinking"))
					}).Description(T("skills.thinkingHint"))
				})
				ui.Field(T("skills.output"), func() {
					ui.SelectNamed(a.sOutput, []string{config.OutputPopup, config.OutputPaste, config.OutputClipboard, config.OutputNone}, func(v string) string {
						return outputLabel(lang, v)
					}).Label(T("skills.output"))
				}).Description(T("skills.outputHint"))
				ui.Field(T("skills.shortcut"), func() {
					ui.ShortcutRecorder(a.sKey).Label(T("skills.shortcut")).OnRecording(a.skillRecorderOnRecording)
				})
				ui.Fieldset(T("skills.delivery"), func() {
					ui.Field(T("skills.deliveryType"), func() {
						ui.SelectNamed(a.dType, []string{"none", config.DeliveryWebhook, config.DeliveryOpenURL, config.DeliveryCommand}, func(v string) string {
							return i18n.T(lang, "delivery."+v)
						}).Label(T("skills.deliveryType"))
					})
					ui.Show(func() bool { return a.dType.Get() == config.DeliveryWebhook }, func() {
						ui.Field(T("skills.webhookMethod"), func() {
							ui.SelectNamed(a.dMethod, []string{"POST", "GET", "PUT", "PATCH", "DELETE"}, func(v string) string { return v }).Label(T("skills.webhookMethod"))
						})
						ui.Field(T("skills.webhookURL"), func() {
							ui.TextInput(a.dURL).Placeholder("https://example.com/webhook").Label(T("skills.webhookURL"))
						})
						ui.Field(T("skills.webhookHeaders"), func() {
							ui.TextArea(a.dHeaders).Lines(2, 5).Placeholder("Authorization: Bearer xxx").Style(s.Width(s.Fill)).Label(T("skills.webhookHeaders"))
						})
						ui.Field(T("skills.webhookBody"), func() {
							ui.TextArea(a.dBody).Lines(3, 8).Placeholder(`{"text": "{{textJSON}}", "result": "{{resultJSON}}"}`).Style(s.Width(s.Fill)).Label(T("skills.webhookBody"))
						})
					})
					ui.Show(func() bool { return a.dType.Get() == config.DeliveryOpenURL }, func() {
						ui.Field(T("skills.openURL"), func() {
							ui.TextInput(a.dURL).Placeholder("https://www.bing.com/search?q={{textURL}}").Label(T("skills.openURL"))
						})
					})
					ui.Show(func() bool { return a.dType.Get() == config.DeliveryCommand }, func() {
						ui.Field(T("skills.command"), func() {
							ui.TextInput(a.dCommand).Placeholder("/usr/bin/say").Label(T("skills.command"))
						})
						ui.Field(T("skills.commandArgs"), func() {
							ui.TextArea(a.dArgs).Lines(2, 5).Placeholder("{{text}}").Style(s.Width(s.Fill)).Label(T("skills.commandArgs"))
						})
						ui.Field(T("skills.shell"), func() {
							ui.Switch(a.dShell, "").Label(T("skills.shell"))
						})
					})
				})
				ui.Text(T("skills.templateHint")).Style(settingsHintStyle)
			}).Style(s.Width(s.Fill))
			ui.Row().Style(settingsActionRowStyle).Children(func() {
				ui.PrimaryButton(T("common.save")).OnClick(a.saveSkill)
				ui.Button(func() string { return a.deleteButtonLabel(lang, "skill", a.sID.Get()) }).OnClick(a.deleteSkill)
			})
		})
	})
}
