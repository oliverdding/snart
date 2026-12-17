package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/oliverdding/snart/internal/config"
	"github.com/oliverdding/snart/internal/history"
	"github.com/oliverdding/snart/internal/i18n"
	"github.com/oliverdding/snart/internal/llm"
	"github.com/oliverdding/snart/internal/selection"
	"github.com/oliverdding/snart/internal/skills"
)

const (
	stageActions = "actions"
	stageResult  = "result"
	stageNotice  = "notice"

	phaseStreaming  = "streaming"
	phaseDelivering = "delivering"
	phaseDone       = "done"
	phaseError      = "error"
	phaseCancelled  = "cancelled"
)

func panelSizeFor(stage string) (int, int) {
	switch stage {
	case stageResult:
		return 560, 480
	case stageNotice:
		return 440, 220
	default:
		return 440, 420
	}
}

// placePanel moves the panel near the pointer, keeping it inside the work
// area of the display under the pointer.
func (a *App) placePanel(w, h int) {
	if a.panel == nil {
		return
	}
	pt := mygo.Screen.CursorScreenPoint()
	d := mygo.Screen.DisplayNearestPoint(pt)
	area := d.WorkArea
	left, top := area.X+8, area.Y+8
	right, bottom := area.X+area.Width-w-8, area.Y+area.Height-h-8
	x, y := pt.X+12, pt.Y+18
	if x > right {
		x = pt.X - w - 12
	}
	if y > bottom {
		y = pt.Y - h - 16
	}
	// Keep the panel inside the display, even when it is larger than the
	// work area.
	x = max(left, min(x, right))
	y = max(top, min(y, bottom))
	a.panel.SetPosition(x, y)
}

// showPanelWindow resizes, positions and shows the panel. It only touches
// window state, so it is safe from any goroutine.
func (a *App) showPanelWindow(stage string) {
	if a.panel == nil {
		return
	}
	w, h := panelSizeFor(stage)
	a.panel.SetSize(w, h)
	a.placePanel(w, h)
	a.panel.Show()
}

// hidePanelWindowOnly hides the panel without touching signals or runs.
func (a *App) hidePanelWindowOnly() {
	if a.panel != nil {
		a.panel.Hide()
	}
}

func (a *App) panelIsVisible() bool {
	return a.panel != nil && a.panel.IsVisible()
}

func (a *App) enabledSkills() []config.Skill {
	var out []config.Skill
	for _, s := range a.cfg.Skills {
		if s.Enabled {
			out = append(out, s)
		}
	}
	return out
}

// onMainShortcut is the main global shortcut: toggle the action panel off when
// it is showing, otherwise capture the selection and open the action panel.
func (a *App) onMainShortcut() {
	if a.panelIsVisible() {
		a.dismissPanel()
		return
	}
	a.beginCapture("")
}

// onSkillShortcut is a skill's dedicated shortcut: capture the selection and
// run that skill directly.
func (a *App) onSkillShortcut(skillID string) {
	if a.panelIsVisible() {
		a.dismissPanel()
	}
	a.beginCapture(skillID)
}

