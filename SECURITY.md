# Security Policy

## Supported versions

| Version | Supported |
| ------- | --------- |
| 0.3.x   | Yes       |
| < 0.3   | No        |

## What the app does

scrcpy-studio is a local desktop GUI (Go/Fyne) that builds command lines for
`scrcpy`/`adb` and launches them as subprocesses. It contains no accounts,
no credentials, no telemetry and no update checker: the app itself never
contacts the network.

Release builds embed the official scrcpy release binaries (`scrcpy`, `adb`,
`scrcpy-server`, plus platform DLLs on Windows). They are downloaded at
build time by `scripts/fetch-scrcpy.sh` from the official Genymobile GitHub
releases and verified against the SHA-256 values pinned in that script
before embedding.
At first run the embedded binaries are extracted to the per-user cache
directory (`scrcpy-studio/<version>/<platform>` under the OS cache dir).
On later runs the extracted files are re-verified byte-for-byte against the
embedded copy, and any extra file planted in the cache directory is also
detected; either discrepancy triggers a fresh extraction. A system `scrcpy`
on `PATH`, or a path configured in the app settings, can override the
bundle.

## Security model

- Subprocesses are started with argument lists (`exec.Command`), never
  through a shell, so user input cannot inject shell syntax.
- User-controlled values are constrained before becoming command-line
  arguments: camera ids and sizes come from `scrcpy --list-cameras`
  output, camera sizes must match `WxH`, bitrates must be an integer with
  an optional `K`/`M` suffix, max-size must be within scrcpy's 0-65535
  range (0 is unlimited), and the
  recording format must be one of the formats scrcpy supports.
- The config file (`config.json` in the OS user-config dir) stores only
  local executable paths chosen by the user. Choosing a path means
  trusting that executable.
- Record paths are passed to scrcpy as values; the app does not read,
  upload or transmit recorded files.

Known limitations: the extracted bundle cache is per-user and is verified
against the embedded binaries, but two instances started at the exact same
moment during a first-run extraction can interfere with each other. Run a
single instance.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's private
vulnerability reporting on the Security tab of this repository (the
"Report a vulnerability" form is enabled by the owner after publication).
Do not report vulnerabilities in public issues or pull requests.

Please include: affected version/commit, OS, Go version (if built from
source), steps to reproduce, and the observed security impact. Do not
include real credentials, private keys or personal device data.
