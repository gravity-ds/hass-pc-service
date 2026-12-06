"""Binary sensors for PC Agent."""

from __future__ import annotations

from homeassistant.components.binary_sensor import (
    BinarySensorDeviceClass,
    BinarySensorEntity,
    BinarySensorEntityDescription,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .entity import PCAgentEntity

ACTIVITY_DESCRIPTIONS: dict[str, BinarySensorEntityDescription] = {
    "fullscreen": BinarySensorEntityDescription(
        key="fullscreen",
        name="Fullscreen",
        icon="mdi:fullscreen",
    ),
    "microphone_in_use": BinarySensorEntityDescription(
        key="microphone_in_use",
        name="Microphone in use",
        device_class=BinarySensorDeviceClass.RUNNING,
        icon="mdi:microphone",
    ),
    "headphones": BinarySensorEntityDescription(
        key="headphones_connected",
        name="Headphones connected",
        icon="mdi:headphones",
    ),
}

DESCRIPTIONS: dict[str, BinarySensorEntityDescription] = {
    "presence": BinarySensorEntityDescription(
        key="presence",
        name="Presence",
        device_class=BinarySensorDeviceClass.OCCUPANCY,
        icon="mdi:account",
    ),
    "locked": BinarySensorEntityDescription(
        key="locked",
        name="Locked",
        icon="mdi:lock",
    ),
    "display": BinarySensorEntityDescription(
        key="display_on",
        name="Display on",
        icon="mdi:monitor",
    ),
    "battery": BinarySensorEntityDescription(
        key="battery_charging",
        name="Battery charging",
        device_class=BinarySensorDeviceClass.BATTERY_CHARGING,
        icon="mdi:battery-charging",
    ),
}


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up binary sensors based on the agent's capabilities."""
    runtime = entry.runtime_data
    advertised = set(runtime.info.get("capabilities", {}).get("sensors", []))
    entities = [
        PCAgentBinarySensor(
            runtime.coordinator,
            entry,
            description,
            runtime.device_info,
        )
        for capability, description in DESCRIPTIONS.items()
        if capability in advertised
    ]
    if runtime.activity_coordinator is not None:
        entities.extend(
            PCAgentBinarySensor(
                runtime.activity_coordinator,
                entry,
                description,
                runtime.device_info,
            )
            for capability, description in ACTIVITY_DESCRIPTIONS.items()
            if capability in advertised
        )
    async_add_entities(entities)


class PCAgentBinarySensor(PCAgentEntity, BinarySensorEntity):
    """One boolean state backed by the agent snapshot."""

    entity_description: BinarySensorEntityDescription

    def __init__(
        self,
        coordinator,
        entry: ConfigEntry,
        description: BinarySensorEntityDescription,
        device_info,
    ) -> None:
        super().__init__(coordinator, entry, description.key, device_info)
        self.entity_description = description
        self._attr_name = description.name
        self._attr_icon = description.icon

    @property
    def is_on(self) -> bool | None:
        key = self.entity_description.key
        data = self.data
        if key == "presence":
            presence = data.get("presence") or {}
            value = presence.get("present")
            return bool(value) if value is not None else None
        if key == "locked":
            value = data.get("locked")
            return bool(value) if value is not None else None
        if key == "display_on":
            value = data.get("display_on")
            return bool(value) if value is not None else None
        if key == "battery_charging":
            battery = data.get("battery") or {}
            state = str(battery.get("state", "")).strip().lower()
            if not state:
                return None
            return state == "charging" or state.startswith("finishing charge")
        if key == "fullscreen":
            value = data.get("fullscreen")
            return bool(value) if value is not None else None
        if key == "microphone_in_use":
            value = data.get("microphone_in_use")
            return bool(value) if value is not None else None
        if key == "headphones_connected":
            output = data.get("audio_output") or {}
            value = output.get("headphones")
            return bool(value) if value is not None else None
        return None

    @property
    def extra_state_attributes(self) -> dict[str, str | bool] | None:
        if self.entity_description.key == "microphone_in_use":
            return {
                "agent_capture": bool(
                    self.data.get("microphone_agent_capture")
                )
            }
        if self.entity_description.key == "headphones_connected":
            output = self.data.get("audio_output") or {}
            name = output.get("name")
            transport = output.get("transport")
            attributes: dict[str, str | bool] = {}
            if isinstance(name, str) and name:
                attributes["output"] = name
            if isinstance(transport, str) and transport:
                attributes["transport"] = transport
            return attributes or None
        return None
