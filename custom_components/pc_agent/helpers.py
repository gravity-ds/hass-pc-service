"""Small shared helpers for PC Agent."""

from __future__ import annotations

from typing import Any

# The public /info fields that are cached in the config entry so entities can
# be created even when Home Assistant starts while the PC is powered off.
STORED_INFO_KEYS = (
    "name",
    "os",
    "arch",
    "agent_version",
    "api_port",
    "ui_port",
    "capabilities",
)


def stored_info(info: dict[str, Any] | None) -> dict[str, Any]:
    """Return the JSON-serialisable subset of /info kept in entry.data."""
    if not isinstance(info, dict):
        return {}
    return {key: info[key] for key in STORED_INFO_KEYS if key in info}


def stored_wol(payload: Any) -> dict[str, Any]:
    """Keep only the wake-on-LAN fields needed to send a magic packet."""
    if not isinstance(payload, dict) or not payload.get("mac"):
        return {}
    return {
        "mac": str(payload.get("mac")),
        "broadcast": str(payload.get("broadcast") or ""),
        "interface": str(payload.get("interface") or ""),
        "supported": bool(payload.get("supported", True)),
        "enabled": bool(payload.get("enabled", False)),
    }
