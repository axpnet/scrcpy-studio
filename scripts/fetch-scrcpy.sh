#!/usr/bin/env bash
# Fetch official scrcpy release binaries into internal/bundle/third_party/scrcpy/
# so they are embedded into the app at build time.
#
# Usage: scripts/fetch-scrcpy.sh [platform ...]
# Platforms: linux-amd64 windows-amd64 darwin-arm64 darwin-amd64
# Env: SCRCPY_VERSION (default: pinned below)
set -euo pipefail

VERSION="${SCRCPY_VERSION:-5.1}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/internal/bundle/third_party/scrcpy"
BASE="https://github.com/Genymobile/scrcpy/releases/download/v${VERSION}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

PLATFORMS="${*:-linux-amd64 windows-amd64 darwin-arm64 darwin-amd64}"

asset_for() {
  case "$1" in
    linux-amd64)    echo "scrcpy-linux-x86_64-v${VERSION}.tar.gz" ;;
    windows-amd64)  echo "scrcpy-win64-v${VERSION}.zip" ;;
    darwin-arm64)   echo "scrcpy-macos-aarch64-v${VERSION}.tar.gz" ;;
    darwin-amd64)   echo "scrcpy-macos-x86_64-v${VERSION}.tar.gz" ;;
    *) echo "unknown platform: $1" >&2; return 1 ;;
  esac
}

verify() {
  local file="$1" name="$2"
  local expected
  expected="$(awk -v n="$name" '$NF == n {print $1}' "$WORK/SHA256SUMS.txt" | head -1)"
  if [ -z "$expected" ]; then
    echo "error: no sha256 entry for $name" >&2
    return 1
  fi
  local actual
  actual="$(sha256sum "$file" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    echo "error: sha256 mismatch for $name" >&2
    return 1
  fi
}

extract() {
  local archive="$1" out="$2"
  mkdir -p "$out"
  case "$archive" in
    *.zip)
      if command -v unzip >/dev/null 2>&1; then
        unzip -q "$archive" -d "$out"
      elif [ -x /c/Windows/System32/tar.exe ]; then
        /c/Windows/System32/tar.exe -xf "$archive" -C "$out"
      else
        tar -xf "$archive" -C "$out"
      fi
      ;;
    *) tar -xzf "$archive" -C "$out" ;;
  esac
}

# Locate the single top-level directory inside an extracted release.
topdir() {
  local dir="$1"
  local count
  count="$(find "$dir" -mindepth 1 -maxdepth 1 -type d | wc -l)"
  if [ "$count" -eq 1 ]; then
    find "$dir" -mindepth 1 -maxdepth 1 -type d
  else
    echo "$dir"
  fi
}

curl -fsSL "$BASE/SHA256SUMS.txt" -o "$WORK/SHA256SUMS.txt"

for platform in $PLATFORMS; do
  asset="$(asset_for "$platform")"
  echo ">> $platform <- $asset"
  archive="$WORK/$asset"
  curl -fsSL "$BASE/$asset" -o "$archive"
  verify "$archive" "$asset"

  raw="$WORK/extract-$platform"
  extract "$archive" "$raw"
  src="$(topdir "$raw")"
  out="$DEST/$platform"
  rm -rf "$out"
  mkdir -p "$out"

  case "$platform" in
    windows-amd64)
      cp "$src"/*.exe "$src"/*.dll "$src"/scrcpy-server "$src"/LICENSE.txt "$out"/
      ;;
    *)
      cp "$src"/scrcpy "$src"/adb "$src"/scrcpy-server "$src"/LICENSE "$out"/
      ;;
  esac
  echo "   installed: $(ls "$out" | tr '\n' ' ')"
done

echo "Done. Bundled scrcpy v${VERSION} in $DEST"
