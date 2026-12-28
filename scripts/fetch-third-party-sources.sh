#!/usr/bin/env bash
# Download and verify the pinned upstream source archives that accompany
# every GitHub Release for LGPL-2.1 source-availability compliance.
#
# Usage: scripts/fetch-third-party-sources.sh [output-dir]
# Default output directory: dist/third-party-sources
set -euo pipefail

OUT_DIR="${1:-dist/third-party-sources}"
mkdir -p "$OUT_DIR"

# name|url|sha256 (pinned from verified upstream downloads)
SOURCES=(
  "scrcpy-5.1.tar.gz|https://github.com/Genymobile/scrcpy/archive/refs/tags/v5.1.tar.gz|af919613f5676cd5310e5b0a4a9bbf58f8f34dd35ff34f00d3ba5f2d93958763"
  "ffmpeg-9.1.tar.xz|https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz|1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433"
  "libusb-1.0.30.tar.gz|https://github.com/libusb/libusb/archive/refs/tags/v1.0.30.tar.gz|2ae28adb0bb9558c86135c4e1c11b320b0805461e207a64a6e520a114094bf07"
)

verify_file() {
  local file="$1" name="$2" expected="$3"
  local actual
  actual="$(sha256sum "$file" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    echo "error: sha256 mismatch for $name: got $actual, want $expected" >&2
    return 1
  fi
}

for entry in "${SOURCES[@]}"; do
  IFS='|' read -r name url expected <<<"$entry"
  dest="$OUT_DIR/$name"
  tmp="$dest.tmp"
  rm -f "$tmp"
  echo ">> $name"
  curl -fsSL --proto '=https' --tlsv1.2 --retry 3 "$url" -o "$tmp"
  verify_file "$tmp" "$name" "$expected"
  mv -f "$tmp" "$dest"
  test -s "$dest" || { echo "error: missing or empty $dest" >&2; exit 1; }
  echo "   verified $expected"
done

echo "Done. Third-party source archives are in $OUT_DIR"
