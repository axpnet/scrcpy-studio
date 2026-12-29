// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/axpnet/scrcpy-studio/internal/adb"
	"github.com/axpnet/scrcpy-studio/internal/bundle"
	"github.com/axpnet/scrcpy-studio/internal/config"
	"github.com/axpnet/scrcpy-studio/internal/i18n"
	"github.com/axpnet/scrcpy-studio/internal/scrcpy"
)

var version = "dev"

func resolveTools(cfg config.Config) *bundle.Toolchain {
	tc, err := bundle.Resolve(cfg.ScrcpyPath, cfg.ADBPath)
	if err == nil {
		return tc
	}
	// Wireless operations can still work without scrcpy.
	path := cfg.ADBPath
	if path == "" {
		path, _ = exec.LookPath("adb")
	}
	return &bundle.Toolchain{ADBPath: path}
}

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

	// activeSerial is the ADB serial currently targeted by scrcpy launches
	// when one or more devices are connected; usbSerial tracks the first online
	// USB device for one-click Wi-Fi switching.
	activeSerial string
	usbSerial    string

	// refreshStatus rewrites the toolchain status label; assigned in
	// main once the label exists. May be treated as optional by helpers.
	refreshStatus func()
	resetCameras  func()
	clearDevices  func()
	refreshAbout  func()
}

func (s *appState) target() scrcpy.Target {
	return scrcpy.Target{Path: s.scrcpyPath, ADBPath: s.adbPath, Serial: s.activeSerial}
}

