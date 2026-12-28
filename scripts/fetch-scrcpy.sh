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

# Pinned upstream release archive hashes for scrcpy v5.1. Do not trust a
# checksum file downloaded from the same place as the archive.
case "$VERSION" in
  5.1)
    ;;
  *)
    echo "error: no pinned SHA256 values for SCRCPY_VERSION '$VERSION'" >&2
    exit 1
    ;;
esac

asset_for() {
  case "$1" in
    linux-amd64)    echo "scrcpy-linux-x86_64-v${VERSION}.tar.gz" ;;
    windows-amd64)  echo "scrcpy-win64-v${VERSION}.zip" ;;
    darwin-arm64)   echo "scrcpy-macos-aarch64-v${VERSION}.tar.gz" ;;
    darwin-amd64)   echo "scrcpy-macos-x86_64-v${VERSION}.tar.gz" ;;
    *) echo "unknown platform: $1" >&2; return 1 ;;
  esac
}

sha256_for() {
  case "$VERSION:$1" in
    5.1:linux-amd64)   echo "2baf9aa7ce484f23fea9acde48dc9d339a271c04ba36df301a6741ffa96e769e" ;;
    5.1:windows-amd64) echo "c605b06a5875f54dcceecc499dcee0eca0e3102ecfacf738660c12dbcbdc78d4" ;;
    5.1:darwin-arm64)  echo "7b7a3323ab4936bcfee60b4312c58406a8367339f528f5d3a0b871798a8eaa26" ;;
    5.1:darwin-amd64)  echo "54a6b3184c72d6fb1a0dda7cb1f38cc6c83ea76f1d8d5ff221fe1a6870a2af93" ;;
    *) echo "error: no pinned SHA256 for $VERSION on $1" >&2; return 1 ;;
  esac
}

verify() {
  local file="$1" name="$2" expected="$3"
  local actual
  actual="$(sha256sum "$file" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    echo "error: sha256 mismatch for $name: got $actual, want $expected" >&2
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

for platform in $PLATFORMS; do
  asset="$(asset_for "$platform")"
  expected="$(sha256_for "$platform")"
  echo ">> $platform <- $asset"
  archive="$WORK/$asset"
  curl -fsSL --proto '=https' --tlsv1.2 "$BASE/$asset" -o "$archive"
  verify "$archive" "$asset" "$expected"

  raw="$WORK/extract-$platform"
  extract "$archive" "$raw"
  src="$(topdir "$raw")"
  out="$DEST/$platform"
  rm -rf "$out"
  mkdir -p "$out"

  case "$platform" in
    windows-amd64)
      cp "$src"/*.exe "$src"/*.dll "$src"/scrcpy-server "$out"/
      ;;
    *)
      cp "$src"/scrcpy "$src"/adb "$src"/scrcpy-server "$out"/
      ;;
  esac
  # Bundle the project notices and third-party licence texts so the app
  # extracts them next to the binaries at runtime.
  cp "$ROOT/LICENSE" "$ROOT/THIRD_PARTY_NOTICES.md" "$out"/
  cp -R "$ROOT/licenses" "$out/licenses"
  echo "   installed: $(ls "$out" | tr '\n' ' ')"
done

echo "Done. Bundled scrcpy v${VERSION} in $DEST"
