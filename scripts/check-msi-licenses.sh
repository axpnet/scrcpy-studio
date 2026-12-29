#!/usr/bin/env bash
# Verify that packaging/scrcpy-studio.wxs references every file under licenses/.
# The MSI manifest lists licence files by hand; this guard fails if a licence
# file exists on disk but would be missing from the installer.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WXS="$ROOT/packaging/scrcpy-studio.wxs"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

grep -oE 'Source="\$\(var\.NoticesSource\)\\licenses\\[^"]+"' "$WXS" \
  | sed -E 's#^Source="[$][(]var[.]NoticesSource[)][\\]##; s#"$##; s#\\#/#g' \
  | LC_ALL=C sort -u > "$WORK/wxs.txt"

(cd "$ROOT" && find licenses -type f | LC_ALL=C sort) > "$WORK/disk.txt"

missing="$(comm -23 "$WORK/disk.txt" "$WORK/wxs.txt")"
extra="$(comm -13 "$WORK/disk.txt" "$WORK/wxs.txt")"

# WiX cannot generate a component GUID from an unversioned key file
# when the component contains several licence files (WIX0367).
awk '
  /<Component / { component = $0; count = 0; notices = 0 }
  /<File / { count++ }
  /NoticesSource/ { notices = 1 }
  /<\/Component>/ && notices && count > 1 && component ~ /Guid="[*]"/ {
    print "error: assign a stable GUID to " component
    failed = 1
  }
  END { exit failed }
' "$WXS" >&2

status=0
if [ -n "$missing" ]; then
  echo "error: files under licenses/ are not listed in packaging/scrcpy-studio.wxs:" >&2
  printf '  %s\n' $missing >&2
  status=1
fi
if [ -n "$extra" ]; then
  echo "error: packaging/scrcpy-studio.wxs lists files not present under licenses/:" >&2
  printf '  %s\n' $extra >&2
  status=1
fi

if [ "$status" -ne 0 ]; then
  exit "$status"
fi
echo "OK: packaging/scrcpy-studio.wxs covers all $(wc -l < "$WORK/disk.txt") files under licenses/"
