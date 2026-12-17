package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
	"github.com/oliverdding/snart/internal/selection"
)

func TestPanelViewActionsAndClick(t *testing.T) {
	srv := openAIServer(t, "**polished** result", nil)
	cfg := config.DefaultConfig()
	cfg.Providers[0].BaseURL = srv.URL + "/v1"
	cfg.Providers[0].Model = "m"
	cfg.AutoPaste = false
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyText = "draft text"

	a.onMainShortcut()
	tt := ui.NewTester(a.panelView, 440, 420)
	defer tt.Close()
	for _, want := range []string{"翻译", "解释", "润色", "总结", "浏览器搜索", "draft text"} {
		if !tt.HasText(want) {
			t.Fatalf("actions panel missing %q; texts: %q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if err := tt.Click("润色"); err != nil {
		t.Fatalf("click polish: %v", err)
	}
	tt.Advance(2 * time.Second)
	if a.resSkillName.Peek() != "润色" || a.resPhase.Peek() != phaseDone || a.resText.Peek() != "**polished** result" {
		t.Fatalf("skill result: skill=%q phase=%q text=%q err=%q", a.resSkillName.Peek(), a.resPhase.Peek(), a.resText.Peek(), a.resError.Peek())
	}
	for _, want := range []string{"润色", "polished", "result", "复制", "粘贴", "重试", "关闭"} {
		if !tt.HasText(want) {
			// The markdown text may be split into spans; check the joined text too.
			joined := strings.Join(tt.Texts(), " ")
			if !strings.Contains(joined, want) {
				t.Errorf("result view missing %q; texts: %q", want, tt.Texts())
			}
		}
	}
	if err := tt.Click("复制"); err != nil {
		t.Errorf("click copy: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.clip.ReadText() != "**polished** result" || a.resNoticeKey.Peek() != "panel.copied" {
		t.Errorf("copy button: clipboard=%q notice=%q", a.clip.ReadText(), a.resNoticeKey.Peek())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Errorf("click close: %v", err)
	}
}

func TestPanelViewKeyboardNavigationAndDigits(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Skills = []config.Skill{config.BuiltinSkills()[4], config.BuiltinSkills()[0]} // web-search, translate
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	var opened string
	a.openURL = func(u string) error { opened = u; return nil }
	sim.copyText = "kbd test"
	a.onMainShortcut()
	tt := ui.NewTester(a.panelView, 440, 420)
	defer tt.Close()

	tt.Key(0, ui.KeyDown)
	if a.choice.Peek() != 1 {
		t.Fatalf("Down did not move choice: %d", a.choice.Peek())
	}
	tt.Key(0, ui.KeyUp)
	if a.choice.Peek() != 0 {
		t.Fatalf("Up did not move choice back: %d", a.choice.Peek())
	}
	// Digit 1 runs the first enabled skill (web search).
	tt.Key(0, ui.Key1)
	tt.Advance(time.Millisecond)
	if opened != "https://www.bing.com/search?q=kbd+test" {
		t.Errorf("digit shortcut opened %q", opened)
	}
	if a.resPhase.Peek() != phaseDone || a.resNoticeKey.Peek() != "" {
		t.Errorf("phase=%q notice=%q", a.resPhase.Peek(), a.resNoticeKey.Peek())
	}
	// A fresh action panel: Enter runs the chosen skill.
	a.onMainShortcut()
	tt.Advance(time.Millisecond)
	opened = ""
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Millisecond)
	if opened == "" {
		t.Errorf("Enter did not run the chosen skill")
	}
	// Escape dismisses the panel and cancels runs.
	before := a.runSeq
	tt.Key(0, ui.KeyEscape)
	if a.runSeq <= before {
		t.Errorf("Escape did not dismiss: runSeq %d -> %d", before, a.runSeq)
	}
}

func TestPanelViewNoticeAndError(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FallbackClipboard = false
	a, _, sim, _ := newTestApp(t, cfg)
	sim.copyErr = fmt.Errorf("%w: denied", selection.ErrPermission)
	a.onMainShortcut()
	tt := ui.NewTester(a.panelView, 440, 420)
	defer tt.Close()
	for _, want := range []string{i18n.T("zh", "capture.permission"), "辅助功能", "关闭"} {
		if !tt.HasText(want) && !strings.Contains(strings.Join(tt.Texts(), ""), want) {
			t.Errorf("notice missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Errorf("close notice: %v", err)
	}

	// Error result view.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()
	cfg2 := config.DefaultConfig()
	cfg2.Providers[0].BaseURL = srv.URL
	cfg2.FallbackClipboard = false
	a2, _, sim2, _ := newTestApp(t, cfg2)
	sim2.copyText = "x"
	a2.onMainShortcut()
	a2.chooseAction(0)
	tt2 := ui.NewTester(a2.panelView, 560, 480)
	defer tt2.Close()
	joined := strings.Join(tt2.Texts(), " ")
	if !strings.Contains(joined, "处理失败") || !strings.Contains(joined, "HTTP 401") {
		t.Errorf("error view not shown: %q", tt2.Texts())
	}
	if err := tt2.Click("重试"); err != nil {
		t.Errorf("retry click: %v", err)
	}
}

func TestSettingsViewGeneralAndToggles(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	tt := ui.NewTester(a.settingsView, 960, 900)
	defer tt.Close()
	for _, want := range []string{"通用", "模型服务", "技能", "历史", "关于", "划词处理快捷键", "自动粘贴替换原选区", "不使用代理"} {
		if !tt.HasText(want) {
			t.Errorf("general tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if err := tt.Click("自动粘贴替换原选区"); err != nil {
		t.Fatalf("click auto paste switch: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.autoPaste.Peek() || a.cfg.AutoPaste {
		t.Errorf("autoPaste not toggled: signal=%v cfg=%v", a.autoPaste.Peek(), a.cfg.AutoPaste)
	}
	if err := tt.Click("粘贴后恢复原剪贴板"); err != nil {
		t.Fatalf("click restore switch: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.restoreClipboard.Peek() || a.cfg.RestoreClipboard {
		t.Errorf("restore clipboard not toggled")
	}
	if err := tt.Click("开机自启"); err != nil {
		t.Fatalf("click login switch: %v", err)
	}
	tt.Advance(time.Millisecond)
	if !a.openAtLogin.Peek() || !a.openAtLoginState {
		t.Errorf("open at login not toggled on")
	}
	// Custom proxy mode enables the URL field and persists the URL.
	if err := tt.Click("不使用代理"); err != nil {
		t.Fatalf("open proxy mode select: %v", err)
	}
	tt.Advance(time.Millisecond)
	if err := tt.Click("自定义代理"); err != nil {
		t.Fatalf("choose custom proxy: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.cfg.Proxy.Mode != config.ProxyCustom {
		t.Errorf("proxy mode = %q, want custom", a.cfg.Proxy.Mode)
	}
	if err := tt.Click("代理地址"); err != nil {
		t.Fatalf("focus proxy URL: %v", err)
	}
	tt.Type("socks5://127.0.0.1:1080")
	tt.Advance(time.Millisecond)
	if a.cfg.Proxy.URL != "socks5://127.0.0.1:1080" {
		t.Errorf("proxy URL = %q", a.cfg.Proxy.URL)
	}

	// Switching language rebuilds the view in English.
	a.changeLanguage(config.LanguageEN)
	tt.Advance(10 * time.Millisecond)
	for _, want := range []string{"General", "Providers", "Skills", "History", "About"} {
		if !tt.HasText(want) {
			t.Errorf("English view missing %q; texts=%q", want, tt.Texts())
		}
	}
	tt.Advance(3100 * time.Millisecond)
	if a.statusText.Peek() != "" {
		t.Errorf("success status should clear automatically, got %q", a.statusText.Peek())
	}
}

func TestSettingsViewProviders(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	tt := ui.NewTester(a.settingsView, 960, 1100)
	defer tt.Close()
	if err := tt.Click("模型服务"); err != nil {
		t.Fatalf("open providers tab: %v", err)
	}
	tt.Advance(time.Millisecond)
	for _, want := range []string{"新建模型服务", "OpenAI", "Base URL", "API Key", "测试连接"} {
		if !tt.HasText(want) {
			t.Errorf("providers tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	// Create a provider.
	if err := tt.Click("新建模型服务"); err != nil {
		t.Fatalf("new provider: %v", err)
	}
	tt.Advance(time.Millisecond)
	if err := tt.Click("名称"); err != nil {
		t.Fatalf("focus name: %v", err)
	}
	tt.Type("DeepSeek")
	if err := tt.Click("模型"); err != nil {
		t.Fatalf("focus model: %v", err)
	}
	tt.Type("deepseek-chat")
	if err := tt.Click("启用 Thinking"); err != nil {
		t.Fatalf("toggle thinking: %v", err)
	}
	if err := tt.Click("最大输出 Token"); err != nil {
		t.Fatalf("focus max tokens: %v", err)
	}
	tt.Type("2048")
	if err := tt.Click("温度"); err != nil {
		t.Fatalf("focus temperature: %v", err)
	}
	tt.Type("0.7")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	tt.Advance(time.Millisecond)
	if len(a.cfg.Providers) != 2 {
		t.Fatalf("providers = %+v", a.cfg.Providers)
	}
	p := a.cfg.Providers[1]
	if p.Name != "DeepSeek" || p.Model != "deepseek-chat" || p.Protocol != config.ProtocolOpenAIChat {
		t.Errorf("saved provider = %+v", p)
	}
	if !p.Thinking || p.MaxTokens != 2048 || p.Temperature == nil || *p.Temperature != 0.7 {
		t.Errorf("model options not saved: %+v", p)
	}
	if a.statusKind.Peek() != "ok" {
		t.Errorf("status = %q/%q", a.statusText.Peek(), a.statusKind.Peek())
	}
	if err := tt.Click("设为默认"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.cfg.DefaultProvider != p.ID {
		t.Errorf("default provider = %q, want %q", a.cfg.DefaultProvider, p.ID)
	}
	// Deleting OpenAI (no longer the default) requires a second confirming click.
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatalf("select openai: %v", err)
	}
	tt.Advance(time.Millisecond)
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("arm delete provider: %v", err)
	}
	tt.Advance(time.Millisecond)
	if len(a.cfg.Providers) != 2 {
		t.Fatalf("first delete click should only arm")
	}
	if err := tt.Click("再次点击确认删除"); err != nil {
		t.Fatalf("confirm delete provider: %v", err)
	}
	tt.Advance(time.Millisecond)
	if len(a.cfg.Providers) != 1 || a.cfg.Providers[0].Name != "DeepSeek" {
		t.Errorf("providers after delete = %+v", a.cfg.Providers)
	}
}

func TestSettingsViewSkills(t *testing.T) {
	a, _, _, env := newTestApp(t, config.DefaultConfig())
	tt := ui.NewTester(a.settingsView, 960, 1500)
	defer tt.Close()
	if err := tt.Click("技能"); err != nil {
		t.Fatalf("open skills tab: %v", err)
	}
	tt.Advance(time.Millisecond)
	for _, want := range []string{"新建技能", "恢复内置技能", "翻译", "系统提示词", "用户提示词模板", "保存"} {
		if !tt.HasText(want) {
			t.Errorf("skills tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	// Disable the selected (translate) skill and save.
	if err := tt.Click("启用此技能"); err != nil {
		t.Fatalf("toggle enabled: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.sEnabled.Peek() {
		t.Fatalf("enabled switch did not toggle draft")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save skill: %v", err)
	}
	tt.Advance(time.Millisecond)
	if sk := a.cfg.FindSkill("translate"); sk == nil || sk.Enabled {
		t.Errorf("saved skill = %+v", sk)
	}
	if a.statusKind.Peek() != "ok" {
		t.Errorf("status = %q/%q", a.statusText.Peek(), a.statusKind.Peek())
	}
	if env.regs["main"] == "" {
		t.Errorf("main shortcut not registered after skill save")
	}
	// Create a new direct webhook skill through the editor.
	if err := tt.Click("新建技能"); err != nil {
		t.Fatalf("new skill: %v", err)
	}
	tt.Advance(time.Millisecond)
	tt.Click("名称")
	tt.Type("Hook")
	// Change kind to direct via select.
	if err := tt.Click("调用模型处理"); err != nil {
		t.Fatalf("open kind select: %v", err)
	}
	tt.Advance(time.Millisecond)
	if err := tt.Click("直接外发（不调用模型）"); err != nil {
		t.Fatalf("choose direct kind: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.sKind.Peek() != config.KindDirect {
		t.Fatalf("kind = %q", a.sKind.Peek())
	}
	// Choose webhook delivery type.
	if err := tt.Click("不外发"); err != nil {
		t.Fatalf("open delivery type: %v", err)
	}
	tt.Advance(time.Millisecond)
	if err := tt.Click("HTTP Webhook"); err != nil {
		t.Fatalf("choose webhook: %v", err)
	}
	tt.Advance(time.Millisecond)
	// Click the webhook URL field and type the URL.
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("focus webhook url: %v", err)
	}
	tt.Type("https://example.com/hook")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save hook skill: %v", err)
	}
	tt.Advance(time.Millisecond)
	found := false
	for _, sk := range a.cfg.Skills {
		if sk.Name == "Hook" {
			found = true
			if sk.Kind != config.KindDirect || sk.Delivery == nil || sk.Delivery.Type != config.DeliveryWebhook || sk.Delivery.URL != "https://example.com/hook" {
				t.Errorf("saved hook = %+v delivery=%+v", sk, sk.Delivery)
			}
		}
	}
	if !found {
		t.Errorf("Hook skill not saved; skills=%+v", a.cfg.Skills)
	}
}

func TestSettingsViewHistory(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	longInput := strings.Repeat("历史输入内容 ", 30) + "TAIL_MARKER"
	a.hist.Add(history.Entry{ID: "h2", SkillName: "发送", Input: "src2", Result: "", Error: "HTTP 500", DeliveryError: "webhook failed"})
	a.hist.Add(history.Entry{ID: "h1", SkillName: "翻译", Input: longInput, Result: "完整结果 FULL_RESULT", Output: config.OutputPopup})
	a.refreshHistory()
	tt := ui.NewTester(a.settingsView, 960, 680)
	defer tt.Close()
	if err := tt.Click("历史"); err != nil {
		t.Fatalf("open history tab: %v", err)
	}
	tt.Advance(time.Millisecond)
	joined := strings.Join(tt.Texts(), " ")
	if !strings.Contains(joined, "翻译") || !strings.Contains(joined, "发送") || !strings.Contains(joined, "HTTP 500") {
		t.Errorf("history entries not shown: %q", joined)
	}
	if strings.Contains(joined, "TAIL_MARKER") {
		t.Errorf("collapsed history should truncate long source")
	}
	if err := tt.Click("查看完整内容"); err != nil {
		t.Fatalf("expand history: %v", err)
	}
	tt.Advance(time.Millisecond)
	joined = strings.Join(tt.Texts(), " ")
	if a.expandedHistory.Peek() != "h1" {
		t.Errorf("expanded id = %q", a.expandedHistory.Peek())
	}
	if !strings.Contains(strings.Join(tt.Texts(), " "), "TAIL_MARKER") {
		t.Errorf("expanded history should show the full source")
	}
	// Copy the first card's result.
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("copy history result: %v", err)
	}
	tt.Advance(time.Millisecond)
	if a.clip.ReadText() != "完整结果 FULL_RESULT" {
		t.Errorf("history copy = %q", a.clip.ReadText())
	}
}

func TestSettingsViewAboutAndUpdates(t *testing.T) {
	a, _, _, _ := newTestApp(t, config.DefaultConfig())
	a.permSupported = true
	a.permCheck = func() permState { return permDenied }
	a.permRequest = func(done func(permState)) { done(permGranted) }
	a.permGuide = func(done func(permState)) { done(permGranted) }
	a.refreshPermission()
	called := false
	a.checkUpdates = func() error { called = true; return nil }
	tt := ui.NewTester(a.settingsView, 960, 680)
	defer tt.Close()
	if err := tt.Click("关于"); err != nil {
		t.Fatalf("open about tab: %v", err)
	}
	tt.Advance(time.Millisecond)
	joined := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Snart", "未授权", "请求授权", "导出配置", "导入配置", "检查更新", a.cfgPath[:10]} {
		if !strings.Contains(joined, want) {
			t.Errorf("about missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("请求授权"); err != nil {
		t.Fatalf("request permission: %v", err)
	}
	tt.Advance(10 * time.Millisecond)
	if a.permSig.Peek() != permGranted {
		t.Errorf("perm after request = %v", a.permSig.Peek())
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("check updates: %v", err)
	}
	tt.Advance(10 * time.Millisecond)
	if !called || a.statusKind.Peek() != "ok" {
		t.Errorf("check updates called=%v status=%q/%q", called, a.statusText.Peek(), a.statusKind.Peek())
	}
}
