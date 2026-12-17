// Package i18n holds Snart's small message catalog for Simplified Chinese
// and English.
package i18n

import (
	"fmt"
	"strings"
)

// T returns the message for key in lang ("en" or "zh"), formatted with args.
func T(lang, key string, args ...any) string {
	m, ok := messages[key]
	if !ok {
		if len(args) > 0 {
			return format(key, args)
		}
		return key
	}
	s := m[0]
	if lang == "en" {
		s = m[1]
	}
	if len(args) > 0 {
		return format(s, args)
	}
	return s
}

// format substitutes %s, %d and %v placeholders in order. It does not call
// fmt.Sprintf so that i18n.T is not a printf-like function to go vet, since
// message keys are often passed at runtime.
func format(s string, args []any) string {
	var b strings.Builder
	ai := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+1 < len(s) && ai < len(args) {
			switch s[i+1] {
			case '%':
				b.WriteByte('%')
				i++
				continue
			case 's', 'd', 'v':
				b.WriteString(fmt.Sprint(args[ai]))
				ai++
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Keys returns every message key, for tests.
func Keys() []string {
	out := make([]string, 0, len(messages))
	for k := range messages {
		out = append(out, k)
	}
	return out
}

var messages = map[string][2]string{
	// Tray menu
	"menu.process":     {"划词处理", "Process Selection"},
	"menu.settings":    {"设置…", "Settings…"},
	"menu.openAtLogin": {"开机自启", "Open at Login"},
	"menu.updates":     {"检查更新…", "Check for Updates…"},
	"menu.quit":        {"退出 Snart", "Quit Snart"},

	// Action / result panel
	"panel.captured":      {"选中的文本", "Selected text"},
	"panel.fromSelection": {"来自选中文本", "From selection"},
	"panel.fromClipboard": {"来自剪贴板", "From clipboard"},
	"panel.choose":        {"选择处理方式", "Choose an action"},
	"panel.hint":          {"↑↓ 选择   ↵ 执行   esc 关闭", "↑↓ Choose   ↵ Run   esc Close"},
	"panel.thinking":      {"思考中…", "Thinking…"},
	"panel.generating":    {"正在生成…", "Generating…"},
	"panel.delivering":    {"正在发送…", "Sending…"},
	"panel.stop":          {"停止生成", "Stop"},
	"panel.copy":          {"复制", "Copy"},
	"panel.paste":         {"粘贴", "Paste"},
	"panel.retry":         {"重试", "Retry"},
	"panel.close":         {"关闭", "Close"},
	"panel.copied":        {"已复制到剪贴板", "Copied to clipboard"},
	"panel.pasted":        {"已粘贴到原处", "Pasted into the original app"},
	"panel.pasteFailed":   {"已复制到剪贴板，请手动粘贴（自动粘贴不可用）", "Copied to clipboard — paste manually (auto-paste unavailable)"},
	"panel.pasteFailedR":  {"已复制到剪贴板，请手动粘贴：%s", "Copied to clipboard — paste manually: %s"},
	"panel.sent":          {"已发送：%s", "Sent: %s"},
	"panel.sentPlain":     {"已发送", "Sent"},
	"panel.deliveryFail":  {"发送失败：%s", "Delivery failed: %s"},
	"panel.cancelled":     {"已取消", "Cancelled"},
	"panel.error":         {"处理失败", "Something went wrong"},
	"panel.notice":        {"提示", "Notice"},
	"panel.noRetry":       {"没有可重试的文本", "Nothing to retry"},
	"panel.emptyResult":   {"（模型没有返回内容）", "(The model returned no content)"},
	"panel.actionsEmpty":  {"没有启用的技能，请在设置中启用或添加技能。", "No enabled skills. Enable or add one in Settings."},
	"panel.directDone":    {"已完成", "Done"},
	"output.popup":        {"弹窗", "Popup"},
	"output.paste":        {"粘贴回", "Paste back"},
	"output.clipboard":    {"剪贴板", "Clipboard"},
	"output.none":         {"静默", "Silent"},

	"error.noProvider":     {"还没有配置模型服务，请先在“模型服务”中添加并选择默认服务。", "No model provider configured. Add one in Providers and choose a default."},
	"error.emptyModel":     {"请为模型服务填写模型名称。", "Please set a model name for the provider."},
	"settings.unsavedHint": {"修改后请点击保存。", "Click Save to apply your changes."},
	"general.proxyHint":    {"自定义代理留空时请求会失败；支持 http://、https://、socks5://。", "Custom proxy must be filled in and supports http://, https:// and socks5://."},

	// Capture errors
	"capture.noText":     {"没有获取到选中的文本", "No selected text found"},
	"capture.noTextHint": {"请先选中文本；Wayland 需安装 wl-clipboard 以读取 Primary Selection，也可以先复制文本再触发快捷键。", "Select some text first; on Wayland install wl-clipboard to read the Primary Selection, or copy the text before triggering the shortcut."},
	"capture.permission": {"需要辅助功能权限", "Accessibility permission is required"},
	"capture.permHint":   {"请在系统设置的“隐私与安全性 → 辅助功能”中允许 Snart，然后重试。", "Allow Snart in System Settings → Privacy & Security → Accessibility, then try again."},
	"capture.failed":     {"获取选中文本失败：%s", "Could not read the selection: %s"},

	// Settings window shell
	"settings.title":    {"Snart 设置", "Snart Settings"},
	"tab.general":       {"通用", "General"},
	"tab.generalDesc":   {"快捷键、粘贴行为与网络代理。", "Shortcuts, paste behavior and the network proxy."},
	"tab.providers":     {"模型服务", "Providers"},
	"tab.providersDesc": {"配置模型服务与默认模型。", "Configure model providers and the default model."},
	"tab.skills":        {"技能", "Skills"},
	"tab.skillsDesc":    {"定义动作、提示词与结果处理方式。", "Define actions, prompts and how results are handled."},
	"tab.history":       {"历史", "History"},
	"tab.historyDesc":   {"仅保存在本机的最近处理记录。", "Recent runs, stored only on this device."},
	"tab.about":         {"关于", "About"},
	"tab.aboutDesc":     {"权限、配置、更新与版本信息。", "Permissions, configuration, updates and version."},

	// General
	"general.shortcutSection":  {"快捷键", "Shortcut"},
	"general.behavior":         {"行为", "Behavior"},
	"general.shortcut":         {"划词处理快捷键", "Process selection shortcut"},
	"general.shortcutHint":     {"按下快捷键会读取当前选中的文本，并在光标附近弹出动作面板。", "Press it to read the selected text and open the action panel near the pointer."},
	"general.autoPaste":        {"自动粘贴替换原选区", "Automatically paste the result back"},
	"general.autoPasteDesc":    {"输出方式为“粘贴回”的技能生成完成后会替换原选区；自动粘贴不可用时降级为复制到剪贴板。", "Skills with “Paste back” output replace the selection when done; falls back to the clipboard when unavailable."},
	"general.restore":          {"粘贴后恢复原剪贴板", "Restore the clipboard after pasting"},
	"general.fallback":         {"模拟复制失败时读取剪贴板", "Fall back to the clipboard when copy simulation fails"},
	"general.fallbackDesc":     {"在无法模拟按键（如 Wayland 或未授权）时，把当前剪贴板文本当作选中文本。", "Use the current clipboard text when key simulation is unavailable (for example on Wayland or without permission)."},
	"general.language":         {"界面语言", "Interface language"},
	"general.openAtLogin":      {"开机自启", "Open at login"},
	"general.openAtLoginDesc":  {"登录后在后台驻留系统托盘。", "Stay in the system tray after you log in."},
	"general.proxy":            {"网络代理", "Network proxy"},
	"general.proxyMode":        {"代理模式", "Proxy mode"},
	"general.proxyURL":         {"代理地址", "Proxy URL"},
	"general.proxyPlaceholder": {"例如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080", "e.g. http://127.0.0.1:7890 or socks5://127.0.0.1:1080"},
	"general.macTip":           {"macOS 首次使用需在“隐私与安全性 → 辅助功能”中授权 Snart，才能自动模拟复制和粘贴。打开设置时 Snart 会显示 Dock 图标和左上角自身的菜单栏，关闭后回到仅托盘的辅助应用模式；若使用 Thaw/Ice/Bartender 等菜单栏管理工具，请在工具中把 Snart 移到可见区域。", "On macOS, grant Snart Accessibility permission in Privacy & Security → Accessibility to simulate copy and paste. While Settings is open Snart shows a Dock icon and its own menu bar in the top-left corner, then returns to a tray-only accessory app when closed. If you use a menu bar manager such as Thaw, Ice or Bartender, move Snart to a visible section there."},
	"general.linuxTip":         {"Linux 支持 Wayland 与 X11：全局快捷键全部由 MyGo GlobalShortcut 注册（Wayland 经 GlobalShortcuts Portal，需要已安装桌面入口并在首次使用时确认授权；X11 使用系统按键抓取）。按键模拟：X11 通过 XTest 自动模拟复制/粘贴；Wayland 下无法注入按键，Snart 会优先通过 wl-clipboard 读取 Primary Selection（需安装 wl-clipboard），读取不到时降级为普通剪贴板模式（先复制文本再按快捷键，或关闭“自动粘贴”仅复制结果）。", "Linux supports Wayland and X11: global shortcuts are registered by MyGo GlobalShortcut (GlobalShortcuts portal on Wayland, which needs an installed desktop entry and a one-time confirmation; X11 grabs on X11). Key simulation: X11 uses XTest for automatic copy/paste; Wayland cannot inject key events, so Snart first reads the Primary Selection through wl-clipboard (install wl-clipboard), then falls back to the ordinary clipboard when unavailable (copy the text first and press the shortcut, or turn off auto-paste to only copy results)."},
	"shortcut.mainDesc":        {"Snart：处理选中的文本", "Snart: process the selected text"},
	"shortcut.skillDesc":       {"Snart 技能：%s", "Snart skill: %s"},
	"proxy.system":             {"跟随系统环境变量", "System environment"},
	"proxy.none":               {"不使用代理", "No proxy"},
	"proxy.custom":             {"自定义代理", "Custom proxy"},
	"language.zh":              {"简体中文", "简体中文"},
	"language.en":              {"English", "English"},
	"status.openAtLoginFailed": {"设置开机自启失败：%s", "Could not change the login item: %s"},
	"status.saved":             {"已保存", "Saved"},
	"status.saveFailed":        {"保存失败：%s", "Could not save: %s"},
	"status.invalidShortcut":   {"无效的快捷键：%s", "Invalid shortcut: %s"},

	// Common
	"common.save":          {"保存", "Save"},
	"common.delete":        {"删除", "Delete"},
	"common.new":           {"新建", "New"},
	"common.copy":          {"复制", "Copy"},
	"common.copied":        {"已复制", "Copied"},
	"common.cancel":        {"取消", "Cancel"},
	"common.export":        {"导出配置", "Export config"},
	"common.import":        {"导入配置", "Import config"},
	"common.exported":      {"配置已导出（不含 API Key）", "Config exported (API keys left out)"},
	"common.imported":      {"配置已导入", "Config imported"},
	"common.error":         {"操作失败：%s", "Failed: %s"},
	"common.confirmDelete": {"再次点击确认删除", "Click again to confirm delete"},
	"common.confirmClear":  {"再次点击确认清空", "Click again to confirm clear"},
	"common.unnamed":       {"未命名", "Unnamed"},
	"common.notSet":        {"未设置", "Not set"},
	"common.selectHint":    {"从左侧选择一项，或点击“新建”。", "Select an item on the left or click New."},

	// Providers
	"providers.new":             {"新建模型服务", "New provider"},
	"providers.name":            {"名称", "Name"},
	"providers.protocol":        {"协议格式", "Protocol"},
	"providers.baseURL":         {"Base URL", "Base URL"},
	"providers.baseHint":        {"留空使用官方默认地址；OpenAI 兼容示例：https://api.openai.com/v1", "Leave empty for the official default; OpenAI-compatible example: https://api.openai.com/v1"},
	"providers.apiKey":          {"API Key", "API key"},
	"providers.apiKeyHint":      {"本地模型可留空；密钥仅保存在本机配置文件中", "Optional for local models; stored only in the local config file"},
	"providers.model":           {"模型", "Model"},
	"providers.modelHint":       {"例如 gpt-4o-mini、deepseek-chat、claude-sonnet-4-5、gemini-2.5-flash", "e.g. gpt-4o-mini, deepseek-chat, claude-sonnet-4-5, gemini-2.5-flash"},
	"providers.thinking":        {"启用 Thinking", "Enable Thinking"},
	"providers.thinkingHint":    {"允许模型进行思考或推理；翻译技能默认关闭。是否支持取决于模型服务。", "Allow reasoning or thinking; translation disables it by default. Support depends on the provider."},
	"providers.maxTokens":       {"最大输出 Token", "Maximum output tokens"},
	"providers.maxTokensHint":   {"留空使用模型服务默认值", "Leave empty to use the provider default"},
	"providers.temperature":     {"温度", "Temperature"},
	"providers.temperatureHint": {"0–2，留空使用模型服务默认值", "0–2; leave empty to use the provider default"},
	"providers.default":         {"默认", "Default"},
	"providers.setDefault":      {"设为默认", "Set as default"},
	"providers.isDefault":       {"当前默认模型服务", "Default provider"},
	"providers.test":            {"测试连接", "Test connection"},
	"providers.testing":         {"正在测试…", "Testing…"},
	"providers.testOK":          {"连接成功，模型可用", "Connection OK — the model responded"},
	"providers.testFailed":      {"连接失败：%s", "Connection failed: %s"},
	"providers.saved":           {"模型服务已保存", "Provider saved"},
	"providers.deleted":         {"模型服务已删除", "Provider deleted"},
	"providers.needDefault":     {"请先切换默认模型服务后再删除", "Set another default provider before deleting this one"},
	"providers.nameInput":       {"名称", "Name"},
	"protocol.openai-chat":      {"OpenAI Chat Completions 兼容", "OpenAI Chat Completions compatible"},
	"protocol.openai-responses": {"OpenAI Responses API", "OpenAI Responses API"},
	"protocol.anthropic":        {"Anthropic Messages", "Anthropic Messages"},
	"protocol.gemini":           {"Google Gemini", "Google Gemini"},

	// Skills
	"skills.new":                    {"新建技能", "New skill"},
	"skills.name":                   {"名称", "Name"},
	"skills.description":            {"简介", "Description"},
	"skills.enabled":                {"启用此技能", "Enable this skill"},
	"skills.kind":                   {"技能类型", "Skill kind"},
	"kind.llm":                      {"调用模型处理", "Process with an LLM"},
	"kind.direct":                   {"直接外发（不调用模型）", "Direct delivery (no LLM)"},
	"skills.systemPrompt":           {"系统提示词", "System prompt"},
	"skills.prompt":                 {"用户提示词模板", "User prompt template"},
	"skills.promptHint":             {"使用 {{text}} 引用选中文本；留空则直接发送选中文本。", "Use {{text}} for the selected text; empty sends the text as is."},
	"skills.provider":               {"模型服务", "Provider"},
	"skills.providerDef":            {"跟随默认", "Use default"},
	"skills.modelOverride":          {"模型覆盖（可选）", "Model override (optional)"},
	"skills.thinking":               {"Thinking", "Thinking"},
	"skills.thinkingHint":           {"跟随模型服务设置，或强制开启、关闭。翻译技能默认强制关闭。", "Follow the provider setting, or force thinking on or off. Translation forces it off by default."},
	"thinking.default":              {"跟随模型服务", "Use provider setting"},
	"thinking.on":                   {"开启", "On"},
	"thinking.off":                  {"关闭", "Off"},
	"skills.output":                 {"结果处理方式", "Result output"},
	"skills.outputHint":             {"弹窗显示、自动粘贴回原处、仅复制到剪贴板，或静默执行。", "Show a popup, paste back into the selection, copy to the clipboard, or stay silent."},
	"skills.shortcut":               {"独立快捷键（可选）", "Dedicated shortcut (optional)"},
	"skills.delivery":               {"外发动作（可选）", "Delivery action (optional)"},
	"skills.deliveryType":           {"外发类型", "Delivery type"},
	"delivery.none":                 {"不外发", "None"},
	"delivery.webhook":              {"HTTP Webhook", "HTTP Webhook"},
	"delivery.open-url":             {"打开链接 / URL Scheme", "Open URL / URL scheme"},
	"delivery.command":              {"执行本机命令", "Run local command"},
	"skills.webhookMethod":          {"请求方法", "Method"},
	"skills.webhookURL":             {"请求地址", "URL"},
	"skills.webhookHeaders":         {"请求头（每行 Key: Value）", "Headers (one Key: Value per line)"},
	"skills.webhookBody":            {"请求体模板", "Body template"},
	"skills.openURL":                {"链接模板", "URL template"},
	"skills.command":                {"命令", "Command"},
	"skills.commandArgs":            {"参数（每行一个）", "Arguments (one per line)"},
	"skills.shell":                  {"通过系统 Shell 执行", "Run through the system shell"},
	"skills.templateHint":           {"模板变量：{{text}} 原文、{{result}} 结果、{{skill}} 技能名；{{textURL}}/{{resultURL}} URL 编码；{{textJSON}}/{{resultJSON}} JSON 转义。", "Template variables: {{text}}, {{result}}, {{skill}}, {{textURL}}/{{resultURL}} URL-encoded, {{textJSON}}/{{resultJSON}} JSON-escaped."},
	"skills.saved":                  {"技能已保存", "Skill saved"},
	"skills.deleted":                {"技能已删除", "Skill deleted"},
	"skills.restore":                {"恢复内置技能", "Restore built-in skills"},
	"skills.restored":               {"已恢复内置技能（自定义技能保留）", "Built-in skills restored (custom skills kept)"},
	"skills.nameRequired":           {"请填写技能名称", "Please enter a skill name"},
	"skills.deliveryRequired":       {"直接外发的技能需要配置外发动作", "A direct skill needs a delivery action"},
	"skills.shortcutConflict":       {"快捷键冲突：%s", "Shortcut conflict: %s"},
	"skills.shortcutInvalid":        {"无效的快捷键：%s", "Invalid shortcut: %s"},
	"skills.shortcutTaken":          {"快捷键 %s 已被其他应用占用", "Shortcut %s is already taken by another app"},
	"skills.shortcutRegisterFailed": {"注册全局快捷键失败：%s", "Could not register global shortcuts: %s"},
	"skills.shortcutEmpty":          {"划词处理主快捷键不能为空", "The main shortcut cannot be empty"},
	"skills.webhookURLRequired":     {"Webhook 需要填写 http(s) 地址", "A webhook needs an http(s) URL"},
	"skills.openURLRequired":        {"请填写要打开的链接模板", "Please enter the URL template"},
	"skills.commandRequired":        {"请填写要执行的命令", "Please enter a command"},

	// History
	"history.empty":      {"还没有处理历史。", "No history yet."},
	"history.clear":      {"清空历史", "Clear history"},
	"history.limit":      {"最多保留 %d 条历史记录", "Keep at most %d entries"},
	"history.source":     {"原文", "Source"},
	"history.result":     {"结果", "Result"},
	"history.delivery":   {"外发", "Delivery"},
	"history.error":      {"错误", "Error"},
	"history.view":       {"查看完整内容", "View full entry"},
	"history.copyResult": {"复制结果", "Copy result"},
	"history.close":      {"关闭", "Close"},
	"history.cleared":    {"历史已清空", "History cleared"},
	"history.deleted":    {"已删除该条历史", "Entry deleted"},

	// About
	"about.tagline":         {"划词即处理的桌面助手：翻译、解释、润色，也能把文本发送到第三方系统或本机应用。", "Select text, press a shortcut, and act on it: translate, explain, polish, or send it to any app or service."},
	"about.version":         {"版本 %s", "Version %s"},
	"about.permission":      {"辅助功能权限", "Accessibility permission"},
	"about.permGranted":     {"已授权：可以自动模拟复制与粘贴。", "Granted: copy and paste can be simulated."},
	"about.permDenied":      {"未授权：只能读取剪贴板，无法自动模拟复制/粘贴。", "Not granted: only the clipboard fallback works; copy and paste cannot be simulated."},
	"about.permNa":          {"当前系统无需此权限。", "Not required on this system."},
	"about.requestPerm":     {"请求授权", "Request permission"},
	"about.openSettings":    {"打开系统设置", "Open System Settings"},
	"about.refreshPerm":     {"重新检查", "Check again"},
	"about.permRequested":   {"已发起授权请求，请在系统提示中允许后点击“重新检查”。", "Permission requested. Allow it in the system prompt, then click Check again."},
	"about.permGuide":       {"已打开系统设置，请按提示授权。", "System Settings opened. Grant permission there."},
	"about.permRequestedOK": {"已获得辅助功能权限。", "Accessibility permission granted."},
	"about.configDir":       {"配置目录", "Config folder"},
	"about.shortcuts":       {"划词处理快捷键：%s", "Process shortcut: %s"},
	"about.checkUpdates":    {"检查更新", "Check for updates"},
	"about.updateNote":      {"自动更新由 MyGo Updater 提供；发布签名更新后，可在托盘菜单和这里检查新版本。", "Auto-update is powered by MyGo Updater. Once signed releases are published, check for updates from the tray menu or here."},
	"about.checking":        {"正在检查更新…", "Checking for updates…"},
	"about.checkFailed":     {"检查更新失败：%s", "Update check failed: %s"},
	"about.checkStarted":    {"已打开更新窗口。", "Update window opened."},
	"about.noUpdateFeed":    {"当前构建没有配置更新源，无法检查更新。", "This build has no update feed configured."},
	"about.noProviders":     {"还没有配置可用的模型服务，请先在“模型服务”中添加。", "No model provider is configured yet. Add one in Providers first."},
}
