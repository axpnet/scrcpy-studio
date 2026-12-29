// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

// Package mcp implements a minimal MCP (Model Context Protocol) server.
// It speaks JSON-RPC 2.0 as newline-delimited JSON over an io.Reader /
// io.Writer pair and exposes an Android device Controller as MCP tools,
// with zero external dependencies.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// protocolVersion is the MCP protocol revision implemented by this server.
const protocolVersion = "2024-11-05"

// JSON-RPC 2.0 error codes used by this server.
const (
	errCodeParseError     = -32700
	errCodeMethodNotFound = -32601
)

// defaultSwipeDurationMs is used by the swipe tool when duration_ms is omitted.
const defaultSwipeDurationMs = 300

// maxRequestLineBytes bounds a single newline-delimited JSON-RPC request so a
// client cannot make the server buffer an unbounded line in memory.
const maxRequestLineBytes = 4 << 20

var errRequestLineTooLong = fmt.Errorf("mcp: request line exceeds %d bytes", maxRequestLineBytes)

// Device describes one Android device visible to the controller.
type Device struct {
	Serial      string `json:"serial"`
	State       string `json:"state"`
	Model       string `json:"model,omitempty"`
	Product     string `json:"product,omitempty"`
	TransportID string `json:"transport_id,omitempty"`
}

// UIElement is one node of the on-device accessibility tree.
type UIElement struct {
	Text        string `json:"text,omitempty"`
	ResourceID  string `json:"resource_id,omitempty"`
	ContentDesc string `json:"content_desc,omitempty"`
	Class       string `json:"class,omitempty"`
	Package     string `json:"package,omitempty"`
	Clickable   bool   `json:"clickable"`
	Enabled     bool   `json:"enabled"`
	CenterX     int    `json:"center_x"`
	CenterY     int    `json:"center_y"`
}

// Controller abstracts the device backend so this package stays decoupled
// from internal/adb and compiles independently.
type Controller interface {
	Devices(ctx context.Context) ([]Device, error)
	Screenshot(ctx context.Context) ([]byte, error)
	UITree(ctx context.Context) ([]UIElement, error)
	Tap(ctx context.Context, x, y int) error
	Swipe(ctx context.Context, x1, y1, x2, y2, durationMs int) error
	TypeText(ctx context.Context, text string) error
	KeyEvent(ctx context.Context, key string) error
	ListApps(ctx context.Context, thirdPartyOnly bool) ([]string, error)
	OpenApp(ctx context.Context, pkg string) error
	OpenSettings(ctx context.Context, section string) error
	CurrentApp(ctx context.Context) (string, error)
}

// Options configures a Server.
type Options struct {
	ServerName    string
	ServerVersion string
	// ReadOnly disables every mutating tool.
	ReadOnly bool
}

// Server is an MCP server bound to a Controller.
type Server struct {
	ctrl  Controller
	opts  Options
	tools []tool
}

// NewServer creates a Server. Empty ServerName/ServerVersion fall back to
// sensible defaults.
func NewServer(ctrl Controller, opts Options) *Server {
	if opts.ServerName == "" {
		opts.ServerName = "scrcpy-studio"
	}
	if opts.ServerVersion == "" {
		opts.ServerVersion = "dev"
	}
	s := &Server{ctrl: ctrl, opts: opts}
	s.tools = s.buildTools()
	return s
}

// rpcRequest is a single incoming JSON-RPC 2.0 message. ID is a pointer so
// that notifications (messages without an id) can be told apart from requests.
type rpcRequest struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Method  string           `json:"method"`
	Params  json.RawMessage  `json:"params"`
}

