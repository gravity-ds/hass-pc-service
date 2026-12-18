#!/usr/bin/env bash
set -euo pipefail

# Build a macOS installer package (pc-agent-setup-<version>-<arch>.pkg) that
# installs the agent into /usr/local and registers the background LaunchAgent
# org.pcagent.agent in /Library/LaunchAgents.
#
# Usage:
#   scripts/build-macos-pkg.sh <version> <arch> <pc-agent-bin> <SSIDHelper.app> <out.pkg>
#
# The version must be numeric-dotted (for example 0.6.0); a leading v is
# accepted and stripped.

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "This packager is macOS-only (pkgbuild is required)." >&2
  exit 1
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${1:?version is required}"
VERSION="${VERSION#v}"
ARCH="${2:?architecture is required}"
AGENT_BIN="${3:?pc-agent binary path is required}"
SSID_APP="${4:?SSIDHelper.app path is required}"
OUT="${5:-$ROOT/dist/pc-agent-setup-${VERSION}-${ARCH}.pkg}"

if [[ ! -f "$AGENT_BIN" ]]; then
  echo "pc-agent binary not found: $AGENT_BIN" >&2
  exit 1
fi
if [[ ! -d "$SSID_APP" ]]; then
  echo "SSIDHelper.app not found: $SSID_APP" >&2
  exit 1
fi
if ! [[ "$VERSION" =~ ^[0-9]+(\.[0-9]+)*$ ]]; then
  echo "Invalid version for pkgbuild: $VERSION" >&2
  exit 1
fi

STAGE="$(mktemp -d "${TMPDIR:-/tmp}/pc-agent-pkg.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT

install -d "$STAGE/usr/local/bin" \
  "$STAGE/usr/local/lib/pc-agent" \
  "$STAGE/Library/LaunchAgents" \
  "$STAGE/Applications"
install -m 755 "$AGENT_BIN" "$STAGE/usr/local/bin/pc-agent"
install -m 755 "$ROOT/installer/macos/launch.sh" "$STAGE/usr/local/lib/pc-agent/launch.sh"
install -m 644 "$ROOT/installer/macos/org.pcagent.agent.plist" \
  "$STAGE/Library/LaunchAgents/org.pcagent.agent.plist"
ditto --noextattr --norsrc "$SSID_APP" "$STAGE/Applications/PC Agent SSID.app"

mkdir -p "$(dirname "$OUT")"
rm -f "$OUT"
chmod +x "$ROOT/installer/macos/scripts/preinstall" "$ROOT/installer/macos/scripts/postinstall"
pkgbuild \
  --root "$STAGE" \
  --scripts "$ROOT/installer/macos/scripts" \
  --identifier "org.pcagent.agent" \
  --version "$VERSION" \
  --install-location "/" \
  --ownership recommended \
  "$OUT"
echo "Built $OUT"
