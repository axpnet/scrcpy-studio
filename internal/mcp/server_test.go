// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// fakePNG stands in for a real screenshot: a PNG magic header plus payload.
var fakePNG = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x01, 0x02, 0x03}

// mockController is an in-memory Controller implementation that records
// every mutating call for assertions.
type mockController struct {
	mu             sync.Mutex
	devices        []Device
	screenshotPNG  []byte
	uiTree         []UIElement
	apps           []string
	currentApp     string
	err            error
	taps           [][2]int
	swipes         [][5]int
	typed          []string
	keys           []string
	openedApps     []string
	openedSettings []string
	thirdPartyOnly []bool
}

func newMockController() *mockController {
	return &mockController{
		devices: []Device{
			{Serial: "emulator-5554", State: "device", Model: "sdk_gphone64_arm64", Product: "emu64a"},
		},
		screenshotPNG: fakePNG,
		uiTree: []UIElement{
			{Text: "Settings help", Clickable: false, Enabled: true, CenterX: 300, CenterY: 400},
			{Text: "Settings", Clickable: true, Enabled: true, CenterX: 100, CenterY: 200},
			{ContentDesc: "Search", Clickable: true, Enabled: true, CenterX: 50, CenterY: 60},
		},
		apps:       []string{"com.example.one", "com.example.two"},
		currentApp: "com.example.one",
	}
}

func (m *mockController) Devices(ctx context.Context) ([]Device, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.devices, nil
}

func (m *mockController) Screenshot(ctx context.Context) ([]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.screenshotPNG, nil
}

func (m *mockController) UITree(ctx context.Context) ([]UIElement, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.uiTree, nil
}

func (m *mockController) Tap(ctx context.Context, x, y int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.taps = append(m.taps, [2]int{x, y})
	return nil
}

func (m *mockController) Swipe(ctx context.Context, x1, y1, x2, y2, durationMs int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.swipes = append(m.swipes, [5]int{x1, y1, x2, y2, durationMs})
	return nil
}

func (m *mockController) TypeText(ctx context.Context, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.typed = append(m.typed, text)
	return nil
}

func (m *mockController) KeyEvent(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.keys = append(m.keys, key)
	return nil
}

func (m *mockController) ListApps(ctx context.Context, thirdPartyOnly bool) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	m.thirdPartyOnly = append(m.thirdPartyOnly, thirdPartyOnly)
	return m.apps, nil
}

func (m *mockController) OpenApp(ctx context.Context, pkg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.openedApps = append(m.openedApps, pkg)
	return nil
}

func (m *mockController) OpenSettings(ctx context.Context, section string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.openedSettings = append(m.openedSettings, section)
	return nil
}

func (m *mockController) CurrentApp(ctx context.Context) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.currentApp, nil
}

// serve runs the server over the given input and returns the parsed response
// lines in order.
func serve(t *testing.T, ctrl Controller, opts Options, input string) []map[string]json.RawMessage {
	t.Helper()
	var out bytes.Buffer
	srv := NewServer(ctrl, opts)
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve returned error: %v", err)
	}
	var resps []map[string]json.RawMessage
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("response line is not valid JSON %q: %v", line, err)
		}
		resps = append(resps, m)
	}
	return resps
}

// call sends a single request line and expects exactly one response.
func call(t *testing.T, ctrl Controller, opts Options, req string) map[string]json.RawMessage {
	t.Helper()
	resps := serve(t, ctrl, opts, req+"\n")
	if len(resps) != 1 {
		t.Fatalf("expected 1 response, got %d", len(resps))
	}
	return resps[0]
}

// callTool invokes a tool through tools/call and returns the result object.
func callTool(t *testing.T, ctrl Controller, opts Options, name, args string) map[string]any {
	t.Helper()
	req := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)
	return resultOf(t, call(t, ctrl, opts, req))
}

// resultOf extracts the result object from a response.
func resultOf(t *testing.T, resp map[string]json.RawMessage) map[string]any {
	t.Helper()
	raw, ok := resp["result"]
	if !ok {
		t.Fatalf("response has no result: %v", resp)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("result is not a JSON object: %v", err)
	}
	return m
}

