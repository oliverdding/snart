package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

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
	ui.Watch(a.selProvider.Get, func(id string, _ string) {
		if id != a.pID.Peek() {
			a.selectProvider(id)
		}
	})
	ui.Row().Style(settingsSplitStyle).Children(func() {
		ui.Column().Style(settingsMasterStyle).Children(func() {
			ui.Button(T("providers.new")).Style(s.Width(s.Fill)).OnClick(a.newProvider)
			ui.List(func() []config.Provider { return a.providersSig.Get() }, func(p config.Provider) string { return p.ID }, func(p config.Provider, _ ui.ListRow) {
				ui.Row().Style(settingsInlineStyle).Children(func() {
					ui.Text(func() string {
						if p.Name != "" {
							return p.Name
						}
						return T("common.unnamed")
					}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
					ui.Show(func() bool { return a.defaultProviderSig.Get() == p.ID }, func() {
						ui.Text(T("providers.default")).Style(settingsBadgeStyle)
					})
				})
				ui.Text(func() string {
					model := p.Model
					if model == "" {
						model = T("common.notSet")
					}
					return p.Protocol + " · " + model
				}).Style(settingsHintStyle, s.SingleLine(true))
			}).Select(a.selProvider).
				RowLabel(func(p config.Provider) string {
					if p.Name != "" {
						return p.Name
					}
					return T("common.unnamed")
				}).
				RowStyle(s.Of(s.Padding(8, 10), s.Gap(2), s.Radius(8))).
				Label(T("tab.providers")).
				Style(s.Grow(1), s.MinHeight(0))
		})
		ui.Box().Style(settingsColumnDivider)
		ui.ScrollView().Style(settingsScrollStyle).Children(func() {
			ui.Column().Style(settingsEditorStyle).Children(func() {
				ui.Row().Style(settingsInlineStyle, s.Width(s.Fill)).Children(func() {
					ui.Text(func() string {
						if a.pID.Get() == "" {
							return T("providers.new")
						}
						if name := a.pName.Get(); name != "" {
							return name
						}
						return T("common.unnamed")
					}).Style(settingsEditorTitleStyle)
					ui.Show(func() bool {
						id := a.pID.Get()
						return id != "" && a.defaultProviderSig.Get() == id
					}, func() {
						ui.Text(T("providers.isDefault")).Style(settingsBadgeStyle)
					})
				})
				ui.Form(func() {
					ui.Field(T("providers.name"), func() {
						ui.TextInput(a.pName).Placeholder(T("providers.name")).Label(T("providers.name"))
					})
					ui.Field(T("providers.protocol"), func() {
						ui.SelectNamed(a.pProtocol, protocolOptions(), func(v string) string {
							return i18n.T(lang, "protocol."+v)
						}).Style(s.Width(s.Fill)).Label(T("providers.protocol"))
					})
					ui.Field(T("providers.baseURL"), func() {
						ui.TextInput(a.pBaseURL).Placeholder("https://api.openai.com/v1").Label(T("providers.baseURL"))
					}).Description(T("providers.baseHint"))
					ui.Field(T("providers.apiKey"), func() {
						ui.TextInput(a.pAPIKey).Placeholder(T("providers.apiKeyHint")).Label(T("providers.apiKey"))
					}).Description(T("providers.apiKeyHint"))
					ui.Field(T("providers.model"), func() {
						ui.TextInput(a.pModel).Placeholder(T("providers.modelHint")).Label(T("providers.model"))
					}).Description(T("providers.modelHint"))
					ui.Field(T("providers.thinking"), func() {
						ui.Switch(a.pThinking, "").Label(T("providers.thinking"))
					}).Description(T("providers.thinkingHint"))
					ui.Field(T("providers.maxTokens"), func() {
						ui.TextInput(a.pMaxTokens).Placeholder(T("providers.maxTokensHint")).Label(T("providers.maxTokens"))
					}).Description(T("providers.maxTokensHint"))
					ui.Field(T("providers.temperature"), func() {
						ui.TextInput(a.pTemperature).Placeholder(T("providers.temperatureHint")).Label(T("providers.temperature"))
					}).Description(T("providers.temperatureHint"))
				}).Style(s.Width(s.Fill))
				ui.Row().Style(settingsActionRowStyle).Children(func() {
					ui.PrimaryButton(T("common.save")).OnClick(a.saveProvider)
					ui.Button(func() string {
						if a.testingProvider.Get() {
							return T("providers.testing")
						}
						return T("providers.test")
					}).Disabled(func() bool { return a.testingProvider.Get() }).OnClick(a.testProvider)
					ui.Button(T("providers.setDefault")).
						Disabled(func() bool {
							id := a.pID.Get()
							return id == "" || a.defaultProviderSig.Get() == id
						}).
						OnClick(a.setDefaultProvider)
					ui.Spacer()
					ui.Button(func() string { return a.deleteButtonLabel(lang, "provider", a.selProvider.Get()) }).
						Disabled(func() bool { return a.selProvider.Get() == "" }).
						OnClick(a.deleteProvider)
				})
			})
		})
	})
}
