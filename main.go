package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/i18n"
)

// trayIcon draws a four-point sparkle: black on transparent on macOS so the
// menu bar tints it, indigo elsewhere.
func trayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 88, G: 101, B: 242, A: 255}
	if runtime.GOOS == "darwin" {
		ink = color.NRGBA{A: 255}
	}
	const c = 15.5
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := math.Abs(float64(x) - c)
			dy := math.Abs(float64(y) - c)
			// A concave four-point star.
			v := math.Pow(dx/13.5, 0.62) + math.Pow(dy/13.5, 0.62)
			if v <= 1.0 {
				img.Set(x, y, ink)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func (a *App) refreshTrayMenu() {
	if a.tray == nil {
		return
	}
	lang := a.cfg.Language
	T := func(key string) string { return i18n.T(lang, key) }
	items := []*mygo.MenuItem{
		{Label: T("menu.process"), Accelerator: a.cfg.MainShortcut, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.onMainShortcut()
		}},
		{Label: T("menu.settings"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showSettings()
		}},
		mygo.Separator(),
		{
			Label: T("menu.openAtLogin"), Type: mygo.MenuItemCheckbox, ID: "login",
			Checked: mygo.App.OpenAtLogin(),
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				if err := a.setOpenAtLogin(it.Checked); err != nil {
					log.Printf("open at login: %v", err)
					return
				}
				a.openAtLoginState = it.Checked
				a.openAtLogin.Set(it.Checked)
				a.refreshTrayMenu()
			},
		},
	}
	if a.checkUpdates != nil {
		items = append(items, &mygo.MenuItem{Label: T("menu.updates"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.checkForUpdates()
		}})
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: T("menu.quit"), Click: func(*mygo.MenuItem, *mygo.Window) {
			mygo.App.Quit()
		}},
	)
	a.tray.SetMenu(mygo.NewMenu(items))
	a.tray.SetToolTip("Snart")
}

func (a *App) updateSettingsTitle() {
	if a.settings != nil {
		a.settings.SetTitle(i18n.T(a.cfg.Language, "settings.title"))
	}
}

func (a *App) showSettings() {
	if a.settings == nil {
		return
	}
	// On macOS an accessory (tray-only) app has no menu bar of its own and
	// cannot appear in the Dock: the system keeps the previous app's menu
	// bar. While the settings window is open switch to the regular policy so
	// Snart has its own menu bar and Dock icon; hideSettings switches back so
	// the idle app stays a tray-only accessory and the floating result panel
	// does not steal the other app's menu bar.
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	}
	a.settings.Show()
	a.settings.Focus()
	if runtime.GOOS == "darwin" {
		mygo.App.Focus()
		// Switching from accessory to regular and showing the first window
		// during launch can be overtaken by LaunchServices' own activation
		// bookkeeping; activate once more right after the event loop runs.
		time.AfterFunc(150*time.Millisecond, mygo.App.Focus)
	}
}

// hideSettings hides the settings window and returns a macOS app to the
// accessory (menu-bar only) activation policy.
func (a *App) hideSettings() {
	if a.settings == nil {
		return
	}
	a.settings.Hide()
	if runtime.GOOS == "darwin" && !a.quitting {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}
}

