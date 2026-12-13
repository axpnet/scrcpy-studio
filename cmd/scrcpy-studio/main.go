// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/axpnet/scrcpy-studio/internal/bundle"
	"github.com/axpnet/scrcpy-studio/internal/config"
	"github.com/axpnet/scrcpy-studio/internal/scrcpy"
)

var version = "dev"

// appState is mutated only on the Fyne UI thread (background goroutines
// funnel updates through post).
type appState struct {
	scrcpyPath string
	adbPath    string
	source     string
	session    *scrcpy.Session

	closed atomic.Bool

	// sessionLabel is the human label of the running session ("display",
	// "camera"); empty when no session is active. stopping marks a
	// user-requested stop so the Wait goroutine does not report the
	// resulting SIGKILL as an error.
	sessionLabel string
	stopping     bool

	// refreshStatus rewrites the toolchain status label; assigned in
	// main once the label exists. May be treated as optional by helpers.
	refreshStatus func()
}

// post runs fn on the Fyne UI thread, unless the window has been closed.
// Background goroutines (session output, Wait, camera detection) must go
// through post instead of fyne.Do directly: after the window closes,
// fyne.Do on a draining driver runs fn inline on the calling goroutine,
// which would mutate widgets off the UI thread.
func (s *appState) post(fn func()) {
	if s.closed.Load() {
		return
	}
	fyne.Do(func() {
		if !s.closed.Load() {
			fn()
		}
	})
}

type buttonPair struct {
	launch *widget.Button
	stop   *widget.Button
}

