package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
	"github.com/oliverdding/snart/internal/llm"
)

// ---- shortcuts and config commits ----

func parseKeyOrZero(acc string) ui.KeyShortcut {
	ks, err := ui.ParseKeyShortcut(strings.TrimSpace(acc))
	if err != nil {
		return ui.KeyShortcut{}
	}
	return ks
}

// normalizeShortcut turns a recorded KeyShortcut's accelerator into a
// portable "CmdOrCtrl+..." form on macOS. Linux and Windows keep Super and
// Ctrl distinct: collapsing them on Linux makes a recorded Win+S look like
// Ctrl+S in the recorder and in the saved settings.
func normalizeShortcut(acc string) string {
	return normalizeShortcutForOS(acc, runtime.GOOS)
}

func normalizeShortcutForOS(acc, goos string) string {
	acc = strings.TrimSpace(acc)
	if acc == "" {
		return ""
	}
	ks, err := ui.ParseKeyShortcut(acc)
	if err != nil {
		return acc
	}
	s := ks.Accelerator()
	if goos == "darwin" {
		if ks.Mods&ui.Super != 0 {
			s = strings.Replace(s, "Super+", "CmdOrCtrl+", 1)
		} else if ks.Mods&ui.Ctrl != 0 {
			s = strings.Replace(s, "Ctrl+", "CmdOrCtrl+", 1)
		}
	}
	return s
}

// planBindings validates shortcuts in c and builds the complete set of global
// shortcut bindings: the main shortcut first, then each enabled skill's
// dedicated shortcut in config order.
func (a *App) planBindings(c *config.Config) ([]shortcutBinding, error) {
	lang := c.Language
	main := strings.TrimSpace(c.MainShortcut)
	if main == "" {
		return nil, errors.New(i18n.T(lang, "skills.shortcutEmpty"))
	}
	mk, err := ui.ParseKeyShortcut(main)
	if err != nil || mk.IsZero() {
		return nil, fmt.Errorf(i18n.T(lang, "skills.shortcutInvalid"), main)
	}
	seen := map[ui.KeyShortcut]string{mk: i18n.T(lang, "general.shortcut")}
	out := []shortcutBinding{{
		ID:          "main",
		Accelerator: main,
		Description: i18n.T(lang, "shortcut.mainDesc"),
		Run:         a.onMainShortcut,
	}}
	for _, sk := range c.Skills {
		if !sk.Enabled || strings.TrimSpace(sk.Shortcut) == "" {
			continue
		}
		acc := strings.TrimSpace(sk.Shortcut)
		k, err := ui.ParseKeyShortcut(acc)
		if err != nil || k.IsZero() {
			return nil, fmt.Errorf(i18n.T(lang, "skills.shortcutInvalid"), acc)
		}
		if owner, dup := seen[k]; dup {
			return nil, fmt.Errorf(i18n.T(lang, "skills.shortcutConflict"), owner+" / "+sk.Name)
		}
		seen[k] = sk.Name
		id := sk.ID
		out = append(out, shortcutBinding{
			ID:          id,
			Accelerator: acc,
			Description: i18n.T(lang, "shortcut.skillDesc", sk.Name),
			Run:         func() { a.onSkillShortcut(id) },
		})
	}
	return out, nil
}

// shortcutTakenMsgError is a localized shortcut failure that remembers that
// the OS refused the accelerator as taken (so startup can try fallbacks).
type shortcutTakenMsgError struct {
	msg   string
	accel string
	err   error
}

func (e *shortcutTakenMsgError) Error() string { return e.msg }
func (e *shortcutTakenMsgError) Unwrap() error { return e.err }

func (a *App) shortcutError(err error, lang string) error {
	if err == nil {
		return nil
	}
	var taken *shortcutTakenError
	if errors.As(err, &taken) {
		return &shortcutTakenMsgError{
			msg:   fmt.Sprintf(i18n.T(lang, "skills.shortcutTaken"), taken.Accelerator),
			accel: taken.Accelerator,
			err:   err,
		}
	}
	return fmt.Errorf(i18n.T(lang, "skills.shortcutRegisterFailed"), err)
}

