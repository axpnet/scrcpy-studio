// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package i18n

import "testing"

// concreteLangs lists the real language codes that must have a full bundle.
var concreteLangs = []string{"en", "it", "es", "fr", "de", "pt", "zh"}

func TestSupported(t *testing.T) {
	want := []Lang{
		{Code: "auto", Name: "Auto"},
		{Code: "en", Name: "English"},
		{Code: "it", Name: "Italiano"},
		{Code: "es", Name: "Español"},
		{Code: "fr", Name: "Français"},
		{Code: "de", Name: "Deutsch"},
		{Code: "pt", Name: "Português"},
		{Code: "zh", Name: "简体中文"},
	}
	got := Supported()
	if len(got) != len(want) {
		t.Fatalf("Supported() returned %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Supported()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTranslationsComplete(t *testing.T) {
	en := translations["en"]
	if len(en) == 0 {
		t.Fatal("english bundle is empty")
	}
	for _, code := range concreteLangs {
		msgs, ok := translations[code]
		if !ok {
			t.Errorf("missing translations for language %q", code)
			continue
		}
		for key := range en {
			got, ok := msgs[key]
			if !ok {
				t.Errorf("language %q: missing key %q", code, key)
			} else if got == "" {
				t.Errorf("language %q: empty value for key %q", code, key)
			}
		}
		for key := range msgs {
			if _, ok := en[key]; !ok {
				t.Errorf("language %q: orphan key %q not present in en", code, key)
			}
		}
	}
}

func TestDetectSystemLang(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"italian from LANG", map[string]string{"LANG": "it_IT.UTF-8"}, "it"},
		{"chinese from LANG", map[string]string{"LANG": "zh_CN.UTF-8"}, "zh"},
		{"dash separator", map[string]string{"LANG": "pt-BR"}, "pt"},
		{"lc_all wins over lang", map[string]string{"LC_ALL": "es_ES.UTF-8", "LANG": "it_IT.UTF-8"}, "es"},
		{"lc_messages before lang", map[string]string{"LC_MESSAGES": "fr_FR.UTF-8", "LANG": "it_IT.UTF-8"}, "fr"},
		{"language variable fallback", map[string]string{"LANGUAGE": "de_DE.UTF-8"}, "de"},
		{"language priority list", map[string]string{"LANGUAGE": "ja:it:en"}, "it"},
		{"c locale falls back to en", map[string]string{"LC_ALL": "C", "LANG": "POSIX"}, "en"},
		{"unsupported falls back to en", map[string]string{"LANG": "ja_JP.UTF-8"}, "en"},
		{"empty env falls back to en", map[string]string{}, "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := DetectSystemLang(); got != tt.want {
				t.Errorf("DetectSystemLang() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNew(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LANG", "it_IT.UTF-8")

	tests := []struct {
		name string
		code string
		want string
	}{
		{"empty uses system lang", "", "it"},
		{"auto uses system lang", "auto", "it"},
		{"explicit code", "fr", "fr"},
		{"uppercase normalized", "ZH", "zh"},
		{"region suffix stripped", "pt-BR", "pt"},
		{"unknown falls back to en", "xx", "en"},
		{"unsupported locale falls back to en", "klingon", "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := New(tt.code).Code(); got != tt.want {
				t.Errorf("New(%q).Code() = %q, want %q", tt.code, got, tt.want)
			}
		})
	}
}

func TestSessionStatusMessages(t *testing.T) {
	for _, code := range concreteLangs {
		b := New(code)
		for _, key := range []string{"status.scrcpy_not_found", "status.session_active", "status.session_stopped"} {
			if got := b.T(key); got == "" || got == key {
				t.Errorf("language %q: T(%q) = %q, want a translation", code, key, got)
			}
		}
	}
}

func TestT(t *testing.T) {
	b := New("it")
	if got := b.T("tab.settings"); got != "Impostazioni" {
		t.Errorf("T(tab.settings) = %q, want %q", got, "Impostazioni")
	}
	if got := b.T("status.active"); got == "" || got == "status.active" {
		t.Errorf("T(status.active) = %q, want a non-empty translation", got)
	}
	// Unknown keys fall back to the key itself.
	if got := b.T("no.such.key"); got != "no.such.key" {
		t.Errorf("T(no.such.key) = %q, want the key itself", got)
	}
	// Unknown codes produce an english bundle.
	en := New("xx")
	if got := en.T("btn.start"); got != "Start" {
		t.Errorf("T(btn.start) on en fallback = %q, want %q", got, "Start")
	}
}

func TestTf(t *testing.T) {
	b := New("en")
	if got, want := b.Tf("btn.save"), b.T("btn.save"); got != want {
		t.Errorf("Tf(btn.save) = %q, want %q", got, want)
	}
	// An unknown key falls back to the key itself, so verbs are formatted.
	if got := b.Tf("hello %s", "world"); got != "hello world" {
		t.Errorf("Tf(hello %%s, world) = %q, want %q", got, "hello world")
	}
}
