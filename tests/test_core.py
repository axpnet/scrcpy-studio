import unittest

from scrcpy_studio.core import cameras, commands


CAMERA_OUTPUT = """
[server] List of cameras:
    --camera-id=0    (back, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[0,68, 15,85])
    --camera-id=1    (front, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[1, 5])
"""

SIZES_OUTPUT = """
    --camera-id=0    (back, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[0,68, 15,85])
        - 4000x3000
        - 3840x2160
        - 1920x1080
      High speed capture (--camera-high-speed):
        - 1280x720 (fps={120, 240})
        - 1920x1080 (fps={120})
    --camera-id=1    (front, 4000x3000, fps={10, 15, 24, 25, 30, 60}, zoom-range=[1, 5])
        - 1920x1080
"""


class CamerasTest(unittest.TestCase):
    def test_parse_cameras_output(self) -> None:
        found = cameras.parse_cameras_output(CAMERA_OUTPUT)
        self.assertEqual([c.id for c in found], [0, 1])
        self.assertEqual(found[0].facing, "back")
        self.assertEqual(found[0].width, 4000)
        self.assertIn(60, found[0].fps)

    def test_parse_camera_sizes_output(self) -> None:
        sizes = cameras.parse_camera_sizes_output(SIZES_OUTPUT)
        self.assertIn(0, sizes)
        self.assertIn(1, sizes)
        labels = [s.label for s in sizes[0].normal]
        self.assertIn("1920x1080", labels)
        self.assertEqual(sizes[0].high_speed[0].fps, (240, 120))
        self.assertTrue(sizes[0].high_speed[0].high_speed)


class CommandsTest(unittest.TestCase):
    def test_display_args(self) -> None:
        args = commands.display_args(
            fullscreen=True,
            turn_screen_off=True,
            stay_awake=True,
            video_bit_rate="8M",
            max_fps=60,
            max_size="1080",
            record="/tmp/a.mp4",
            record_format="mp4",
        )
        self.assertIn("--fullscreen", args)
        self.assertIn("--turn-screen-off", args)
        self.assertIn("--stay-awake", args)
        self.assertIn("--video-bit-rate=8M", args)
        self.assertIn("--max-fps=60", args)
        self.assertIn("--max-size=1080", args)
        self.assertIn("--record=/tmp/a.mp4", args)
        self.assertIn("--record-format=mp4", args)

    def test_camera_args(self) -> None:
        args = commands.camera_args(
            camera_id=0,
            size="1920x1080",
            fps=30,
            high_speed=False,
            torch=True,
        )
        self.assertEqual(args[0], "--video-source=camera")
        self.assertIn("--camera-id=0", args)
        self.assertIn("--camera-size=1920x1080", args)
        self.assertIn("--camera-fps=30", args)
        self.assertIn("--camera-torch", args)
        self.assertNotIn("--camera-high-speed", args)

    def test_camera_args_rejects_bad_size(self) -> None:
        with self.assertRaises(ValueError):
            commands.camera_args(camera_id=0, size="bad")


if __name__ == "__main__":
    unittest.main()
