// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package adb

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseDevices(t *testing.T) {
	output := `List of devices attached
emulator-5554          device product:sdk_gphone64_x86_64 model:sdk_gphone64_x86_64 device:emu64x86a transport_id:1
192.168.1.10:5555      offline
0a1b2c3d4e5f           unauthorized
* daemon not running; starting now at tcp:5037

`
	devices := ParseDevices(output)
	want := []Device{
		{Serial: "emulator-5554", State: "device", Model: "sdk_gphone64_x86_64", Product: "sdk_gphone64_x86_64", TransportID: "1"},
		{Serial: "192.168.1.10:5555", State: "offline"},
		{Serial: "0a1b2c3d4e5f", State: "unauthorized"},
	}
	if !reflect.DeepEqual(devices, want) {
		t.Fatalf("ParseDevices() = %+v, want %+v", devices, want)
	}
}

func TestParseDevicesEmpty(t *testing.T) {
	if got := ParseDevices(""); len(got) != 0 {
		t.Fatalf("ParseDevices(\"\") = %+v, want empty", got)
	}
	if got := ParseDevices("List of devices attached\n\n"); len(got) != 0 {
		t.Fatalf("ParseDevices(header only) = %+v, want empty", got)
	}
}

func TestParseBounds(t *testing.T) {
	valid := map[string]Bounds{
		"[0,0][1080,2400]": {Left: 0, Top: 0, Right: 1080, Bottom: 2400},
		"[10,20][110,220]": {Left: 10, Top: 20, Right: 110, Bottom: 220},
		"[0,0][0,0]":       {Left: 0, Top: 0, Right: 0, Bottom: 0},
		" [5,6][7,8] ":     {Left: 5, Top: 6, Right: 7, Bottom: 8},
	}
	for in, want := range valid {
		got, err := ParseBounds(in)
		if err != nil {
			t.Fatalf("ParseBounds(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Fatalf("ParseBounds(%q) = %+v, want %+v", in, got, want)
		}
	}
	invalid := []string{
		"",
		"[]",
		"[1,2]",
		"[0,0][100]",
		"abc",
		"[0,0][1,2] extra",
		"[-1,0][100,100]",
		"[0,-5][100,100]",
		"[100,0][50,200]",
		"[0,100][100,50]",
		"[0,0][1080,2400",
	}
	for _, in := range invalid {
		if _, err := ParseBounds(in); err == nil {
			t.Fatalf("ParseBounds(%q) expected error, got nil", in)
		}
	}
}

func TestBoundsCenter(t *testing.T) {
	cases := []struct {
		b            Bounds
		wantX, wantY int
	}{
		{Bounds{0, 0, 100, 200}, 50, 100},
		{Bounds{0, 0, 101, 201}, 50, 100},
		{Bounds{10, 20, 110, 220}, 60, 120},
	}
	for _, c := range cases {
		x, y := c.b.Center()
		if x != c.wantX || y != c.wantY {
			t.Fatalf("%+v.Center() = (%d, %d), want (%d, %d)", c.b, x, y, c.wantX, c.wantY)
		}
	}
}

const uiTreeDump = `UI hier dumped to: /dev/tty
<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node index="0" text="Settings" resource-id="com.android.settings:id/dashboard" class="android.widget.FrameLayout" package="com.android.settings" content-desc="" checkable="false" checked="false" clickable="false" enabled="true" focusable="false" focused="false" bounds="[0,0][1080,2400]">
    <node index="0" text="Wi-Fi" resource-id="com.android.settings:id/wifi" class="android.widget.TextView" package="com.android.settings" content-desc="Wi-Fi" checkable="false" checked="false" clickable="true" enabled="true" focusable="true" focused="true" bounds="[100,200][300,260]"/>
  </node>
</hierarchy>
some trailing log line
`

func TestParseUITree(t *testing.T) {
	elements, err := ParseUITree([]byte(uiTreeDump))
	if err != nil {
		t.Fatalf("ParseUITree() unexpected error: %v", err)
	}
	if len(elements) != 2 {
		t.Fatalf("ParseUITree() returned %d elements, want 2", len(elements))
	}
	root := elements[0]
	if root.Text != "Settings" || root.ResourceID != "com.android.settings:id/dashboard" ||
		root.Class != "android.widget.FrameLayout" || root.Package != "com.android.settings" ||
		root.Clickable || !root.Enabled {
		t.Fatalf("ParseUITree() root = %+v", root)
	}
	if root.Bounds != (Bounds{0, 0, 1080, 2400}) || root.CenterX != 540 || root.CenterY != 1200 {
		t.Fatalf("ParseUITree() root bounds/center = %+v (%d, %d)", root.Bounds, root.CenterX, root.CenterY)
	}
	child := elements[1]
	if child.Text != "Wi-Fi" || !child.Clickable || child.ContentDesc != "Wi-Fi" ||
		child.CenterX != 200 || child.CenterY != 230 {
		t.Fatalf("ParseUITree() child = %+v", child)
	}
}

func TestParseUITreeSkipsInvalidBounds(t *testing.T) {
	doc := `<hierarchy><node text="bad" bounds="nope"><node text="good" bounds="[0,0][10,10]"/></node></hierarchy>`
	elements, err := ParseUITree([]byte(doc))
	if err != nil {
		t.Fatalf("ParseUITree() unexpected error: %v", err)
	}
	if len(elements) != 1 || elements[0].Text != "good" {
		t.Fatalf("ParseUITree() = %+v, want only the child with valid bounds", elements)
	}
}

func TestParseUITreeMalformed(t *testing.T) {
	if _, err := ParseUITree([]byte("this is not xml at all")); err == nil {
		t.Fatal("ParseUITree(garbage) expected error, got nil")
	}
	if _, err := ParseUITree([]byte("<hierarchy><node bounds='[0,0][1,1]'>")); err == nil {
		t.Fatal("ParseUITree(unclosed) expected error, got nil")
	}
}

func TestEscapeInputText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hello world", "hello%sworld"},
		{"a b  c", "a%sb%s%sc"},
		{"plain_text-123.", "plain_text-123."},
		{`$(rm -rf /)`, `\$\(rm%s-rf%s/\)`},
		{`it's "quoted"`, `it\'s%s\"quoted\"`},
		{"a&b|c;d", `a\&b\|c\;d`},
		{"<tag>`cmd`$x", "\\<tag\\>\\`cmd\\`\\$x"},
		{"*?[~]#[]()", `\*\?\[\~\]\#\[\]\(\)`},
	}
	for _, c := range cases {
		if got := EscapeInputText(c.in); got != c.want {
			t.Fatalf("EscapeInputText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Every listed metacharacter must be backslash-escaped.
	all := "\\'\"()&;|<" + ">$`*?[]~#"
	want := "\\\\" + "\\'" + "\\\"" + "\\(" + "\\)" + "\\&" + "\\;" + "\\|" +
		"\\<" + "\\>" + "\\$" + "\\`" + "\\*" + "\\?" + "\\[" + "\\]" + "\\~" + "\\#"
	if got := EscapeInputText(all); got != want {
		t.Fatalf("EscapeInputText(all metachars) = %q, want %q", got, want)
	}
}

func TestResolveKeyCode(t *testing.T) {
	valid := map[string]string{
		"HOME":         "KEYCODE_HOME",
		"home":         "KEYCODE_HOME",
		"Back":         "KEYCODE_BACK",
		"enter":        "KEYCODE_ENTER",
		"RECENTS":      "KEYCODE_APP_SWITCH",
		"app_switch":   "KEYCODE_APP_SWITCH",
		"power":        "KEYCODE_POWER",
		"VOLUME_UP":    "KEYCODE_VOLUME_UP",
		"volume_down":  "KEYCODE_VOLUME_DOWN",
		"tab":          "KEYCODE_TAB",
		"del":          "KEYCODE_DEL",
		"BACKSPACE":    "KEYCODE_DEL",
		"escape":       "KEYCODE_ESCAPE",
		"dpad_up":      "KEYCODE_DPAD_UP",
		"DPAD_DOWN":    "KEYCODE_DPAD_DOWN",
		"dpad_left":    "KEYCODE_DPAD_LEFT",
		"DPAD_RIGHT":   "KEYCODE_DPAD_RIGHT",
		"dpad_center":  "KEYCODE_DPAD_CENTER",
		"KEYCODE_HOME": "KEYCODE_HOME",
		"keycode_a":    "KEYCODE_A",
		"KEYCODE_1":    "KEYCODE_1",
	}
	for in, want := range valid {
		got, err := ResolveKeyCode(in)
		if err != nil {
			t.Fatalf("ResolveKeyCode(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Fatalf("ResolveKeyCode(%q) = %q, want %q", in, got, want)
		}
	}
	invalid := []string{"", "NOPE", "KEYCODE_", "KEYCODE_a-b", "HOME ", "keycode home", "KEYCODE_!"}
	for _, in := range invalid {
		if _, err := ResolveKeyCode(in); err == nil {
			t.Fatalf("ResolveKeyCode(%q) expected error, got nil", in)
		}
	}
}

func TestValidatePackageName(t *testing.T) {
	valid := []string{"com.example.app", "a.b", "Com.Example_1.App2", "org.mozilla.firefox"}
	for _, in := range valid {
		if err := ValidatePackageName(in); err != nil {
			t.Fatalf("ValidatePackageName(%q) unexpected error: %v", in, err)
		}
	}
	invalid := []string{
		"",
		"com",
		"1com.example",
		".com.example",
		"com..example",
		"com.example;rm -rf /",
		"com.example.app extra",
		"$(whoami)",
		"com.example/app",
		"com.example\n.app",
		"com.example.app`id`",
	}
	for _, in := range invalid {
		if err := ValidatePackageName(in); err == nil {
			t.Fatalf("ValidatePackageName(%q) expected error, got nil", in)
		}
	}
}

func TestSettingsAction(t *testing.T) {
	want := map[string]string{
		"":          "android.settings.SETTINGS",
		"main":      "android.settings.SETTINGS",
		"MAIN":      "android.settings.SETTINGS",
		" wifi ":    "android.settings.WIFI_SETTINGS",
		"bluetooth": "android.settings.BLUETOOTH_SETTINGS",
		"display":   "android.settings.DISPLAY_SETTINGS",
		"apps":      "android.settings.APPLICATION_SETTINGS",
		"battery":   "android.settings.BATTERY_SAVER_SETTINGS",
		"developer": "android.settings.APPLICATION_DEVELOPMENT_SETTINGS",
		"location":  "android.settings.LOCATION_SOURCE_SETTINGS",
		"sound":     "android.settings.SOUND_SETTINGS",
		"about":     "android.settings.DEVICE_INFO_SETTINGS",
	}
	for in, action := range want {
		got, err := SettingsAction(in)
		if err != nil {
			t.Fatalf("SettingsAction(%q) unexpected error: %v", in, err)
		}
		if got != action {
			t.Fatalf("SettingsAction(%q) = %q, want %q", in, got, action)
		}
	}
	for _, in := range []string{"root", "wifi; reboot", "../..", "SETTINGS_EXTRA"} {
		if _, err := SettingsAction(in); err == nil {
			t.Fatalf("SettingsAction(%q) expected error, got nil", in)
		}
	}
}

func TestParseCurrentApp(t *testing.T) {
	cases := []struct {
		name, output, want string
	}{
		{
			"current focus",
			"  mCurrentFocus=Window{3f2a1b u0 com.google.android.apps.nexuslauncher/com.android.launcher3.Launcher}\n",
			"com.google.android.apps.nexuslauncher",
		},
		{
			"focused app fallback",
			"  mFocusedApp=AppWindowToken{9ab token=Token{x ActivityRecord{y u0 com.example.chat/.MainActivity t42}}}\n",
			"com.example.chat",
		},
		{
			"top resumed fallback",
			"  topResumedActivity=ActivityRecord{abc u0 com.example.video/com.example.video.Player t7}\n",
			"com.example.video",
		},
		{
			"current focus wins over others",
			"mFocusedApp=AppWindowToken{1 u0 com.other/.A}\nmCurrentFocus=Window{2 u0 com.winner/.B}\n",
			"com.winner",
		},
		{
			"null focus",
			"  mCurrentFocus=null\n  mFocusedApp=null\n",
			"",
		},
		{"empty", "", ""},
	}
	for _, c := range cases {
		if got := ParseCurrentApp(c.output); got != c.want {
			t.Fatalf("ParseCurrentApp(%s) = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestMain lets the test binary double as the fake adb executable: the client
// under test launches it again with FAKE_ADB_LOG set. A shell script would not
// run on Windows.
func TestMain(m *testing.M) {
	if logPath := os.Getenv("FAKE_ADB_LOG"); logPath != "" {
		os.Exit(runFakeADB(logPath, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// runFakeADB logs its arguments to logPath, prints canned output for the
// subcommands used in tests and returns the process exit code.
func runFakeADB(logPath string, args []string) int {
	line := strings.Join(args, " ")
	log, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake adb:", err)
		return 1
	}
	_, err = fmt.Fprintln(log, line)
	if closeErr := log.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake adb:", err)
		return 1
	}
	fmt.Print(fakeADBOutput(line))
	return 0
}

func fakeADBOutput(line string) string {
	enabled := func(name string) bool { return os.Getenv(name) == "1" }
	switch {
	case strings.Contains(line, "devices -l"):
		return "List of devices attached\nemulator-5554\tdevice product:sdk_gphone model:sdk_gphone device:emu64a transport_id:7\n192.168.0.2:5555\toffline\n"
	case strings.Contains(line, "exec-out screencap -p"):
		if enabled("FAKE_ADB_BAD_PNG") {
			return "this is not a png"
		}
		return "\x89PNG\r\n\x1a\nFAKEPNGDATA"
	case enabled("FAKE_ADB_FILE_DUMP") && strings.Contains(line, "uiautomator dump /dev/tty"):
		return "no tty"
	case strings.Contains(line, "uiautomator dump /dev/tty"), strings.Contains(line, "exec-out cat /data/local/tmp/"):
		return `UI hier dumped to: /dev/tty
<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<hierarchy rotation="0"><node index="0" text="OK" resource-id="com.example:id/ok" class="android.widget.Button" package="com.example" clickable="true" enabled="true" bounds="[10,20][110,220]"><node text="Cancel" class="android.widget.Button" package="com.example" clickable="false" enabled="true" bounds="[0,0][50,60]"/></node></hierarchy>
trailing garbage
`
	case strings.Contains(line, "dumpsys window"):
		return "  mCurrentFocus=Window{abc123 u0 com.example.app/com.example.MainActivity}\n"
	case strings.Contains(line, "pm list packages"):
		return "package:com.example.b\npackage:com.example.a\n"
	case strings.Contains(line, "shell ip route"):
		if enabled("FAKE_ADB_NO_ROUTE") {
			return "RTNETLINK answers: No such device\n"
		}
		return "default via 192.168.1.1 dev wlan0 proto dhcp metric 600\n192.168.1.0/24 dev wlan0 proto kernel scope link src 192.168.1.42 metric 600\n"
	case strings.Contains(line, "shell ip -f inet addr show wlan0"):
		if enabled("FAKE_ADB_NO_INET") {
			return "Device \"wlan0\" does not exist.\n"
		}
		return "3: wlan0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc noqueue state UP group default qlen 1000\n    inet 192.168.1.42/24 brd 192.168.1.255 scope global wlan0\n       valid_lft forever preferred_lft forever\n"
	case strings.Contains(line, "tcpip "):
		return "restarting in TCP mode port: " + line[strings.LastIndex(line, " ")+1:] + "\n"
	case strings.Contains(line, "disconnect"):
		return "disconnected everything\n"
	case strings.Contains(line, "connect "):
		switch {
		case enabled("FAKE_ADB_NOT_CONNECTED"):
			return "not connected to 192.168.1.42:5555"
		case enabled("FAKE_ADB_CONNECT_FAIL"):
			return "cannot connect to 192.168.1.42:5555: Connection refused\n"
		case enabled("FAKE_ADB_ALREADY"):
			return "already connected to 192.168.1.42:5555\n"
		}
		return "connected to 192.168.1.42:5555\n"
	}
	return ""
}

// newFakeClient returns a client that runs the fake adb (see TestMain) plus the
// path of the file where the fake logs every invocation.
func newFakeClient(t *testing.T, serial string) (*Client, string) {
	t.Helper()
	adbPath, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test binary: %v", err)
	}
	logPath := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("FAKE_ADB_LOG", logPath)
	return &Client{ADBPath: adbPath, Serial: serial}, logPath
}

func readLog(t *testing.T, logPath string) string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read adb invocation log: %v", err)
	}
	return strings.TrimSpace(string(data))
}

func TestClientEmptyADBPath(t *testing.T) {
	c := &Client{}
	ctx := context.Background()
	if _, err := c.Devices(ctx); err == nil {
		t.Fatal("Devices with empty ADBPath expected error, got nil")
	}
	if _, err := c.Screenshot(ctx); err == nil {
		t.Fatal("Screenshot with empty ADBPath expected error, got nil")
	}
	if err := c.Tap(ctx, 1, 1); err == nil {
		t.Fatal("Tap with empty ADBPath expected error, got nil")
	}
}

func TestClientDevices(t *testing.T) {
	c, log := newFakeClient(t, "")
	devices, err := c.Devices(context.Background())
	if err != nil {
		t.Fatalf("Devices() error: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("Devices() returned %d devices, want 2", len(devices))
	}
	want := Device{Serial: "emulator-5554", State: "device", Product: "sdk_gphone", Model: "sdk_gphone", TransportID: "7"}
	if devices[0] != want {
		t.Fatalf("Devices()[0] = %+v, want %+v", devices[0], want)
	}
	if devices[1].State != "offline" {
		t.Fatalf("Devices()[1] = %+v, want state offline", devices[1])
	}
	if got := readLog(t, log); got != "devices -l" {
		t.Fatalf("adb invoked with %q, want %q", got, "devices -l")
	}
}

func TestClientSerialPrepended(t *testing.T) {
	c, log := newFakeClient(t, "emulator-5554")
	if _, err := c.Devices(context.Background()); err != nil {
		t.Fatalf("Devices() error: %v", err)
	}
	if got := readLog(t, log); got != "-s emulator-5554 devices -l" {
		t.Fatalf("adb invoked with %q, want %q", got, "-s emulator-5554 devices -l")
	}
}

func TestClientScreenshot(t *testing.T) {
	c, _ := newFakeClient(t, "")
	png, err := c.Screenshot(context.Background())
	if err != nil {
		t.Fatalf("Screenshot() error: %v", err)
	}
	if !bytes.HasPrefix(png, pngMagic) {
		t.Fatalf("Screenshot() does not start with PNG magic: %q", png)
	}
	if string(png) != "\x89PNG\r\n\x1a\nFAKEPNGDATA" {
		t.Fatalf("Screenshot() = %q", png)
	}
}

func TestClientScreenshotRejectsNonPNG(t *testing.T) {
	t.Setenv("FAKE_ADB_BAD_PNG", "1")
	c, _ := newFakeClient(t, "")
	if _, err := c.Screenshot(context.Background()); err == nil {
		t.Fatal("Screenshot() with non-PNG output expected error, got nil")
	}
}

func TestClientUITree(t *testing.T) {
	c, _ := newFakeClient(t, "")
	elements, err := c.UITree(context.Background())
	if err != nil {
		t.Fatalf("UITree() error: %v", err)
	}
	if len(elements) != 2 {
		t.Fatalf("UITree() returned %d elements, want 2", len(elements))
	}
	if elements[0].Text != "OK" || elements[0].CenterX != 60 || elements[0].CenterY != 120 {
		t.Fatalf("UITree()[0] = %+v", elements[0])
	}
	if elements[1].Text != "Cancel" {
		t.Fatalf("UITree()[1] = %+v", elements[1])
	}
}

func TestClientTap(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.Tap(context.Background(), 10, 20); err != nil {
		t.Fatalf("Tap() error: %v", err)
	}
	if got := readLog(t, log); got != "shell input tap 10 20" {
		t.Fatalf("adb invoked with %q, want %q", got, "shell input tap 10 20")
	}
	if err := c.Tap(context.Background(), -1, 0); err == nil {
		t.Fatal("Tap(-1, 0) expected error, got nil")
	}
	if err := c.Tap(context.Background(), 0, -5); err == nil {
		t.Fatal("Tap(0, -5) expected error, got nil")
	}
}

func TestClientSwipe(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.Swipe(context.Background(), 0, 0, 100, 200, 0); err != nil {
		t.Fatalf("Swipe() error: %v", err)
	}
	if got := readLog(t, log); got != "shell input swipe 0 0 100 200 300" {
		t.Fatalf("adb invoked with %q, want default duration 300", got)
	}

	c2, log2 := newFakeClient(t, "")
	if err := c2.Swipe(context.Background(), 1, 2, 3, 4, 20000); err != nil {
		t.Fatalf("Swipe() error: %v", err)
	}
	if got := readLog(t, log2); got != "shell input swipe 1 2 3 4 10000" {
		t.Fatalf("adb invoked with %q, want capped duration 10000", got)
	}

	if err := c.Swipe(context.Background(), -1, 0, 10, 10, 100); err == nil {
		t.Fatal("Swipe with negative coordinate expected error, got nil")
	}
}

func TestClientTypeText(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.TypeText(context.Background(), "hello world"); err != nil {
		t.Fatalf("TypeText() error: %v", err)
	}
	if got := readLog(t, log); got != "shell input text hello%sworld" {
		t.Fatalf("adb invoked with %q, want %q", got, "shell input text hello%sworld")
	}
	if err := c.TypeText(context.Background(), ""); err == nil {
		t.Fatal("TypeText(\"\") expected error, got nil")
	}
	if err := c.TypeText(context.Background(), "a\nb"); err == nil {
		t.Fatal("TypeText with newline expected error, got nil")
	}
	if err := c.TypeText(context.Background(), "a\tb"); err == nil {
		t.Fatal("TypeText with tab expected error, got nil")
	}
}

func TestClientKeyEvent(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.KeyEvent(context.Background(), "Home"); err != nil {
		t.Fatalf("KeyEvent() error: %v", err)
	}
	if got := readLog(t, log); got != "shell input keyevent KEYCODE_HOME" {
		t.Fatalf("adb invoked with %q, want %q", got, "shell input keyevent KEYCODE_HOME")
	}
	if err := c.KeyEvent(context.Background(), "not a key"); err == nil {
		t.Fatal("KeyEvent with unknown key expected error, got nil")
	}
}

func TestClientListApps(t *testing.T) {
	c, log := newFakeClient(t, "")
	pkgs, err := c.ListApps(context.Background(), false)
	if err != nil {
		t.Fatalf("ListApps() error: %v", err)
	}
	want := []string{"com.example.a", "com.example.b"}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("ListApps() = %v, want %v", pkgs, want)
	}
	if got := readLog(t, log); got != "shell pm list packages" {
		t.Fatalf("adb invoked with %q, want %q", got, "shell pm list packages")
	}

	c2, log2 := newFakeClient(t, "")
	if _, err := c2.ListApps(context.Background(), true); err != nil {
		t.Fatalf("ListApps(true) error: %v", err)
	}
	if got := readLog(t, log2); got != "shell pm list packages -3" {
		t.Fatalf("adb invoked with %q, want %q", got, "shell pm list packages -3")
	}
}

func TestClientOpenApp(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.OpenApp(context.Background(), "com.example.app"); err != nil {
		t.Fatalf("OpenApp() error: %v", err)
	}
	want := "shell monkey -p com.example.app -c android.intent.category.LAUNCHER 1"
	if got := readLog(t, log); got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}
	if err := c.OpenApp(context.Background(), "com.example.app; rm -rf /"); err == nil {
		t.Fatal("OpenApp with injection attempt expected error, got nil")
	}
}

func TestClientOpenSettings(t *testing.T) {
	c, log := newFakeClient(t, "")
	if err := c.OpenSettings(context.Background(), "wifi"); err != nil {
		t.Fatalf("OpenSettings() error: %v", err)
	}
	want := "shell am start -a android.settings.WIFI_SETTINGS"
	if got := readLog(t, log); got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}
	if err := c.OpenSettings(context.Background(), "bogus"); err == nil {
		t.Fatal("OpenSettings with unknown section expected error, got nil")
	}
}

func TestClientCurrentApp(t *testing.T) {
	c, _ := newFakeClient(t, "")
	pkg, err := c.CurrentApp(context.Background())
	if err != nil {
		t.Fatalf("CurrentApp() error: %v", err)
	}
	if pkg != "com.example.app" {
		t.Fatalf("CurrentApp() = %q, want %q", pkg, "com.example.app")
	}
}

func TestParseDeviceIP(t *testing.T) {
	cases := []struct{ name, output, want string }{
		{
			"ip route prefers src over gateway",
			"default via 192.168.1.1 dev wlan0 proto dhcp metric 600\n192.168.1.0/24 dev wlan0 proto kernel scope link src 192.168.1.42 metric 600\n",
			"192.168.1.42",
		},
		{
			"ip route single line",
			"10.0.0.0/24 dev wlan0 proto kernel scope link src 10.0.0.5\n",
			"10.0.0.5",
		},
		{
			"inet addr show wlan0",
			"3: wlan0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc noqueue state UP group default qlen 1000\n    inet 192.168.1.42/24 brd 192.168.1.255 scope global wlan0\n       valid_lft forever preferred_lft forever\n",
			"192.168.1.42",
		},
		{
			"loopback and link-local skipped",
			"127.0.0.1/8 dev lo scope host src 127.0.0.1\n169.254.0.0/16 dev wlan0 scope link src 169.254.7.8\ninet 172.16.5.9/24 scope global wlan0\n",
			"172.16.5.9",
		},
		{
			"first valid token when no src",
			"default via 10.0.0.1 dev eth0\n",
			"10.0.0.1",
		},
	}
	for _, c := range cases {
		got, err := ParseDeviceIP(c.output)
		if err != nil {
			t.Fatalf("ParseDeviceIP(%s) unexpected error: %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("ParseDeviceIP(%s) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseDeviceIPNoValidIP(t *testing.T) {
	invalid := []string{
		"",
		"\n\n",
		"no addresses here\n",
		"127.0.0.1/8 dev lo scope host src 127.0.0.1\n",
		"169.254.3.4/16 dev wlan0 scope link src 169.254.3.4\n",
		"fe80::1/64 dev wlan0 scope link\n",
		"inet 127.0.0.1/8 scope host lo\n",
	}
	for _, in := range invalid {
		if got, err := ParseDeviceIP(in); err == nil {
			t.Fatalf("ParseDeviceIP(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeWirelessAddr(t *testing.T) {
	valid := map[string]string{
		"192.168.1.42":                            "192.168.1.42:5555",
		"  192.168.1.42  ":                        "192.168.1.42:5555",
		"192.168.1.42:5555":                       "192.168.1.42:5555",
		"192.168.1.42:1234":                       "192.168.1.42:1234",
		"192.168.1.42:":                           "192.168.1.42:5555",
		"10.0.0.1:1":                              "10.0.0.1:1",
		"10.0.0.1:65535":                          "10.0.0.1:65535",
		"example.com":                             "example.com:5555",
		"example.com:8080":                        "example.com:8080",
		"my-device.local:7":                       "my-device.local:7",
		"host_name:5555":                          "host_name:5555",
		"device.:5555":                            "device.:5555",
		"adb-SERIAL._adb-tls-connect._tcp.":       "adb-SERIAL._adb-tls-connect._tcp.:5555",
		"adb-SERIAL._adb-tls-connect._tcp.:37000": "adb-SERIAL._adb-tls-connect._tcp.:37000",
	}
	for in, want := range valid {
		got, err := NormalizeWirelessAddr(in)
		if err != nil {
			t.Fatalf("NormalizeWirelessAddr(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Fatalf("NormalizeWirelessAddr(%q) = %q, want %q", in, got, want)
		}
	}
	invalid := []string{
		"",
		"   ",
		"\t\n",
		":5555",
		"192.168.1.42:0",
		"192.168.1.42:65536",
		"192.168.1.42:99999",
		"192.168.1.42:-1",
		"192.168.1.42:abc",
		"192.168.1.42:+5555",
		"192.168.1.42:55 55",
		"192.168.1. 42:5555",
		"192.168.1.42\t:5555",
		"192.168.1.42\n:5555",
		"bad:addr:5555:extra",
		"-device:5555",
		"device-:5555",
		"host;rm:5555",
		"a..b:5555",
		".device:5555",
		"device..:5555",
		"adb-SERIAL._adb-tls-connect._tcp..:5555",
		"host name:5555",
		strings.Repeat("a", 64) + ".com:5555",
		strings.Repeat("a", 250) + ".com:5555",
	}
	for _, in := range invalid {
		if got, err := NormalizeWirelessAddr(in); err == nil {
			t.Fatalf("NormalizeWirelessAddr(%q) = %q, want error", in, got)
		}
	}
}

func TestClientDeviceIP(t *testing.T) {
	c, log := newFakeClient(t, "emulator-5554")
	ip, err := c.DeviceIP(context.Background())
	if err != nil {
		t.Fatalf("DeviceIP() error: %v", err)
	}
	if ip != "192.168.1.42" {
		t.Fatalf("DeviceIP() = %q, want %q", ip, "192.168.1.42")
	}
	if got, want := readLog(t, log), "-s emulator-5554 shell ip route"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}
}

func TestClientDeviceIPFallback(t *testing.T) {
	t.Setenv("FAKE_ADB_NO_ROUTE", "1")
	c, log := newFakeClient(t, "")
	ip, err := c.DeviceIP(context.Background())
	if err != nil {
		t.Fatalf("DeviceIP() error: %v", err)
	}
	if ip != "192.168.1.42" {
		t.Fatalf("DeviceIP() = %q, want %q", ip, "192.168.1.42")
	}
	want := "shell ip route\nshell ip -f inet addr show wlan0"
	if got := readLog(t, log); got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}
}

func TestClientDeviceIPNoAddress(t *testing.T) {
	t.Setenv("FAKE_ADB_NO_ROUTE", "1")
	t.Setenv("FAKE_ADB_NO_INET", "1")
	c, _ := newFakeClient(t, "")
	if _, err := c.DeviceIP(context.Background()); err == nil {
		t.Fatal("DeviceIP() with no usable address expected error, got nil")
	}
}

func TestClientEnableTCPIP(t *testing.T) {
	ctx := context.Background()
	c, log := newFakeClient(t, "emulator-5554")
	if err := c.EnableTCPIP(ctx, 0); err != nil {
		t.Fatalf("EnableTCPIP(0) error: %v", err)
	}
	if got, want := readLog(t, log), "-s emulator-5554 tcpip 5555"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	c2, log2 := newFakeClient(t, "")
	if err := c2.EnableTCPIP(ctx, 6666); err != nil {
		t.Fatalf("EnableTCPIP(6666) error: %v", err)
	}
	if got, want := readLog(t, log2), "tcpip 6666"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	if err := c.EnableTCPIP(ctx, -5); err != nil {
		t.Fatalf("EnableTCPIP(-5) should default to 5555, got error: %v", err)
	}
	if err := c.EnableTCPIP(ctx, 65536); err == nil {
		t.Fatal("EnableTCPIP(65536) expected error, got nil")
	}
	if err := c.EnableTCPIP(ctx, 1<<20); err == nil {
		t.Fatal("EnableTCPIP(1<<20) expected error, got nil")
	}
}

func TestClientConnect(t *testing.T) {
	ctx := context.Background()
	c, log := newFakeClient(t, "emulator-5554")
	if err := c.Connect(ctx, "192.168.1.42"); err != nil {
		t.Fatalf("Connect() error: %v", err)
	}
	// connect must not carry -s <serial>: it is a server-global command.
	if got, want := readLog(t, log), "connect 192.168.1.42:5555"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	c2, log2 := newFakeClient(t, "")
	if err := c2.Connect(ctx, "  192.168.1.42:6000  "); err != nil {
		t.Fatalf("Connect() error: %v", err)
	}
	if got, want := readLog(t, log2), "connect 192.168.1.42:6000"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	if err := c.Connect(ctx, ""); err == nil {
		t.Fatal(`Connect("") expected error, got nil`)
	}
	if err := c.Connect(ctx, "bad address"); err == nil {
		t.Fatal("Connect with invalid address expected error, got nil")
	}
}

func TestClientConnectAlreadyConnected(t *testing.T) {
	t.Setenv("FAKE_ADB_ALREADY", "1")
	c, _ := newFakeClient(t, "")
	if err := c.Connect(context.Background(), "192.168.1.42:5555"); err != nil {
		t.Fatalf("Connect() with 'already connected to' output expected success, got: %v", err)
	}
}

func TestClientConnectFailure(t *testing.T) {
	t.Setenv("FAKE_ADB_CONNECT_FAIL", "1")
	c, _ := newFakeClient(t, "")
	err := c.Connect(context.Background(), "192.168.1.42:5555")
	if err == nil {
		t.Fatal("Connect() with 'cannot connect' output expected error, got nil")
	}
	if !strings.Contains(err.Error(), "cannot connect") {
		t.Fatalf("Connect() error = %q, want it to contain the trimmed adb output", err)
	}
}

func TestClientDisconnect(t *testing.T) {
	ctx := context.Background()
	c, log := newFakeClient(t, "emulator-5554")
	if err := c.Disconnect(ctx, "192.168.1.42"); err != nil {
		t.Fatalf("Disconnect() error: %v", err)
	}
	// disconnect must not carry -s <serial> either.
	if got, want := readLog(t, log), "disconnect 192.168.1.42:5555"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	c2, log2 := newFakeClient(t, "emulator-5554")
	if err := c2.Disconnect(ctx, ""); err != nil {
		t.Fatalf(`Disconnect("") error: %v`, err)
	}
	if err := c2.Disconnect(ctx, "   "); err != nil {
		t.Fatalf("Disconnect(whitespace) error: %v", err)
	}
	if got, want := readLog(t, log2), "disconnect\ndisconnect"; got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	if err := c.Disconnect(ctx, "bad address"); err == nil {
		t.Fatal("Disconnect with invalid address expected error, got nil")
	}
}

func TestClientEnableWireless(t *testing.T) {
	ctx := context.Background()
	c, log := newFakeClient(t, "emulator-5554")
	addr, err := c.EnableWireless(ctx, 0)
	if err != nil {
		t.Fatalf("EnableWireless() error: %v", err)
	}
	if addr != "192.168.1.42:5555" {
		t.Fatalf("EnableWireless() = %q, want %q", addr, "192.168.1.42:5555")
	}
	want := "-s emulator-5554 shell ip route\n-s emulator-5554 tcpip 5555\nconnect 192.168.1.42:5555"
	if got := readLog(t, log); got != want {
		t.Fatalf("adb invoked with %q, want %q", got, want)
	}

	c2, log2 := newFakeClient(t, "")
	addr2, err := c2.EnableWireless(ctx, 8888)
	if err != nil {
		t.Fatalf("EnableWireless(8888) error: %v", err)
	}
	if addr2 != "192.168.1.42:8888" {
		t.Fatalf("EnableWireless(8888) = %q, want %q", addr2, "192.168.1.42:8888")
	}
	want2 := "shell ip route\ntcpip 8888\nconnect 192.168.1.42:8888"
	if got := readLog(t, log2); got != want2 {
		t.Fatalf("adb invoked with %q, want %q", got, want2)
	}
}

func TestClientEnableWirelessConnectFails(t *testing.T) {
	t.Setenv("FAKE_ADB_CONNECT_FAIL", "1")
	c, _ := newFakeClient(t, "")
	if _, err := c.EnableWireless(context.Background(), 5555); err == nil {
		t.Fatal("EnableWireless() with failing connect expected error, got nil")
	}
}

func TestUITreeIsolatedFallback(t *testing.T) {
	t.Setenv("FAKE_ADB_FILE_DUMP", "1")
	c, log := newFakeClient(t, "")
	for range 2 {
		if _, err := c.UITree(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Split(readLog(t, log), "\n")
	if len(lines) != 8 || lines[1] == lines[5] {
		t.Fatalf("expected separate dump files: %v", lines)
	}
	for _, i := range []int{1, 5} {
		path := strings.TrimPrefix(lines[i], "shell uiautomator dump ")
		if lines[i+1] != "exec-out cat "+path || lines[i+2] != "shell rm -f "+path {
			t.Fatalf("wrong file cleanup: %v", lines)
		}
	}
}

func TestConnectRejectsNegativeResponse(t *testing.T) {
	t.Setenv("FAKE_ADB_NOT_CONNECTED", "1")
	c, _ := newFakeClient(t, "")
	if err := c.Connect(t.Context(), "192.168.1.42"); err == nil {
		t.Fatal("not connected reported as success")
	}
}