// applyBindingsWithout keeps every configured shortcut registered except the
// binding whose ID is exclude. Recorders use it to pause a shortcut while the
// user records a new key combination.
func (a *App) applyBindingsWithout(exclude string) error {
	bindings, err := a.planBindings(a.cfg)
	if err != nil {
		return a.shortcutError(err, a.cfg.Language)
	}
	filtered := make([]shortcutBinding, 0, len(bindings))
	for _, b := range bindings {
		if b.ID != exclude {
			filtered = append(filtered, b)
		}
	}
	if err := a.shortcuts.Set(filtered); err != nil {
		return a.shortcutError(err, a.cfg.Language)
	}
	return nil
}

// resumeBindings reapplies the bindings described by the current config.
func (a *App) resumeBindings() error {
	bindings, err := a.planBindings(a.cfg)
	if err != nil {
		return a.shortcutError(err, a.cfg.Language)
	}
	if err := a.shortcuts.Set(bindings); err != nil {
		return a.shortcutError(err, a.cfg.Language)
	}
	return nil
}

// activateConfig makes newCfg the live config and refreshes everything that
// derives from it.
func (a *App) activateConfig(newCfg *config.Config) {
	langChanged := a.cfg.Language != newCfg.Language
	a.cfg = newCfg
	a.hist.SetLimit(newCfg.HistoryLimit)
	a.syncSignalsFromConfig()
	if langChanged {
		a.updateSettingsTitle()
	}
	a.refreshTrayMenu()
}

// commitLite saves a config change that does not change global shortcuts.
func (a *App) commitLite(newCfg *config.Config) error {
	newCfg = newCfg.Clone()
	config.Normalize(newCfg)
	if err := config.Validate(newCfg); err != nil {
		return err
	}
	if err := config.Save(a.cfgPath, newCfg); err != nil {
		return err
	}
	a.activateConfig(newCfg)
	return nil
}

// commitConfig saves a config change and replaces the registered global
// shortcuts. On registration or save failure the old shortcuts stay active
// (the backend restores its previous set) and the old config is kept.
func (a *App) commitConfig(newCfg *config.Config) error {
	newCfg = newCfg.Clone()
	config.Normalize(newCfg)
	if err := config.Validate(newCfg); err != nil {
		return err
	}
	bindings, err := a.planBindings(newCfg)
	if err != nil {
		return err
	}
	if err := a.shortcuts.Set(bindings); err != nil {
		return a.shortcutError(err, newCfg.Language)
	}
	if err := config.Save(a.cfgPath, newCfg); err != nil {
		if old, oerr := a.planBindings(a.cfg); oerr == nil {
			_ = a.shortcuts.Set(old)
		}
		return err
	}
	a.activateConfig(newCfg)
	return nil
}

// ---- general settings ----

func (a *App) commitSetting(c *config.Config, statusKey string) {
	if err := a.commitLite(c); err != nil {
		a.setStatusKey("status.saveFailed", "err", err.Error())
		return
	}
	if statusKey != "" {
		a.setStatusKey(statusKey, "ok")
	}
}

func (a *App) changeLanguage(lang string) {
	if lang == a.cfg.Language {
		return
	}
	c := a.cfg.Clone()
	c.Language = lang
	a.commitSetting(c, "status.saved")
}

func (a *App) startOpenAtLogin(v bool) {
	if v == a.openAtLoginState {
		return
	}
	if err := a.setOpenAtLogin(v); err != nil {
		a.setStatusKey("status.openAtLoginFailed", "err", err.Error())
		a.openAtLogin.Set(a.openAtLoginState)
		return
	}
	a.openAtLoginState = v
	a.setStatusKey("status.saved", "ok")
	a.refreshTrayMenu()
}

// ---- providers ----

