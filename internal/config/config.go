// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	ScrcpyPath string `json:"scrcpy_path"`
	ADBPath    string `json:"adb_path"`
	Language   string `json:"language,omitempty"`
	Theme      string `json:"theme,omitempty"`
}

// NormalizeLanguage returns s when it is a supported language code
// ("auto", "en", "it", "es", "fr", "de", "pt", "zh"), otherwise "auto".
// The empty string is included in the "otherwise" case.
func NormalizeLanguage(s string) string {
	switch s {
	case "auto", "en", "it", "es", "fr", "de", "pt", "zh":
		return s
	default:
		return "auto"
	}
}

// NormalizeTheme returns s when it is a supported theme mode
// ("auto", "dark", "light"), otherwise "auto".
// The empty string is included in the "otherwise" case.
func NormalizeTheme(s string) string {
	switch s {
	case "auto", "dark", "light":
		return s
	default:
		return "auto"
	}
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "scrcpy-studio"), nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load() Config {
	path, err := Path()
	if err != nil {
		return Config{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}
	}
	cfg.Language = NormalizeLanguage(cfg.Language)
	cfg.Theme = NormalizeTheme(cfg.Theme)
	return cfg
}

func Save(cfg Config) error {
	cfg.Language = NormalizeLanguage(cfg.Language)
	cfg.Theme = NormalizeTheme(cfg.Theme)
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	// Publish only complete JSON, even if the write fails or MCP reads concurrently.
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(data, '\n'))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