// contentText returns the text of the first content item of a tool result.
func contentText(t *testing.T, res map[string]any) string {
	t.Helper()
	content, ok := res["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("result has no content: %v", res)
	}
	item, ok := content[0].(map[string]any)
	if !ok {
		t.Fatalf("content item is not an object: %v", content[0])
	}
	text, _ := item["text"].(string)
	return text
}

// isErrorFlag returns the isError flag of a tool result.
func isErrorFlag(t *testing.T, res map[string]any) bool {
	t.Helper()
	v, _ := res["isError"].(bool)
	return v
}

func TestInitialize(t *testing.T) {
	resp := call(t, newMockController(), Options{ServerName: "scrcpy-studio", ServerVersion: "1.2.3"},
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	res := resultOf(t, resp)
	if res["protocolVersion"] != "2024-11-05" {
		t.Fatalf("unexpected protocolVersion: %v", res["protocolVersion"])
	}
	caps, ok := res["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities missing or not an object: %v", res)
	}
	if _, ok := caps["tools"]; !ok {
		t.Fatalf("capabilities.tools missing: %v", caps)
	}
	info, ok := res["serverInfo"].(map[string]any)
	if !ok || info["name"] != "scrcpy-studio" || info["version"] != "1.2.3" {
		t.Fatalf("unexpected serverInfo: %v", res["serverInfo"])
	}
}

func TestPing(t *testing.T) {
	resp := call(t, newMockController(), Options{}, `{"jsonrpc":"2.0","id":"ping-1","method":"ping"}`)
	res := resultOf(t, resp)
	if len(res) != 0 {
		t.Fatalf("ping result should be an empty object, got %v", res)
	}
	if string(resp["id"]) != `"ping-1"` {
		t.Fatalf("string id not echoed: %s", resp["id"])
	}
}

func TestNotificationProducesNoOutput(t *testing.T) {
	input := `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1,"reason":"x"}}` + "\n"
	resps := serve(t, newMockController(), Options{}, input)
	if len(resps) != 0 {
		t.Fatalf("expected no responses for notifications, got %d", len(resps))
	}
}

