// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package scrcpy

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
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

// captureTimeout bounds --list-cameras / --list-camera-sizes invocations so
// a wedged scrcpy/adb cannot block the UI forever.
var captureTimeout = 30 * time.Second

var (
	cameraRe     = regexp.MustCompile(`--camera-id=(\d+)\s+\(([^,]+),\s*(\d+)x(\d+)(?:,\s*fps=\{([^}]*)\})?`)
	sizeHeaderRe = regexp.MustCompile(`--camera-id=(\d+)`)
	sizeRe       = regexp.MustCompile(`^\s*-\s*(\d+)x(\d+)(?:\s*\(fps=\{([^}]*)\}\))?`)
	cameraSizeRe = regexp.MustCompile(`^\d+x\d+$`)
	// scrcpy parses the bit rate as an integer with an optional K/M
	// suffix only: decimals ("8.5M") and G are rejected by scrcpy itself.
	bitRateRe = regexp.MustCompile(`^\d+[KMkm]?$`)
	maxSizeRe = regexp.MustCompile(`^\d+$`)
)

// recordFormats are the values scrcpy accepts for --record-format
// (see `scrcpy --help`). Formats outside this list (e.g. mov) are left to
// scrcpy to infer from the recording file extension.
var recordFormats = map[string]bool{
	"mp4": true, "mkv": true, "m4a": true, "mka": true,
	"opus": true, "aac": true, "flac": true, "wav": true,
}

var cameraFacings = map[string]bool{
	"back": true, "front": true, "external": true,
}

// RecordFormatForPath returns the --record-format value to pass for a
// recording path, or "" when scrcpy should infer the format itself.
func RecordFormatForPath(path string) string {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	if recordFormats[strings.ToLower(ext)] {
		return strings.ToLower(ext)
	}
	return ""
}

// Target snapshots the tools and device for a whole operation.
type Target struct {
	Path, ADBPath, Serial string
}

func (t Target) command(ctx context.Context, args ...string) *exec.Cmd {
	if t.Serial != "" {
		args = append([]string{"-s", t.Serial}, args...)
	}
	cmd := exec.CommandContext(ctx, t.Path, args...)
	if t.ADBPath != "" {
		cmd.Env = append(cmd.Environ(), "ADB="+t.ADBPath)
	}
	return cmd
}

func (t Target) runCapture(args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), captureTimeout)
	defer cancel()
	cmd := t.command(ctx, args...)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return stdout.String(), stderr.String(),
			fmt.Errorf("%s timed out after %s", t.Path, captureTimeout)
	}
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

