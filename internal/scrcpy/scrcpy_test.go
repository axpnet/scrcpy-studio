// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package scrcpy

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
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
	if os.Getenv("GO_WANT_HELPER_WORKER") != "1" {
		return
	}
	fmt.Println("helper-out") // stdout (println would go to stderr)
	os.Stderr.WriteString("helper-err\n")
	os.Exit(3)
}

func TestSessionForwardsOutputAndWait(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_WORKER", "1")
	var mu sync.Mutex
	var lines []string
	s, err := Start(os.Args[0], []string{"-test.run=TestHelperProcess", "--"}, func(line string) {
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
		s, err := Start(os.Args[0], []string{"-test.run=TestHelperProcess", "--"}, func(line string) {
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