func TestToolsList(t *testing.T) {
	resp := call(t, newMockController(), Options{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	res := resultOf(t, resp)
	toolsRaw, ok := res["tools"].([]any)
	if !ok {
		t.Fatalf("tools missing or not an array: %v", res)
	}
	want := []string{
		"list_devices", "screenshot", "ui_tree", "current_app", "list_apps",
		"tap", "tap_text", "swipe", "type_text", "press_key", "open_app", "open_settings",
	}
	if len(toolsRaw) != len(want) {
		t.Fatalf("expected %d tools, got %d", len(want), len(toolsRaw))
	}
	for i, w := range want {
		m, ok := toolsRaw[i].(map[string]any)
		if !ok {
			t.Fatalf("tool %d is not an object", i)
		}
		if m["name"] != w {
			t.Fatalf("tool %d: expected name %q, got %v", i, w, m["name"])
		}
		if desc, _ := m["description"].(string); desc == "" {
			t.Fatalf("tool %q has no description", w)
		}
		schema, ok := m["inputSchema"].(map[string]any)
		if !ok || schema["type"] != "object" {
			t.Fatalf("tool %q has no valid inputSchema object: %v", w, m["inputSchema"])
		}
	}
}

func TestScreenshot(t *testing.T) {
	res := callTool(t, newMockController(), Options{}, "screenshot", `{}`)
	if isErrorFlag(t, res) {
		t.Fatalf("screenshot returned error: %v", res)
	}
	content := res["content"].([]any)
	item := content[0].(map[string]any)
	if item["type"] != "image" {
		t.Fatalf("expected image content, got %v", item["type"])
	}
	if item["mimeType"] != "image/png" {
		t.Fatalf("expected mimeType image/png, got %v", item["mimeType"])
	}
	data, err := base64.StdEncoding.DecodeString(item["data"].(string))
	if err != nil {
		t.Fatalf("image data is not valid base64: %v", err)
	}
	if !bytes.Equal(data, fakePNG) {
		t.Fatalf("decoded image does not match controller output: %v", data)
	}
}

func TestUITree(t *testing.T) {
	ctrl := newMockController()
	res := callTool(t, ctrl, Options{}, "ui_tree", `{}`)
	if isErrorFlag(t, res) {
		t.Fatalf("ui_tree returned error: %v", res)
	}
	var elements []UIElement
	if err := json.Unmarshal([]byte(contentText(t, res)), &elements); err != nil {
		t.Fatalf("ui_tree text is not valid JSON: %v", err)
	}
	if len(elements) != len(ctrl.uiTree) {
		t.Fatalf("expected %d elements, got %d", len(ctrl.uiTree), len(elements))
	}
	if elements[1].Text != "Settings" || elements[1].CenterX != 100 || elements[1].CenterY != 200 {
		t.Fatalf("unexpected element: %+v", elements[1])
	}
}

func TestCurrentAppAndListApps(t *testing.T) {
	ctrl := newMockController()
	res := callTool(t, ctrl, Options{}, "current_app", `{}`)
	if isErrorFlag(t, res) || contentText(t, res) != "com.example.one" {
		t.Fatalf("unexpected current_app result: %v", res)
	}
	res = callTool(t, ctrl, Options{}, "list_apps", `{"third_party_only":true}`)
	if isErrorFlag(t, res) {
		t.Fatalf("list_apps returned error: %v", res)
	}
	if text := contentText(t, res); text != "com.example.one\ncom.example.two" {
		t.Fatalf("unexpected list_apps text: %q", text)
	}
	if len(ctrl.thirdPartyOnly) != 1 || !ctrl.thirdPartyOnly[0] {
		t.Fatalf("third_party_only not forwarded: %v", ctrl.thirdPartyOnly)
	}
}

func TestTap(t *testing.T) {
	ctrl := newMockController()
	res := callTool(t, ctrl, Options{}, "tap", `{"x":10,"y":20}`)
	if isErrorFlag(t, res) {
		t.Fatalf("tap returned error: %v", res)
	}
	if len(ctrl.taps) != 1 || ctrl.taps[0] != [2]int{10, 20} {
		t.Fatalf("tap not recorded: %v", ctrl.taps)
	}
	// Missing required argument -> isError result.
	res = callTool(t, ctrl, Options{}, "tap", `{"x":10}`)
	if !isErrorFlag(t, res) {
		t.Fatalf("expected isError for missing y, got %v", res)
	}
	// Wrong type -> isError result.
	res = callTool(t, ctrl, Options{}, "tap", `{"x":"a","y":20}`)
	if !isErrorFlag(t, res) {
		t.Fatalf("expected isError for non-integer x, got %v", res)
	}
}

func TestTapText(t *testing.T) {
	t.Run("exact match case-insensitive", func(t *testing.T) {
		ctrl := newMockController()
		res := callTool(t, ctrl, Options{}, "tap_text", `{"query":"SETTINGS","exact":true}`)
		if isErrorFlag(t, res) {
			t.Fatalf("tap_text returned error: %v", res)
		}
		if len(ctrl.taps) != 1 || ctrl.taps[0] != [2]int{100, 200} {
			t.Fatalf("expected tap at (100, 200), got %v", ctrl.taps)
		}
	})
	t.Run("partial match prefers clickable and enabled", func(t *testing.T) {
		ctrl := newMockController()
		// "sett" matches both "Settings help" (not clickable, listed first)
		// and "Settings" (clickable and enabled).
		res := callTool(t, ctrl, Options{}, "tap_text", `{"query":"sett"}`)
		if isErrorFlag(t, res) {
			t.Fatalf("tap_text returned error: %v", res)
		}
		if len(ctrl.taps) != 1 || ctrl.taps[0] != [2]int{100, 200} {
			t.Fatalf("expected tap at (100, 200), got %v", ctrl.taps)
		}
	})
	t.Run("content_desc match", func(t *testing.T) {
		ctrl := newMockController()
		res := callTool(t, ctrl, Options{}, "tap_text", `{"query":"search"}`)
		if isErrorFlag(t, res) {
			t.Fatalf("tap_text returned error: %v", res)
		}
		if len(ctrl.taps) != 1 || ctrl.taps[0] != [2]int{50, 60} {
			t.Fatalf("expected tap at (50, 60), got %v", ctrl.taps)
		}
	})
	t.Run("not found", func(t *testing.T) {
		ctrl := newMockController()
		res := callTool(t, ctrl, Options{}, "tap_text", `{"query":"nonexistent"}`)
		if !isErrorFlag(t, res) {
			t.Fatalf("expected isError for unknown query, got %v", res)
		}
		if !strings.Contains(contentText(t, res), "nonexistent") {
			t.Fatalf("error message should mention the query: %v", res)
		}
		if len(ctrl.taps) != 0 {
			t.Fatalf("no tap should have been recorded, got %v", ctrl.taps)
		}
	})
}

func TestMutatingTools(t *testing.T) {
	ctrl := newMockController()

	res := callTool(t, ctrl, Options{}, "swipe", `{"x1":1,"y1":2,"x2":3,"y2":4,"duration_ms":150}`)
	if isErrorFlag(t, res) {
		t.Fatalf("swipe returned error: %v", res)
	}
	if len(ctrl.swipes) != 1 || ctrl.swipes[0] != [5]int{1, 2, 3, 4, 150} {
		t.Fatalf("swipe not recorded: %v", ctrl.swipes)
	}

	res = callTool(t, ctrl, Options{}, "swipe", `{"x1":1,"y1":2,"x2":3,"y2":4}`)
	if isErrorFlag(t, res) {
		t.Fatalf("swipe returned error: %v", res)
	}
	if ctrl.swipes[1][4] != defaultSwipeDurationMs {
		t.Fatalf("default duration not applied: %v", ctrl.swipes[1])
	}

	if res = callTool(t, ctrl, Options{}, "type_text", `{"text":"hello"}`); isErrorFlag(t, res) {
		t.Fatalf("type_text returned error: %v", res)
	}
	if res = callTool(t, ctrl, Options{}, "press_key", `{"key":"BACK"}`); isErrorFlag(t, res) {
		t.Fatalf("press_key returned error: %v", res)
	}
	if res = callTool(t, ctrl, Options{}, "open_app", `{"package":"com.example.two"}`); isErrorFlag(t, res) {
		t.Fatalf("open_app returned error: %v", res)
	}
	if res = callTool(t, ctrl, Options{}, "open_settings", `{"section":"wifi"}`); isErrorFlag(t, res) {
		t.Fatalf("open_settings returned error: %v", res)
	}

	if len(ctrl.typed) != 1 || ctrl.typed[0] != "hello" {
		t.Fatalf("type_text not recorded: %v", ctrl.typed)
	}
	if len(ctrl.keys) != 1 || ctrl.keys[0] != "BACK" {
		t.Fatalf("press_key not recorded: %v", ctrl.keys)
	}
	if len(ctrl.openedApps) != 1 || ctrl.openedApps[0] != "com.example.two" {
		t.Fatalf("open_app not recorded: %v", ctrl.openedApps)
	}
	if len(ctrl.openedSettings) != 1 || ctrl.openedSettings[0] != "wifi" {
		t.Fatalf("open_settings not recorded: %v", ctrl.openedSettings)
	}
}

func TestReadOnlyMode(t *testing.T) {
	ctrl := newMockController()
	opts := Options{ReadOnly: true}

	mutating := map[string]string{
		"tap":           `{"x":1,"y":2}`,
		"tap_text":      `{"query":"settings"}`,
		"swipe":         `{"x1":1,"y1":2,"x2":3,"y2":4}`,
		"type_text":     `{"text":"hi"}`,
		"press_key":     `{"key":"BACK"}`,
		"open_app":      `{"package":"com.example.two"}`,
		"open_settings": `{"section":"wifi"}`,
	}
	for name, args := range mutating {
		res := callTool(t, ctrl, opts, name, args)
		if !isErrorFlag(t, res) {
			t.Fatalf("read-only mode: tool %q should return isError, got %v", name, res)
		}
		if msg := contentText(t, res); !strings.Contains(msg, "read-only mode") || !strings.Contains(msg, name) {
			t.Fatalf("read-only mode: unexpected message for %q: %q", name, msg)
		}
	}

	readOnly := map[string]string{
		"list_devices": "{}",
		"screenshot":   "{}",
		"ui_tree":      "{}",
		"current_app":  "{}",
		"list_apps":    `{"third_party_only":false}`,
	}
	for name, args := range readOnly {
		res := callTool(t, ctrl, opts, name, args)
		if isErrorFlag(t, res) {
			t.Fatalf("read-only mode: tool %q should be allowed, got %v", name, res)
		}
	}

	if len(ctrl.taps) != 0 || len(ctrl.swipes) != 0 || len(ctrl.typed) != 0 ||
		len(ctrl.keys) != 0 || len(ctrl.openedApps) != 0 || len(ctrl.openedSettings) != 0 {
		t.Fatalf("read-only mode: mutating calls reached the controller: %+v", ctrl)
	}
}

func TestUnknownMethod(t *testing.T) {
	resp := call(t, newMockController(), Options{}, `{"jsonrpc":"2.0","id":7,"method":"bogus/method"}`)
	rawErr, ok := resp["error"]
	if !ok {
		t.Fatalf("expected error object, got %v", resp)
	}
	var rpcErr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rawErr, &rpcErr); err != nil {
		t.Fatalf("error is not an object: %v", err)
	}
	if rpcErr.Code != -32601 {
		t.Fatalf("expected code -32601, got %d", rpcErr.Code)
	}
	if string(resp["id"]) != "7" {
		t.Fatalf("id not echoed: %s", resp["id"])
	}
}

func TestOversizedRequestLine(t *testing.T) {
	ctrl := newMockController()
	srv := NewServer(ctrl, Options{})
	input := strings.Repeat("x", (4<<20)+1) + "\n"
	var out bytes.Buffer
	err := srv.Serve(context.Background(), strings.NewReader(input), &out)
	if err == nil || !strings.Contains(err.Error(), "request line exceeds") {
		t.Fatalf("Serve error = %v, want an oversized request line error", err)
	}
	if out.Len() != 0 {
		t.Fatalf("Serve wrote %q, want no output", out.String())
	}
}

func TestInvalidJSON(t *testing.T) {
	resp := call(t, newMockController(), Options{}, `{this is not json`)
	rawErr, ok := resp["error"]
	if !ok {
		t.Fatalf("expected error object, got %v", resp)
	}
	var rpcErr struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rawErr, &rpcErr); err != nil {
		t.Fatalf("error is not an object: %v", err)
	}
	if rpcErr.Code != -32700 {
		t.Fatalf("expected code -32700, got %d", rpcErr.Code)
	}
	if string(resp["id"]) != "null" {
		t.Fatalf("id should be null for parse errors, got %s", resp["id"])
	}
}

