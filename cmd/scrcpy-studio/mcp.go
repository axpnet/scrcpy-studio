// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/axpnet/scrcpy-studio/internal/adb"
	"github.com/axpnet/scrcpy-studio/internal/config"
	"github.com/axpnet/scrcpy-studio/internal/mcp"
)

type adbController struct {
	client *adb.Client
}

func (a *adbController) Devices(ctx context.Context) ([]mcp.Device, error) {
	devs, err := a.client.Devices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]mcp.Device, 0, len(devs))
	for _, d := range devs {
		out = append(out, mcp.Device{
			Serial:      d.Serial,
			State:       d.State,
			Model:       d.Model,
			Product:     d.Product,
			TransportID: d.TransportID,
		})
	}
	return out, nil
}

func (a *adbController) Screenshot(ctx context.Context) ([]byte, error) {
	return a.client.Screenshot(ctx)
}

func (a *adbController) UITree(ctx context.Context) ([]mcp.UIElement, error) {
	elems, err := a.client.UITree(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]mcp.UIElement, 0, len(elems))
	for _, e := range elems {
		out = append(out, mcp.UIElement{
			Text:        e.Text,
			ResourceID:  e.ResourceID,
			ContentDesc: e.ContentDesc,
			Class:       e.Class,
			Package:     e.Package,
			Clickable:   e.Clickable,
			Enabled:     e.Enabled,
			CenterX:     e.CenterX,
			CenterY:     e.CenterY,
		})
	}
	return out, nil
}

func (a *adbController) Tap(ctx context.Context, x, y int) error {
	return a.client.Tap(ctx, x, y)
}

func (a *adbController) Swipe(ctx context.Context, x1, y1, x2, y2, durationMs int) error {
	return a.client.Swipe(ctx, x1, y1, x2, y2, durationMs)
}

func (a *adbController) TypeText(ctx context.Context, text string) error {
	return a.client.TypeText(ctx, text)
}

func (a *adbController) KeyEvent(ctx context.Context, key string) error {
	return a.client.KeyEvent(ctx, key)
}

func (a *adbController) ListApps(ctx context.Context, thirdPartyOnly bool) ([]string, error) {
	return a.client.ListApps(ctx, thirdPartyOnly)
}

func (a *adbController) OpenApp(ctx context.Context, pkg string) error {
	return a.client.OpenApp(ctx, pkg)
}

func (a *adbController) OpenSettings(ctx context.Context, section string) error {
	return a.client.OpenSettings(ctx, section)
}

func (a *adbController) CurrentApp(ctx context.Context) (string, error) {
	return a.client.CurrentApp(ctx)
}

func runMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	readOnly := fs.Bool("read-only", false, "disable mutating tools (tap, swipe, type_text, press_key, open_app, open_settings)")
	serial := fs.String("serial", "", "target Android device serial (optional)")
	adbOverride := fs.String("adb", "", "override path to adb binary (optional)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "scrcpy-studio mcp: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	adbPath := *adbOverride
	if adbPath == "" {
		cfg := config.Load()
		if cfg.ADBPath != "" {
			adbPath = cfg.ADBPath
		} else {
			adbPath = resolveTools(cfg).ADBPath
		}
	}
	if adbPath == "" {
		fmt.Fprintln(os.Stderr, "scrcpy-studio mcp: adb not found (install adb or configure it in Settings)")
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := mcp.NewServer(&adbController{
		client: &adb.Client{
			ADBPath: adbPath,
			Serial:  *serial,
		},
	}, mcp.Options{
		ServerName:    "scrcpy-studio",
		ServerVersion: version,
		ReadOnly:      *readOnly,
	})

	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "scrcpy-studio mcp: %v\n", err)
		return 1
	}
	return 0
}