// rpcError is the JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcResponse is a single outgoing JSON-RPC 2.0 message.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads newline-delimited JSON-RPC messages from r, dispatches them,
// and writes one response line per request to w. Notifications (messages
// without an id) produce no output. Serve returns nil on EOF and ctx.Err()
// if the context is canceled.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lines := make(chan []byte)
	readErr := make(chan error, 1)
	go func() {
		br := bufio.NewReader(r)
		for {
			line, err := readRequestLine(br, maxRequestLineBytes)
			if len(bytes.TrimSpace(line)) > 0 {
				select {
				case lines <- line:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				readErr <- err
				return
			}
		}
	}()

	bw := bufio.NewWriter(w)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readErr:
			if err == io.EOF {
				return nil
			}
			return err
		case line := <-lines:
			resp := s.dispatch(ctx, line)
			if resp == nil {
				continue
			}
			data, err := json.Marshal(resp)
			if err != nil {
				return fmt.Errorf("mcp: encode response: %w", err)
			}
			if _, err := bw.Write(data); err != nil {
				return err
			}
			if err := bw.WriteByte('\n'); err != nil {
				return err
			}
			if err := bw.Flush(); err != nil {
				return err
			}
		}
	}
}

// readRequestLine reads one newline-terminated line up to limit bytes. It
// returns errRequestLineTooLong instead of buffering beyond the limit.
func readRequestLine(br *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(line)+len(frag) > limit {
			return nil, errRequestLineTooLong
		}
		line = append(line, frag...)
		if err == bufio.ErrBufferFull {
			continue
		}
		return line, err
	}
}

// dispatch handles one request line. It returns nil for notifications and
// for unparseable lines it returns a -32700 error response.
func (s *Server) dispatch(ctx context.Context, line []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: errCodeParseError, Message: "parse error: " + err.Error()},
		}
	}
	if req.ID == nil {
		// Notification: never answered.
		return nil
	}
	resp := &rpcResponse{JSONRPC: "2.0", ID: *req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    s.opts.ServerName,
				"version": s.opts.ServerVersion,
			},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": s.toolList()}
	case "tools/call":
		resp.Result = s.callTool(ctx, req.Params)
	default:
		resp.Error = &rpcError{Code: errCodeMethodNotFound, Message: "method not found: " + req.Method}
	}
	return resp
}

// tool is one MCP tool definition plus its handler.
type tool struct {
	name        string
	description string
	mutating    bool
	schema      map[string]any
	call        func(ctx context.Context, args map[string]json.RawMessage) any
}

// toolList renders the tool definitions for tools/list.
func (s *Server) toolList() []map[string]any {
	out := make([]map[string]any, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, map[string]any{
			"name":        t.name,
			"description": t.description,
			"inputSchema": t.schema,
		})
	}
	return out
}

// callTool handles a tools/call request and always returns an MCP result
// object (argument and controller errors become isError results).
func (s *Server) callTool(ctx context.Context, params json.RawMessage) any {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return errorResult("invalid tools/call params: " + err.Error())
	}
	if p.Name == "" {
		return errorResult("invalid tools/call params: missing tool name")
	}
	var t *tool
	for i := range s.tools {
		if s.tools[i].name == p.Name {
			t = &s.tools[i]
			break
		}
	}
	if t == nil {
		return errorResult(fmt.Sprintf("unknown tool %q", p.Name))
	}
	if s.opts.ReadOnly && t.mutating {
		return errorResult(fmt.Sprintf("read-only mode: mutating tool %q is disabled", t.name))
	}
	args, err := parseArgs(p.Arguments)
	if err != nil {
		return errorResult(fmt.Sprintf("invalid arguments for tool %q: %v", t.name, err))
	}
	// Requests are served serially. Bound a stalled ADB operation.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return t.call(ctx, args)
}

