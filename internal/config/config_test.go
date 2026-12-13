// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("UserConfigDir ignores XDG_CONFIG_HOME/AppData on darwin")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir) // Windows: os.UserConfigDir reads %APPDATA%

	want := Config{ScrcpyPath: "/opt/scrcpy/scrcpy", ADBPath: "/opt/scrcpy/adb"}
	if err := Save(want); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scrcpy-studio", "config.json")); err != nil {
		t.Fatalf("expected config file: %v", err)
	}
	if got := Load(); got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadMissingReturnsEmpty(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("UserConfigDir ignores XDG_CONFIG_HOME/AppData on darwin")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if got := Load(); got != (Config{}) {
		t.Fatalf("Load() with no file = %+v, want zero Config", got)
	}
}