func TestControllerError(t *testing.T) {
	ctrl := newMockController()
	ctrl.err = errors.New("device offline")
	res := callTool(t, ctrl, Options{}, "list_devices", `{}`)
	if !isErrorFlag(t, res) {
		t.Fatalf("expected isError when controller fails, got %v", res)
	}
	if msg := contentText(t, res); !strings.Contains(msg, "device offline") {
		t.Fatalf("error message should include the controller error: %q", msg)
	}
}

func TestUnknownTool(t *testing.T) {
	res := callTool(t, newMockController(), Options{}, "does_not_exist", `{}`)
	if !isErrorFlag(t, res) {
		t.Fatalf("expected isError for unknown tool, got %v", res)
	}
	if msg := contentText(t, res); !strings.Contains(msg, "unknown tool") {
		t.Fatalf("unexpected message: %q", msg)
	}
}

type deadlineController struct {
	*mockController
	bounded bool
}

func (c *deadlineController) Devices(ctx context.Context) ([]Device, error) {
	_, c.bounded = ctx.Deadline()
	return nil, nil
}

func TestToolCallHasDeadline(t *testing.T) {
	c := &deadlineController{mockController: newMockController()}
	NewServer(c, Options{}).callTool(context.Background(), json.RawMessage(`{"name":"list_devices"}`))
	if !c.bounded {
		t.Fatal("ADB call has no deadline")
	}
}
