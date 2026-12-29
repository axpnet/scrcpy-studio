// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

// Package adb provides a small, safe engine to control an Android device
// through the adb command line tool. It is designed to be driven by an AI
// agent over MCP or CLI, so every user supplied value is validated or
// escaped before it reaches a shell.
package adb

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Client wraps an adb executable and, optionally, a single device serial.
type Client struct {
	ADBPath string
	Serial  string
}

// Device describes one entry of the `adb devices -l` output.
type Device struct {
	Serial      string `json:"serial"`
	State       string `json:"state"`
	Model       string `json:"model,omitempty"`
	Product     string `json:"product,omitempty"`
	TransportID string `json:"transport_id,omitempty"`
}

// Bounds is a rectangle in screen coordinates, as reported by uiautomator.
type Bounds struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

// Center returns the integer coordinates of the rectangle center.
func (b Bounds) Center() (int, int) {
	return (b.Left + b.Right) / 2, (b.Top + b.Bottom) / 2
}

// UIElement is a single node of the uiautomator hierarchy.
type UIElement struct {
	Text        string `json:"text,omitempty"`
	ResourceID  string `json:"resource_id,omitempty"`
	ContentDesc string `json:"content_desc,omitempty"`
	Class       string `json:"class,omitempty"`
	Package     string `json:"package,omitempty"`
	Clickable   bool   `json:"clickable"`
	Enabled     bool   `json:"enabled"`
	Bounds      Bounds `json:"bounds"`
	CenterX     int    `json:"center_x"`
	CenterY     int    `json:"center_y"`
}

// pngMagic is the 8 byte signature every PNG file starts with.
var pngMagic = []byte("\x89PNG\r\n\x1a\n")

const (
	defaultSwipeDurationMs = 300
	maxSwipeDurationMs     = 10000
	defaultWirelessPort    = 5555
)

// command builds the adb command line, inserting `-s <serial>` before the
// subcommand when a serial is configured.
func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	full := make([]string, 0, len(args)+2)
	if c.Serial != "" {
		full = append(full, "-s", c.Serial)
	}
	full = append(full, args...)
	return exec.CommandContext(ctx, c.ADBPath, full...)
}

// commandGlobal builds the adb command line without `-s <serial>`. It is
// used for server-global subcommands such as connect and disconnect, which
// do not accept a device serial.
func (c *Client) commandGlobal(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, c.ADBPath, args...)
}

// run executes adb with the given subcommand arguments and returns stdout.
func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	return c.runCmd(c.command(ctx, args...), args)
}

// runGlobal is like run but never prepends `-s <serial>`; it is meant for
// server-global subcommands such as connect and disconnect.
func (c *Client) runGlobal(ctx context.Context, args ...string) ([]byte, error) {
	return c.runCmd(c.commandGlobal(ctx, args...), args)
}

// runCmd executes cmd and returns stdout, wrapping failures with stderr.
func (c *Client) runCmd(cmd *exec.Cmd, args []string) ([]byte, error) {
	if c.ADBPath == "" {
		return nil, errors.New("adb: ADBPath is empty")
	}
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, detail)
		}
		return nil, fmt.Errorf("adb %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// Devices returns the list of devices known to the adb server.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	out, err := c.run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(string(out)), nil
}

// Screenshot captures the device screen and returns the raw PNG bytes.
func (c *Client) Screenshot(ctx context.Context) ([]byte, error) {
	out, err := c.run(ctx, "exec-out", "screencap", "-p")
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(out, pngMagic) {
		return nil, errors.New("adb: screenshot output does not start with the PNG magic signature")
	}
	return out, nil
}

// UITree dumps the current uiautomator hierarchy and parses it into elements.
// Some Android devices do not emit XML to /dev/tty; when that happens, UITree
// falls back to dumping to a temporary file under /data/local/tmp and reading it.
func (c *Client) UITree(ctx context.Context) ([]UIElement, error) {
	out, err := c.run(ctx, "shell", "uiautomator", "dump", "/dev/tty")
	if err == nil {
		if elems, perr := ParseUITree(out); perr == nil {
			return elems, nil
		}
	}
	tmpPath := "/data/local/tmp/scrcpy-studio-ui-" + rand.Text() + ".xml"
	if _, derr := c.run(ctx, "shell", "uiautomator", "dump", tmpPath); derr != nil {
		if err != nil {
			return nil, err
		}
		return nil, derr
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = c.run(cleanup, "shell", "rm", "-f", tmpPath)
	}()
	xmlData, rerr := c.run(ctx, "exec-out", "cat", tmpPath)
	if rerr != nil {
		return nil, rerr
	}
	return ParseUITree(xmlData)
}

