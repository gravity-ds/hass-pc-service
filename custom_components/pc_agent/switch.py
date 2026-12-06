"""Switch entities for PC Agent."""

from __future__ import annotations

from homeassistant.components.switch import SwitchEntity, SwitchEntityDescription
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .entity import PCAgentEntity

MUTE = SwitchEntityDescription(
    key="mute",
    name="Mute",
    icon="mdi:volume-off",
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up mute when the agent supports it."""
    runtime = entry.runtime_data
    enabled = set(runtime.info.get("capabilities", {}).get("actions", []))
    if "set_mute" not in enabled:
        return
    async_add_entities([PCAgentMute(runtime.coordinator, entry, runtime.device_info)])


class PCAgentMute(PCAgentEntity, SwitchEntity):
    """Mute the system output."""

    entity_description = MUTE

    def __init__(self, coordinator, entry: ConfigEntry, device_info) -> None:
        super().__init__(coordinator, entry, MUTE.key, device_info)
        self._attr_name = MUTE.name
        self._attr_icon = MUTE.icon

    @property
    def is_on(self) -> bool | None:
        volume = self.data.get("volume") or {}
        muted = volume.get("muted")
        return bool(muted) if muted is not None else None

    async def async_turn_on(self, **kwargs) -> None:
        await self.async_execute("set_mute", {"muted": True})

    async def async_turn_off(self, **kwargs) -> None:
        await self.async_execute("set_mute", {"muted": False})
