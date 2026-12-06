"""Notify entity for PC Agent."""

from __future__ import annotations

from homeassistant.components.notify import NotifyEntity, NotifyEntityFeature
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .api import PCAgentError
from .entity import PCAgentEntity


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up the notification entity."""
    runtime = entry.runtime_data
    async_add_entities(
        [PCAgentNotify(runtime.coordinator, entry, runtime.device_info)]
    )


class PCAgentNotify(PCAgentEntity, NotifyEntity):
    """Send a toast notification to the PC."""

    _attr_name = "Notification"
    _attr_supported_features = NotifyEntityFeature.TITLE

    def __init__(self, coordinator, entry: ConfigEntry, device_info) -> None:
        super().__init__(coordinator, entry, "notify", device_info)

    async def async_send_message(
        self, message: str, title: str | None = None
    ) -> None:
        try:
            await self.coordinator.async_notify(title or "PC Agent", message)
        except PCAgentError as err:
            raise HomeAssistantError(f"Could not notify PC Agent: {err}") from err