// Tap sends a tap at the given screen coordinates.
func (c *Client) Tap(ctx context.Context, x, y int) error {
	if x < 0 || y < 0 {
		return fmt.Errorf("adb: tap coordinates must be >= 0, got (%d, %d)", x, y)
	}
	_, err := c.run(ctx, "shell", "input", "tap", strconv.Itoa(x), strconv.Itoa(y))
	return err
}

// Swipe sends a swipe gesture. A durationMs <= 0 defaults to 300 ms and any
// value above 10000 ms is capped to 10000 ms.
func (c *Client) Swipe(ctx context.Context, x1, y1, x2, y2, durationMs int) error {
	if x1 < 0 || y1 < 0 || x2 < 0 || y2 < 0 {
		return fmt.Errorf("adb: swipe coordinates must be >= 0, got (%d, %d, %d, %d)", x1, y1, x2, y2)
	}
	if durationMs <= 0 {
		durationMs = defaultSwipeDurationMs
	}
	if durationMs > maxSwipeDurationMs {
		durationMs = maxSwipeDurationMs
	}
	_, err := c.run(ctx, "shell", "input", "swipe",
		strconv.Itoa(x1), strconv.Itoa(y1), strconv.Itoa(x2), strconv.Itoa(y2), strconv.Itoa(durationMs))
	return err
}

// TypeText types text with `input text`. Empty text and control characters
// (including newlines) are rejected; everything else is shell-escaped.
func (c *Client) TypeText(ctx context.Context, text string) error {
	if text == "" {
		return errors.New("adb: text is empty")
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("adb: text contains control character U+%04X", r)
		}
	}
	_, err := c.run(ctx, "shell", "input", "text", EscapeInputText(text))
	return err
}

// KeyEvent sends a key event. The key may be a friendly name (for example
// "HOME" or "back") or a raw KEYCODE_* constant.
func (c *Client) KeyEvent(ctx context.Context, key string) error {
	code, err := ResolveKeyCode(key)
	if err != nil {
		return err
	}
	_, err = c.run(ctx, "shell", "input", "keyevent", code)
	return err
}

// ListApps returns the installed package names, sorted alphabetically. When
// thirdPartyOnly is true only third party packages are listed.
func (c *Client) ListApps(ctx context.Context, thirdPartyOnly bool) ([]string, error) {
	args := []string{"shell", "pm", "list", "packages"}
	if thirdPartyOnly {
		args = append(args, "-3")
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "package:")
		if line != "" {
			pkgs = append(pkgs, line)
		}
	}
	sort.Strings(pkgs)
	return pkgs, nil
}

// OpenApp launches the launcher activity of the given package.
func (c *Client) OpenApp(ctx context.Context, pkg string) error {
	if err := ValidatePackageName(pkg); err != nil {
		return err
	}
	_, err := c.run(ctx, "shell", "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1")
	return err
}

// OpenSettings opens a system settings section by friendly name.
func (c *Client) OpenSettings(ctx context.Context, section string) error {
	action, err := SettingsAction(section)
	if err != nil {
		return err
	}
	_, err = c.run(ctx, "shell", "am", "start", "-a", action)
	return err
}

// CurrentApp returns the package name of the app currently in the foreground.
func (c *Client) CurrentApp(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "shell", "dumpsys", "window")
	if err != nil {
		return "", err
	}
	if pkg := ParseCurrentApp(string(out)); pkg != "" {
		return pkg, nil
	}
	out, err = c.run(ctx, "shell", "dumpsys", "activity", "activities")
	if err != nil {
		return "", err
	}
	if pkg := ParseCurrentApp(string(out)); pkg != "" {
		return pkg, nil
	}
	return "", errors.New("adb: could not determine the current app")
}

