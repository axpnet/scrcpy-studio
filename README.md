<p align="center">
  <img src="assets/logo.svg" alt="scrcpy-studio" width="112" height="112">
</p>

<h1 align="center">scrcpy-studio</h1>

<p align="center">
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/releases"><img src="https://img.shields.io/github/v/release/axpnet/scrcpy-studio" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg" alt="License: GPL-3.0-or-later"></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/go-1.24+-00ADD8.svg?logo=go&logoColor=white" alt="Go 1.24+"></a>
</p>

GUI launcher and preset manager for [scrcpy](https://github.com/Genymobile/scrcpy) on Linux and Windows, written in Go with Fyne.

> Status: early development. The app detects `scrcpy`/`adb`, lists cameras exposed by `scrcpy --video-source=camera`, builds command lines and launches scrcpy with sensible presets.

## Features

- Bundled scrcpy runtime: official release binaries (`scrcpy`, `adb`, `scrcpy-server`, platform DLLs on Windows) are embedded at build time and extracted to the user cache on first run, so end users do not need to install scrcpy separately. A system `scrcpy` on `PATH` or a configured path can still override the bundle.
- Display mirroring presets: fullscreen, turn screen off, stay awake, read-only mode, bitrate/FPS/size, recording.
- Camera source presets: camera detection via `scrcpy --list-cameras`, size/fps selection, high-speed mode, torch, recording.
- Cross-platform paths and config storage.
- Native-ish desktop app with a small footprint compared to Python/Qt bundles.

## Requirements

- Go 1.24+ to build from source
- `adb` installed and a device authorized with USB debugging
- Android 12+ for camera mirroring (`--video-source=camera`)

Release artifacts bundle scrcpy, so no separate scrcpy install is needed. When building from source, either run `scripts/fetch-scrcpy.sh` before `go build` to embed the binaries, or have `scrcpy` on `PATH` as a fallback.

On Linux, building the Fyne UI needs X11/GL development headers (`libgl1-mesa-dev`, `xorg-dev`, `libgtk-3-dev`, `libxxf86vm-dev`, `pkg-config`). GitHub Actions installs them automatically.

## Install

Download the latest artifact from GitHub Actions, or build from source:

```bash
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
./scripts/fetch-scrcpy.sh linux-amd64   # optional: embed scrcpy binaries
go build -o scrcpy-studio ./cmd/scrcpy-studio
./scrcpy-studio
```

On Windows:

```powershell
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
bash scripts/fetch-scrcpy.sh windows-amd64   # optional: embed scrcpy binaries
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