// buildTools defines the tool table exposed via tools/list.
func (s *Server) buildTools() []tool {
	return []tool{
		{
			name:        "list_devices",
			description: "List the Android devices currently visible to the controller, with serial, state and model.",
			schema:      objSchema(nil, nil),
			call:        s.callListDevices,
		},
		{
			name:        "screenshot",
			description: "Take a screenshot of the device screen and return it as a base64-encoded PNG image.",
			schema:      objSchema(nil, nil),
			call:        s.callScreenshot,
		},
		{
			name:        "ui_tree",
			description: "Return the current on-screen UI element tree (accessibility nodes) as compact JSON.",
			schema:      objSchema(nil, nil),
			call:        s.callUITree,
		},
		{
			name:        "current_app",
			description: "Return the package name of the app currently in the foreground.",
			schema:      objSchema(nil, nil),
			call:        s.callCurrentApp,
		},
		{
			name:        "list_apps",
			description: "List the package names of the apps installed on the device.",
			schema: objSchema(map[string]any{
				"third_party_only": boolProp("When true, list only third-party (non-system) apps."),
			}, nil),
			call: s.callListApps,
		},
		{
			name:        "tap",
			description: "Tap the device screen at the given pixel coordinates.",
			mutating:    true,
			schema: objSchema(map[string]any{
				"x": intProp("Horizontal coordinate in pixels."),
				"y": intProp("Vertical coordinate in pixels."),
			}, []string{"x", "y"}),
			call: s.callTap,
		},
		{
			name:        "tap_text",
			description: "Find a UI element by its text or content description (case-insensitive) and tap its center. Clickable and enabled elements are preferred.",
			mutating:    true,
			schema: objSchema(map[string]any{
				"query": strProp("Text or content description to search for."),
				"exact": boolProp("When true, require an exact match instead of a substring match."),
			}, []string{"query"}),
			call: s.callTapText,
		},
		{
			name:        "swipe",
			description: "Perform a swipe gesture on the device screen from (x1, y1) to (x2, y2).",
			mutating:    true,
			schema: objSchema(map[string]any{
				"x1":          intProp("Start horizontal coordinate in pixels."),
				"y1":          intProp("Start vertical coordinate in pixels."),
				"x2":          intProp("End horizontal coordinate in pixels."),
				"y2":          intProp("End vertical coordinate in pixels."),
				"duration_ms": intProp("Swipe duration in milliseconds. Defaults to 300."),
			}, []string{"x1", "y1", "x2", "y2"}),
			call: s.callSwipe,
		},
		{
			name:        "type_text",
			description: "Type a text string into the currently focused input field.",
			mutating:    true,
			schema: objSchema(map[string]any{
				"text": strProp("The text to type."),
			}, []string{"text"}),
			call: s.callTypeText,
		},
		{
			name:        "press_key",
			description: "Send an Android key event (for example HOME, BACK, VOLUME_UP, ENTER).",
			mutating:    true,
			schema: objSchema(map[string]any{
				"key": strProp("The key event name, for example HOME, BACK or VOLUME_UP."),
			}, []string{"key"}),
			call: s.callPressKey,
		},
		{
			name:        "open_app",
			description: "Launch an installed app by its package name.",
			mutating:    true,
			schema: objSchema(map[string]any{
				"package": strProp("The app package name, for example com.android.settings."),
			}, []string{"package"}),
			call: s.callOpenApp,
		},
		{
			name:        "open_settings",
			description: "Open a section of the Android system settings (for example wifi, bluetooth, display).",
			mutating:    true,
			schema: objSchema(map[string]any{
				"section": strProp("The settings section to open, for example wifi or bluetooth."),
			}, []string{"section"}),
			call: s.callOpenSettings,
		},
	}
}

// callListDevices implements the list_devices tool.
func (s *Server) callListDevices(ctx context.Context, args map[string]json.RawMessage) any {
	devices, err := s.ctrl.Devices(ctx)
	if err != nil {
		return errorResult("list_devices failed: " + err.Error())
	}
	if devices == nil {
		devices = []Device{}
	}
	data, err := json.Marshal(devices)
	if err != nil {
		return errorResult("list_devices failed: " + err.Error())
	}
	return textResult(string(data))
}

// callScreenshot implements the screenshot tool.
func (s *Server) callScreenshot(ctx context.Context, args map[string]json.RawMessage) any {
	png, err := s.ctrl.Screenshot(ctx)
	if err != nil {
		return errorResult("screenshot failed: " + err.Error())
	}
	return imageResult(png)
}