// DetectCameras gets both lists from the same device snapshot. If the
// size listing omits camera details, query them separately.
func (t Target) DetectCameras() ([]Camera, map[int]CameraSizes, error) {
	stdout, stderr, err := t.runCapture("--video-source=camera", "--list-camera-sizes")
	output := stdout + "\n" + stderr
	sizes := ParseCameraSizes(output)
	if cams := ParseCameras(output); len(cams) > 0 {
		return cams, sizes, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("scrcpy --list-camera-sizes failed: %w: %s", err, strings.TrimSpace(stderr))
	}
	stdout, stderr, err = t.runCapture("--video-source=camera", "--list-cameras")
	cams := ParseCameras(stdout + "\n" + stderr)
	if err != nil && len(cams) == 0 {
		return nil, nil, fmt.Errorf("scrcpy --list-cameras failed: %w: %s", err, strings.TrimSpace(stderr))
	}
	return cams, sizes, nil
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

func validateBitRate(value string) error {
	if value != "" && !bitRateRe.MatchString(value) {
		return fmt.Errorf("invalid video bit rate %q (expected e.g. 8M)", value)
	}
	return nil
}

func validateRecord(recordPath, format string) error {
	if format != "" {
		if recordPath == "" {
			return fmt.Errorf("record format %q requires a record path", format)
		}
		if !recordFormats[strings.ToLower(format)] {
			return fmt.Errorf("invalid record format %q", format)
		}
	}
	return nil
}

func DisplayArgs(o DisplayOptions) ([]string, error) {
	if o.NoControl && (o.TurnScreenOff || o.StayAwake) {
		return nil, fmt.Errorf("--turn-screen-off and --stay-awake require device control")
	}
	if err := validateBitRate(o.VideoBitRate); err != nil {
		return nil, err
	}
	if o.MaxSize != "" {
		// scrcpy accepts 0 (unlimited) up to 65535.
		n, err := strconv.Atoi(o.MaxSize)
		if !maxSizeRe.MatchString(o.MaxSize) || err != nil || n < 0 || n > 65535 {
			return nil, fmt.Errorf("invalid max size %q (expected an integer between 0 and 65535)", o.MaxSize)
		}
	}
	if o.MaxFPS < 0 {
		return nil, fmt.Errorf("invalid max fps %d (expected a positive integer or 0)", o.MaxFPS)
	}
	if err := validateRecord(o.Record, o.RecordFormat); err != nil {
		return nil, err
	}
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
	return args, nil
}

func CameraArgs(o CameraOptions) ([]string, error) {
	if o.Size != "" && !cameraSizeRe.MatchString(o.Size) {
		return nil, fmt.Errorf("invalid camera size: %s", o.Size)
	}
	if o.Facing != "" && !cameraFacings[o.Facing] {
		return nil, fmt.Errorf("invalid camera facing %q (expected back, front or external)", o.Facing)
	}
	if err := validateBitRate(o.VideoBitRate); err != nil {
		return nil, err
	}
	if o.CameraID >= 0 && o.Facing != "" {
		return nil, fmt.Errorf("cannot specify both --camera-id and --camera-facing")
	}
	if o.HighSpeed && o.FPS == 0 {
		return nil, fmt.Errorf("--camera-high-speed requires --camera-fps")
	}
	if o.FPS < 0 || o.FPS > 65535 {
		return nil, fmt.Errorf("invalid camera fps %d (expected 0 to 65535)", o.FPS)
	}
	if err := validateRecord(o.Record, o.RecordFormat); err != nil {
		return nil, err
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

// outputDrainGrace bounds how long Wait() keeps collecting output after
// the process has exited. A grandchild (e.g. adb spawned by scrcpy) may
// inherit the pipes and hold them open; without a bound, Wait() could
// block forever on readers that never see EOF.
var outputDrainGrace = 2 * time.Second

// Session is a running scrcpy process with its stdout/stderr being
// forwarded line-by-line to onOutput.
type Session struct {
	cmd      *exec.Cmd
	readers  sync.WaitGroup
	pipes    []*os.File
	finished atomic.Bool
}

// Start launches scrcpy with args. If onOutput is non-nil, output lines
// from both stdout and stderr are delivered to it from background
// goroutines; callers must not assume any particular goroutine. If
// onOutput is nil the child output is discarded.
func (t Target) Start(args []string, onOutput func(line string)) (*Session, error) {
	cmd := t.command(context.Background(), args...)
	s := &Session{cmd: cmd}
	if onOutput == nil {
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return s, nil
	}
	// Use explicit os.Pipe pairs rather than StdoutPipe/StderrPipe:
	// cmd.Wait closes StdoutPipe/StderrPipe descriptors as soon as the
	// process exits, which can race with the reader goroutines and drop
	// output that was already written. With our own pipes cmd.Wait leaves
	// the read ends open until Wait has drained them (bounded by
	// outputDrainGrace).
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		return nil, err
	}
	cmd.Stdout = stdoutW
	cmd.Stderr = stderrW
	if err := cmd.Start(); err != nil {
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		_ = stderrR.Close()
		_ = stderrW.Close()
		return nil, err
	}
	// The child has its own copies of the write ends; close ours so the
	// readers see EOF when the child (and any descendants) exit.
	_ = stdoutW.Close()
	_ = stderrW.Close()
	s.pipes = []*os.File{stdoutR, stderrR}
	for _, r := range s.pipes {
		s.readers.Add(1)
		go func(r *os.File) {
			defer s.readers.Done()
			defer r.Close()
			sc := bufio.NewScanner(r)
			sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for sc.Scan() {
				if !s.finished.Load() {
					onOutput(sc.Text())
				}
			}
		}(r)
	}
	return s, nil
}

// Stop terminates the process. Wait returns afterwards.
func (s *Session) Stop() {
	if s != nil && s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// Wait blocks until the process exits and the forwarded output has been
// drained (bounded by outputDrainGrace, see its documentation), then
// returns the process exit error (nil for a clean exit). Output arriving
// after Wait returns is no longer forwarded.
func (s *Session) Wait() error {
	err := s.cmd.Wait()
	drained := make(chan struct{})
	go func() {
		s.readers.Wait()
		close(drained)
	}()
	select {
	case <-drained:
	case <-time.After(outputDrainGrace):
		// A descendant may still hold the write ends open. Stop forwarding
		// and close the read ends so the reader goroutines can exit. Close
		// asynchronously: on Windows a synchronous pipe close can block
		// until a pending ReadFile returns (until the descendant exits).
		s.finished.Store(true)
		for _, r := range s.pipes {
			go func(r *os.File) { _ = r.Close() }(r)
		}
	}
	s.finished.Store(true)
	return err
}