func main() {
	a := app.New()
	w := a.NewWindow("scrcpy-studio " + version)
	w.Resize(fyne.NewSize(980, 720))

	state := &appState{}
	applyToolchain := func(tc *bundle.Toolchain) {
		state.scrcpyPath = tc.ScrcpyPath
		state.adbPath = tc.ADBPath
		state.source = tc.Source
		if tc.Version != "" && tc.Version != "unknown" {
			state.source += " v" + tc.Version
		}
	}
	startCfg := config.Load()
	if tc, err := bundle.Resolve(startCfg.ScrcpyPath, startCfg.ADBPath); err == nil {
		applyToolchain(tc)
	}

	status := widget.NewLabel("")
	refreshStatus := func() {
		text := fmt.Sprintf("scrcpy: %s [%s] | adb: %s", dash(state.scrcpyPath), dash(state.source), dash(state.adbPath))
		if state.sessionLabel != "" {
			text = "Attiva: " + state.sessionLabel + " | " + text
		}
		status.SetText(text)
	}
	state.refreshStatus = refreshStatus
	refreshStatus()

	log := widget.NewMultiLineEntry()
	log.Disable()
	logf := func(format string, args ...any) {
		log.SetText(log.Text + "\n" + fmt.Sprintf(format, args...))
	}

	var pairs []*buttonPair
	register := func(launch, stop *widget.Button) {
		pairs = append(pairs, &buttonPair{launch: launch, stop: stop})
	}
	setRunning := func(running bool) {
		for _, p := range pairs {
			if running {
				p.launch.Disable()
				p.stop.Enable()
			} else {
				p.launch.Enable()
				p.stop.Disable()
			}
		}
	}

	displayTab := buildDisplayTab(state, logf, setRunning, register, status)
	cameraTab := buildCameraTab(state, logf, setRunning, register, status)
	settingsTab := buildSettingsTab(state, applyToolchain, logf, refreshStatus)

	tabs := container.NewAppTabs(
		container.NewTabItem("Schermo", displayTab),
		container.NewTabItem("Fotocamera", cameraTab),
		container.NewTabItem("Impostazioni", settingsTab),
	)

	top := container.NewHBox(status)
	content := container.NewVBox(top, tabs, log)
	w.SetContent(content)
	w.SetOnClosed(func() {
		state.closed.Store(true)
		state.session.Stop()
	})
	w.ShowAndRun()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func intOrZero(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func buildDisplayTab(state *appState, logf func(string, ...any), setRunning func(bool), register func(*widget.Button, *widget.Button), status *widget.Label) fyne.CanvasObject {
	fullscreen := widget.NewCheck("Fullscreen", nil)
	turnOff := widget.NewCheck("Spegni schermo telefono", nil)
	awake := widget.NewCheck("Mantieni sveglio", nil)
	noControl := widget.NewCheck("Sola visione", nil)
	bitrate := widget.NewEntry()
	bitrate.SetText("8M")
	maxFPS := widget.NewEntry()
	maxFPS.SetText("0")
	maxSize := widget.NewEntry()
	maxSize.SetText("1080")
	record := widget.NewEntry()
	record.SetPlaceHolder("/percorso/video.mp4")

	form := widget.NewForm(
		widget.NewFormItem("", fullscreen),
		widget.NewFormItem("", turnOff),
		widget.NewFormItem("", awake),
		widget.NewFormItem("", noControl),
		widget.NewFormItem("Bitrate", bitrate),
		widget.NewFormItem("Max FPS", maxFPS),
		widget.NewFormItem("Max size", maxSize),
		widget.NewFormItem("Registra", record),
	)

	var launchBtn, stopBtn *widget.Button
	launchBtn = widget.NewButton("Avvia", func() {
		recordPath := strings.TrimSpace(record.Text)
		args, err := scrcpy.DisplayArgs(scrcpy.DisplayOptions{
			Fullscreen:    fullscreen.Checked,
			TurnScreenOff: turnOff.Checked,
			StayAwake:     awake.Checked,
			NoControl:     noControl.Checked,
			VideoBitRate:  strings.TrimSpace(bitrate.Text),
			MaxFPS:        intOrZero(maxFPS.Text),
			MaxSize:       strings.TrimSpace(maxSize.Text),
			Record:        recordPath,
			RecordFormat:  scrcpy.RecordFormatForPath(recordPath),
		})
		if err != nil {
			// Keep the status label showing the toolchain; the log
			// carries the actual validation error.
			logf("invalid display args: %v", err)
			return
		}
		startProcess(state, args, "display", setRunning, status, logf)
	})
	stopBtn = widget.NewButton("Ferma", func() { stopSession(state, logf) })
	stopBtn.Disable()
	register(launchBtn, stopBtn)
	form.AppendItem(widget.NewFormItem("", container.NewHBox(launchBtn, stopBtn)))
	return container.NewVBox(form)
}

func buildCameraTab(state *appState, logf func(string, ...any), setRunning func(bool), register func(*widget.Button, *widget.Button), status *widget.Label) fyne.CanvasObject {
	camSelect := widget.NewSelect([]string{}, nil)
	sizeSelect := widget.NewSelect([]string{}, nil)
	fpsSelect := widget.NewSelect([]string{}, nil)
	highSpeed := widget.NewCheck("High speed", nil)
	torch := widget.NewCheck("Torcia", nil)
	bitrate := widget.NewEntry()
	bitrate.SetText("8M")
	record := widget.NewEntry()
	record.SetPlaceHolder("/percorso/fotocamera.mp4")

	var cams []scrcpy.Camera
	var camItems []string
	var sizes map[int]scrcpy.CameraSizes
	var currentSizes []scrcpy.CameraSize

	populateFPS := func(sizeLabel string) {
		fpsSet := map[int]bool{}
		for _, s := range currentSizes {
			if s.Label() == sizeLabel {
				for _, f := range s.FPS {
					fpsSet[f] = true
				}
			}
		}
		if len(fpsSet) == 0 {
			for _, f := range []int{30, 60, 24, 25, 15, 10} {
				fpsSet[f] = true
			}
		}
		fpsList := make([]int, 0, len(fpsSet))
		for f := range fpsSet {
			fpsList = append(fpsList, f)
		}
		for i := 0; i < len(fpsList); i++ {
			for j := i + 1; j < len(fpsList); j++ {
				if fpsList[j] > fpsList[i] {
					fpsList[i], fpsList[j] = fpsList[j], fpsList[i]
				}
			}
		}
		fpsItems := make([]string, 0, len(fpsList))
		for _, f := range fpsList {
			fpsItems = append(fpsItems, strconv.Itoa(f))
		}
		fpsSelect.Options = fpsItems
		if len(fpsItems) > 0 {
			fpsSelect.SetSelected(fpsItems[0])
		}
	}

	populateSizes := func(cameraID int) {
		cs := sizes[cameraID]
		list := cs.Normal
		if highSpeed.Checked {
			list = cs.HighSpeed
		}
		if len(list) == 0 {
			list = cs.Normal
		}
		currentSizes = append([]scrcpy.CameraSize(nil), list...)
		items := make([]string, 0, len(list))
		for _, s := range list {
			items = append(items, s.Label())
		}
		sizeSelect.Options = items
		if len(items) > 0 {
			sizeSelect.SetSelected(items[0])
			populateFPS(items[0])
		} else {
			sizeSelect.SetSelected("")
			fpsSelect.Options = nil
		}
	}

	camSelect.OnChanged = func(s string) {
		for i, item := range camItems {
			if item == s && i < len(cams) {
				populateSizes(cams[i].ID)
				return
			}
		}
	}
	sizeSelect.OnChanged = func(s string) { populateFPS(s) }
	highSpeed.OnChanged = func(_ bool) {
		for i, item := range camItems {
			if item == camSelect.Selected && i < len(cams) {
				populateSizes(cams[i].ID)
				return
			}
		}
	}

	var detectBtn *widget.Button
	detectBtn = widget.NewButton("Rileva fotocamere", func() {
		path := state.scrcpyPath
		if path == "" {
			status.SetText("scrcpy non trovato")
			return
		}
		status.SetText("Rilevo fotocamere...")
		detectBtn.Disable()
		// Detection can take seconds (adb round-trips); keep it off the
		// UI thread and funnel results back with fyne.Do.
		go func() {
			found, err := scrcpy.ListCameras(path)
			foundSizes := map[int]scrcpy.CameraSizes{}
			if err == nil && len(found) > 0 {
				if s, serr := scrcpy.ListCameraSizes(path); serr == nil {
					foundSizes = s
				}
			}
			state.post(func() {
				detectBtn.Enable()
				if state.refreshStatus != nil {
					state.refreshStatus()
				}
				if err != nil {
					logf("camera detect failed: %v", err)
					return
				}
				cams = found
				sizes = foundSizes
				camItems = camItems[:0]
				for _, c := range found {
					camItems = append(camItems, fmt.Sprintf("id=%d %s %dx%d", c.ID, c.Facing, c.Width, c.Height))
				}
				camSelect.Options = camItems
				logf("cameras: %v", found)
				if len(camItems) > 0 {
					camSelect.SetSelected(camItems[0])
					populateSizes(found[0].ID)
				}
			})
		}()
	})

	var launchBtn, stopBtn *widget.Button
	launchBtn = widget.NewButton("Avvia", func() {
		cameraID := -1
		for i, item := range camItems {
			if item == camSelect.Selected && i < len(cams) {
				cameraID = cams[i].ID
			}
		}
		recordPath := strings.TrimSpace(record.Text)
		args, err := scrcpy.CameraArgs(scrcpy.CameraOptions{
			CameraID:     cameraID,
			Size:         strings.TrimSpace(sizeSelect.Selected),
			FPS:          intOrZero(fpsSelect.Selected),
			HighSpeed:    highSpeed.Checked,
			Torch:        torch.Checked,
			VideoBitRate: strings.TrimSpace(bitrate.Text),
			Record:       recordPath,
			RecordFormat: scrcpy.RecordFormatForPath(recordPath),
		})
		if err != nil {
			logf("invalid camera args: %v", err)
			return
		}
		startProcess(state, args, "camera", setRunning, status, logf)
	})
	stopBtn = widget.NewButton("Ferma", func() { stopSession(state, logf) })
	stopBtn.Disable()
	register(launchBtn, stopBtn)

	form := widget.NewForm(
		widget.NewFormItem("Fotocamera", camSelect),
		widget.NewFormItem("Rilevamento", detectBtn),
		widget.NewFormItem("Risoluzione", sizeSelect),
		widget.NewFormItem("FPS", fpsSelect),
		widget.NewFormItem("", highSpeed),
		widget.NewFormItem("", torch),
		widget.NewFormItem("Bitrate", bitrate),
		widget.NewFormItem("Registra", record),
		widget.NewFormItem("", container.NewHBox(launchBtn, stopBtn)),
	)
	return container.NewVBox(form)
}

func buildSettingsTab(state *appState, applyToolchain func(*bundle.Toolchain), logf func(string, ...any), refreshStatus func()) fyne.CanvasObject {
	cfg := config.Load()
	scrcpyEntry := widget.NewEntry()
	scrcpyEntry.SetText(cfg.ScrcpyPath)
	scrcpyEntry.SetPlaceHolder("vuoto = bundle integrato, poi PATH")
	adbEntry := widget.NewEntry()
	adbEntry.SetText(cfg.ADBPath)
	adbEntry.SetPlaceHolder("vuoto = bundle integrato / accanto a scrcpy")

	hint := widget.NewLabel("Lascia entrambi vuoti per usare scrcpy integrato (build di release) o scrcpy di sistema nel PATH. Le modifiche valgono dal prossimo avvio.")
	hint.Wrapping = fyne.TextWrapWord
	saved := widget.NewLabel("")

	saveBtn := widget.NewButton("Salva", func() {
		newCfg := config.Config{
			ScrcpyPath: strings.TrimSpace(scrcpyEntry.Text),
			ADBPath:    strings.TrimSpace(adbEntry.Text),
		}
		if err := config.Save(newCfg); err != nil {
			saved.SetText("Salvataggio fallito: " + err.Error())
			logf("config save failed: %v", err)
			return
		}
		if tc, err := bundle.Resolve(newCfg.ScrcpyPath, newCfg.ADBPath); err == nil {
			applyToolchain(tc)
		} else {
			state.scrcpyPath = ""
			state.adbPath = ""
			state.source = ""
			logf("resolve failed: %v", err)
		}
		refreshStatus()
		saved.SetText("Impostazioni salvate")
	})

	form := widget.NewForm(
		widget.NewFormItem("Percorso scrcpy", scrcpyEntry),
		widget.NewFormItem("Percorso adb", adbEntry),
		widget.NewFormItem("", saveBtn),
	)
	return container.NewVBox(form, hint, saved)
}

func stopSession(state *appState, logf func(string, ...any)) {
	if state.session == nil {
		return
	}
	state.stopping = true
	state.session.Stop()
	logf("stop requested")
	// state.session is cleared (and the buttons re-enabled) by the Wait
	// goroutine in startProcess once the process has actually exited.
}

func startProcess(state *appState, args []string, label string, setRunning func(bool), status *widget.Label, logf func(string, ...any)) {
	if state.scrcpyPath == "" {
		status.SetText("scrcpy non trovato")
		return
	}
	if state.session != nil {
		logf("una sessione e' gia' attiva")
		return
	}
	onOutput := func(line string) {
		state.post(func() { logf("%s", line) })
	}
	session, err := scrcpy.Start(state.scrcpyPath, args, onOutput)
	if err != nil {
		logf("start failed: %v", err)
		return
	}
	state.session = session
	state.sessionLabel = label
	state.stopping = false
	setRunning(true)
	if state.refreshStatus != nil {
		state.refreshStatus()
	}
	logf("$ scrcpy %s", strings.Join(args, " "))
	go func() {
		err := session.Wait()
		state.post(func() {
			state.session = nil
			state.sessionLabel = ""
			setRunning(false)
			if state.stopping {
				logf("scrcpy fermato")
			} else if err != nil {
				logf("scrcpy exited: %v", err)
			} else {
				logf("scrcpy exited")
			}
			state.stopping = false
			if state.refreshStatus != nil {
				state.refreshStatus()
			}
		})
	}()
}