func (s *appState) setDevice(serial, usb string) {
	if serial != s.activeSerial && s.resetCameras != nil {
		s.resetCameras()
	}
	s.activeSerial, s.usbSerial = serial, usb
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
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(runMCP(os.Args[2:]))
	}
	a := app.New()
	w := a.NewWindow("scrcpy-studio " + version)
	w.Resize(fyne.NewSize(880, 680))

	state := &appState{}
	applyToolchain := func(tc *bundle.Toolchain) {
		if state.adbPath != tc.ADBPath && state.clearDevices != nil {
			state.clearDevices()
		}
		if state.scrcpyPath != tc.ScrcpyPath && state.resetCameras != nil {
			state.resetCameras()
		}
		state.scrcpyPath = tc.ScrcpyPath
		state.adbPath = tc.ADBPath
		state.source = tc.Source
		if tc.Version != "" && tc.Version != "unknown" {
			state.source += " v" + tc.Version
		}
	}
	startCfg := config.Load()
	applyTheme(a, startCfg.Theme)
	tr := i18n.New(startCfg.Language)
	applyToolchain(resolveTools(startCfg))

	status := widget.NewLabel("")
	status.Truncation = fyne.TextTruncateEllipsis
	refreshStatus := func() {
		text := fmt.Sprintf("scrcpy: %s [%s]  •  adb: %s", dash(state.scrcpyPath), dash(state.source), dash(state.adbPath))
		if state.sessionLabel != "" {
			text = "● " + tr.T("status.active") + ": " + state.sessionLabel + "  •  " + text
		}
		status.SetText(text)
	}
	state.refreshStatus = refreshStatus
	refreshStatus()

	logEntry := widget.NewMultiLineEntry()
	logEntry.TextStyle = fyne.TextStyle{Monospace: true}
	logEntry.Wrapping = fyne.TextWrapWord
	logEntry.SetPlaceHolder(tr.T("label.log_placeholder"))
	logEntry.Disable()
	logf := func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		logEntry.SetText(appendLog(logEntry.Text, line))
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

	displayTab := buildDisplayTab(state, tr, logf, setRunning, register, status)
	cameraTab := buildCameraTab(state, tr, logf, setRunning, register, status)
	wirelessTab := paddedTab(buildWirelessCard(state, tr, func() wirelessController {
		if state.adbPath == "" {
			return nil
		}
		return &adb.Client{ADBPath: state.adbPath, Serial: state.usbSerial}
	}, logf))
	settingsTab := buildSettingsTab(a, state, tr, applyToolchain, logf, refreshStatus)
	aboutTab := buildAboutTab(state, tr)

	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(tr.T("tab.display"), theme.ComputerIcon(), displayTab),
		container.NewTabItemWithIcon(tr.T("tab.camera"), theme.MediaPhotoIcon(), cameraTab),
		container.NewTabItemWithIcon(tr.T("tab.wireless"), theme.RadioButtonCheckedIcon(), wirelessTab),
		container.NewTabItemWithIcon(tr.T("tab.settings"), theme.SettingsIcon(), settingsTab),
		container.NewTabItemWithIcon(tr.T("tab.about"), theme.InfoIcon(), aboutTab),
	)

	logTitle := widget.NewLabelWithStyle(tr.T("label.log"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	clearLogBtn := widget.NewButtonWithIcon(tr.T("btn.clear"), theme.DeleteIcon(), func() {
		logEntry.SetText("")
	})
	clearLogBtn.Importance = widget.LowImportance
	logHeader := container.NewBorder(nil, nil, logTitle, clearLogBtn)
	logPanel := container.New(
		layout.NewCustomPaddedLayout(8, 8, 16, 16),
		container.NewBorder(logHeader, nil, nil, nil, logEntry),
	)

	logVisible := false
	split := container.NewVSplit(tabs, logPanel)
	split.SetOffset(0.70)

	mainArea := container.NewStack(tabs)
	var toggleLogBtn *widget.Button
	toggleLogBtn = widget.NewButtonWithIcon(tr.T("label.log"), theme.MoveUpIcon(), func() {
		logVisible = !logVisible
		if logVisible {
			toggleLogBtn.SetIcon(theme.MoveDownIcon())
			split.Leading = tabs
			split.Trailing = logPanel
			split.Refresh()
			mainArea.Objects = []fyne.CanvasObject{split}
		} else {
			toggleLogBtn.SetIcon(theme.MoveUpIcon())
			mainArea.Objects = []fyne.CanvasObject{tabs}
		}
		mainArea.Refresh()
	})
	toggleLogBtn.Importance = widget.LowImportance

	ledNone := color.NRGBA{R: 100, G: 116, B: 139, A: 255}
	ledUSB := color.NRGBA{R: 16, G: 185, B: 129, A: 255}
	ledWiFi := color.NRGBA{R: 56, G: 189, B: 248, A: 255}
	devLED := canvas.NewCircle(ledNone)
	devLEDWrap := container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), devLED))
	devLabel := widget.NewLabel(tr.T("label.no_device"))

	updateDevices := func(devs []adb.Device) {
		var online []adb.Device
		for _, d := range devs {
			if d.State == "device" {
				online = append(online, d)
			}
		}
		if len(online) == 0 {
			state.setDevice("", "")
			devLED.FillColor = ledNone
			devLED.Refresh()
			devLabel.SetText(tr.T("label.no_device"))
			return
		}
		// Keep current selection if still online; otherwise pick the first online device.
		chosen := online[0]
		for _, d := range online {
			if d.Serial == state.activeSerial {
				chosen = d
				break
			}
		}
		var usbSerial string

		hasUSB, hasWiFi := false, false
		for _, d := range online {
			if wirelessSerial(d.Serial) {
				hasWiFi = true
			} else {
				hasUSB = true
				if usbSerial == "" && !strings.HasPrefix(d.Serial, "emulator-") {
					usbSerial = d.Serial
				}
			}
		}
		state.setDevice(chosen.Serial, usbSerial)
		if wirelessSerial(chosen.Serial) {
			devLED.FillColor = ledWiFi
		} else {
			devLED.FillColor = ledUSB
		}
		devLED.Refresh()

		name := chosen.Model
		if name == "" {
			name = chosen.Serial
		}
		transport := "USB"
		if wirelessSerial(chosen.Serial) {
			transport = "Wi-Fi"
		}
		if len(online) == 1 {
			devLabel.SetText(fmt.Sprintf("%s: %s", transport, name))
		} else {
			modes := "USB"
			if hasUSB && hasWiFi {
				modes = "USB + Wi-Fi"
			} else if hasWiFi {
				modes = "Wi-Fi"
			}
			devLabel.SetText(fmt.Sprintf("%s: %s (%d: %s)", transport, name, len(online), modes))
		}
	}

	state.clearDevices = func() { updateDevices(nil) }

	// Only the UI thread reads the current toolchain and tracks in-flight polls.
	pollCtx, stopPolling := context.WithCancel(context.Background())
	polling := false
	pollOnce := func() {
		if polling || state.adbPath == "" {
			return
		}
		polling = true
		path := state.adbPath
		go func() {
			ctx, cancel := context.WithTimeout(pollCtx, 2*time.Second)
			defer cancel()
			devs, err := (&adb.Client{ADBPath: path}).Devices(ctx)
			state.post(func() {
				polling = false
				if path != state.adbPath {
					return
				}
				if err != nil {
					devs = nil
				}
				updateDevices(devs)
			})
		}()
	}
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		state.post(pollOnce)
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ticker.C:
				state.post(pollOnce)
			}
		}
	}()

	devBadge := container.NewHBox(devLEDWrap, devLabel)
	statusRow := container.NewBorder(nil, nil, devBadge, toggleLogBtn, status)
	statusBar := container.NewVBox(
		widget.NewSeparator(),
		container.New(layout.NewCustomPaddedLayout(4, 6, 16, 16), statusRow),
	)

	content := container.NewBorder(nil, statusBar, nil, nil, mainArea)
	w.SetContent(content)
	w.SetOnClosed(func() {
		state.closed.Store(true)
		stopPolling()
		state.session.Stop()
	})
	w.ShowAndRun()
}

