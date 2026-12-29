// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package bundle

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestManifestVersion(t *testing.T) {
	if got := manifestVersion(); got == "" || got == "unknown" {
		t.Fatalf("manifestVersion() = %q, want a real version", got)
	}
}

func TestExeName(t *testing.T) {
	got := exeName("scrcpy")
	if runtime.GOOS == "windows" {
		if got != "scrcpy.exe" {
			t.Fatalf("exeName on windows = %q", got)
		}
	} else if got != "scrcpy" {
		t.Fatalf("exeName = %q", got)
	}
}

// isolateCacheDir points os.UserCacheDir at a temp dir so extraction tests
// never touch the real user cache. Skips on platforms where the cache dir
// cannot be overridden through the environment (darwin).
func isolateCacheDir(t *testing.T) {
	t.Helper()
	switch runtime.GOOS {
	case "linux":
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
	case "windows":
		t.Setenv("LocalAppData", t.TempDir())
	default:
		t.Skip("no cache dir override for " + runtime.GOOS)
	}
}

func TestBundledExtraction(t *testing.T) {
	if _, err := fs.Stat(scrcpyFS, bundleRoot+"/"+platformDir()); err != nil {
		t.Skipf("no bundled scrcpy for %s", platformDir())
	}
	isolateCacheDir(t)
	dir, err := bundledDir()
	if err != nil {
		t.Fatalf("bundledDir() error: %v", err)
	}
	for _, name := range []string{exeName("scrcpy"), exeName("adb"), "scrcpy-server", ".complete"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in bundle dir: %v", name, err)
		}
	}
	// Second call must reuse the marker without re-extracting.
	again, err := bundledDir()
	if err != nil || again != dir {
		t.Fatalf("bundledDir() second call = %q, %v", again, err)
	}
}

func TestBundledExtractionIncludesNotices(t *testing.T) {
	if _, err := fs.Stat(scrcpyFS, bundleRoot+"/"+platformDir()); err != nil {
		t.Skipf("no bundled scrcpy for %s", platformDir())
	}
	isolateCacheDir(t)
	dir, err := bundledDir()
	if err != nil {
		t.Fatalf("bundledDir() error: %v", err)
	}
	for _, rel := range []string{
		"LICENSE",
		"THIRD_PARTY_NOTICES.md",
		"licenses/go-modules.txt",
		"licenses/scrcpy/LICENSE.txt",
		"licenses/ffmpeg/COPYING.LGPLv2.1",
		"licenses/libusb/COPYING",
		"licenses/mingw-w64/COPYING",
		"licenses/mingw-w64/COPYING.MinGW-w64-runtime.txt",
		"licenses/gcc/COPYING3",
		"licenses/gcc/COPYING.RUNTIME",
		"licenses/sdl/LICENSE.txt",
		"licenses/dav1d/COPYING",
		"licenses/zlib/LICENSE-1.2.11",
		"licenses/zlib/LICENSE-1.3.1",
		"licenses/platform-tools/NOTICE-linux.txt",
		"licenses/platform-tools/NOTICE-windows.txt",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %s in extracted bundle: %v", rel, err)
		}
	}
}

func TestBundledTamperReextracts(t *testing.T) {
	if _, err := fs.Stat(scrcpyFS, bundleRoot+"/"+platformDir()); err != nil {
		t.Skipf("no bundled scrcpy for %s", platformDir())
	}
	isolateCacheDir(t)
	dir, err := bundledDir()
	if err != nil {
		t.Fatalf("bundledDir() error: %v", err)
	}
	// Tamper with an extracted binary and plant an extra file: the next
	// Resolve must notice both against the embedded copy and re-extract,
	// not trust the .complete marker.
	victim := filepath.Join(dir, exeName("scrcpy"))
	if err := os.WriteFile(victim, []byte("tampered"), 0o755); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(dir, "evil.dll")
	if err := os.WriteFile(extra, []byte("planted"), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := bundledDir()
	if err != nil || again != dir {
		t.Fatalf("bundledDir() after tamper = %q, %v", again, err)
	}
	embedded, err := fs.ReadFile(scrcpyFS, bundleRoot+"/"+platformDir()+"/"+exeName("scrcpy"))
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(victim)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(embedded, onDisk) {
		t.Fatal("tampered binary was not restored from the embedded copy")
	}
	if _, err := os.Stat(extra); !os.IsNotExist(err) {
		t.Fatalf("planted extra file still present after re-extraction (err=%v)", err)
	}
}

func TestResolveFallback(t *testing.T) {
	fake := filepath.Join(t.TempDir(), exeName("scrcpy"))
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tc, err := Resolve(fake, "")
	if err != nil {
		t.Fatalf("Resolve with custom path error: %v", err)
	}
	if tc.Source != "config" || tc.ScrcpyPath != fake {
		t.Fatalf("unexpected toolchain: %+v", tc)
	}
}

func TestResolveRejectsMissingCustomPath(t *testing.T) {
	if _, err := Resolve(filepath.Join(t.TempDir(), "no-such-scrcpy"), ""); err == nil {
		t.Fatal("Resolve with a missing custom path = nil error, want error")
	}
}

func TestResolveADBOverride(t *testing.T) {
	isolateCacheDir(t)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, name := range []string{"scrcpy", "adb", "other-adb"} {
		if err := os.WriteFile(filepath.Join(dir, exeName(name)), []byte("test"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	override := filepath.Join(dir, exeName("other-adb"))
	for _, path := range []string{"", "scrcpy"} {
		tc, err := Resolve(path, override)
		if err != nil || tc.ADBPath != override {
			t.Fatalf("Resolve(%q) = %+v, %v", path, tc, err)
		}
	}
}

func TestBundleRestoresExecutableMode(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Unix permissions and isolated cache")
	}
	isolateCacheDir(t)
	dir, err := bundledDir()
	if err == errNotBundled {
		t.Skip("no bundle")
	}
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "adb")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := bundledDir(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode()&0100 == 0 {
		t.Fatalf("adb is not executable: %v", err)
	}
}
