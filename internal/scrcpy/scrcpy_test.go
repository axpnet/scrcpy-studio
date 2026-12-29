// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package scrcpy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const cameraOutput = `
    --camera-id=0    (back, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[0,68, 15,85])
    --camera-id=1    (front, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[1, 5])
`

const sizesOutput = `
    --camera-id=0    (back, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[0,68, 15,85])
        - 4000x3000
        - 3840x2160
        - 1920x1080
      High speed capture (--camera-high-speed):
        - 1280x720 (fps={120, 240})
        - 1920x1080 (fps={120})
    --camera-id=1    (front, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[1, 5])
        - 1920x1080
`

func TestParseCameras(t *testing.T) {
	cams := ParseCameras(cameraOutput)
	if len(cams) != 2 || cams[0].ID != 0 || cams[0].Facing != "back" || cams[0].Width != 4000 {
		t.Fatalf("unexpected cameras: %+v", cams)
	}
}

func TestParseCameraSizes(t *testing.T) {
	sizes := ParseCameraSizes(sizesOutput)
	if len(sizes[0].Normal) == 0 || len(sizes[0].HighSpeed) == 0 {
		t.Fatalf("unexpected sizes: %+v", sizes[0])
	}
	if sizes[0].HighSpeed[0].FPS[0] != 240 {
		t.Fatalf("unexpected fps order: %+v", sizes[0].HighSpeed[0].FPS)
	}
}

func TestCameraArgs(t *testing.T) {
	args, err := CameraArgs(CameraOptions{CameraID: 0, Size: "1920x1080", FPS: 30, Torch: true})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--video-source=camera", "--camera-id=0", "--camera-size=1920x1080", "--camera-fps=30", "--camera-torch"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
}

func TestDisplayArgs(t *testing.T) {
	args, err := DisplayArgs(DisplayOptions{
		Fullscreen:   true,
		VideoBitRate: "8M",
		MaxSize:      "1080",
		Record:       "/tmp/clip.mp4",
		RecordFormat: RecordFormatForPath("/tmp/clip.mp4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--fullscreen", "--video-bit-rate=8M", "--max-size=1080", "--record=/tmp/clip.mp4", "--record-format=mp4"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}

	// 0 is scrcpy's "unlimited" max-size and must be accepted.
	args, err = DisplayArgs(DisplayOptions{MaxSize: "0"})
	if err != nil {
		t.Fatalf("DisplayArgs(MaxSize 0): %v", err)
	}
	if !strings.Contains(strings.Join(args, " "), "--max-size=0") {
		t.Fatalf("missing --max-size=0 in %v", args)
	}
}

func TestDisplayArgsRejectsInvalid(t *testing.T) {
	cases := []DisplayOptions{
		{VideoBitRate: "8X"},
		{VideoBitRate: "8.5M"}, // scrcpy parses an integer bit rate only
		{VideoBitRate: "8G"},   // only K/M suffixes are supported
		{VideoBitRate: "-1"},
		{VideoBitRate: "fast"},
		{MaxSize: "-5"},
		{MaxSize: "65536"}, // scrcpy range is 0..65535
		{MaxSize: "1080x720"},
		{MaxFPS: -1},
		{Record: "/tmp/clip.mp4", RecordFormat: "avi"},
		{RecordFormat: "mp4"}, // format without a record path
	}
	for _, o := range cases {
		if args, err := DisplayArgs(o); err == nil {
			t.Fatalf("DisplayArgs(%+v) = %v, want error", o, args)
		}
	}
}

func TestCameraArgsRejectsInvalid(t *testing.T) {
	cases := []CameraOptions{
		{CameraID: 0, Size: "big"},
		{CameraID: 0, Facing: "sideways"},
		{CameraID: 0, VideoBitRate: "8Q"},
		{CameraID: 0, FPS: -30},
		{CameraID: 0, Record: "/tmp/clip.mkv", RecordFormat: "webm"},
	}
	for _, o := range cases {
		if args, err := CameraArgs(o); err == nil {
			t.Fatalf("CameraArgs(%+v) = %v, want error", o, args)
		}
	}
}

func TestRecordFormatForPath(t *testing.T) {
	cases := map[string]string{
		"/tmp/clip.mp4":    "mp4",
		"/tmp/clip.MKV":    "mkv",
		"/tmp/clip.mov":    "", // inferred by scrcpy from the extension
		"/tmp/clip":        "",
		"/tmp/clip.tar.gz": "",
		"":                 "",
	}
	for path, want := range cases {
		if got := RecordFormatForPath(path); got != want {
			t.Fatalf("RecordFormatForPath(%q) = %q, want %q", path, got, want)
		}
	}
}

// TestHelperProcess is the fake scrcpy used by TestSessionForwardsOutput.
// It only acts when re-executed as a child process (GO_WANT_HELPER_WORKER).
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_DESCENDANT_LEAF") == "1" {
		if pidfile := os.Getenv("GO_WANT_DESCENDANT_PIDFILE"); pidfile != "" {
			_ = os.WriteFile(pidfile, []byte(strconv.Itoa(os.Getpid())), 0o600)
		}
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if os.Getenv("GO_WANT_DESCENDANT_WORKER") == "1" {
		// Start a descendant that inherits our stdout/stderr write ends and
		// keeps them open after this process exits.
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess", "--")
		cmd.Env = append(os.Environ(), "GO_WANT_DESCENDANT_LEAF=1")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		pidfile := os.Getenv("GO_WANT_DESCENDANT_PIDFILE")
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := os.Stat(pidfile); err == nil {
				break
			}
			if time.Now().After(deadline) {
				os.Exit(4)
			}
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Println("parent-line")
		os.Exit(0)
	}
	if os.Getenv("GO_WANT_HELPER_WORKER") != "1" {
		return
	}
	if os.Getenv("GO_WANT_BULK_WORKER") == "1" {
		for i := 0; i < 70; i++ {
			fmt.Printf("line-%03d %s\n", i, strings.Repeat("x", 1000))
		}
		os.Stderr.WriteString("helper-err\n")
		os.Exit(3)
	}
	fmt.Println("helper-out") // stdout (println would go to stderr)
	os.Stderr.WriteString("helper-err\n")
	os.Exit(3)
}

func TestSessionForwardsOutputAndWait(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_WORKER", "1")
	var mu sync.Mutex
	var lines []string
	s, err := Target{Path: os.Args[0]}.Start([]string{"-test.run=TestHelperProcess", "--"}, func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(); err == nil {
		t.Fatal("Wait() = nil, want exit error from helper (exit 3)")
	}
	mu.Lock()
	joined := strings.Join(lines, "\n")
	mu.Unlock()
	if !strings.Contains(joined, "helper-out") || !strings.Contains(joined, "helper-err") {
		t.Fatalf("forwarded output = %q, want helper-out and helper-err lines", joined)
	}
}

// TestSessionForwardsOutputRepeatedly guards against a race where Wait
// closed the stdout/stderr pipes before the reader goroutines had drained
// output written just before the child exited.
func TestSessionForwardsOutputRepeatedly(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_WORKER", "1")
	for i := 0; i < 100; i++ {
		var mu sync.Mutex
		var lines []string
		s, err := Target{Path: os.Args[0]}.Start([]string{"-test.run=TestHelperProcess", "--"}, func(line string) {
			mu.Lock()
			lines = append(lines, line)
			mu.Unlock()
		})
		if err != nil {
			t.Fatalf("iteration %d: Start: %v", i, err)
		}
		if err := s.Wait(); err == nil {
			t.Fatalf("iteration %d: Wait() = nil, want exit error from helper", i)
		}
		mu.Lock()
		joined := strings.Join(lines, "\n")
		mu.Unlock()
		if !strings.Contains(joined, "helper-out") || !strings.Contains(joined, "helper-err") {
			t.Fatalf("iteration %d: forwarded output = %q, want helper-out and helper-err lines", i, joined)
		}
	}
}

// TestSessionDrainsLargeOutputWhileConsumerIsBusy makes the old race
// deterministic: the child writes more than one 64 KiB scanner read and
// exits while the consumer callback for the first line is still running.
// Closing the pipes in Wait as soon as the child exits discards the tail
// still sitting in the pipe.
func TestSessionDrainsLargeOutputWhileConsumerIsBusy(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_WORKER", "1")
	t.Setenv("GO_WANT_BULK_WORKER", "1")
	const wantLines = 70
	firstSeen := make(chan struct{})
	release := make(chan struct{})
	var firstOnce sync.Once
	var mu sync.Mutex
	var lines []string
	s, err := Target{Path: os.Args[0]}.Start([]string{"-test.run=TestHelperProcess", "--"}, func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
		if strings.HasPrefix(line, "line-000 ") {
			firstOnce.Do(func() { close(firstSeen) })
			<-release
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstSeen:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first output line was not delivered")
	}
	waitDone := make(chan error, 1)
	go func() { waitDone <- s.Wait() }()
	time.Sleep(200 * time.Millisecond)
	close(release)
	select {
	case err := <-waitDone:
		if err == nil {
			t.Fatal("Wait() = nil, want exit error from helper (exit 3)")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return")
	}
	mu.Lock()
	got := append([]string(nil), lines...)
	mu.Unlock()
	stdoutLines := 0
	gotErr := false
	for _, line := range got {
		if strings.HasPrefix(line, "line-") {
			stdoutLines++
		}
		if line == "helper-err" {
			gotErr = true
		}
	}
	if stdoutLines != wantLines || !gotErr {
		t.Fatalf("forwarded %d/%d stdout lines and stderr=%v; tail data was lost", stdoutLines, wantLines, gotErr)
	}
	for i := 0; i < wantLines; i++ {
		wantPrefix := fmt.Sprintf("line-%03d ", i)
		found := false
		for _, line := range got {
			if strings.HasPrefix(line, wantPrefix) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing forwarded line %d (got %d lines total)", i, len(got))
		}
	}
}

// TestSessionWaitBoundedWhenDescendantHoldsPipes checks that Wait returns
// after outputDrainGrace even when a descendant of scrcpy keeps the pipe
// write ends open. It runs on Windows too, where closing a synchronous pipe
// with a pending ReadFile can block until the descendant exits.
func TestSessionWaitBoundedWhenDescendantHoldsPipes(t *testing.T) {
	oldGrace := outputDrainGrace
	outputDrainGrace = 300 * time.Millisecond
	t.Cleanup(func() { outputDrainGrace = oldGrace })

	pidfile := filepath.Join(t.TempDir(), "leaf.pid")
	t.Setenv("GO_WANT_DESCENDANT_WORKER", "1")
	t.Setenv("GO_WANT_DESCENDANT_PIDFILE", pidfile)
	lineSeen := make(chan struct{})
	var once sync.Once
	s, err := Target{Path: os.Args[0]}.Start([]string{"-test.run=TestHelperProcess", "--"}, func(line string) {
		if line == "parent-line" {
			once.Do(func() { close(lineSeen) })
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-lineSeen:
	case <-time.After(10 * time.Second):
		t.Fatal("parent output was not forwarded")
	}
	pidData, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatalf("reading descendant pid file: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid descendant pid %q", string(pidData))
	}
	t.Cleanup(func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	})
	waitDone := make(chan error, 1)
	started := time.Now()
	go func() { waitDone <- s.Wait() }()
	select {
	case err := <-waitDone:
		if err != nil {
			t.Fatalf("Wait() = %v, want nil", err)
		}
		elapsed := time.Since(started)
		if elapsed < outputDrainGrace/2 {
			t.Fatalf("Wait returned after %s, before the drain grace: descendant did not hold the pipes open", elapsed)
		}
		if elapsed > 3*time.Second {
			t.Fatalf("Wait took %s, want bounded by outputDrainGrace (%s)", elapsed, outputDrainGrace)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait blocked while a descendant held the pipes open")
	}
}

func TestTargetCommand(t *testing.T) {
	t.Setenv("ADB", "old-adb")
	target := Target{Path: os.Args[0], Serial: "phone:5555", ADBPath: "custom adb"}
	cmd := target.command(t.Context(), "--list-camera-sizes")
	if got := strings.Join(cmd.Args[1:], " "); got != "-s phone:5555 --list-camera-sizes" {
		t.Fatalf("wrong arguments %q", got)
	}
	var adb []string
	for _, env := range cmd.Environ() {
		if strings.HasPrefix(env, "ADB=") {
			adb = append(adb, env)
		}
	}
	if len(adb) != 1 || adb[0] != "ADB=custom adb" || os.Getenv("ADB") != "old-adb" {
		t.Fatalf("unexpected adb environment %v", adb)
	}
}

func TestCameraWithoutReportedRates(t *testing.T) {
	cams := ParseCameras("--camera-id=2 (front, 1280x720, zoom-range=[1, 4])")
	if len(cams) != 1 || cams[0].ID != 2 || len(cams[0].FPS) != 0 {
		t.Fatalf("got %+v", cams)
	}
}

func TestIncompatibleOptions(t *testing.T) {
	for _, o := range []DisplayOptions{{NoControl: true, StayAwake: true}, {NoControl: true, TurnScreenOff: true}} {
		if _, err := DisplayArgs(o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
	for _, o := range []CameraOptions{{HighSpeed: true}, {Facing: "front", CameraID: 1}, {FPS: 65536}} {
		if _, err := CameraArgs(o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}
