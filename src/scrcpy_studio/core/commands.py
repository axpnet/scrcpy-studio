from __future__ import annotations

import re

_SIZE_RE = re.compile(r"^\d+x\d+$")


def _flag_args(flag: str, value: object) -> list[str]:
    if value in (None, ""):
        return []
    return [f"{flag}={value}"]


def _switch_args(enabled: bool, flag: str) -> list[str]:
    return [flag] if enabled else []


def display_args(
    *,
    fullscreen: bool = False,
    turn_screen_off: bool = False,
    stay_awake: bool = False,
    no_control: bool = False,
    video_bit_rate: str | None = None,
    max_fps: int | None = None,
    max_size: str | int | None = None,
    record: str | None = None,
    record_format: str | None = None,
    extra: list[str] | tuple[str, ...] = (),
) -> list[str]:
    args: list[str] = []
    args += _switch_args(fullscreen, "--fullscreen")
    args += _switch_args(turn_screen_off, "--turn-screen-off")
    args += _switch_args(stay_awake, "--stay-awake")
    args += _switch_args(no_control, "--no-control")
    args += _flag_args("--video-bit-rate", video_bit_rate)
    args += _flag_args("--max-fps", max_fps)
    args += _flag_args("--max-size", max_size)
    args += _flag_args("--record", record)
    args += _flag_args("--record-format", record_format)
    args += list(extra)
    return args


def camera_args(
    *,
    camera_id: int | None = None,
    facing: str | None = None,
    size: str | None = None,
    fps: int | None = None,
    high_speed: bool = False,
    torch: bool = False,
    video_bit_rate: str | None = None,
    max_fps: int | None = None,
    record: str | None = None,
    record_format: str | None = None,
    extra: list[str] | tuple[str, ...] = (),
) -> list[str]:
    if size is not None and not _SIZE_RE.match(size):
        raise ValueError(f"invalid camera size: {size}")
    args: list[str] = ["--video-source=camera"]
    if camera_id is not None:
        args.append(f"--camera-id={camera_id}")
    if facing:
        args.append(f"--camera-facing={facing}")
    args += _flag_args("--camera-size", size)
    args += _flag_args("--camera-fps", fps)
    args += _switch_args(high_speed, "--camera-high-speed")
    args += _switch_args(torch, "--camera-torch")
    args += _flag_args("--video-bit-rate", video_bit_rate)
    args += _flag_args("--max-fps", max_fps)
    args += _flag_args("--record", record)
    args += _flag_args("--record-format", record_format)
    args += list(extra)
    return args
