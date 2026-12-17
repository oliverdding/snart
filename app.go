package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
	"github.com/oliverdding/snart/internal/llm"
	"github.com/oliverdding/snart/internal/selection"
)

func sig[T comparable](v T) *ui.Signal[T] { return ui.NewSignal(v) }

type mygoClipboard struct{}

func (mygoClipboard) ReadText() string   { return mygo.Clipboard.ReadText() }
func (mygoClipboard) WriteText(s string) { mygo.Clipboard.WriteText(s) }

type execJob struct {
	skill            config.Skill
	text             string
	prevClipboard    string
	autoPaste        bool
	restoreClipboard bool
	proxy            llm.ProxyConfig
	provider         llm.Provider
	providerLabel    string
	thinking         bool
	maxTokens        int
	temperature      *float64
	lang             string
}

type appOptions struct {
	cfgPath string
	cfg     *config.Config
	hist    *history.Store
	clip    selection.Clipboard
	sim     selection.Simulator
}

// defaultConfigDir is where Snart keeps config.json and history.json:
// SNART_CONFIG_DIR when set, otherwise MyGo's per-user data directory.
func defaultConfigDir() string {
	if dir := strings.TrimSpace(os.Getenv("SNART_CONFIG_DIR")); dir != "" {
		return dir
	}
	if d, err := mygo.App.Path(mygo.PathUserData); err == nil && d != "" {
		return d
	}
	return filepath.Join(".", "snart-data")
}

func defaultOptions() appOptions {
	return appOptions{
		cfgPath: filepath.Join(defaultConfigDir(), "config.json"),
		clip:    mygoClipboard{},
		sim:     selection.NewSimulator(),
	}
}

// App is Snart's state: persisted config and history, native window handles,
// main-thread runtime state and the signals the native UI binds to.
type App struct {
	cfgPath  string
	cfg      *config.Config
	hist     *history.Store
	firstRun bool

	// Platform services and testable hooks.
	clip           selection.Clipboard
	sim            selection.Simulator
	primary        selection.PrimarySelectionReader
	openURL        func(string) error
	setOpenAtLogin func(bool) error
	goAsync        func(func())
	postHook       func(func())
	saveFile       func(string) (string, error)
	openFile       func() (string, error)
	checkUpdates   func() error
	shortcuts      shortcutBackend
	permCheck      func() permState
	permRequest    func(done func(permState))
	permGuide      func(done func(permState))
	permSupported  bool

	// Native handles, set in ready.
	panel    *mygo.Window
	settings *mygo.Window
	tray     *mygo.Tray
	quitting bool

	// Main-thread runtime state.
	runSeq           int
	cancelRun        context.CancelFunc
	activeJob        *execJob
	currentCapture   selection.CaptureResult
	captureSeq       int
	cancelCapture    context.CancelFunc
	openAtLoginState bool

	// Language, current settings section and status line.
	lang       *ui.Signal[string]
	statusText *ui.Signal[string]
	statusKind *ui.Signal[string]
	section    *ui.Signal[string]

	// General settings.
	mainKey           *ui.Signal[ui.KeyShortcut]
	autoPaste         *ui.Signal[bool]
	restoreClipboard  *ui.Signal[bool]
	fallbackClipboard *ui.Signal[bool]
	proxyMode         *ui.Signal[string]
	proxyURL          *ui.Signal[string]
	openAtLogin       *ui.Signal[bool]

	// Panel.
	stage           *ui.Signal[string]
	capturedText    *ui.Signal[string]
	captureSource   *ui.Signal[string]
	choice          *ui.Signal[int]
	resSkillName    *ui.Signal[string]
	resProvider     *ui.Signal[string]
	resText         *ui.Signal[string]
	resDone         *ui.Signal[bool]
	resPhase        *ui.Signal[string]
	resThinking     *ui.Signal[bool]
	resError        *ui.Signal[string]
	resNoticeKey    *ui.Signal[string]
	resNoticeDetail *ui.Signal[string]
	resNoticeKind   *ui.Signal[string]
	noticeTitle     *ui.Signal[string]
	noticeBody      *ui.Signal[string]
	mdOpts          markdown.Options

	// Providers section.
	selProvider        *ui.Signal[string]
	pID                *ui.Signal[string]
	pName              *ui.Signal[string]
	pProtocol          *ui.Signal[string]
	pBaseURL           *ui.Signal[string]
	pAPIKey            *ui.Signal[string]
	pModel             *ui.Signal[string]
	pThinking          *ui.Signal[bool]
	pMaxTokens         *ui.Signal[string]
	pTemperature       *ui.Signal[string]
	providersSig       *ui.Signal[[]config.Provider]
	defaultProviderSig *ui.Signal[string]
	testingProvider    *ui.Signal[bool]

	// Skills section.
	selSkill  *ui.Signal[string]
	sID       *ui.Signal[string]
	sName     *ui.Signal[string]
	sDesc     *ui.Signal[string]
	sKind     *ui.Signal[string]
	sSystem   *ui.Signal[string]
	sPrompt   *ui.Signal[string]
	sProvider *ui.Signal[string]
	sModel    *ui.Signal[string]
	sThinking *ui.Signal[string]
	sOutput   *ui.Signal[string]
	sEnabled  *ui.Signal[bool]
	sKey      *ui.Signal[ui.KeyShortcut]
	dType     *ui.Signal[string]
	dMethod   *ui.Signal[string]
	dURL      *ui.Signal[string]
	dHeaders  *ui.Signal[string]
	dBody     *ui.Signal[string]
	dCommand  *ui.Signal[string]
	dArgs     *ui.Signal[string]
	dShell    *ui.Signal[bool]
	skillsSig *ui.Signal[[]config.Skill]

	// History section.
	historySig      *ui.Signal[[]history.Entry]
	expandedHistory *ui.Signal[string]

	// Shared UI state.
	armDelete *ui.Signal[string]
	permSig   *ui.Signal[permState]
}