// callUITree implements the ui_tree tool.
func (s *Server) callUITree(ctx context.Context, args map[string]json.RawMessage) any {
	elements, err := s.ctrl.UITree(ctx)
	if err != nil {
		return errorResult("ui_tree failed: " + err.Error())
	}
	if elements == nil {
		elements = []UIElement{}
	}
	data, err := json.Marshal(elements)
	if err != nil {
		return errorResult("ui_tree failed: " + err.Error())
	}
	return textResult(string(data))
}

// callCurrentApp implements the current_app tool.
func (s *Server) callCurrentApp(ctx context.Context, args map[string]json.RawMessage) any {
	pkg, err := s.ctrl.CurrentApp(ctx)
	if err != nil {
		return errorResult("current_app failed: " + err.Error())
	}
	if pkg == "" {
		pkg = "unknown"
	}
	return textResult(pkg)
}

// callListApps implements the list_apps tool.
func (s *Server) callListApps(ctx context.Context, args map[string]json.RawMessage) any {
	thirdPartyOnly, err := argBool(args, "third_party_only", false)
	if err != nil {
		return errorResult(err.Error())
	}
	apps, err := s.ctrl.ListApps(ctx, thirdPartyOnly)
	if err != nil {
		return errorResult("list_apps failed: " + err.Error())
	}
	if len(apps) == 0 {
		return textResult("no apps found")
	}
	return textResult(strings.Join(apps, "\n"))
}

