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
         "$APPDIR/usr/share/icons/hicolor/512x512/apps"

install -m 755 "$BIN" "$APPDIR/usr/bin/$APP"
install -m 644 "$ROOT/assets/icon.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/com.axpnet.scrcpy-studio.png"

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

# linuxdeploy and appimagetool only ship rolling "continuous" releases,
# there are no pinned versions or published checksums upstream.
curl -fsSL -o "$WORK/linuxdeploy" \
  https://github.com/linuxdeploy/linuxdeploy/releases/download/continuous/linuxdeploy-x86_64.AppImage
curl -fsSL -o "$WORK/appimagetool" \
  https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage
chmod +x "$WORK/linuxdeploy" "$WORK/appimagetool"

cd "$WORK"
export PATH="$WORK:$PATH"
export APPIMAGE_EXTRACT_AND_RUN=1
"$WORK/linuxdeploy" --appdir "$APPDIR" --output appimage

BUILT="$WORK/$APP-x86_64.AppImage"
[ -f "$BUILT" ] || BUILT="$(find "$WORK" -maxdepth 1 -name '*.AppImage' ! -name 'linuxdeploy*' ! -name 'appimagetool*' | head -1)"
mv "$BUILT" "$OUT"
[ -f "$OUT" ] || { echo "error: AppImage not found at $OUT" >&2; exit 1; }
echo "AppImage written to $OUT"