func labeledField(label string, field fyne.CanvasObject) fyne.CanvasObject {
	lbl := widget.NewLabelWithStyle(label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return container.NewVBox(lbl, field)
}

func paddedTab(objects ...fyne.CanvasObject) fyne.CanvasObject {
	body := container.New(layout.NewCustomPaddedVBoxLayout(14), objects...)
	return container.NewVScroll(
		container.New(layout.NewCustomPaddedLayout(16, 16, 20, 20), body),
	)
}

func actionBar(launchBtn, stopBtn *widget.Button) fyne.CanvasObject {
	return container.New(
		layout.NewCustomPaddedLayout(4, 0, 0, 0),
		container.NewHBox(launchBtn, stopBtn, layout.NewSpacer()),
	)
}

// Bound the text Fyne has to lay out during long sessions.
func appendLog(previous, line string) string {
	const limit = 64 * 1024
	if previous != "" {
		line = previous + "\n" + line
	}
	if len(line) <= limit {
		return line
	}
	tail := line[len(line)-limit:]
	if _, rest, ok := strings.Cut(tail, "\n"); ok {
		return rest
	}
	return strings.ToValidUTF8(tail, "")
}

func wirelessSerial(serial string) bool {
	return strings.Contains(serial, ":") || strings.Contains(serial, "._adb-tls-connect._tcp")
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

func buildDisplayTab(state *appState, tr *i18n.Bundle, logf func(string, ...any), setRunning func(bool), register func(*widget.Button, *widget.Button), status *widget.Label) fyne.CanvasObject {
	fullscreen := widget.NewCheck(tr.T("opt.fullscreen"), nil)
	turnOff := widget.NewCheck(tr.T("opt.turn_off_screen"), nil)
	awake := widget.NewCheck(tr.T("opt.stay_awake"), nil)
	noControl := widget.NewCheck(tr.T("opt.no_control"), func(disabled bool) {
		for _, option := range []*widget.Check{turnOff, awake} {
			if disabled {
				option.SetChecked(false)
				option.Disable()
			} else {
				option.Enable()
			}
		}
	})
	bitrate := widget.NewEntry()
	bitrate.SetText("8M")
	maxFPS := widget.NewEntry()
	maxFPS.SetText("0")
	maxSize := widget.NewEntry()
	maxSize.SetText("1080")
	record := widget.NewEntry()
	record.SetPlaceHolder(tr.T("ph.record_video"))

	var launchBtn, stopBtn *widget.Button
	launchBtn = widget.NewButtonWithIcon(tr.T("btn.start"), theme.MediaPlayIcon(), func() {
		recordPath := strings.TrimSpace(record.Text)
		fps, err := strconv.Atoi(strings.TrimSpace(maxFPS.Text))
		if err != nil && strings.TrimSpace(maxFPS.Text) != "" {
			status.SetText(tr.T("field.max_fps") + ": " + err.Error())
			return
		}
		args, err := scrcpy.DisplayArgs(scrcpy.DisplayOptions{
			Fullscreen:    fullscreen.Checked,
			TurnScreenOff: turnOff.Checked,
			StayAwake:     awake.Checked,
			NoControl:     noControl.Checked,
			VideoBitRate:  strings.TrimSpace(bitrate.Text),
			MaxFPS:        fps,
			MaxSize:       strings.TrimSpace(maxSize.Text),
			Record:        recordPath,
			RecordFormat:  scrcpy.RecordFormatForPath(recordPath),
		})
		if err != nil {
			status.SetText(err.Error())
			logf("invalid display args: %v", err)
			return
		}
		startProcess(state, tr, args, "display", setRunning, status, logf)
	})
	launchBtn.Importance = widget.HighImportance
	stopBtn = widget.NewButtonWithIcon(tr.T("btn.stop"), theme.MediaStopIcon(), func() { stopSession(state, logf) })
	stopBtn.Importance = widget.DangerImportance
	stopBtn.Disable()
	register(launchBtn, stopBtn)

	optionsCard := widget.NewCard(
		tr.T("card.options"),
		"",
		container.NewGridWithColumns(2, fullscreen, turnOff, awake, noControl),
	)

	videoGrid := container.NewGridWithColumns(
		3,
		labeledField(tr.T("field.bitrate"), bitrate),
		labeledField(tr.T("field.max_fps"), maxFPS),
		labeledField(tr.T("field.max_size"), maxSize),
	)
	videoCard := widget.NewCard(
		tr.T("card.video_record"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			videoGrid,
			labeledField(tr.T("field.record_optional"), record),
		),
	)

	return paddedTab(optionsCard, videoCard, actionBar(launchBtn, stopBtn))
}

func buildCameraTab(state *appState, tr *i18n.Bundle, logf func(string, ...any), setRunning func(bool), register func(*widget.Button, *widget.Button), status *widget.Label) fyne.CanvasObject {
	camSelect := widget.NewSelect([]string{}, nil)
	sizeSelect := widget.NewSelect([]string{}, nil)
	fpsSelect := widget.NewSelect([]string{}, nil)
	highSpeed := widget.NewCheck(tr.T("opt.high_speed"), nil)
	torch := widget.NewCheck(tr.T("opt.torch"), nil)
	bitrate := widget.NewEntry()
	bitrate.SetText("8M")
	record := widget.NewEntry()
	record.SetPlaceHolder(tr.T("ph.record_camera"))

	var cams []scrcpy.Camera
	var camItems []string
	var sizes map[int]scrcpy.CameraSizes
	var currentSizes []scrcpy.CameraSize
	var cameraFPS []int
	state.resetCameras = func() {
		cams, camItems, sizes, currentSizes, cameraFPS = nil, nil, nil, nil, nil
		for _, sel := range []*widget.Select{camSelect, sizeSelect, fpsSelect} {
			sel.SetOptions(nil)
			sel.ClearSelected()
		}
		highSpeed.SetChecked(false)
		highSpeed.Disable()
	}
	highSpeed.Disable()

	populateFPS := func(sizeLabel string) {
		fpsSet := map[int]bool{}
		for _, s := range currentSizes {
			if s.Label() == sizeLabel {
				for _, f := range s.FPS {
					fpsSet[f] = true
				}
			}
		}
		if len(fpsSet) == 0 && !highSpeed.Checked {
			for _, f := range cameraFPS {
				fpsSet[f] = true
			}
		}
		fpsList := make([]int, 0, len(fpsSet))
		for f := range fpsSet {
			fpsList = append(fpsList, f)
		}
		slices.Sort(fpsList)
		slices.Reverse(fpsList)
		fpsItems := make([]string, 0, len(fpsList))
		for _, f := range fpsList {
			fpsItems = append(fpsItems, strconv.Itoa(f))
		}
		fpsSelect.SetOptions(fpsItems)
		fpsSelect.ClearSelected()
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
		currentSizes = append([]scrcpy.CameraSize(nil), list...)
		items := make([]string, 0, len(list))
		for _, s := range list {
			items = append(items, s.Label())
		}
		sizeSelect.SetOptions(items)
		if len(items) > 0 {
			sizeSelect.SetSelected(items[0])
		} else {
			sizeSelect.ClearSelected()
		}
	}

	camSelect.OnChanged = func(s string) {
		for i, item := range camItems {
			if item == s && i < len(cams) {
				cameraFPS = cams[i].FPS
				if len(sizes[cams[i].ID].HighSpeed) == 0 {
					highSpeed.SetChecked(false)
					highSpeed.Disable()
				} else {
					highSpeed.Enable()
				}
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
	detectBtn = widget.NewButtonWithIcon(tr.T("btn.detect"), theme.ViewRefreshIcon(), func() {
		target := state.target()
		if target.Path == "" {
			status.SetText(tr.T("status.scrcpy_not_found"))
			return
		}
		status.SetText(tr.T("status.detecting_cameras"))
		detectBtn.Disable()
		// Detection can take seconds (adb round-trips); keep it off the
		// UI thread and funnel results back with fyne.Do.
		go func() {
			found, foundSizes, err := target.DetectCameras()
			state.post(func() {
				detectBtn.Enable()
				if state.refreshStatus != nil {
					state.refreshStatus()
				}
				if target != state.target() {
					return
				}
				state.resetCameras()
				if err != nil {
					status.SetText(err.Error())
					logf("camera detect failed: %v", err)
					return
				}
				cams = found
				sizes = foundSizes
				camItems = camItems[:0]
				for _, c := range found {
					camItems = append(camItems, fmt.Sprintf("id=%d %s %dx%d", c.ID, c.Facing, c.Width, c.Height))
				}
				camSelect.SetOptions(camItems)
				logf("cameras: %v", found)
				if len(camItems) > 0 {
					camSelect.SetSelected(camItems[0])
				}
			})
		}()
	})

	var launchBtn, stopBtn *widget.Button
	launchBtn = widget.NewButtonWithIcon(tr.T("btn.start"), theme.MediaPlayIcon(), func() {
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
			status.SetText(err.Error())
			logf("invalid camera args: %v", err)
			return
		}
		startProcess(state, tr, args, "camera", setRunning, status, logf)
	})
	launchBtn.Importance = widget.HighImportance
	stopBtn = widget.NewButtonWithIcon(tr.T("btn.stop"), theme.MediaStopIcon(), func() { stopSession(state, logf) })
	stopBtn.Importance = widget.DangerImportance
	stopBtn.Disable()
	register(launchBtn, stopBtn)

	camSelect.PlaceHolder = tr.T("ph.camera_detect")
	sizeSelect.PlaceHolder = tr.T("ph.auto")
	fpsSelect.PlaceHolder = tr.T("ph.auto")

	camRow := container.NewBorder(nil, nil, nil, detectBtn, camSelect)
	paramsGrid := container.NewGridWithColumns(
		3,
		labeledField(tr.T("field.resolution"), sizeSelect),
		labeledField(tr.T("field.fps"), fpsSelect),
		labeledField(tr.T("field.bitrate"), bitrate),
	)
	sourceCard := widget.NewCard(
		tr.T("card.camera_source"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			labeledField(tr.T("field.camera"), camRow),
			paramsGrid,
			container.NewGridWithColumns(2, highSpeed, torch),
		),
	)

	recordCard := widget.NewCard(
		tr.T("card.recording"),
		"",
		labeledField(tr.T("field.record_optional"), record),
	)

	return paddedTab(sourceCard, recordCard, actionBar(launchBtn, stopBtn))
}

func buildSettingsTab(a fyne.App, state *appState, tr *i18n.Bundle, applyToolchain func(*bundle.Toolchain), logf func(string, ...any), refreshStatus func()) fyne.CanvasObject {
	cfg := config.Load()

	langs := i18n.Supported()
	langLabels := make([]string, len(langs))
	langByLabel := make(map[string]string, len(langs))
	currentLangLabel := langs[0].Name
	for i, l := range langs {
		langLabels[i] = l.Name
		langByLabel[l.Name] = l.Code
		if l.Code == config.NormalizeLanguage(cfg.Language) {
			currentLangLabel = l.Name
		}
	}
	langSelect := widget.NewSelect(langLabels, nil)
	langSelect.SetSelected(currentLangLabel)

	themeCodes := []string{"auto", "dark", "light"}
	themeLabels := []string{tr.T("theme.auto"), tr.T("theme.dark"), tr.T("theme.light")}
	themeByLabel := map[string]string{
		themeLabels[0]: "auto",
		themeLabels[1]: "dark",
		themeLabels[2]: "light",
	}
	currentThemeLabel := themeLabels[0]
	for i, code := range themeCodes {
		if code == config.NormalizeTheme(cfg.Theme) {
			currentThemeLabel = themeLabels[i]
		}
	}
	themeSelect := widget.NewSelect(themeLabels, func(selected string) {
		if code, ok := themeByLabel[selected]; ok {
			applyTheme(a, code)
		}
	})
	themeSelect.SetSelected(currentThemeLabel)

	langHint := widget.NewLabel(tr.T("settings.restart_lang_hint"))
	langHint.Wrapping = fyne.TextWrapWord

	appearanceCard := widget.NewCard(
		tr.T("card.appearance"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			container.NewGridWithColumns(
				2,
				labeledField(tr.T("field.language"), langSelect),
				labeledField(tr.T("field.theme"), themeSelect),
			),
			langHint,
		),
	)

	scrcpyEntry := widget.NewEntry()
	scrcpyEntry.SetText(cfg.ScrcpyPath)
	scrcpyEntry.SetPlaceHolder(tr.T("ph.scrcpy_path"))
	adbEntry := widget.NewEntry()
	adbEntry.SetText(cfg.ADBPath)
	adbEntry.SetPlaceHolder(tr.T("ph.adb_path"))

	hint := widget.NewLabel(tr.T("settings.hint"))
	hint.Wrapping = fyne.TextWrapWord
	saved := widget.NewLabel("")

	saveBtn := widget.NewButtonWithIcon(tr.T("btn.save"), theme.DocumentSaveIcon(), func() {
		selectedLang := langByLabel[langSelect.Selected]
		selectedTheme := themeByLabel[themeSelect.Selected]
		newCfg := config.Config{
			ScrcpyPath: strings.TrimSpace(scrcpyEntry.Text),
			ADBPath:    strings.TrimSpace(adbEntry.Text),
			Language:   config.NormalizeLanguage(selectedLang),
			Theme:      config.NormalizeTheme(selectedTheme),
		}
		for _, path := range []string{newCfg.ScrcpyPath, newCfg.ADBPath} {
			if path == "" {
				continue
			}
			if _, err := exec.LookPath(path); err != nil {
				logf("invalid path: %v", err)
				saved.SetText(tr.T("settings.save_failed") + ": " + err.Error())
				return
			}
		}
		if err := config.Save(newCfg); err != nil {
			saved.SetText(tr.T("settings.save_failed") + ": " + err.Error())
			logf("config save failed: %v", err)
			return
		}
		applyTheme(a, newCfg.Theme)
		applyToolchain(resolveTools(newCfg))
		refreshStatus()
		if state.refreshAbout != nil {
			state.refreshAbout()
		}
		saved.SetText(tr.T("settings.saved"))
	})
	saveBtn.Importance = widget.HighImportance

	pathsCard := widget.NewCard(
		tr.T("card.toolchain"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			labeledField(tr.T("field.scrcpy_path"), scrcpyEntry),
			labeledField(tr.T("field.adb_path"), adbEntry),
			hint,
		),
	)

	saved.Wrapping = fyne.TextWrapWord
	saveRow := container.NewBorder(nil, nil, saveBtn, nil, saved)
	return paddedTab(appearanceCard, pathsCard, saveRow)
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

func startProcess(state *appState, tr *i18n.Bundle, args []string, label string, setRunning func(bool), status *widget.Label, logf func(string, ...any)) {
	if state.scrcpyPath == "" {
		status.SetText(tr.T("status.scrcpy_not_found"))
		return
	}
	if state.session != nil {
		logf("%s", tr.T("status.session_active"))
		return
	}
	onOutput := func(line string) {
		state.post(func() { logf("%s", line) })
	}
	session, err := state.target().Start(args, onOutput)
	if err != nil {
		status.SetText(err.Error())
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
	if state.activeSerial != "" {
		args = append([]string{"-s", state.activeSerial}, args...)
	}
	logf("$ scrcpy %s", strings.Join(args, " "))
	go func() {
		err := session.Wait()
		state.post(func() {
			state.session = nil
			state.sessionLabel = ""
			setRunning(false)
			if state.stopping {
				logf("%s", tr.T("status.session_stopped"))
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
