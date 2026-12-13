# scrcpy-studio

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
