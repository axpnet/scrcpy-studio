// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package bundle

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed third_party/scrcpy
var scrcpyFS embed.FS

const bundleRoot = "third_party/scrcpy"

type manifest struct {
	ScrcpyVersion string `json:"scrcpy_version"`
}

type Toolchain struct {
	Dir        string
	ScrcpyPath string
	ADBPath    string
	Version    string
	Source     string
}

var errNotBundled = errors.New("scrcpy bundle not embedded for this platform")

func platformDir() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func manifestVersion() string {
	data, err := fs.ReadFile(scrcpyFS, bundleRoot+"/manifest.json")
	if err != nil {
		return "unknown"
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil || m.ScrcpyVersion == "" {
		return "unknown"
	}
	return m.ScrcpyVersion
}

func bundledDir() (string, error) {
	pdir := platformDir()
	root := bundleRoot + "/" + pdir
	if _, err := fs.Stat(scrcpyFS, root); err != nil {
		return "", errNotBundled
	}
	version := manifestVersion()
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dest := filepath.Join(cacheBase, "scrcpy-studio", version, pdir)
	marker := filepath.Join(dest, ".complete")
	// The marker alone is not trusted: a tampered or partially deleted
	// cache must never be executed blindly. Re-verify the extracted files
	// against the embedded copy and re-extract on any mismatch.
	if _, err := os.Stat(marker); err == nil && verifyExtracted(root, dest) {
		return dest, nil
	}
	if err := extract(root, dest); err != nil {
		return "", err
	}
	if err := os.WriteFile(marker, []byte(version+"\n"), 0o644); err != nil {
		return "", err
	}
	return dest, nil
}

// verifyExtracted reports whether dest contains exactly the embedded
// files under root, with identical contents: every embedded file must be
// present unchanged, and no extra file may be present (an extra DLL next
// to scrcpy.exe would be picked up by the Windows DLL search order).
// The .complete marker is the only tolerated extra file.
func verifyExtracted(root, dest string) bool {
	embedded := map[string]bool{}
	ok := true
	_ = fs.WalkDir(scrcpyFS, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			ok = false
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(path, root+"/")
		embedded[rel] = true
		data, err := fs.ReadFile(scrcpyFS, path)
		if err != nil {
			ok = false
			return nil
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		info, err := os.Lstat(target)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(data)) {
			ok = false
			return nil
		}
		if runtime.GOOS != "windows" && (rel == "scrcpy" || rel == "adb") && info.Mode()&0o100 == 0 {
			ok = false
			return nil
		}
		onDisk, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(data, onDisk) {
			ok = false
		}
		return nil
	})
	if !ok {
		return false
	}
	_ = filepath.WalkDir(dest, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			ok = false
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dest, path)
		if err != nil {
			ok = false
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !d.Type().IsRegular() || (rel != ".complete" && !embedded[rel]) {
			ok = false
		}
		return nil
	})
	return ok
}

func extract(root, dest string) error {
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	return fs.WalkDir(scrcpyFS, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, root+"/")
		if rel == path {
			return nil
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(scrcpyFS, path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if runtime.GOOS != "windows" && (rel == "scrcpy" || rel == "adb") {
			perm = 0o755
		}
		return os.WriteFile(target, data, perm)
	})
}

func resolveADB(custom, dir string) string {
	if custom != "" {
		return custom
	}
	sibling := filepath.Join(dir, exeName("adb"))
	if _, err := os.Stat(sibling); err == nil {
		return sibling
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	return ""
}

func Resolve(customScrcpy, customADB string) (*Toolchain, error) {
	if customScrcpy != "" {
		path, err := exec.LookPath(customScrcpy)
		if err != nil {
			return nil, fmt.Errorf("scrcpy: %w", err)
		}
		dir := filepath.Dir(path)
		return &Toolchain{
			Dir:        dir,
			ScrcpyPath: path,
			ADBPath:    resolveADB(customADB, dir),
			Source:     "config",
		}, nil
	}
	if dir, err := bundledDir(); err == nil {
		tc := &Toolchain{
			Dir:        dir,
			ScrcpyPath: filepath.Join(dir, exeName("scrcpy")),
			ADBPath:    resolveADB(customADB, dir),
			Version:    manifestVersion(),
			Source:     "bundled",
		}
		return tc, nil
	}
	if p, err := exec.LookPath("scrcpy"); err == nil {
		dir := filepath.Dir(p)
		return &Toolchain{
			Dir:        dir,
			ScrcpyPath: p,
			ADBPath:    resolveADB(customADB, dir),
			Source:     "system",
		}, nil
	}
	return nil, errors.New("scrcpy non trovato: nessun bundle integrato e nessun eseguibile nel PATH")
}