// DeviceIP returns the IPv4 address of the device. It runs `ip route` on the
// device first and falls back to `ip -f inet addr show wlan0` when the
// route output carries no usable address.
func (c *Client) DeviceIP(ctx context.Context) (string, error) {
	if out, err := c.run(ctx, "shell", "ip", "route"); err == nil {
		if ip, perr := ParseDeviceIP(string(out)); perr == nil {
			return ip, nil
		}
	}
	out, err := c.run(ctx, "shell", "ip", "-f", "inet", "addr", "show", "wlan0")
	if err != nil {
		return "", err
	}
	return ParseDeviceIP(string(out))
}

// EnableTCPIP restarts the device adb daemon in TCP mode on the given port.
// A port <= 0 selects the default 5555; a port above 65535 is rejected.
func (c *Client) EnableTCPIP(ctx context.Context, port int) error {
	if port <= 0 {
		port = defaultWirelessPort
	}
	if port > 65535 {
		return fmt.Errorf("adb: tcpip port %d is out of range (1-65535)", port)
	}
	_, err := c.run(ctx, "tcpip", strconv.Itoa(port))
	return err
}

// Connect connects to a device over Wi-Fi ADB. The address is normalized
// with NormalizeWirelessAddr. The command runs without `-s <serial>`
// because `adb connect` is a server-global command, not a per-device one.
func (c *Client) Connect(ctx context.Context, addr string) error {
	norm, err := NormalizeWirelessAddr(addr)
	if err != nil {
		return err
	}
	out, err := c.runGlobal(ctx, "connect", norm)
	if err != nil {
		return err
	}
	msg := strings.ToLower(strings.TrimSpace(string(out)))
	if !strings.HasPrefix(msg, "connected to ") && !strings.HasPrefix(msg, "already connected to ") {
		return fmt.Errorf("adb: connect %s failed: %s", norm, strings.TrimSpace(string(out)))
	}
	return nil
}

// Disconnect drops a Wi-Fi ADB connection. When addr is empty every
// connection is dropped, otherwise only the normalized addr is. Like
// Connect it runs without `-s <serial>`.
func (c *Client) Disconnect(ctx context.Context, addr string) error {
	args := []string{"disconnect"}
	if strings.TrimSpace(addr) != "" {
		norm, err := NormalizeWirelessAddr(addr)
		if err != nil {
			return err
		}
		args = append(args, norm)
	}
	_, err := c.runGlobal(ctx, args...)
	return err
}

// EnableWireless is a one-click Wi-Fi ADB helper: it reads the device IP,
// switches the adb daemon to TCP mode and connects to it. It returns the
// normalized host:port address that was connected.
func (c *Client) EnableWireless(ctx context.Context, port int) (string, error) {
	ip, err := c.DeviceIP(ctx)
	if err != nil {
		return "", err
	}
	if err := c.EnableTCPIP(ctx, port); err != nil {
		return "", err
	}
	if port <= 0 {
		port = defaultWirelessPort
	}
	addr := fmt.Sprintf("%s:%d", ip, port)
	// `adb tcpip` restarts adbd on the device, which can take 1-2 seconds before
	// port 5555 accepts connections. Retry briefly before failing.
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(750 * time.Millisecond):
			}
		}
		if err := c.Connect(ctx, addr); err == nil {
			return addr, nil
		} else {
			lastErr = err
		}
	}
	return "", lastErr
}

// ParseDevices parses the output of `adb devices -l` into a device list.
func ParseDevices(output string) []Device {
	var devices []Device
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{Serial: fields[0], State: fields[1]}
		for _, kv := range fields[2:] {
			key, value, ok := strings.Cut(kv, ":")
			if !ok {
				continue
			}
			switch key {
			case "model":
				d.Model = value
			case "product":
				d.Product = value
			case "transport_id":
				d.TransportID = value
			}
		}
		devices = append(devices, d)
	}
	return devices
}

// boundsPattern matches the uiautomator bounds format "[l,t][r,b]".
var boundsPattern = regexp.MustCompile(`^\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]$`)