func (a *App) newProvider() {
	a.selProvider.Set("")
	a.pID.Set("")
	a.pName.Set("")
	a.pProtocol.Set(config.ProtocolOpenAIChat)
	a.pBaseURL.Set("")
	a.pAPIKey.Set("")
	a.pModel.Set("")
	a.pThinking.Set(false)
	a.pMaxTokens.Set("")
	a.pTemperature.Set("")
	a.armDelete.Set("")
}

func (a *App) selectProvider(id string) {
	p := a.cfg.FindProvider(id)
	if p == nil {
		a.newProvider()
		return
	}
	a.selProvider.Set(id)
	a.pID.Set(p.ID)
	a.pName.Set(p.Name)
	a.pProtocol.Set(p.Protocol)
	a.pBaseURL.Set(p.BaseURL)
	a.pAPIKey.Set(p.APIKey)
	a.pModel.Set(p.Model)
	a.pThinking.Set(p.Thinking)
	a.pMaxTokens.Set("")
	if p.MaxTokens > 0 {
		a.pMaxTokens.Set(strconv.Itoa(p.MaxTokens))
	}
	a.pTemperature.Set("")
	if p.Temperature != nil {
		a.pTemperature.Set(strconv.FormatFloat(*p.Temperature, 'f', -1, 64))
	}
	a.armDelete.Set("")
}

func parseOptionalInt(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid non-negative integer %q", value)
	}
	return n, nil
}

func parseOptionalFloat(value string, min, max float64) (*float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n < min || n > max {
		return nil, fmt.Errorf("invalid number %q (want %g–%g)", value, min, max)
	}
	return &n, nil
}

