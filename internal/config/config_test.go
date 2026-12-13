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

	want := Config{ScrcpyPath: "/opt/scrcpy/scrcpy", ADBPath: "/opt/scrcpy/adb", Language: "auto", Theme: "auto"}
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

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"":        "auto",
		"auto":    "auto",
		"en":      "en",
		"it":      "it",
		"es":      "es",
		"fr":      "fr",
		"de":      "de",
		"pt":      "pt",
		"zh":      "zh",
		"EN":      "auto",
		"  fr  ":  "auto",
		"ru":      "auto",
		"english": "auto",
		"auto-IT": "auto",
	}
	for in, want := range cases {
		if got := NormalizeLanguage(in); got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeTheme(t *testing.T) {
	cases := map[string]string{
		"":        "auto",
		"auto":    "auto",
		"dark":    "dark",
		"light":   "light",
		"DARK":    "auto",
		" light ": "auto",
		"blue":    "auto",
		"system":  "auto",
	}
	for in, want := range cases {
		if got := NormalizeTheme(in); got != want {
			t.Errorf("NormalizeTheme(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveLoadRoundTripWithLanguageAndTheme(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("UserConfigDir ignores XDG_CONFIG_HOME/AppData on darwin")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir) // Windows: os.UserConfigDir reads %APPDATA%

	want := Config{
		ScrcpyPath: "/opt/scrcpy/scrcpy",
		ADBPath:    "/opt/scrcpy/adb",
		Language:   "it",
		Theme:      "dark",
	}
	if err := Save(want); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	if got := Load(); got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadLegacyConfigNormalizesDefaults(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("UserConfigDir ignores XDG_CONFIG_HOME/AppData on darwin")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)

	cfgDir := filepath.Join(dir, "scrcpy-studio")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	legacy := `{"scrcpy_path":"/opt/scrcpy/scrcpy","adb_path":"/opt/scrcpy/adb"}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(legacy), 0o644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	got := Load()
	if got.Language != "auto" || got.Theme != "auto" {
		t.Fatalf("Load() Language/Theme = %q/%q, want auto/auto", got.Language, got.Theme)
	}
	if got.ScrcpyPath != "/opt/scrcpy/scrcpy" || got.ADBPath != "/opt/scrcpy/adb" {
		t.Fatalf("Load() paths = %+v", got)
	}
}

func TestLoadInvalidLanguageAndThemeNormalizes(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("UserConfigDir ignores XDG_CONFIG_HOME/AppData on darwin")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)

	cfgDir := filepath.Join(dir, "scrcpy-studio")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	bad := `{"language":"klingon","theme":"sepia"}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(bad), 0o644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	got := Load()
	if got.Language != "auto" || got.Theme != "auto" {
		t.Fatalf("Load() Language/Theme = %q/%q, want auto/auto", got.Language, got.Theme)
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