// ParseBounds parses a uiautomator bounds string such as "[0,0][1080,2400]".
func ParseBounds(s string) (Bounds, error) {
	m := boundsPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Bounds{}, fmt.Errorf("adb: invalid bounds %q", s)
	}
	nums := make([]int, 4)
	for i := range nums {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return Bounds{}, fmt.Errorf("adb: invalid bounds %q: %w", s, err)
		}
		nums[i] = n
	}
	b := Bounds{Left: nums[0], Top: nums[1], Right: nums[2], Bottom: nums[3]}
	if b.Left < 0 || b.Top < 0 {
		return Bounds{}, fmt.Errorf("adb: bounds coordinates must be >= 0, got %q", s)
	}
	if b.Right < b.Left || b.Bottom < b.Top {
		return Bounds{}, fmt.Errorf("adb: inverted bounds %q", s)
	}
	return b, nil
}

// uiNodeXML mirrors one <node> element of the uiautomator dump.
type uiNodeXML struct {
	Text        string      `xml:"text,attr"`
	ResourceID  string      `xml:"resource-id,attr"`
	ContentDesc string      `xml:"content-desc,attr"`
	Class       string      `xml:"class,attr"`
	Package     string      `xml:"package,attr"`
	Clickable   bool        `xml:"clickable,attr"`
	Enabled     bool        `xml:"enabled,attr"`
	Bounds      string      `xml:"bounds,attr"`
	Children    []uiNodeXML `xml:"node"`
}

// uiHierarchyXML mirrors the <hierarchy> root of the uiautomator dump.
type uiHierarchyXML struct {
	XMLName xml.Name    `xml:"hierarchy"`
	Nodes   []uiNodeXML `xml:"node"`
}

// extractXMLFragment cuts the XML document out of raw `uiautomator dump`
// output, which may carry log lines before and after the document.
func extractXMLFragment(data []byte) []byte {
	s := string(data)
	start := strings.Index(s, "<?xml")
	if start < 0 {
		start = strings.Index(s, "<hierarchy")
	}
	if start < 0 {
		return data
	}
	end := strings.LastIndex(s, "</hierarchy>")
	if end < 0 {
		return []byte(s[start:])
	}
	return []byte(s[start : end+len("</hierarchy>")])
}

// ParseUITree parses uiautomator dump XML into a flat list of elements.
// Nodes with missing or invalid bounds are skipped, their children are
// still visited.
func ParseUITree(xmlData []byte) ([]UIElement, error) {
	var h uiHierarchyXML
	if err := xml.Unmarshal(extractXMLFragment(xmlData), &h); err != nil {
		return nil, fmt.Errorf("adb: invalid uiautomator XML: %w", err)
	}
	var out []UIElement
	var walk func(nodes []uiNodeXML)
	walk = func(nodes []uiNodeXML) {
		for _, n := range nodes {
			if b, err := ParseBounds(n.Bounds); err == nil {
				cx, cy := b.Center()
				out = append(out, UIElement{
					Text:        n.Text,
					ResourceID:  n.ResourceID,
					ContentDesc: n.ContentDesc,
					Class:       n.Class,
					Package:     n.Package,
					Clickable:   n.Clickable,
					Enabled:     n.Enabled,
					Bounds:      b,
					CenterX:     cx,
					CenterY:     cy,
				})
			}
			walk(n.Children)
		}
	}
	walk(h.Nodes)
	return out, nil
}

// isShellMetachar reports whether r must be backslash-escaped when passed to
// `adb shell input text`.
func isShellMetachar(r rune) bool {
	switch r {
	case '\\', '\'', '"', '(', ')', '&', ';', '|', '<', '>', '$', '`', '*', '?', '[', ']', '~', '#':
		return true
	}
	return false
}