func (a *App) saveProvider() {
	lang := a.lang.Peek()
	name := strings.TrimSpace(a.pName.Peek())
	if name == "" {
		name = i18n.T(lang, "common.unnamed")
	}
	maxTokens, err := parseOptionalInt(a.pMaxTokens.Peek())
	if err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	temperature, err := parseOptionalFloat(a.pTemperature.Peek(), 0, 2)
	if err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	id := a.pID.Peek()
	c := a.cfg.Clone()
	isNew := id == ""
	if isNew {
		id = config.NewID("provider")
	}
	p := config.Provider{
		ID:          id,
		Name:        name,
		Protocol:    a.pProtocol.Peek(),
		BaseURL:     strings.TrimSpace(a.pBaseURL.Peek()),
		APIKey:      strings.TrimSpace(a.pAPIKey.Peek()),
		Model:       strings.TrimSpace(a.pModel.Peek()),
		Thinking:    a.pThinking.Peek(),
		MaxTokens:   maxTokens,
		Temperature: temperature,
	}
	replaced := false
	for i := range c.Providers {
		if c.Providers[i].ID == id {
			c.Providers[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		c.Providers = append(c.Providers, p)
	}
	if c.DefaultProvider == "" {
		c.DefaultProvider = id
	}
	if err := a.commitLite(c); err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	a.pID.Set(id)
	a.selProvider.Set(id)
	a.armDelete.Set("")
	a.setStatusKey("providers.saved", "ok")
}

func (a *App) armKey(kind, id string) bool {
	key := kind + ":" + id
	if a.armDelete.Peek() != key {
		a.armDelete.Set(key)
		return false
	}
	a.armDelete.Set("")
	return true
}

func (a *App) deleteProvider() {
	id := a.selProvider.Peek()
	if id == "" {
		a.newProvider()
		return
	}
	if len(a.cfg.Providers) > 1 && id == a.cfg.DefaultProvider {
		a.setStatusKey("providers.needDefault", "err")
		a.armDelete.Set("")
		return
	}
	if !a.armKey("provider", id) {
		return
	}
	c := a.cfg.Clone()
	out := c.Providers[:0:0]
	for _, p := range c.Providers {
		if p.ID != id {
			out = append(out, p)
		}
	}
	c.Providers = out
	for i := range c.Skills {
		if c.Skills[i].Provider == id {
			c.Skills[i].Provider = ""
		}
	}
	if c.DefaultProvider == id {
		if len(c.Providers) > 0 {
			c.DefaultProvider = c.Providers[0].ID
		} else {
			c.DefaultProvider = ""
		}
	}
	if err := a.commitLite(c); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	if len(a.cfg.Providers) > 0 {
		a.selectProvider(a.cfg.Providers[0].ID)
	} else {
		a.newProvider()
	}
	a.setStatusKey("providers.deleted", "ok")
}

func (a *App) setDefaultProvider() {
	id := a.pID.Peek()
	if id == "" || a.cfg.FindProvider(id) == nil {
		return
	}
	c := a.cfg.Clone()
	c.DefaultProvider = id
	if err := a.commitLite(c); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	a.setStatusKey("status.saved", "ok")
}

func (a *App) testProvider() {
	if a.testingProvider.Peek() {
		return
	}
	lang := a.lang.Peek()
	lp := llm.Provider{
		Protocol: a.pProtocol.Peek(),
		BaseURL:  strings.TrimSpace(a.pBaseURL.Peek()),
		APIKey:   strings.TrimSpace(a.pAPIKey.Peek()),
		Model:    strings.TrimSpace(a.pModel.Peek()),
	}
	maxTokens, err := parseOptionalInt(a.pMaxTokens.Peek())
	if err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	temperature, err := parseOptionalFloat(a.pTemperature.Peek(), 0, 2)
	if err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	if lp.Model == "" {
		a.setStatus(i18n.T(lang, "error.emptyModel"), "err")
		return
	}
	thinking := a.pThinking.Peek()
	proxy := llm.ProxyConfig{Mode: a.cfg.Proxy.Mode, URL: a.cfg.Proxy.URL}
	a.testingProvider.Set(true)
	a.setStatusKey("providers.testing", "")
	a.goAsync(func() {
		ok := false
		msg := ""
		hc, err := llm.NewHTTPClient(proxy)
		if err != nil {
			msg = err.Error()
		} else {
			defer hc.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			client := llm.NewClient(hc)
			got := false
			cb := llm.Callbacks{
				Delta: func(string) {
					if !got {
						got = true
						cancel()
					}
				},
				Reasoning: func(string) {
					if !got {
						got = true
						cancel()
					}
				},
			}
			_, serr := client.Stream(ctx, lp, llm.Request{
				Prompt:      "Reply with OK.",
				MaxTokens:   maxTokens,
				Temperature: temperature,
				Thinking:    &thinking,
			}, cb)
			if got || serr == nil {
				ok = true
			} else {
				msg = serr.Error()
			}
		}
		a.post(func() {
			a.testingProvider.Set(false)
			if ok {
				a.setStatusKey("providers.testOK", "ok")
			} else {
				a.setStatusKey("providers.testFailed", "err", msg)
			}
		})
	})
}

// ---- skills ----

// clearDelivery resets the delivery editor to "none".
func (a *App) clearDelivery() {
	a.dType.Set("none")
	a.dMethod.Set("POST")
	a.dURL.Set("")
	a.dHeaders.Set("")
	a.dBody.Set("")
	a.dCommand.Set("")
	a.dArgs.Set("")
	a.dShell.Set(false)
}

func (a *App) newSkill() {
	a.selSkill.Set("")
	a.sID.Set("")
	a.sName.Set("")
	a.sDesc.Set("")
	a.sKind.Set(config.KindLLM)
	a.sSystem.Set("")
	a.sPrompt.Set("")
	a.sProvider.Set("")
	a.sModel.Set("")
	a.sThinking.Set("default")
	a.sOutput.Set(config.OutputPopup)
	a.sEnabled.Set(true)
	a.sKey.Set(ui.KeyShortcut{})
	a.clearDelivery()
	a.armDelete.Set("")
}

func headersToText(h map[string]string) string {
	if len(h) == 0 {
		return ""
	}
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, k+": "+h[k])
	}
	return strings.Join(lines, "\n")
}

