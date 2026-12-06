"""Device triggers for PC Agent."""

from __future__ import annotations

from collections.abc import Callable
from typing import Any

import voluptuous as vol
from homeassistant.components.device_automation import DEVICE_TRIGGER_BASE_SCHEMA
from homeassistant.const import CONF_DEVICE_ID, CONF_TYPE
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers import device_registry as dr
from homeassistant.helpers.dispatcher import async_dispatcher_connect
from homeassistant.helpers.trigger import TriggerActionType, TriggerInfo

from .const import DOMAIN

TRIGGER_TYPES: tuple[str, ...] = (
    "locked",
    "unlocked",
    "logged_in",
    "logged_out",
    "app_started",
    "app_activated",
    "app_closed",
    "headphones_connected",
    "headphones_disconnected",
    "audio_output_changed",
    "display_on",
    "display_off",
)

TRIGGER_SCHEMA = DEVICE_TRIGGER_BASE_SCHEMA.extend(
    {vol.Required(CONF_TYPE): vol.In(TRIGGER_TYPES)}
)


def _entry_id_for_device(hass: HomeAssistant, device_id: str) -> str | None:
    device = dr.async_get(hass).async_get(device_id)
    if device is None:
        return None
    for entry_id in device.config_entries:
        entry = hass.config_entries.async_get_entry(entry_id)
        if entry is not None and entry.domain == DOMAIN:
            return entry_id
    return None


async def async_get_triggers(
    hass: HomeAssistant, device_id: str
) -> list[dict[str, Any]]:
    """Return the supported triggers for a PC device."""
    if _entry_id_for_device(hass, device_id) is None:
        return []
    return [
        {
            "platform": "device",
            "domain": DOMAIN,
            "device_id": device_id,
            "type": trigger_type,
        }
        for trigger_type in TRIGGER_TYPES
    ]


async def async_attach_trigger(
    hass: HomeAssistant,
    config: dict[str, Any],
    action: TriggerActionType,
    trigger_info: TriggerInfo,
) -> Callable[[], None] | None:
    """Attach a device trigger to the agent event stream."""
    entry_id = _entry_id_for_device(hass, config[CONF_DEVICE_ID])
    if entry_id is None:
        return None

    trigger_type = config[CONF_TYPE]

    @callback
    def handle_event(event: dict[str, Any]) -> None:
        if event.get("type") != trigger_type:
            return
        payload = {
            "type": trigger_type,
            "event": event,
        }
        payload.update(event.get("data") or {})
        action(payload)

    return async_dispatcher_connect(
        hass,
        f"{DOMAIN}_event_{entry_id}",
        handle_event,
    )