// EscapeInputText makes text safe for `adb shell input text`: spaces become
// %s and shell metacharacters are backslash-escaped.
func EscapeInputText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == ' ':
			b.WriteString("%s")
		case isShellMetachar(r):
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// friendlyKeyCodes maps case-insensitive friendly key names to Android
// keycode constants.
var friendlyKeyCodes = map[string]string{
	"HOME":        "KEYCODE_HOME",
	"BACK":        "KEYCODE_BACK",
	"ENTER":       "KEYCODE_ENTER",
	"RECENTS":     "KEYCODE_APP_SWITCH",
	"APP_SWITCH":  "KEYCODE_APP_SWITCH",
	"POWER":       "KEYCODE_POWER",
	"VOLUME_UP":   "KEYCODE_VOLUME_UP",
	"VOLUME_DOWN": "KEYCODE_VOLUME_DOWN",
	"TAB":         "KEYCODE_TAB",
	"DEL":         "KEYCODE_DEL",
	"BACKSPACE":   "KEYCODE_DEL",
	"ESCAPE":      "KEYCODE_ESCAPE",
	"DPAD_UP":     "KEYCODE_DPAD_UP",
	"DPAD_DOWN":   "KEYCODE_DPAD_DOWN",
	"DPAD_LEFT":   "KEYCODE_DPAD_LEFT",
	"DPAD_RIGHT":  "KEYCODE_DPAD_RIGHT",
	"DPAD_CENTER": "KEYCODE_DPAD_CENTER",
}

// keycodePattern validates raw KEYCODE_* constants.
var keycodePattern = regexp.MustCompile(`^KEYCODE_[A-Z0-9_]+$`)

// ResolveKeyCode maps a friendly key name (case-insensitive) or a raw
// KEYCODE_[A-Z0-9_]+ constant to an Android keycode constant.
func ResolveKeyCode(key string) (string, error) {
	if key == "" {
		return "", errors.New("adb: empty key name")
	}
	upper := strings.ToUpper(key)
	if code, ok := friendlyKeyCodes[upper]; ok {
		return code, nil
	}
	if keycodePattern.MatchString(upper) {
		return upper, nil
	}
	return "", fmt.Errorf("adb: unknown key %q", key)
}

// packageNamePattern accepts Java style package names only, which makes shell
// injection through a package name impossible.
var packageNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$`)

// ValidatePackageName reports whether pkg is a syntactically valid Android
// package name.
func ValidatePackageName(pkg string) error {
	if !packageNamePattern.MatchString(pkg) {
		return fmt.Errorf("adb: invalid package name %q", pkg)
	}
	return nil
}

// settingsActions is the allowlist of settings sections that OpenSettings
// can open.
var settingsActions = map[string]string{
	"":          "android.settings.SETTINGS",
	"main":      "android.settings.SETTINGS",
	"wifi":      "android.settings.WIFI_SETTINGS",
	"bluetooth": "android.settings.BLUETOOTH_SETTINGS",
	"display":   "android.settings.DISPLAY_SETTINGS",
	"apps":      "android.settings.APPLICATION_SETTINGS",
	"battery":   "android.settings.BATTERY_SAVER_SETTINGS",
	"developer": "android.settings.APPLICATION_DEVELOPMENT_SETTINGS",
	"location":  "android.settings.LOCATION_SOURCE_SETTINGS",
	"sound":     "android.settings.SOUND_SETTINGS",
	"about":     "android.settings.DEVICE_INFO_SETTINGS",
}

// SettingsAction maps a friendly settings section name (case-insensitive) to
// its android.settings action constant.
func SettingsAction(section string) (string, error) {
	action, ok := settingsActions[strings.ToLower(strings.TrimSpace(section))]
	if !ok {
		return "", fmt.Errorf("adb: unknown settings section %q", section)
	}
	return action, nil
}

// currentAppMarkers are the dumpsys keys that reveal the foreground app, in
// decreasing order of reliability.
var currentAppMarkers = []string{"mCurrentFocus", "mFocusedApp", "topResumedActivity"}

// packagePrefixPattern matches a package name followed by "/", as it appears
// in dumpsys lines like "mCurrentFocus=Window{... u0 com.example/com.Main}".
var packagePrefixPattern = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9_]*(?:\.[a-zA-Z0-9_]+)+)/`)

