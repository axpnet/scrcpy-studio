#!/usr/bin/env bash
# Build a linuxdeploy AppImage for scrcpy-studio.
# Usage: scripts/build-appimage.sh <path-to-binary> <output-file>
set -euo pipefail

BIN="${1:?usage: build-appimage.sh <binary> <output-file>}"
OUT="$(realpath -m -- "${2:?usage: build-appimage.sh <binary> <output-file>}")"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP=scrcpy-studio
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
APPDIR="$WORK/$APP.AppDir"

mkdir -p "$APPDIR/usr/bin" \
         "$APPDIR/usr/share/applications" \
         "$APPDIR/usr/share/icons/hicolor/512x512/apps" \
         "$APPDIR/usr/share/doc/$APP"

install -m 755 "$BIN" "$APPDIR/usr/bin/$APP"
install -m 644 "$ROOT/assets/icon.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/com.axpnet.scrcpy-studio.png"
install -m 644 "$ROOT/LICENSE" "$ROOT/THIRD_PARTY_NOTICES.md" "$APPDIR/usr/share/doc/$APP/"
cp -R "$ROOT/licenses" "$APPDIR/usr/share/doc/$APP/licenses"

cat > "$APPDIR/usr/share/applications/com.axpnet.scrcpy-studio.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=scrcpy-studio
Comment=GUI launcher and preset manager for scrcpy
Exec=$APP %U
Icon=com.axpnet.scrcpy-studio
Terminal=false
Categories=Utility;
Keywords=scrcpy;android;screen;mirror;
EOF

cat > "$APPDIR/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/scrcpy-studio" "$@"
EOF
chmod +x "$APPDIR/AppRun"

# Pin both AppImage build tools to fixed releases and verify the published
# SHA-256 before any downloaded tool is made executable or run.
LINUXDEPLOY_VERSION="1-alpha-20251107-1"
LINUXDEPLOY_URL="https://github.com/linuxdeploy/linuxdeploy/releases/download/${LINUXDEPLOY_VERSION}/linuxdeploy-x86_64.AppImage"
LINUXDEPLOY_SHA256="c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d"
APPIMAGETOOL_VERSION="1.9.1"
APPIMAGETOOL_URL="https://github.com/AppImage/appimagetool/releases/download/${APPIMAGETOOL_VERSION}/appimagetool-x86_64.AppImage"
APPIMAGETOOL_SHA256="ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0"

fetch_pinned() {
  local name="$1" url="$2" expected="$3" dest="$4"
  local actual
  curl -fsSL --proto '=https' --tlsv1.2 -o "$dest" "$url"
  actual="$(sha256sum "$dest" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    echo "error: sha256 mismatch for $name: got $actual, want $expected" >&2
    exit 1
  fi
}

fetch_pinned linuxdeploy "$LINUXDEPLOY_URL" "$LINUXDEPLOY_SHA256" "$WORK/linuxdeploy"
fetch_pinned appimagetool "$APPIMAGETOOL_URL" "$APPIMAGETOOL_SHA256" "$WORK/appimagetool"
chmod +x "$WORK/linuxdeploy" "$WORK/appimagetool"

export PATH="$WORK:$PATH"
export APPIMAGE_EXTRACT_AND_RUN=1
export ARCH=x86_64

# Prepare the AppDir with the pinned linuxdeploy, then package it with the
# pinned appimagetool. linuxdeploy's bundled appimage plugin would otherwise
# run its own embedded appimagetool instead of the verified binary.
"$WORK/linuxdeploy" --appdir "$APPDIR"
"$WORK/appimagetool" "$APPDIR" "$OUT"
[ -f "$OUT" ] || { echo "error: AppImage not found at $OUT" >&2; exit 1; }
echo "AppImage written to $OUT"
