// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeviceChange(t *testing.T) {
	resets := 0
	s := appState{resetCameras: func() { resets++ }}
	s.setDevice("usb", "usb")
	s.setDevice("usb", "usb")
	s.setDevice("", "")
	if resets != 2 || s.usbSerial != "" || s.target().Serial != "" {
		t.Fatal("device selection was not cleared correctly")
	}
	for _, serial := range []string{"192.168.1.1:5555", "adb-phone._adb-tls-connect._tcp."} {
		if !wirelessSerial(serial) {
			t.Errorf("%s classified as USB", serial)
		}
	}
}

func TestAppendLog(t *testing.T) {
	if got := appendLog("abc", "def"); got != "abc\ndef" {
		t.Fatal(got)
	}
	big := strings.Repeat("界", 30000)
	if got := appendLog("", big); len(got) > 65536 || !utf8.ValidString(got) {
		t.Fatal("bad log truncation")
	}
	if got := appendLog(big, "latest"); got != "latest" {
		t.Fatal("lost latest line")
	}
}

func TestMCPRejectsMisplacedFlags(t *testing.T) {
	if got := runMCP([]string{"unexpected", "--read-only"}); got != 2 {
		t.Fatalf("exit status %d", got)
	}
}