// ParseCurrentApp extracts the foreground package name from `dumpsys window`
// or `dumpsys activity activities` output. It returns an empty string when
// no app can be found.
func ParseCurrentApp(output string) string {
	for _, marker := range currentAppMarkers {
		for _, line := range strings.Split(output, "\n") {
			idx := strings.Index(line, marker)
			if idx < 0 {
				continue
			}
			if m := packagePrefixPattern.FindStringSubmatch(line[idx:]); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// ParseDeviceIP extracts the first usable IPv4 address from the output of
// `ip route` or `ip -f inet addr show <iface>` on the device. An address
// following the `src` keyword (typical of `ip route`) is preferred over any
// other IPv4 token (typical of `inet <addr>/<prefix>`). Loopback and
// link-local addresses are ignored. It returns an error when the output
// carries no usable IPv4 address.
func ParseDeviceIP(output string) (string, error) {
	lines := strings.Split(output, "\n")
	// Pass 1: prefer `src <ip>` on a Wi-Fi interface (wlan*) so cellular
	// interfaces (rmnet_data*, ccmni*) do not shadow the LAN address.
	for _, line := range lines {
		if !strings.Contains(line, "dev wlan") {
			continue
		}
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "src" && i+1 < len(fields) {
				if ip := parseDeviceIPv4(fields[i+1]); ip != nil {
					return ip.String(), nil
				}
			}
		}
	}
	// Pass 2: prefer the address following the `src` keyword on any interface.
	for _, line := range lines {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "src" && i+1 < len(fields) {
				if ip := parseDeviceIPv4(fields[i+1]); ip != nil {
					return ip.String(), nil
				}
			}
		}
	}
	// Pass 3: take the first usable IPv4 token of any line.
	for _, line := range lines {
		for _, f := range strings.Fields(line) {
			if ip := parseDeviceIPv4(f); ip != nil {
				return ip.String(), nil
			}
		}
	}
	return "", errors.New("adb: no usable IPv4 address found in the device output")
}

// parseDeviceIPv4 parses s as an IPv4 address, ignoring a trailing /prefix
// length. It returns nil unless s is a valid IPv4 address that is neither
// loopback nor link-local unicast.
func parseDeviceIPv4(s string) net.IP {
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	ip := net.ParseIP(s).To4()
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return nil
	}
	return ip
}

// validateWirelessHost rejects malformed host names and strings that could
// be parsed as an adb option or shell input. It accepts IPv4 addresses and
// DNS-style host names (letters, digits, hyphens, underscores and dots,
// including a single trailing dot), not IPv6 yet. Underscores and the
// trailing dot are needed for Android mDNS service names such as
// adb-SERIAL._adb-tls-connect._tcp.
func validateWirelessHost(host string) error {
	if len(host) > 253 {
		return fmt.Errorf("adb: wireless host %q is too long", host)
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
		return nil
	}
	if strings.HasSuffix(host, ".") {
		host = strings.TrimSuffix(host, ".")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return fmt.Errorf("adb: invalid host %q in wireless address", host)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("adb: invalid host %q in wireless address", host)
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
				(r < '0' || r > '9') && r != '-' && r != '_' {
				return fmt.Errorf("adb: invalid host %q in wireless address", host)
			}
		}
	}
	return nil
}

// NormalizeWirelessAddr validates and normalizes a Wi-Fi ADB address. The
// input is trimmed; empty values and control or whitespace characters are
// rejected. When the port is missing, the default 5555 is appended. The
// host must be a valid IPv4 address or DNS-style host name (including mDNS
// names with underscores and an optional trailing dot), and the port must be
// in the 1-65535 range. It returns the normalized host:port form.
func NormalizeWirelessAddr(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", errors.New("adb: wireless address is empty")
	}
	for _, r := range addr {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("adb: wireless address contains a control or space character (U+%04X)", r)
		}
	}
	host, portStr := addr, ""
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		host, portStr = addr[:i], addr[i+1:]
	}
	if host == "" {
		return "", fmt.Errorf("adb: wireless address %q has an empty host", addr)
	}
	if err := validateWirelessHost(host); err != nil {
		return "", err
	}
	port := defaultWirelessPort
	if portStr != "" {
		for _, r := range portStr {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("adb: invalid port %q in wireless address %q", portStr, addr)
			}
		}
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			return "", fmt.Errorf("adb: invalid port %q in wireless address %q", portStr, addr)
		}
		port = p
	}
	return fmt.Sprintf("%s:%d", host, port), nil
}
