#!/usr/bin/env bash
set -euo pipefail

# Install the integration into a local Home Assistant config directory and
# restart the Docker container named "homeassistant" when it exists.
#
# Usage:
#   HA_CONFIG=~/homeassistant-test ./scripts/install-local-ha.sh
#   HA_CONTAINER=my-ha ./scripts/install-local-ha.sh

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HA_CONFIG="${HA_CONFIG:-$HOME/homeassistant-test}"
HA_CONTAINER="${HA_CONTAINER:-homeassistant}"

if [[ ! -d "$HA_CONFIG" ]]; then
  echo "Home Assistant config directory not found: $HA_CONFIG" >&2
  echo "Set HA_CONFIG to the directory containing configuration.yaml." >&2
  exit 1
fi

mkdir -p "$HA_CONFIG/custom_components"
rm -rf "$HA_CONFIG/custom_components/pc_agent"
cp -R "$ROOT/custom_components/pc_agent" "$HA_CONFIG/custom_components/"
echo "Copied pc_agent to $HA_CONFIG/custom_components/pc_agent"

if command -v docker >/dev/null 2>&1 && docker ps --format '{{.Names}}' | grep -qx "$HA_CONTAINER"; then
  echo "Restarting Docker container $HA_CONTAINER"
  docker restart "$HA_CONTAINER" >/dev/null
else
  echo "Restart Home Assistant manually to load the integration."
fi
