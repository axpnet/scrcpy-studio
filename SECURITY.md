# Security Policy

## Scope

scrcpy-studio is a local GUI launcher for the `scrcpy` and `adb` executables already installed on the user's system. It does not bundle scrcpy binaries, does not contact the network, does not collect telemetry and does not handle credentials.

Supported version: `0.1.x`.

## Security model

- The app resolves `scrcpy`/`adb` from `PATH` or from the local config file and executes them with argument lists, never through a shell.
- User-controlled values are constrained before becoming command-line arguments: camera ids come from `scrcpy --list-cameras`, sizes are validated as `WxH`, fps values come from detected lists.
- Record paths are passed to scrcpy as values; the app does not read, upload or transmit files.
- Config storage contains only local paths/preferences under the user config directory.

## Reporting a vulnerability

While the repository is private, report issues through a private GitHub issue or direct contact with the maintainer. When the project becomes public, use GitHub Security Advisories.

Please include: affected version/commit, OS, Python version, steps to reproduce, and the observed security impact. Do not include real credentials, private keys or personal device data.
