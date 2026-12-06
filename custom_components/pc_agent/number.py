"""Number entities for PC Agent."""

from __future__ import annotations

from homeassistant.components.number import (
    NumberEntity,
    NumberEntityDescription,
    NumberMode,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import PERCENTAGE
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .entity import PCAgentEntity

VOLUME = NumberEntityDescription(
    key="volume",
    name="Volume",
    native_min_value=0,
    native_max_value=100,
    native_step=1,
    native_unit_of_measurement=PERCENTAGE,
    mode=NumberMode.SLIDER,
    icon="mdi:volume-high",
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up volume when the agent supports it."""
    runtime = entry.runtime_data
    enabled = set(runtime.info.get("capabilities", {}).get("actions", []))
    if "set_volume" not in enabled:
        return
    async_add_entities(
        [PCAgentVolume(runtime.coordinator, entry, runtime.device_info)]
    )


class PCAgentVolume(PCAgentEntity, NumberEntity):
    """System output volume."""

    entity_description = VOLUME

    def __init__(self, coordinator, entry: ConfigEntry, device_info) -> None:
        super().__init__(coordinator, entry, VOLUME.key, device_info)
        self._attr_name = VOLUME.name
        self._attr_icon = VOLUME.icon
        self._attr_native_min_value = VOLUME.native_min_value
        self._attr_native_max_value = VOLUME.native_max_value
        self._attr_native_step = VOLUME.native_step
        self._attr_native_unit_of_measurement = VOLUME.native_unit_of_measurement
        self._attr_mode = VOLUME.mode

    @property
    def native_value(self) -> float | None:
        volume = self.data.get("volume") or {}
        value = volume.get("level")
        return float(value) if isinstance(value, (int, float)) else None

    async def async_set_native_value(self, value: float) -> None:
        await self.async_execute("set_volume", {"value": int(value)})
