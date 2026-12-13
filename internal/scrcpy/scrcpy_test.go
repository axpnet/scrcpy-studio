package scrcpy

import "testing"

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
	joined := ""
	for _, a := range args {
		joined += a + " "
	}
	for _, want := range []string{"--video-source=camera", "--camera-id=0", "--camera-size=1920x1080", "--camera-fps=30", "--camera-torch"} {
		if !contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
