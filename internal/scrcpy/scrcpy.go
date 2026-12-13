package scrcpy

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Camera struct {
	ID     int
	Facing string
	Width  int
	Height int
	FPS    []int
}

type CameraSize struct {
	Width     int
	Height    int
	FPS       []int
	HighSpeed bool
}

func (s CameraSize) Label() string {
	return fmt.Sprintf("%dx%d", s.Width, s.Height)
}

type CameraSizes struct {
	Normal    []CameraSize
	HighSpeed []CameraSize
}

type DisplayOptions struct {
	Fullscreen    bool
	TurnScreenOff bool
	StayAwake     bool
	NoControl     bool
	VideoBitRate  string
	MaxFPS        int
	MaxSize       string
	Record        string
	RecordFormat  string
	Extra         []string
}

type CameraOptions struct {
	CameraID     int
	Facing       string
	Size         string
	FPS          int
	HighSpeed    bool
	Torch        bool
	VideoBitRate string
	MaxFPS       int
	Record       string
	RecordFormat string
	Extra        []string
}

var (
	cameraRe     = regexp.MustCompile(`--camera-id=(\d+)\s+\(([^,]+),\s*(\d+)x(\d+),\s*fps=\{([^}]*)\}`)
	sizeHeaderRe = regexp.MustCompile(`--camera-id=(\d+)`)
	sizeRe       = regexp.MustCompile(`^\s*-\s*(\d+)x(\d+)(?:\s*\(fps=\{([^}]*)\}\))?`)
	cameraSizeRe = regexp.MustCompile(`^\d+x\d+$`)
)

func FindExecutable(name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return ""
}

func runCapture(name string, args ...string) (string, string, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func fpsValues(raw string) []int {
	seen := map[int]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' }) {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			seen[n] = true
		}
	}
	out := make([]int, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

func ParseCameras(text string) []Camera {
	var out []Camera
	for _, line := range strings.Split(text, "\n") {
		m := cameraRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		out = append(out, Camera{ID: id, Facing: strings.TrimSpace(m[2]), Width: w, Height: h, FPS: fpsValues(m[5])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func ParseCameraSizes(text string) map[int]CameraSizes {
	result := map[int]CameraSizes{}
	current := -1
	highSpeed := false
	for _, line := range strings.Split(text, "\n") {
		if m := sizeHeaderRe.FindStringSubmatch(line); m != nil {
			current, _ = strconv.Atoi(m[1])
			highSpeed = false
			continue
		}
		if current < 0 {
			continue
		}
		if strings.Contains(strings.ToLower(line), "high speed") {
			highSpeed = true
			continue
		}
		m := sizeRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		item := CameraSize{Width: w, Height: h, FPS: fpsValues(m[3]), HighSpeed: highSpeed}
		cs := result[current]
		if highSpeed {
			cs.HighSpeed = append(cs.HighSpeed, item)
		} else {
			cs.Normal = append(cs.Normal, item)
		}
		result[current] = cs
	}
	return result
}

func ListCameras(scrcpy string) ([]Camera, error) {
	stdout, stderr, err := runCapture(scrcpy, "--video-source=camera", "--list-cameras")
	found := ParseCameras(stdout + stderr)
	if err != nil && len(found) == 0 {
		return nil, fmt.Errorf("scrcpy --list-cameras failed: %w", err)
	}
	return found, nil
}

func ListCameraSizes(scrcpy string) (map[int]CameraSizes, error) {
	stdout, stderr, err := runCapture(scrcpy, "--video-source=camera", "--list-camera-sizes")
	found := ParseCameraSizes(stdout + stderr)
	if err != nil && len(found) == 0 {
		return nil, fmt.Errorf("scrcpy --list-camera-sizes failed: %w", err)
	}
	return found, nil
}

func flagArgs(flag string, value string) []string {
	if value == "" {
		return nil
	}
	return []string{flag + "=" + value}
}

func switchArgs(enabled bool, flag string) []string {
	if enabled {
		return []string{flag}
	}
	return nil
}

func intFlag(flag string, value int) []string {
	if value <= 0 {
		return nil
	}
	return []string{fmt.Sprintf("%s=%d", flag, value)}
}

func DisplayArgs(o DisplayOptions) []string {
	args := []string{}
	args = append(args, switchArgs(o.Fullscreen, "--fullscreen")...)
	args = append(args, switchArgs(o.TurnScreenOff, "--turn-screen-off")...)
	args = append(args, switchArgs(o.StayAwake, "--stay-awake")...)
	args = append(args, switchArgs(o.NoControl, "--no-control")...)
	args = append(args, flagArgs("--video-bit-rate", o.VideoBitRate)...)
	args = append(args, intFlag("--max-fps", o.MaxFPS)...)
	args = append(args, flagArgs("--max-size", o.MaxSize)...)
	args = append(args, flagArgs("--record", o.Record)...)
	args = append(args, flagArgs("--record-format", o.RecordFormat)...)
	args = append(args, o.Extra...)
	return args
}

func CameraArgs(o CameraOptions) ([]string, error) {
	if o.Size != "" && !cameraSizeRe.MatchString(o.Size) {
		return nil, fmt.Errorf("invalid camera size: %s", o.Size)
	}
	args := []string{"--video-source=camera"}
	if o.CameraID >= 0 {
		args = append(args, fmt.Sprintf("--camera-id=%d", o.CameraID))
	}
	if o.Facing != "" {
		args = append(args, "--camera-facing="+o.Facing)
	}
	args = append(args, flagArgs("--camera-size", o.Size)...)
	args = append(args, intFlag("--camera-fps", o.FPS)...)
	args = append(args, switchArgs(o.HighSpeed, "--camera-high-speed")...)
	args = append(args, switchArgs(o.Torch, "--camera-torch")...)
	args = append(args, flagArgs("--video-bit-rate", o.VideoBitRate)...)
	args = append(args, intFlag("--max-fps", o.MaxFPS)...)
	args = append(args, flagArgs("--record", o.Record)...)
	args = append(args, flagArgs("--record-format", o.RecordFormat)...)
	args = append(args, o.Extra...)
	return args, nil
}

func Start(scrcpy string, args []string) (*exec.Cmd, error) {
	cmd := exec.Command(scrcpy, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func Stop(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