// registerInitialShortcuts registers the configured shortcuts at launch. If
// the configuration cannot be validated or the platform reports a shortcut as
// taken, the main shortcut still registers with fallback accelerators so the
// app remains usable.
func (a *App) registerInitialShortcuts() {
	lang := a.cfg.Language
	err := a.commitConfig(a.cfg)
	if err == nil {
		return
	}
	log.Printf("shortcuts: %v", err)
	var taken *shortcutTakenMsgError
	if !errors.As(err, &taken) {
		// Portal unavailable/denied, Wayland session missing, or an invalid
		// config: keep the config and surface the error in the settings
		// status area. The tray stays usable.
		a.setStatus(err.Error(), "err")
		return
	}
	candidates := []string{a.cfg.MainShortcut}
	if a.cfg.MainShortcut != config.DefaultMainShortcut {
		candidates = append(candidates, config.DefaultMainShortcut)
	}
	candidates = append(candidates, "CmdOrCtrl+Alt+Shift+S", "Alt+Shift+S")
	parse := func(acc string) (ui.KeyShortcut, bool) {
		k, err := ui.ParseKeyShortcut(strings.TrimSpace(acc))
		return k, err == nil && !k.IsZero()
	}
	var active []shortcutBinding
	var mainKey ui.KeyShortcut
	for _, cand := range candidates {
		k, ok := parse(cand)
		if !ok {
			continue
		}
		b := shortcutBinding{
			ID:          "main",
			Accelerator: cand,
			Description: i18n.T(lang, "shortcut.mainDesc"),
			Run:         a.onMainShortcut,
		}
		if err := a.shortcuts.Set([]shortcutBinding{b}); err == nil {
			active = []shortcutBinding{b}
			mainKey = k
			break
		}
	}
	if len(active) == 0 {
		a.setStatus(i18n.T(lang, "skills.shortcutRegisterFailed", "main shortcut"), "err")
		return
	}
	seen := map[ui.KeyShortcut]bool{mainKey: true}
	for _, sk := range a.cfg.Skills {
		if !sk.Enabled || strings.TrimSpace(sk.Shortcut) == "" {
			continue
		}
		acc := strings.TrimSpace(sk.Shortcut)
		k, ok := parse(acc)
		if !ok || seen[k] {
			continue
		}
		id := sk.ID
		b := shortcutBinding{
			ID:          id,
			Accelerator: acc,
			Description: i18n.T(lang, "shortcut.skillDesc", sk.Name),
			Run:         func() { a.onSkillShortcut(id) },
		}
		next := append(append([]shortcutBinding(nil), active...), b)
		if err := a.shortcuts.Set(next); err == nil {
			active = next
			seen[k] = true
		}
	}
	if active[0].Accelerator != a.cfg.MainShortcut {
		c := a.cfg.Clone()
		c.MainShortcut = active[0].Accelerator
		if err := config.Save(a.cfgPath, c); err == nil {
			a.cfg = c
			a.syncSignalsFromConfig()
			a.refreshTrayMenu()
		}
	}
}

func (a *App) ready() {
	// Floating panel: hidden until a shortcut captures a selection. A
	// popover material gives it the native macOS look; the view falls back to
	// the opaque theme background where no material is available.
	panelW, panelH := panelSizeFor(stageActions)
	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Snart",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyPopover,
		CornerRadius:  16,
		Width:         panelW,
		Height:        panelH,
		DisableResize: true,
		Content:       ui.View(a.panelView),
	})
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		a.dismissPanel()
	})
	a.panel.OnBlur(a.onPanelBlur)

	// Settings window: created hidden once, shown from the tray or a second
	// launch.
	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:          i18n.T(a.cfg.Language, "settings.title"),
		Width:          960,
		Height:         680,
		MinWidth:       780,
		MinHeight:      540,
		StateKey:       "settings",
		Hidden:         true,
		TitleBarStyle:  mygo.TitleBarHiddenInset,
		TitleBarHeight: 52,
		Vibrancy:       mygo.VibrancySidebar,
		Content:        ui.View(a.settingsView),
	})
	a.settings.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		a.hideSettings()
	})
	a.settings.OnFocus(func() { a.refreshPermission() })

	a.openAtLoginState = mygo.App.OpenAtLogin()
	a.openAtLogin.Set(a.openAtLoginState)

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIcon(),
		IconIsTemplate: runtime.GOOS == "darwin",
		ToolTip:        "Snart",
	})
	if err != nil {
		log.Printf("tray: %v", err)
	} else {
		a.tray = tray
		a.refreshTrayMenu()
	}

	a.registerInitialShortcuts()
	a.refreshPermission()

	if a.firstRun && !mygo.App.WasOpenedAtLogin() {
		a.showSettings()
	}
}

func main() {
	// Set the name before anything reads MyGo's user data directory or the
	// single-instance lock: both are keyed by it.
	mygo.App.SetName("Snart")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := newApp(nil)
	// Auto-updates: the official updater window and background checks. Signed
	// releases and keys are configured in mygo.json when publishing.
	mygo.Use(updater.New(updater.Options{
		Language:      a.cfg.Language,
		OfferRelaunch: true,
	}))
	a.checkUpdates = defaultCheckUpdates
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {}) // a tray app stays alive without windows
	mygo.App.OnSecondInstance(func([]string, string) { a.showSettings() })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		// Clicking the app again while it runs hidden opens settings; a login
		// launch stays quietly in the tray.
		if hasVisibleWindows || mygo.App.WasOpenedAtLogin() {
			return
		}
		a.showSettings()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.shortcuts != nil {
			_ = a.shortcuts.Close()
		}
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
