"""Event entities for PC Agent."""

from __future__ import annotations

from homeassistant.components.event import EventEntity
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.dispatcher import async_dispatcher_connect
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import DOMAIN

EVENT_GROUPS: dict[str, tuple[str, tuple[str, ...]]] = {
    "event_session": (
        "Session event",
        ("locked", "unlocked", "logged_in", "logged_out"),
    ),
    "event_app": (
        "App event",
        ("app_started", "app_activated", "app_closed"),
    ),
    "event_audio": (
        "Audio event",
        (
            "headphones_connected",
            "headphones_disconnected",
            "audio_output_changed",
        ),
    ),
    "event_power": (
        "Power event",
        ("display_on", "display_off"),
    ),
}


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up grouped event entities."""
    runtime = entry.runtime_data
    async_add_entities(
        PCAgentEvent(
            entry,
            runtime.device_info,
            key,
            name,
            event_types,
        )
        for key, (name, event_types) in EVENT_GROUPS.items()
    )


class PCAgentEvent(EventEntity):
    """One grouped event stream from the PC."""

    _attr_has_entity_name = True

    def __init__(
        self,
        entry: ConfigEntry,
        device_info,
        key: str,
        name: str,
        event_types: tuple[str, ...],
    ) -> None:
        self._attr_unique_id = f"{entry.unique_id}_{key}"
        self._attr_name = name
        self._attr_device_info = device_info
        self._attr_event_types = list(event_types)
        self._entry_id = entry.entry_id

    async def async_added_to_hass(self) -> None:
        await super().async_added_to_hass()
        self.async_on_remove(
            async_dispatcher_connect(
                self.hass,
                f"{DOMAIN}_event_{self._entry_id}",
                self._handle_event,
            )
        )

    @callback
    def _handle_event(self, event: dict) -> None:
        event_type = event.get("type")
        if event_type not in self._attr_event_types:
            return
        self._trigger_event(event_type, event.get("data") or {})
        self.async_write_ha_state()
