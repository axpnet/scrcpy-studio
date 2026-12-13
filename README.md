<p align="center">
  <img src="assets/logo.svg" alt="scrcpy-studio" width="112" height="112">
</p>

<h1 align="center">scrcpy-studio</h1>

<p align="center">
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg" alt="License: GPL-3.0-or-later"></a>
  <a href="#requirements"><img src="https://img.shields.io/badge/python-3.11%2B-3776AB.svg?logo=python&logoColor=white" alt="Python 3.11+"></a>
</p>

GUI launcher and preset manager for [scrcpy](https://github.com/Genymobile/scrcpy) on Linux and Windows.

> Status: early development. The app detects `scrcpy`/`adb`, lists cameras exposed by `scrcpy --video-source=camera`, builds command lines and launches scrcpy with sensible presets.

## Features

- Display mirroring presets: fullscreen, turn screen off, stay awake, read-only mode, bitrate/FPS/size, recording.
- Camera source presets: camera detection via `scrcpy --list-cameras`, size/fps selection, high-speed mode, torch, recording.
- Cross-platform paths and config storage.
- No scrcpy binaries bundled: the app uses the `scrcpy` executable already installed on the system.

## Requirements

- Python 3.11+
- `scrcpy` installed and on `PATH` (Linux: package/release; Windows: `winget install --exact Genymobile.scrcpy`, Chocolatey, Scoop or official zip)
- `adb` installed and a device authorized with USB debugging
- Android 12+ for camera mirroring (`--video-source=camera`)

## Install

```bash
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
python3 -m venv .venv
source .venv/bin/activate
pip install -e .
scrcpy-studio
```

On Windows:

```powershell
py -3 -m venv .venv
.\.venv\Scripts\Activate.ps1
pip install -e .
scrcpy-studio
```

## Development

```bash
pip install -e .[dev]
pytest
```

## License

GPL-3.0-or-later. See `LICENSE`.
