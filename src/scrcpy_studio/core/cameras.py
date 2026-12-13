from __future__ import annotations

import re
from dataclasses import dataclass

from .process import run

_CAMERA_RE = re.compile(
    r"--camera-id=(?P<id>\d+)\s+\((?P<facing>[^,]+),\s*(?P<width>\d+)x(?P<height>\d+),\s*fps=\{(?P<fps>[^}]*)\}"
)
_SIZE_RE = re.compile(r"^\s*-\s*(?P<width>\d+)x(?P<height>\d+)(?:\s*\(fps=\{(?P<fps>[^}]*)\}\))?")
_SIZE_HEADER_RE = re.compile(r"--camera-id=(?P<id>\d+)")


@dataclass(frozen=True)
class Camera:
    id: int
    facing: str
    width: int
    height: int
    fps: tuple[int, ...]


@dataclass(frozen=True)
class CameraSize:
    width: int
    height: int
    fps: tuple[int, ...] = ()
    high_speed: bool = False

    @property
    def label(self) -> str:
        return f"{self.width}x{self.height}"


@dataclass(frozen=True)
class CameraSizes:
    normal: tuple[CameraSize, ...] = ()
    high_speed: tuple[CameraSize, ...] = ()


def _fps_values(raw: str | None) -> tuple[int, ...]:
    if not raw:
        return ()
    return tuple(sorted({int(x) for x in re.findall(r"\d+", raw)}, reverse=True))


def parse_cameras_output(text: str) -> list[Camera]:
    cameras: list[Camera] = []
    for line in text.splitlines():
        match = _CAMERA_RE.search(line)
        if not match:
            continue
        cameras.append(
            Camera(
                id=int(match.group("id")),
                facing=match.group("facing").strip(),
                width=int(match.group("width")),
                height=int(match.group("height")),
                fps=_fps_values(match.group("fps")),
            )
        )
    return sorted(cameras, key=lambda c: c.id)


def parse_camera_sizes_output(text: str) -> dict[int, CameraSizes]:
    sizes: dict[int, list[CameraSize]] = {}
    high_speed: dict[int, list[CameraSize]] = {}
    current_id: int | None = None
    in_high_speed = False
    for line in text.splitlines():
        header = _SIZE_HEADER_RE.search(line)
        if header:
            current_id = int(header.group("id"))
            sizes.setdefault(current_id, [])
            high_speed.setdefault(current_id, [])
            in_high_speed = False
            continue
        if current_id is None:
            continue
        if "high speed" in line.lower():
            in_high_speed = True
            continue
        size = _SIZE_RE.match(line)
        if not size:
            continue
        item = CameraSize(
            width=int(size.group("width")),
            height=int(size.group("height")),
            fps=_fps_values(size.group("fps")),
            high_speed=in_high_speed,
        )
        (high_speed if in_high_speed else sizes)[current_id].append(item)
    return {
        camera_id: CameraSizes(normal=tuple(items), high_speed=tuple(high_speed.get(camera_id, [])))
        for camera_id, items in sizes.items()
    }


def list_cameras(scrcpy: str, timeout: float = 20.0) -> list[Camera]:
    result = run([scrcpy, "--video-source=camera", "--list-cameras"], timeout=timeout)
    text = result.stdout + result.stderr
    return parse_cameras_output(text)


def list_camera_sizes(scrcpy: str, timeout: float = 20.0) -> dict[int, CameraSizes]:
    result = run([scrcpy, "--video-source=camera", "--list-camera-sizes"], timeout=timeout)
    text = result.stdout + result.stderr
    return parse_camera_sizes_output(text)