func parseHeadersText(text string) (map[string]string, error) {
	var out map[string]string
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			return nil, fmt.Errorf("invalid header on line %d (want Key: Value)", i+1)
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if k == "" {
			return nil, fmt.Errorf("invalid header on line %d", i+1)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out, nil
}

func linesOf(s string) []string {
	var out []string
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (a *App) selectSkill(id string) {
	sk := a.cfg.FindSkill(id)
	if sk == nil {
		a.newSkill()
		return
	}
	a.selSkill.Set(id)
	a.sID.Set(sk.ID)
	a.sName.Set(sk.Name)
	a.sDesc.Set(sk.Description)
	a.sKind.Set(sk.Kind)
	a.sSystem.Set(sk.SystemPrompt)
	a.sPrompt.Set(sk.Prompt)
	a.sProvider.Set(sk.Provider)
	a.sModel.Set(sk.Model)
	a.sThinking.Set("default")
	if sk.Thinking != nil {
		if *sk.Thinking {
			a.sThinking.Set("on")
		} else {
			a.sThinking.Set("off")
		}
	}
	a.sOutput.Set(sk.Output)
	a.sEnabled.Set(sk.Enabled)
	a.sKey.Set(parseKeyOrZero(sk.Shortcut))
	if sk.Delivery != nil {
		a.dType.Set(sk.Delivery.Type)
		method := sk.Delivery.Method
		if method == "" {
			method = "POST"
		}
		a.dMethod.Set(method)
		a.dURL.Set(sk.Delivery.URL)
		a.dHeaders.Set(headersToText(sk.Delivery.Headers))
		a.dBody.Set(sk.Delivery.Body)
		a.dCommand.Set(sk.Delivery.Command)
		a.dArgs.Set(strings.Join(sk.Delivery.Args, "\n"))
		a.dShell.Set(sk.Delivery.Shell)
	} else {
		a.clearDelivery()
	}
	a.armDelete.Set("")
}

func (a *App) skillRecorderOnRecording(on bool) {
	if on {
		id := a.sID.Peek()
		if id == "" {
			return
		}
		if err := a.applyBindingsWithout(id); err != nil {
			a.setStatus(err.Error(), "err")
		}
		return
	}
	// Recording stopped: keep the saved shortcut registered until the user
	// saves the edited skill.
	if err := a.resumeBindings(); err != nil {
		a.setStatus(err.Error(), "err")
	}
}

func (a *App) saveSkill() {
	lang := a.lang.Peek()
	name := strings.TrimSpace(a.sName.Peek())
	if name == "" {
		a.setStatusKey("skills.nameRequired", "err")
		return
	}
	sk := config.Skill{
		ID:           a.sID.Peek(),
		Name:         name,
		Description:  strings.TrimSpace(a.sDesc.Peek()),
		Enabled:      a.sEnabled.Peek(),
		Kind:         a.sKind.Peek(),
		SystemPrompt: a.sSystem.Peek(),
		Prompt:       a.sPrompt.Peek(),
		Provider:     a.sProvider.Peek(),
		Model:        strings.TrimSpace(a.sModel.Peek()),
		Output:       a.sOutput.Peek(),
	}
	switch a.sThinking.Peek() {
	case "on":
		on := true
		sk.Thinking = &on
	case "off":
		off := false
		sk.Thinking = &off
	}
	if ks := a.sKey.Peek(); !ks.IsZero() {
		sk.Shortcut = normalizeShortcut(ks.Accelerator())
	}
	dt := a.dType.Peek()
	if dt != "" && dt != "none" {
		d := &config.Delivery{Type: dt, Shell: a.dShell.Peek()}
		switch dt {
		case config.DeliveryWebhook:
			d.Method = strings.ToUpper(strings.TrimSpace(a.dMethod.Peek()))
			d.URL = strings.TrimSpace(a.dURL.Peek())
			if d.Method == "" {
				d.Method = "POST"
			}
			if d.URL == "" {
				a.setStatusKey("skills.webhookURLRequired", "err")
				return
			}
			headers, err := parseHeadersText(a.dHeaders.Peek())
			if err != nil {
				a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
				return
			}
			d.Headers = headers
			d.Body = a.dBody.Peek()
		case config.DeliveryOpenURL:
			d.URL = strings.TrimSpace(a.dURL.Peek())
			if d.URL == "" {
				a.setStatusKey("skills.openURLRequired", "err")
				return
			}
		case config.DeliveryCommand:
			d.Command = a.dCommand.Peek()
			d.Args = linesOf(a.dArgs.Peek())
			if strings.TrimSpace(d.Command) == "" && len(d.Args) == 0 {
				a.setStatusKey("skills.commandRequired", "err")
				return
			}
		default:
			a.setStatusKey("skills.deliveryRequired", "err")
			return
		}
		sk.Delivery = d
	}
	if sk.Kind == config.KindDirect && sk.Delivery == nil {
		a.setStatusKey("skills.deliveryRequired", "err")
		return
	}
	c := a.cfg.Clone()
	isNew := sk.ID == ""
	if isNew {
		sk.ID = config.NewID("skill")
	}
	replaced := false
	for i := range c.Skills {
		if c.Skills[i].ID == sk.ID {
			c.Skills[i] = sk
			replaced = true
			break
		}
	}
	if !replaced {
		c.Skills = append(c.Skills, sk)
	}
	if err := a.commitConfig(c); err != nil {
		a.setStatus(i18n.T(lang, "common.error", err.Error()), "err")
		return
	}
	a.sID.Set(sk.ID)
	a.selSkill.Set(sk.ID)
	a.armDelete.Set("")
	a.setStatusKey("skills.saved", "ok")
}

func (a *App) deleteSkill() {
	id := a.sID.Peek()
	if id == "" {
		a.newSkill()
		return
	}
	if !a.armKey("skill", id) {
		return
	}
	c := a.cfg.Clone()
	out := c.Skills[:0:0]
	for _, sk := range c.Skills {
		if sk.ID != id {
			out = append(out, sk)
		}
	}
	c.Skills = out
	if err := a.commitConfig(c); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	if len(a.cfg.Skills) > 0 {
		a.selectSkill(a.cfg.Skills[0].ID)
	} else {
		a.newSkill()
	}
	a.setStatusKey("skills.deleted", "ok")
}

func (a *App) restoreBuiltins() {
	c := a.cfg.Clone()
	builtins := config.BuiltinSkills()
	byID := map[string]config.Skill{}
	for _, b := range builtins {
		byID[b.ID] = b
	}
	seen := map[string]bool{}
	for i := range c.Skills {
		if b, ok := byID[c.Skills[i].ID]; ok {
			c.Skills[i] = b
			seen[b.ID] = true
		}
	}
	for _, b := range builtins {
		if !seen[b.ID] {
			c.Skills = append(c.Skills, b)
		}
	}
	if err := a.commitConfig(c); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	if cur := a.selSkill.Peek(); cur != "" && a.cfg.FindSkill(cur) != nil {
		a.selectSkill(cur)
	} else if len(a.cfg.Skills) > 0 {
		a.selectSkill(a.cfg.Skills[0].ID)
	} else {
		a.newSkill()
	}
	a.setStatusKey("skills.restored", "ok")
}

// ---- history ----

func (a *App) clearHistory() {
	if !a.armKey("history", "clear") {
		return
	}
	if err := a.hist.Clear(); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	a.expandedHistory.Set("")
	a.refreshHistory()
	a.setStatusKey("history.cleared", "ok")
}

func (a *App) deleteHistory(id string) {
	if id == "" {
		return
	}
	if !a.armKey("history", id) {
		return
	}
	if err := a.hist.Delete(id); err != nil {
		a.setStatus(i18n.T(a.lang.Peek(), "common.error", err.Error()), "err")
		return
	}
	if a.expandedHistory.Peek() == id {
		a.expandedHistory.Set("")
	}
	a.refreshHistory()
	a.setStatusKey("history.deleted", "ok")
}

func (a *App) toggleHistoryExpand(id string) {
	if a.expandedHistory.Peek() == id {
		a.expandedHistory.Set("")
	} else {
		a.expandedHistory.Set(id)
	}
}

func (a *App) copyHistoryResult(e history.Entry) {
	text := e.Result
	if text == "" {
		text = e.Input
	}
	if text == "" {
		return
	}
	a.clip.WriteText(text)
	a.setStatusKey("common.copied", "ok")
}

// ---- import, export, updates, permissions ----

func (a *App) exportConfig() {
	data, err := config.Export(a.cfg)
	if err != nil {
		a.setStatusKey("common.error", "err", err.Error())
		return
	}
	a.goAsync(func() {
		path, err := a.saveFile("snart-config.json")
		if err != nil {
			msg := err.Error()
			a.post(func() { a.setStatusKey("common.error", "err", msg) })
			return
		}
		if strings.TrimSpace(path) == "" {
			return
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			msg := err.Error()
			a.post(func() { a.setStatusKey("common.error", "err", msg) })
			return
		}
		a.post(func() { a.setStatusKey("common.exported", "ok") })
	})
}

func (a *App) importConfig() {
	existing := a.cfg.Clone()
	a.goAsync(func() {
		path, err := a.openFile()
		if err != nil {
			msg := err.Error()
			a.post(func() { a.setStatusKey("common.error", "err", msg) })
			return
		}
		if strings.TrimSpace(path) == "" {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			msg := err.Error()
			a.post(func() { a.setStatusKey("common.error", "err", msg) })
			return
		}
		imported, err := config.Import(data, existing)
		if err != nil {
			msg := err.Error()
			a.post(func() { a.setStatusKey("common.error", "err", msg) })
			return
		}
		a.post(func() {
			if err := a.commitConfig(imported); err != nil {
				a.setStatusKey("common.error", "err", err.Error())
				return
			}
			a.afterConfigReloaded()
			a.setStatusKey("common.imported", "ok")
		})
	})
}

func (a *App) afterConfigReloaded() {
	if len(a.cfg.Providers) > 0 {
		a.selectProvider(a.cfg.Providers[0].ID)
	} else {
		a.newProvider()
	}
	if len(a.cfg.Skills) > 0 {
		a.selectSkill(a.cfg.Skills[0].ID)
	} else {
		a.newSkill()
	}
	a.expandedHistory.Set("")
	a.armDelete.Set("")
	a.refreshPermission()
}

func (a *App) refreshPermission() {
	if a.permCheck == nil {
		return
	}
	a.permSig.Set(a.permCheck())
}

func (a *App) requestPermission() {
	if a.permCheck == nil {
		return
	}
	st := a.permCheck()
	a.permSig.Set(st)
	if st == permGranted {
		a.setStatusKey("about.permGranted", "ok")
		return
	}
	a.setStatusKey("about.permRequested", "")
	a.permRequest(func(st permState) {
		a.post(func() {
			a.permSig.Set(st)
			if st == permGranted {
				a.setStatusKey("about.permGranted", "ok")
			}
		})
	})
}

func (a *App) guidePermission() {
	if a.permCheck == nil {
		return
	}
	a.setStatusKey("about.permGuide", "")
	a.permGuide(func(st permState) {
		a.post(func() {
			a.permSig.Set(st)
			if st == permGranted {
				a.setStatusKey("about.permGranted", "ok")
			}
		})
	})
}

func (a *App) checkForUpdates() {
	if a.checkUpdates == nil {
		a.setStatusKey("about.noUpdateFeed", "err")
		return
	}
	a.setStatusKey("about.checking", "")
	a.goAsync(func() {
		err := a.checkUpdates()
		a.post(func() {
			if err != nil {
				a.setStatusKey("about.checkFailed", "err", err.Error())
			} else {
				a.setStatusKey("about.checkStarted", "ok")
			}
		})
	})
}
