package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/axpnet/scrcpy-studio/internal/bundle"
	"github.com/axpnet/scrcpy-studio/internal/config"
	"github.com/axpnet/scrcpy-studio/internal/scrcpy"
)

var version = "dev"

func main() {
	a := app.New()
	w := a.NewWindow("scrcpy-studio " + version)
	w.Resize(fyne.NewSize(980, 720))

	cfg := config.Load()
	scrcpyPath, adbPath, source := "", "", ""
	if tc, err := bundle.Resolve(cfg.ScrcpyPath, cfg.ADBPath); err == nil {
		scrcpyPath, adbPath = tc.ScrcpyPath, tc.ADBPath
		source = tc.Source
		if tc.Version != "" && tc.Version != "unknown" {
			source += " v" + tc.Version
		}
	}

	sourceLabel := dash(source)
	status := widget.NewLabel(fmt.Sprintf("scrcpy: %s [%s] | adb: %s", dash(scrcpyPath), sourceLabel, dash(adbPath)))
	log := widget.NewMultiLineEntry()
	log.Disable()

	var active *exec.Cmd
	setRunning := func(running bool) {}

	logf := func(format string, args ...any) {
		log.SetText(log.Text + "\n" + fmt.Sprintf(format, args...))
	}

	displayTab := buildDisplayTab(scrcpyPath, logf, func(args []string, label string) *exec.Cmd {
		return active
	}, &active, setRunning, status)

	cameraTab := buildCameraTab(scrcpyPath, logf, &active, setRunning, status)

	tabs := container.NewAppTabs(
		container.NewTabItem("Schermo", displayTab),
		container.NewTabItem("Fotocamera", cameraTab),
	)

	top := container.NewHBox(status)
	content := container.NewVBox(top, tabs, log)
	w.SetContent(content)
	w.SetOnClosed(func() { scrcpy.Stop(active) })
	w.ShowAndRun()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func recordFormat(path string) string {
	return strings.TrimPrefix(filepath.Ext(path), ".")
}

func intOrZero(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func buildDisplayTab(scrcpyPath string, logf func(string, ...any), getActive func([]string, string) *exec.Cmd, active **exec.Cmd, setRunning func(bool), status *widget.Label) fyne.CanvasObject {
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
		args := scrcpy.DisplayArgs(scrcpy.DisplayOptions{
			Fullscreen:    fullscreen.Checked,
			TurnScreenOff: turnOff.Checked,
			StayAwake:     awake.Checked,
			NoControl:     noControl.Checked,
			VideoBitRate:  strings.TrimSpace(bitrate.Text),
			MaxFPS:        intOrZero(maxFPS.Text),
			MaxSize:       strings.TrimSpace(maxSize.Text),
			Record:        strings.TrimSpace(record.Text),
			RecordFormat:  recordFormat(strings.TrimSpace(record.Text)),
		})
		startProcess(scrcpyPath, args, "display", active, setRunning, status, logf, &launchBtn, &stopBtn)
	})
	stopBtn = widget.NewButton("Ferma", func() {
		scrcpy.Stop(*active)
		*active = nil
		setRunning(false)
		if launchBtn != nil {
			launchBtn.Enable()
		}
		if stopBtn != nil {
			stopBtn.Disable()
		}
		logf("stop requested")
	})
	stopBtn.Disable()
	form.AppendItem(widget.NewFormItem("", container.NewHBox(launchBtn, stopBtn)))
	return container.NewVBox(form)
}

func buildCameraTab(scrcpyPath string, logf func(string, ...any), active **exec.Cmd, setRunning func(bool), status *widget.Label) fyne.CanvasObject {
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

	detect := widget.NewButton("Rileva fotocamere", func() {
		if scrcpyPath == "" {
			status.SetText("scrcpy non trovato")
			return
		}
		status.SetText("Rilevo fotocamere...")
		found, err := scrcpy.ListCameras(scrcpyPath)
		if err != nil {
			status.SetText("Rilevamento fallito")
			logf("camera detect failed: %v", err)
			return
		}
		cams = found
		sizes = map[int]scrcpy.CameraSizes{}
		if len(found) > 0 {
			if s, err := scrcpy.ListCameraSizes(scrcpyPath); err == nil {
				sizes = s
			}
		}
		camItems = camItems[:0]
		for _, c := range found {
			camItems = append(camItems, fmt.Sprintf("id=%d %s %dx%d", c.ID, c.Facing, c.Width, c.Height))
		}
		camSelect.Options = camItems
		status.SetText(fmt.Sprintf("Fotocamere: %d", len(found)))
		logf("cameras: %v", found)
		if len(camItems) > 0 {
			camSelect.SetSelected(camItems[0])
			populateSizes(found[0].ID)
		}
	})

	var launchBtn, stopBtn *widget.Button
	launchBtn = widget.NewButton("Avvia", func() {
		cameraID := -1
		for i, item := range camItems {
			if item == camSelect.Selected && i < len(cams) {
				cameraID = cams[i].ID
			}
		}
		args, err := scrcpy.CameraArgs(scrcpy.CameraOptions{
			CameraID:     cameraID,
			Size:         strings.TrimSpace(sizeSelect.Selected),
			FPS:          intOrZero(fpsSelect.Selected),
			HighSpeed:    highSpeed.Checked,
			Torch:        torch.Checked,
			VideoBitRate: strings.TrimSpace(bitrate.Text),
			Record:       strings.TrimSpace(record.Text),
			RecordFormat: recordFormat(strings.TrimSpace(record.Text)),
		})
		if err != nil {
			logf("invalid camera args: %v", err)
			return
		}
		startProcess(scrcpyPath, args, "camera", active, setRunning, status, logf, &launchBtn, &stopBtn)
	})
	stopBtn = widget.NewButton("Ferma", func() {
		scrcpy.Stop(*active)
		*active = nil
		setRunning(false)
		if launchBtn != nil {
			launchBtn.Enable()
		}
		if stopBtn != nil {
			stopBtn.Disable()
		}
		logf("stop requested")
	})
	stopBtn.Disable()

	form := widget.NewForm(
		widget.NewFormItem("Fotocamera", camSelect),
		widget.NewFormItem("Rilevamento", detect),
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

func startProcess(scrcpyPath string, args []string, label string, active **exec.Cmd, setRunning func(bool), status *widget.Label, logf func(string, ...any), launchBtn, stopBtn **widget.Button) {
	if scrcpyPath == "" {
		status.SetText("scrcpy non trovato")
		return
	}
	if *active != nil {
		logf("una sessione e' gia' attiva")
		return
	}
	cmd, err := scrcpy.Start(scrcpyPath, args)
	if err != nil {
		logf("start failed: %v", err)
		return
	}
	*active = cmd
	setRunning(true)
	status.SetText("Avviato: " + label)
	logf("$ scrcpy %s", strings.Join(args, " "))
	if launchBtn != nil && *launchBtn != nil {
		(*launchBtn).Disable()
	}
	if stopBtn != nil && *stopBtn != nil {
		(*stopBtn).Enable()
	}
}