func (a *App) beginCapture(skillID string) {
	a.captureSeq++
	seq := a.captureSeq
	if a.cancelCapture != nil {
		a.cancelCapture()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelCapture = cancel
	svc := &selection.Service{
		Clip:                a.clip,
		Sim:                 a.sim,
		Primary:             a.primary,
		FallbackToClipboard: a.cfg.FallbackClipboard,
		RestoreClipboard:    a.cfg.RestoreClipboard,
	}
	lang := a.cfg.Language
	a.goAsync(func() {
		res, err := svc.Capture(ctx)
		cancel()
		a.post(func() {
			if seq != a.captureSeq {
				return
			}
			a.cancelCapture = nil
			if err != nil {
				a.showCaptureError(err, lang)
				return
			}
			a.currentCapture = res
			if skillID != "" {
				if sk := a.cfg.FindSkill(skillID); sk != nil {
					a.startSkillRun(*sk, res)
					return
				}
			}
			a.openActionsPanel(res)
		})
	})
}

func (a *App) showCaptureError(err error, lang string) {
	if errors.Is(err, context.Canceled) {
		return
	}
	title := i18n.T(lang, "panel.error")
	body := ""
	switch {
	case errors.Is(err, selection.ErrPermission):
		title = i18n.T(lang, "capture.permission")
		body = i18n.T(lang, "capture.permHint")
	case errors.Is(err, selection.ErrNoSelection):
		title = i18n.T(lang, "capture.noText")
		body = i18n.T(lang, "capture.noTextHint")
	default:
		body = i18n.T(lang, "capture.failed", err.Error())
	}
	a.showPanelNotice(title, body)
}

func (a *App) showPanelNotice(title, body string) {
	a.noticeTitle.Set(title)
	a.noticeBody.Set(body)
	a.stage.Set(stageNotice)
	a.showPanelWindow(stageNotice)
}

func (a *App) openActionsPanel(res selection.CaptureResult) {
	a.stage.Set(stageActions)
	a.capturedText.Set(res.Text)
	a.captureSource.Set(res.Source)
	a.choice.Set(0)
	a.showPanelWindow(stageActions)
}

func (a *App) chooseAction(idx int) {
	list := a.enabledSkills()
	if idx < 0 || idx >= len(list) {
		return
	}
	a.startSkillRun(list[idx], a.currentCapture)
}

func (a *App) moveChoice(delta int) {
	if a.stage.Peek() != stageActions {
		return
	}
	n := len(a.enabledSkills())
	if n == 0 {
		return
	}
	next := (a.choice.Peek() + delta) % n
	if next < 0 {
		next += n
	}
	a.choice.Set(next)
}

func (a *App) chooseDigit(n int) {
	if a.stage.Peek() != stageActions {
		return
	}
	idx := n - 1
	if idx >= 0 && idx < len(a.enabledSkills()) {
		a.chooseAction(idx)
	}
}

func (a *App) handleEscape() {
	a.dismissPanel()
}

func (a *App) dismissPanel() {
	if a.cancelRun != nil {
		a.cancelRun()
		a.cancelRun = nil
	}
	a.runSeq++
	if a.cancelCapture != nil {
		a.cancelCapture()
		a.cancelCapture = nil
	}
	a.captureSeq++
	a.hidePanelWindowOnly()
}

func (a *App) onPanelBlur() {
	st := a.stage.Peek()
	if st == stageActions || st == stageNotice {
		a.dismissPanel()
	}
}

func (a *App) stopStreaming() {
	if a.cancelRun != nil {
		a.cancelRun()
		a.cancelRun = nil
	}
}

func cloneSkillValue(s config.Skill) config.Skill {
	return *cloneSkillPtr(&s)
}

func (a *App) buildJob(skill config.Skill, cap selection.CaptureResult) (execJob, error) {
	job := execJob{
		skill:            cloneSkillValue(skill),
		text:             cap.Text,
		prevClipboard:    cap.PreviousClipboard,
		autoPaste:        a.cfg.AutoPaste,
		restoreClipboard: a.cfg.RestoreClipboard,
		proxy:            llm.ProxyConfig{Mode: a.cfg.Proxy.Mode, URL: a.cfg.Proxy.URL},
		lang:             a.cfg.Language,
	}
	if job.skill.Kind != config.KindDirect {
		pid := job.skill.Provider
		if pid == "" {
			pid = a.cfg.DefaultProvider
		}
		prov := a.cfg.FindProvider(pid)
		if prov == nil {
			return job, errors.New(i18n.T(a.cfg.Language, "error.noProvider"))
		}
		model := strings.TrimSpace(job.skill.Model)
		if model == "" {
			model = strings.TrimSpace(prov.Model)
		}
		if model == "" {
			return job, errors.New(i18n.T(a.cfg.Language, "error.emptyModel"))
		}
		thinking := prov.Thinking
		if job.skill.Thinking != nil {
			thinking = *job.skill.Thinking
		}
		job.provider = llm.Provider{
			Protocol: prov.Protocol,
			BaseURL:  prov.BaseURL,
			APIKey:   prov.APIKey,
			Model:    model,
		}
		job.providerLabel = prov.Name + " · " + model
		job.thinking = thinking
		job.maxTokens = prov.MaxTokens
		job.temperature = prov.Temperature
	}
	return job, nil
}

// startSkillRun begins a run for skill on the captured text: it resets the
// result panel signals, shows the panel in result mode and starts the worker.
func (a *App) startSkillRun(skill config.Skill, cap selection.CaptureResult) {
	job, err := a.buildJob(skill, cap)
	if err != nil {
		a.showPanelNotice(a.t("panel.error"), err.Error())
		return
	}
	a.currentCapture = cap
	jobCopy := job
	a.activeJob = &jobCopy
	a.resSkillName.Set(job.skill.Name)
	a.resProvider.Set(job.providerLabel)
	a.resText.Set("")
	a.resDone.Set(false)
	a.resPhase.Set(phaseStreaming)
	a.resThinking.Set(false)
	a.resError.Set("")
	a.resNoticeKey.Set("")
	a.resNoticeDetail.Set("")
	a.resNoticeKind.Set("")
	a.stage.Set(stageResult)
	a.showPanelWindow(stageResult)

	if a.cancelRun != nil {
		a.cancelRun()
	}
	a.runSeq++
	rid := a.runSeq
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelRun = cancel
	a.goAsync(func() { a.executeSkill(ctx, rid, job) })
}

func (a *App) recordHistory(job execJob, result, errMsg, delivery, deliveryErr string, refresh func()) {
	if a.hist == nil {
		return
	}
	_, _ = a.hist.Add(history.Entry{
		SkillID:       job.skill.ID,
		SkillName:     job.skill.Name,
		Provider:      job.providerLabel,
		Model:         job.provider.Model,
		Output:        job.skill.Output,
		Input:         job.text,
		Result:        result,
		Error:         errMsg,
		Delivery:      delivery,
		DeliveryError: deliveryErr,
	})
	refresh()
}

// executeSkill runs one skill for the captured text. It runs on a goroutine
// (or synchronously in tests when goAsync is overridden) and only writes
// signals through a.post.
func (a *App) executeSkill(ctx context.Context, rid int, job execJob) {
	post := func(fn func()) {
		a.post(func() {
			if rid != a.runSeq {
				return
			}
			fn()
		})
	}
	refreshHistory := func() { a.post(a.refreshHistory) }
	cancelled := func() bool { return errors.Is(ctx.Err(), context.Canceled) }
	lang := job.lang

	setCancelled := func() {
		post(func() {
			a.resDone.Set(true)
			a.resPhase.Set(phaseCancelled)
			a.resNoticeKey.Set("panel.cancelled")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("")
		})
	}

	hc, err := llm.NewHTTPClient(job.proxy)
	if err != nil {
		msg := err.Error()
		post(func() { a.resDone.Set(true); a.resPhase.Set(phaseError); a.resError.Set(msg) })
		a.recordHistory(job, "", msg, "", "", refreshHistory)
		return
	}
	defer hc.CloseIdleConnections()

	var resultText string
	if job.skill.Kind != config.KindDirect {
		system, prompt := skills.BuildMessages(job.skill, job.text)
		client := llm.NewClient(hc)
		res, err := client.Stream(ctx, job.provider, llm.Request{
			System:      system,
			Prompt:      prompt,
			MaxTokens:   job.maxTokens,
			Temperature: job.temperature,
			Thinking:    &job.thinking,
		}, llm.Callbacks{
			Delta: func(text string) {
				post(func() {
					if a.resPhase.Peek() != phaseStreaming {
						return
					}
					a.resThinking.Set(false)
					a.resText.Update(func(s string) string { return s + text })
				})
			},
			Reasoning: func(string) {
				post(func() {
					if a.resPhase.Peek() != phaseStreaming {
						return
					}
					if a.resText.Peek() == "" {
						a.resThinking.Set(true)
					}
				})
			},
		})
		if err != nil {
			if cancelled() || errors.Is(err, context.Canceled) {
				setCancelled()
				return
			}
			msg := err.Error()
			post(func() { a.resDone.Set(true); a.resPhase.Set(phaseError); a.resError.Set(msg) })
			a.recordHistory(job, "", msg, "", "", refreshHistory)
			return
		}
		resultText = res.Text
		post(func() {
			a.resDone.Set(true)
			if a.resText.Peek() != resultText {
				a.resText.Set(resultText)
			}
		})
	} else {
		post(func() { a.resDone.Set(true) })
	}
	if cancelled() {
		setCancelled()
		return
	}

	deliveryDetail := ""
	deliveryErr := ""
	if job.skill.Delivery != nil {
		post(func() {
			a.resPhase.Set(phaseDelivering)
			a.resNoticeKey.Set("")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("")
		})
		deliv := &skills.Deliverer{HTTP: hc, OpenURL: a.openURL, Timeout: 30 * time.Second}
		detail, derr := deliv.Deliver(ctx, *job.skill.Delivery, skills.Vars{
			Text:   job.text,
			Result: resultText,
			Skill:  job.skill.Name,
		})
		if cancelled() || (derr != nil && errors.Is(derr, context.Canceled)) {
			setCancelled()
			return
		}
		if derr != nil {
			deliveryErr = derr.Error()
			msg := derr.Error()
			if job.skill.Kind == config.KindDirect {
				post(func() { a.resDone.Set(true); a.resPhase.Set(phaseError); a.resError.Set(msg) })
				a.recordHistory(job, "", msg, "", deliveryErr, refreshHistory)
				return
			}
			// Keep the LLM result visible with the delivery error notice.
			post(func() {
				a.resDone.Set(true)
				a.resPhase.Set(phaseDone)
				a.resNoticeKey.Set("panel.deliveryFail")
				a.resNoticeDetail.Set(msg)
				a.resNoticeKind.Set("err")
			})
			a.recordHistory(job, resultText, "", "", deliveryErr, refreshHistory)
			return
		}
		deliveryDetail = detail
		if job.skill.Kind == config.KindDirect {
			if detail != "" {
				resultText = i18n.T(lang, "panel.sent", detail)
			} else {
				resultText = i18n.T(lang, "panel.sentPlain")
			}
			post(func() { a.resText.Set(resultText) })
		}
	} else if job.skill.Kind == config.KindDirect {
		resultText = i18n.T(lang, "panel.directDone")
		post(func() { a.resText.Set(resultText) })
	}

	record := func(errMsg string) {
		a.recordHistory(job, resultText, errMsg, deliveryDetail, deliveryErr, refreshHistory)
	}
	if cancelled() {
		setCancelled()
		return
	}

	output := job.skill.Output
	switch output {
	case config.OutputNone:
		record("")
		post(func() {
			a.resDone.Set(true)
			a.resPhase.Set(phaseDone)
			a.resNoticeKey.Set("")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("")
		})
		a.hidePanelWindowOnly()
	case config.OutputPaste:
		if !job.autoPaste {
			a.clip.WriteText(resultText)
			record("")
			post(func() {
				a.resDone.Set(true)
				a.resPhase.Set(phaseDone)
				a.resNoticeKey.Set("panel.copied")
				a.resNoticeDetail.Set("")
				a.resNoticeKind.Set("ok")
			})
			return
		}
		post(func() {
			a.resDone.Set(true)
			a.resNoticeKey.Set("")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("")
		})
		a.hidePanelWindowOnly()
		svc := &selection.Service{Clip: a.clip, Sim: a.sim, RestoreClipboard: job.restoreClipboard}
		perr := svc.Paste(ctx, resultText, job.prevClipboard)
		if perr == nil {
			record("")
			post(func() {
				a.resPhase.Set(phaseDone)
				a.resNoticeKey.Set("panel.pasted")
				a.resNoticeDetail.Set("")
				a.resNoticeKind.Set("ok")
			})
			return
		}
		if errors.Is(perr, context.Canceled) {
			setCancelled()
			a.showPanelWindow(stageResult)
			return
		}
		record("")
		msg := perr.Error()
		post(func() {
			a.resDone.Set(true)
			a.resPhase.Set(phaseDone)
			a.resNoticeKey.Set("panel.pasteFailed")
			a.resNoticeDetail.Set(msg)
			a.resNoticeKind.Set("err")
		})
		a.showPanelWindow(stageResult)
	case config.OutputClipboard:
		a.clip.WriteText(resultText)
		record("")
		post(func() {
			a.resDone.Set(true)
			a.resPhase.Set(phaseDone)
			a.resNoticeKey.Set("panel.copied")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("ok")
		})
	default: // popup
		record("")
		post(func() {
			a.resDone.Set(true)
			a.resPhase.Set(phaseDone)
			if deliveryDetail != "" && deliveryErr == "" {
				a.resNoticeKey.Set("panel.sent")
				a.resNoticeDetail.Set(deliveryDetail)
				a.resNoticeKind.Set("ok")
			} else {
				a.resNoticeKey.Set("")
				a.resNoticeDetail.Set("")
				a.resNoticeKind.Set("")
			}
		})
	}
}

func (a *App) copyResultFromPanel() {
	text := a.resText.Peek()
	if text == "" {
		return
	}
	a.clip.WriteText(text)
	a.resNoticeKey.Set("panel.copied")
	a.resNoticeDetail.Set("")
	a.resNoticeKind.Set("ok")
}

func (a *App) pasteResultFromPanel() {
	text := a.resText.Peek()
	if text == "" {
		return
	}
	prev := a.currentCapture.PreviousClipboard
	restore := a.cfg.RestoreClipboard
	rid := a.runSeq
	a.hidePanelWindowOnly()
	a.goAsync(func() {
		svc := &selection.Service{Clip: a.clip, Sim: a.sim, RestoreClipboard: restore}
		err := svc.Paste(context.Background(), text, prev)
		if err != nil {
			msg := err.Error()
			a.post(func() {
				if rid != a.runSeq {
					return
				}
				a.resNoticeKey.Set("panel.pasteFailed")
				a.resNoticeDetail.Set(msg)
				a.resNoticeKind.Set("err")
				a.showPanelWindow(stageResult)
			})
			return
		}
		a.post(func() {
			if rid != a.runSeq {
				return
			}
			a.resNoticeKey.Set("panel.pasted")
			a.resNoticeDetail.Set("")
			a.resNoticeKind.Set("ok")
		})
	})
}

func (a *App) retryActive() {
	if a.activeJob == nil || strings.TrimSpace(a.currentCapture.Text) == "" {
		return
	}
	skill := a.activeJob.skill
	if cur := a.cfg.FindSkill(skill.ID); cur != nil {
		skill = *cur
	}
	a.startSkillRun(skill, a.currentCapture)
}
