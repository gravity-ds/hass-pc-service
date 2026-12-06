"""Diagnostics for PC Agent."""

from __future__ import annotations

from typing import Any

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant

from .const import CONF_TOKEN


async def async_get_config_entry_diagnostics(
    hass: HomeAssistant, entry: ConfigEntry
) -> dict[str, Any]:
    """Return redacted diagnostics."""
    data = dict(entry.data)
    data.pop(CONF_TOKEN, None)
    runtime = getattr(entry, "runtime_data", None)
    return {
        "entry": {
            "data": data,
            "options": dict(entry.options),
            "title": entry.title,
            "unique_id": entry.unique_id,
        },
        "info": getattr(runtime, "info", None),
        "state": getattr(getattr(runtime, "coordinator", None), "data", None),
        "last_update_success": getattr(
            getattr(runtime, "coordinator", None), "last_update_success", None
        ),
    }
