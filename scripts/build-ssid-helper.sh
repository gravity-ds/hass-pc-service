#!/usr/bin/env bash
set -euo pipefail

# Build a tiny macOS helper that owns Location permission and publishes the
# current SSID to ~/Library/Application Support/pc-agent/wifi.json.
#
# Usage: ./scripts/build-ssid-helper.sh [--run]

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="${SSID_HELPER_APP:-$HOME/Library/Application Support/pc-agent/SSIDHelper.app}"
BIN="$DEST/Contents/MacOS/SSIDHelper"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "This helper is macOS-only." >&2
  exit 1
fi

TARGET_ARCH="${SSID_HELPER_ARCH:-$(uname -m)}"
case "$TARGET_ARCH" in
  arm64|aarch64)
    SWIFT_TARGET="arm64-apple-macosx11.0"
    ;;
  amd64|x86_64)
    SWIFT_TARGET="x86_64-apple-macosx11.0"
    ;;
  *)
    echo "Unsupported helper architecture: $TARGET_ARCH (use arm64 or x86_64)" >&2
    exit 1
    ;;
esac

rm -rf "$DEST"
mkdir -p "$DEST/Contents/MacOS" "$DEST/Contents/Resources"
cp "$ROOT/agent/macos/Info.plist" "$DEST/Contents/Info.plist"
cp "$ROOT/agent/macos/AppIcon.icns" "$DEST/Contents/Resources/AppIcon.icns"

swiftc -O -target "$SWIFT_TARGET" \
  -framework Cocoa \
  -framework CoreLocation \
  -framework CoreWLAN \
  "$ROOT/agent/macos/SSIDHelper.swift" \
  -o "$BIN"

codesign --force --deep --sign - "$DEST" >/dev/null 2>&1 || true
echo "Built $DEST"

if [[ "${1:-}" == "--run" ]]; then
  open "$DEST"
  echo "Launched helper. Approve Location Services for 'PC Agent SSID' if prompted."
fi
