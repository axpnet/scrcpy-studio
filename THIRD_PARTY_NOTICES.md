# Third-Party Notices

scrcpy-studio bundles or interfaces with third-party software. This file
summarizes the licenses that apply.

## scrcpy (bundled at build time)

Release builds embed the official
[scrcpy](https://github.com/Genymobile/scrcpy) binaries for the target
platform (`scrcpy`, `adb`, `scrcpy-server`, and on Windows the SDL/ffmpeg/ADB
dynamic libraries), fetched by `scripts/fetch-scrcpy.sh` from the official
Genymobile GitHub releases and verified against `SHA256SUMS.txt`.

- License: Apache License 2.0
- Copyright: Romain Vimont and contributors
- The full license text ships inside the bundle as `LICENSE` (Linux/macOS) or
  `LICENSE.txt` (Windows) and is extracted next to the binaries at runtime.

scrcpy-studio is an independent project and is not affiliated with or endorsed
by Genymobile.

## Fyne (GUI toolkit)

- License: BSD 3-Clause
- Copyright: Fyne contributors
- https://fyne.io

## Go standard library and modules

The application is written in Go. The Go toolchain and standard library are
distributed under the BSD-style license. Go module dependencies keep their own
licenses; the main ones include:

- `fyne.io/fyne/v2` and related Fyne packages: BSD 3-Clause
- `golang.org/x/*` packages: BSD 3-Clause
- `github.com/nicksnyder/go-i18n/v2`: MIT
- `github.com/BurntSushi/toml`, `github.com/stretchr/testify` and other
  indirect dependencies: MIT / BSD-style licenses

For a complete list, run `go list -m all` in the repository.