func newApp(opts *appOptions) *App {
	var o appOptions
	if opts != nil {
		o = *opts
	} else {
		o = defaultOptions()
	}
	if o.cfgPath == "" {
		o.cfgPath = filepath.Join(defaultConfigDir(), "config.json")
	}
	a := &App{cfgPath: o.cfgPath}
	if o.cfg != nil {
		a.cfg = o.cfg.Clone()
		config.Normalize(a.cfg)
	} else {
		cfg, created, err := config.LoadOrCreate(o.cfgPath)
		if err != nil {
			log.Printf("config: %v", err)
			if cfg == nil {
				cfg = config.DefaultConfig()
			}
		}
		a.cfg = cfg
		a.firstRun = created
	}
	if o.hist != nil {
		a.hist = o.hist
	} else {
		histPath := filepath.Join(filepath.Dir(o.cfgPath), "history.json")
		h, err := history.Open(histPath, a.cfg.HistoryLimit)
		if err != nil {
			log.Printf("history: %v", err)
		}
		if h == nil {
			h = history.NewMemory(a.cfg.HistoryLimit)
		}
		a.hist = h
	}
	a.hist.SetLimit(a.cfg.HistoryLimit)
	if o.clip != nil {
		a.clip = o.clip
	} else {
		a.clip = mygoClipboard{}
	}
	if o.sim != nil {
		a.sim = o.sim
	} else {
		a.sim = selection.NewSimulator()
	}
	a.primary = selection.NewPrimarySelectionReader()

	// Default hooks; tests replace fields after newApp.
	if a.openURL == nil {
		a.openURL = func(u string) error { return mygo.Shell.OpenExternal(u) }
	}
	if a.setOpenAtLogin == nil {
		a.setOpenAtLogin = mygo.App.SetOpenAtLogin
	}
	if a.goAsync == nil {
		a.goAsync = func(fn func()) { go fn() }
	}
	if a.saveFile == nil {
		a.saveFile = func(defaultName string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{
				Title:       "Export Snart config",
				DefaultPath: defaultName,
				Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			})
		}
	}
	if a.openFile == nil {
		a.openFile = func() (string, error) {
			files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Title:   "Import Snart config",
				Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			})
			if err != nil || len(files) == 0 {
				return "", err
			}
			return files[0], nil
		}
	}
	if a.permCheck == nil {
		a.setupPermissionHooks()
	}

	// Signals.
	a.lang = sig(a.cfg.Language)
	a.statusText = sig("")
	a.statusKind = sig("")
	a.section = sig(sectionGeneral)
	a.mainKey = sig(parseKeyOrZero(a.cfg.MainShortcut))
	a.autoPaste = sig(a.cfg.AutoPaste)
	a.restoreClipboard = sig(a.cfg.RestoreClipboard)
	a.fallbackClipboard = sig(a.cfg.FallbackClipboard)
	a.proxyMode = sig(a.cfg.Proxy.Mode)
	a.proxyURL = sig(a.cfg.Proxy.URL)
	a.openAtLogin = sig(false)

	a.stage = sig("") // hidden until a capture opens the panel
	a.capturedText = sig("")
	a.captureSource = sig("")
	a.choice = sig(0)
	a.resSkillName = sig("")
	a.resProvider = sig("")
	a.resText = sig("")
	a.resDone = sig(false)
	a.resPhase = sig("streaming")
	a.resThinking = sig(false)
	a.resError = sig("")
	a.resNoticeKey = sig("")
	a.resNoticeDetail = sig("")
	a.resNoticeKind = sig("")
	a.noticeTitle = sig("")
	a.noticeBody = sig("")
	a.mdOpts = markdown.Options{}

	a.selProvider = sig("")
	a.pID = sig("")
	a.pName = sig("")
	a.pProtocol = sig(config.ProtocolOpenAIChat)
	a.pBaseURL = sig("")
	a.pAPIKey = sig("")
	a.pModel = sig("")
	a.pThinking = sig(false)
	a.pMaxTokens = sig("")
	a.pTemperature = sig("")
	a.providersSig = ui.NewSignalFunc([]config.Provider(nil), slices.Equal)
	a.defaultProviderSig = sig("")
	a.testingProvider = sig(false)

	a.selSkill = sig("")
	a.sID = sig("")
	a.sName = sig("")
	a.sDesc = sig("")
	a.sKind = sig(config.KindLLM)
	a.sSystem = sig("")
	a.sPrompt = sig("")
	a.sProvider = sig("")
	a.sModel = sig("")
	a.sThinking = sig("default")
	a.sOutput = sig(config.OutputPopup)
	a.sEnabled = sig(true)
	a.sKey = sig(ui.KeyShortcut{})
	a.dType = sig("none")
	a.dMethod = sig("POST")
	a.dURL = sig("")
	a.dHeaders = sig("")
	a.dBody = sig("")
	a.dCommand = sig("")
	a.dArgs = sig("")
	a.dShell = sig(false)
	a.skillsSig = ui.NewSignalFunc([]config.Skill(nil), func(x, y []config.Skill) bool { return reflect.DeepEqual(x, y) })

	a.historySig = ui.NewSignalFunc([]history.Entry(nil), slices.Equal)
	a.expandedHistory = sig("")
	a.armDelete = sig("")
	a.permSig = sig(permUnsupported)
	a.shortcuts = newMygoPlatformShortcutBackend()

	a.syncSignalsFromConfig()
	// Preload the editors with the first provider and skill.
	if len(a.cfg.Providers) > 0 {
		a.selectProvider(a.cfg.Providers[0].ID)
	}
	if len(a.cfg.Skills) > 0 {
		a.selectSkill(a.cfg.Skills[0].ID)
	}
	a.refreshPermission()
	return a
}

