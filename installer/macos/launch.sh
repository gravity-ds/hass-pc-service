#!/bin/sh
# LaunchAgent wrapper: keeps logs in the user's config directory and starts
# the agent in the GUI login session so session sensors are available.
set -eu

CONFIG_DIR="$HOME/Library/Application Support/pc-agent"
LOG="$CONFIG_DIR/agent.log"
mkdir -p "$CONFIG_DIR"
chmod 700 "$CONFIG_DIR" 2>/dev/null || true

if [ -f "$LOG" ]; then
  size="$(stat -f%z "$LOG" 2>/dev/null || echo 0)"
  if [ "$size" -gt 5242880 ]; then
    mv -f "$LOG" "$LOG.1" 2>/dev/null || true
  fi
fi

exec /usr/local/bin/pc-agent "$@" >>"$LOG" 2>&1
