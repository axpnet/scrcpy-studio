<p align="center">
  <img src="assets/logo.svg" alt="scrcpy-studio" width="112" height="112">
</p>

<h1 align="center">scrcpy-studio</h1>

<p align="center">
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg" alt="License: GPL-3.0-or-later"></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/go-1.24+-00ADD8.svg?logo=go&logoColor=white" alt="Go 1.24+"></a>
</p>

GUI launcher and preset manager for [scrcpy](https://github.com/Genymobile/scrcpy) on Linux and Windows, written in Go with Fyne.

> Status: early development. The app detects `scrcpy`/`adb`, lists cameras exposed by `scrcpy --video-source=camera`, builds command lines and launches scrcpy with sensible presets.

## Features

- Display mirroring presets: fullscreen, turn screen off, stay awake, read-only mode, bitrate/FPS/size, recording.
- Camera source presets: camera detection via `scrcpy --list-cameras`, size/fps selection, high-speed mode, torch, recording.
- Cross-platform paths and config storage.
- Native-ish desktop app with a small footprint compared to Python/Qt bundles.

## Requirements

- Go 1.24+ to build from source
- `scrcpy` installed and on `PATH` (Linux: package/release; Windows: `winget install --exact Genymobile.scrcpy`, Chocolatey, Scoop or official zip)
- `adb` installed and a device authorized with USB debugging
- Android 12+ for camera mirroring (`--video-source=camera`)

On Linux, building the Fyne UI needs X11/GL development headers (`libgl1-mesa-dev`, `xorg-dev`, `libgtk-3-dev`, `libxxf86vm-dev`, `pkg-config`). GitHub Actions installs them automatically.

## Install

Download the latest artifact from GitHub Actions, or build from source:

```bash
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
go build -o scrcpy-studio ./cmd/scrcpy-studio
./scrcpy-studio
```

On Windows:

```powershell
go build -o scrcpy-studio.exe .\cmd\scrcpy-studio
.\scrcpy-studio.exe
```

## Development

```bash
go test ./...
go build ./cmd/scrcpy-studio
```

## License

GPL-3.0-or-later. See `LICENSE`.