func (a *App) t(key string, args ...any) string {
	return i18n.T(a.lang.Peek(), key, args...)
}

// post runs fn on the main thread where signals may be written.
func (a *App) post(fn func()) {
	if a.postHook != nil {
		a.postHook(fn)
		return
	}
	switch {
	case a.panel != nil:
		a.panel.Update(fn)
	case a.settings != nil:
		a.settings.Update(fn)
	default:
		fn()
	}
}

func (a *App) setStatus(text, kind string) {
	a.statusText.Set(text)
	a.statusKind.Set(kind)
}

func (a *App) setStatusKey(key, kind string, args ...any) {
	a.setStatus(a.t(key, args...), kind)
}

func (a *App) syncSignalsFromConfig() {
	c := a.cfg
	a.lang.Set(c.Language)
	a.autoPaste.Set(c.AutoPaste)
	a.restoreClipboard.Set(c.RestoreClipboard)
	a.fallbackClipboard.Set(c.FallbackClipboard)
	a.proxyMode.Set(c.Proxy.Mode)
	a.proxyURL.Set(c.Proxy.URL)
	a.mainKey.Set(parseKeyOrZero(c.MainShortcut))
	a.providersSig.Set(append([]config.Provider(nil), c.Providers...))
	a.defaultProviderSig.Set(c.DefaultProvider)
	a.skillsSig.Set(c.Clone().Skills)
	a.historySig.Set(a.hist.List())
}

func (a *App) refreshHistory() {
	a.historySig.Set(a.hist.List())
}

// newHTTPClient builds a client for the current proxy settings. Callers that
// run off the main thread pass a snapshot instead (see jobHTTPClient).
func (a *App) newHTTPClient(proxy llm.ProxyConfig) (*http.Client, error) {
	return llm.NewHTTPClient(proxy)
}

func cloneSkillPtr(s *config.Skill) *config.Skill {
	if s == nil {
		return nil
	}
	cp := *s
	if s.Delivery != nil {
		d := *s.Delivery
		if s.Delivery.Headers != nil {
			d.Headers = make(map[string]string, len(s.Delivery.Headers))
			for k, v := range s.Delivery.Headers {
				d.Headers[k] = v
			}
		}
		if s.Delivery.Args != nil {
			d.Args = append([]string(nil), s.Delivery.Args...)
		}
		cp.Delivery = &d
	}
	return &cp
}