// callTap implements the tap tool.
func (s *Server) callTap(ctx context.Context, args map[string]json.RawMessage) any {
	x, err := argInt(args, "x", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	y, err := argInt(args, "y", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.Tap(ctx, x, y); err != nil {
		return errorResult("tap failed: " + err.Error())
	}
	return textResult(fmt.Sprintf("tapped at (%d, %d)", x, y))
}

// callTapText implements the tap_text tool.
func (s *Server) callTapText(ctx context.Context, args map[string]json.RawMessage) any {
	query, err := argString(args, "query", true)
	if err != nil {
		return errorResult(err.Error())
	}
	if query == "" {
		return errorResult(`argument "query" must not be empty`)
	}
	exact, err := argBool(args, "exact", false)
	if err != nil {
		return errorResult(err.Error())
	}
	elements, err := s.ctrl.UITree(ctx)
	if err != nil {
		return errorResult("tap_text failed: " + err.Error())
	}
	q := strings.ToLower(query)
	var matches []UIElement
	for _, el := range elements {
		text := strings.ToLower(el.Text)
		desc := strings.ToLower(el.ContentDesc)
		if exact {
			if text == q || desc == q {
				matches = append(matches, el)
			}
		} else if strings.Contains(text, q) || strings.Contains(desc, q) {
			matches = append(matches, el)
		}
	}
	if len(matches) == 0 {
		return errorResult(fmt.Sprintf("no UI element matches %q", query))
	}
	// Prefer clickable and enabled elements.
	sort.SliceStable(matches, func(i, j int) bool {
		return tapScore(matches[i]) > tapScore(matches[j])
	})
	target := matches[0]
	if err := s.ctrl.Tap(ctx, target.CenterX, target.CenterY); err != nil {
		return errorResult("tap_text failed: " + err.Error())
	}
	label := target.Text
	if label == "" {
		label = target.ContentDesc
	}
	return textResult(fmt.Sprintf("tapped %q at (%d, %d)", label, target.CenterX, target.CenterY))
}

// tapScore ranks UI elements for tap_text: clickable and enabled first.
func tapScore(el UIElement) int {
	if el.Clickable && el.Enabled {
		return 2
	}
	if el.Clickable {
		return 1
	}
	return 0
}

// callSwipe implements the swipe tool.
func (s *Server) callSwipe(ctx context.Context, args map[string]json.RawMessage) any {
	x1, err := argInt(args, "x1", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	y1, err := argInt(args, "y1", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	x2, err := argInt(args, "x2", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	y2, err := argInt(args, "y2", true, 0)
	if err != nil {
		return errorResult(err.Error())
	}
	durationMs, err := argInt(args, "duration_ms", false, defaultSwipeDurationMs)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.Swipe(ctx, x1, y1, x2, y2, durationMs); err != nil {
		return errorResult("swipe failed: " + err.Error())
	}
	return textResult(fmt.Sprintf("swiped from (%d, %d) to (%d, %d) in %d ms", x1, y1, x2, y2, durationMs))
}

// callTypeText implements the type_text tool.
func (s *Server) callTypeText(ctx context.Context, args map[string]json.RawMessage) any {
	text, err := argString(args, "text", true)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.TypeText(ctx, text); err != nil {
		return errorResult("type_text failed: " + err.Error())
	}
	return textResult(fmt.Sprintf("typed %d characters", len(text)))
}

// callPressKey implements the press_key tool.
func (s *Server) callPressKey(ctx context.Context, args map[string]json.RawMessage) any {
	key, err := argString(args, "key", true)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.KeyEvent(ctx, key); err != nil {
		return errorResult("press_key failed: " + err.Error())
	}
	return textResult("pressed " + key)
}

// callOpenApp implements the open_app tool.
func (s *Server) callOpenApp(ctx context.Context, args map[string]json.RawMessage) any {
	pkg, err := argString(args, "package", true)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.OpenApp(ctx, pkg); err != nil {
		return errorResult("open_app failed: " + err.Error())
	}
	return textResult("opened " + pkg)
}

// callOpenSettings implements the open_settings tool.
func (s *Server) callOpenSettings(ctx context.Context, args map[string]json.RawMessage) any {
	section, err := argString(args, "section", true)
	if err != nil {
		return errorResult(err.Error())
	}
	if err := s.ctrl.OpenSettings(ctx, section); err != nil {
		return errorResult("open_settings failed: " + err.Error())
	}
	return textResult("opened settings section " + section)
}

// textResult builds a successful MCP tool result with one text content item.
func textResult(text string) map[string]any {
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}},
		"isError": false,
	}
}

// errorResult builds an MCP tool result with isError set to true.
func errorResult(msg string) map[string]any {
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": msg}},
		"isError": true,
	}
}

// imageResult builds a successful MCP tool result with one base64 PNG image.
func imageResult(png []byte) map[string]any {
	return map[string]any{
		"content": []any{map[string]any{
			"type":     "image",
			"data":     base64.StdEncoding.EncodeToString(png),
			"mimeType": "image/png",
		}},
		"isError": false,
	}
}

// parseArgs decodes the arguments object of a tools/call request. Missing or
// null arguments decode to an empty map.
func parseArgs(raw json.RawMessage) (map[string]json.RawMessage, error) {
	args := map[string]json.RawMessage{}
	if len(raw) == 0 || string(raw) == "null" {
		return args, nil
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	return args, nil
}

// argString reads a string argument.
func argString(args map[string]json.RawMessage, key string, required bool) (string, error) {
	raw, ok := args[key]
	if !ok || string(raw) == "null" {
		if required {
			return "", fmt.Errorf("missing required argument %q", key)
		}
		return "", nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("argument %q must be a string", key)
	}
	return v, nil
}

// argInt reads an integer argument. Non-required missing arguments return def.
func argInt(args map[string]json.RawMessage, key string, required bool, def int) (int, error) {
	raw, ok := args[key]
	if !ok || string(raw) == "null" {
		if required {
			return 0, fmt.Errorf("missing required argument %q", key)
		}
		return def, nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil || f != float64(int(f)) {
		return 0, fmt.Errorf("argument %q must be an integer", key)
	}
	return int(f), nil
}

// argBool reads a boolean argument, defaulting to def when absent.
func argBool(args map[string]json.RawMessage, key string, def bool) (bool, error) {
	raw, ok := args[key]
	if !ok || string(raw) == "null" {
		return def, nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, fmt.Errorf("argument %q must be a boolean", key)
	}
	return v, nil
}

// objSchema builds a JSON Schema object with the given properties and
// required keys.
func objSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// intProp builds an integer schema property.
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

// strProp builds a string schema property.
func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// boolProp builds a boolean schema property.
func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
