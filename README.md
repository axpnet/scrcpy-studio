<p align="center">
  <img src="assets/logo.svg" alt="scrcpy-studio" width="128" height="128">
</p>

<h1 align="center">scrcpy-studio</h1>

<p align="center">
  <strong>Desktop GUI launcher, preset manager, and headless MCP server for <a href="https://github.com/Genymobile/scrcpy">scrcpy</a> &amp; Android ADB.</strong><br>
  Written in Go with Fyne for Linux and Windows.
</p>

<p align="center">
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml"><img src="https://github.com/axpnet/scrcpy-studio/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="https://github.com/axpnet/scrcpy-studio/releases"><img src="https://img.shields.io/github/v/release/axpnet/scrcpy-studio" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg" alt="License: GPL-3.0-or-later"></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/go-1.26+-00ADD8.svg?logo=go&logoColor=white" alt="Go 1.26+"></a>
  <img src="https://img.shields.io/badge/MCP-stdio%20JSON--RPC%202.0-10B981.svg" alt="MCP Server">
</p>

> [!NOTE]
> **Status:** active early development. Release builds bundle official `scrcpy` and `adb` binaries out of the box, with a clean card-based desktop UI (localized in seven languages) and a zero-dependency headless MCP server for AI agents.

---

## Highlights

| Area | Capabilities |
| :--- | :--- |
| **Display Mirroring** | Fullscreen, turn screen off, stay awake, read-only mode, custom bitrate / max FPS / max size, MP4/MKV recording. |
| **Camera Source** | Live camera discovery (`scrcpy --list-camera-sizes`), resolution &amp; FPS picker, high-speed mode, torch toggle, recording (Android 12+). |
| **Bundled Runtime** | Official `scrcpy`, `adb`, `scrcpy-server` (and Windows DLLs) embedded at build time and extracted on first run; Settings override the bundle, with `PATH` as a fallback. |
| **Clean Desktop UI** | Native Go + Fyne layout with grouped cards, multi-column forms, status bar, and a collapsible monospace log drawer (closed by default). |
| **AI Agent Control (MCP)** | Built-in headless `scrcpy-studio mcp` server (JSON-RPC 2.0 over `stdio`) exposing 12 Android inspection and control tools with `--read-only` safety mode. |

---

## AI Agent Control (MCP Server)

`scrcpy-studio` includes a standalone headless **Model Context Protocol (MCP)** server that lets desktop AI agents (Antigravity, Claude Code, Cursor, Codex, and other MCP clients) inspect and operate a connected Android device over ADB while you watch live in `scrcpy`.

```bash
# Full interactive control
scrcpy-studio mcp

# Read-only inspection mode (blocks tap, tap_text, swipe, type_text, press_key, open_app, open_settings)
scrcpy-studio mcp --read-only

# Target a specific device serial or custom adb binary
scrcpy-studio mcp --serial <device-serial> --adb /path/to/adb
```

> [!TIP]
> Start the GUI and click **Avvia** to mirror your phone screen in real time while an MCP agent navigates apps, opens settings, or captures screenshots.

<details>
<summary><strong>MCP Client Configuration (JSON)</strong></summary>

Add `scrcpy-studio` to your MCP client configuration:

```json
{
  "mcpServers": {
    "scrcpy-studio": {
      "command": "/path/to/scrcpy-studio",
      "args": ["mcp"]
    }
  }
}
```

For read-only inspection only, change `"args"` to `["mcp", "--read-only"]`.

</details>

<details>
<summary><strong>Available MCP Tools (12 tools)</strong></summary>

| Tool | Mode | Parameters | Description |
| :--- | :--- | :--- | :--- |
| `list_devices` | Read-only | *(none)* | List connected Android devices with serial, state, and model. |
| `screenshot` | Read-only | *(none)* | Capture the current screen as a base64-encoded PNG image. |
| `ui_tree` | Read-only | *(none)* | Dump the Android `uiautomator` hierarchy with text, `resource_id`, `clickable`, and center `(x, y)`. |
| `current_app` | Read-only | *(none)* | Return the foreground application package name. |
| `list_apps` | Read-only | `third_party_only` *(bool, optional)* | List installed application packages. |
| `tap` | Interactive | `x`, `y` *(int)* | Tap at exact screen coordinates. |
| `tap_text` | Interactive | `query` *(string)*, `exact` *(bool, optional)* | Find a UI element by text or `content-desc` and tap its center. |
| `swipe` | Interactive | `x1`, `y1`, `x2`, `y2` *(int)*, `duration_ms` *(int, optional)* | Perform a swipe gesture (default 300 ms). |
| `type_text` | Interactive | `text` *(string)* | Type text into the focused input field (shell-escaped). |
| `press_key` | Interactive | `key` *(string)* | Send a key event (`HOME`, `BACK`, `ENTER`, `RECENTS`, `POWER`, `VOLUME_UP`, `KEYCODE_*`). |
| `open_app` | Interactive | `package` *(string)* | Launch an app by validated Android package name. |
| `open_settings` | Interactive | `section` *(string)* | Open an allowlisted Android Settings screen (`main`, `wifi`, `bluetooth`, `display`, `apps`, `battery`, `developer`, `location`, `sound`, `about`). |

</details>

---

## Install

Download a Linux AppImage or tarball, or a Windows MSI or ZIP, from the [Releases page](https://github.com/axpnet/scrcpy-studio/releases). Verify your download against `SHA256SUMS.txt` from the same release. You can also build from source as described below.

### Requirements

- An Android device authorized with **USB debugging**
- **Android 12+** for camera mirroring (`--video-source=camera`)
- **Go 1.26+** only when building from source

<details>
<summary><strong>Build from source (Linux &amp; Windows)</strong></summary>

#### Linux

Building the Fyne UI requires X11/GL or Wayland development headers (`libgl1-mesa-dev`, `xorg-dev`, `libgtk-3-dev`, `libxxf86vm-dev`, `pkg-config`).

```bash
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
./scripts/fetch-scrcpy.sh linux-amd64   # optional: embed scrcpy binaries
go build -o scrcpy-studio ./cmd/scrcpy-studio
./scrcpy-studio
```

On Wayland-only setups without `libxxf86vm-dev`:

```bash
go build -tags wayland -o scrcpy-studio ./cmd/scrcpy-studio
```

#### Windows

```powershell
git clone https://github.com/axpnet/scrcpy-studio.git
cd scrcpy-studio
bash scripts/fetch-scrcpy.sh windows-amd64   # optional: embed scrcpy binaries
go build -o scrcpy-studio.exe .\cmd\scrcpy-studio
.\scrcpy-studio.exe
```

</details>

<details>
<summary><strong>Development &amp; Quality Gates</strong></summary>

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./cmd/scrcpy-studio
```

Vulnerability check (also enforced in CI on every push):

```bash
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

</details>

---

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
