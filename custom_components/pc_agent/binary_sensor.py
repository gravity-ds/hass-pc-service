"""Binary sensors for PC Agent."""

from __future__ import annotations

import time

from homeassistant.components.binary_sensor import (
    BinarySensorDeviceClass,
    BinarySensorEntity,
    BinarySensorEntityDescription,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.event import async_call_later
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import ONLINE_GRACE_SECONDS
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
    entities.append(
        PCAgentOnlineSensor(
            runtime.coordinator,
            entry,
            runtime.device_info,
            runtime,
        )
    )
    async_add_entities(entities)


class PCAgentOnlineSensor(CoordinatorEntity, BinarySensorEntity):
    """Whether the PC is reachable, i.e. powered on with the agent running.

    The sensor is always available: when the agent stops answering it turns
    off after a short grace period instead of becoming unavailable.
    """

    _attr_has_entity_name = True
    _attr_name = "Online"
    _attr_device_class = BinarySensorDeviceClass.CONNECTIVITY

    def __init__(self, coordinator, entry: ConfigEntry, device_info, runtime) -> None:
        super().__init__(coordinator)
        self._attr_unique_id = f"{entry.unique_id}_online"
        self._attr_device_info = device_info
        self._runtime = runtime
        self._unsub_timer = None

    async def async_added_to_hass(self) -> None:
        await super().async_added_to_hass()
        if not self.coordinator.last_update_success:
            self._arm_timer()

    async def async_will_remove_from_hass(self) -> None:
        self._cancel_timer()
        await super().async_will_remove_from_hass()

    def _cancel_timer(self) -> None:
        if self._unsub_timer is not None:
            self._unsub_timer()
            self._unsub_timer = None

    def _is_on_now(self) -> bool:
        last_ok = getattr(self._runtime, "last_ok", 0.0)
        return last_ok > 0 and (time.monotonic() - last_ok) < ONLINE_GRACE_SECONDS

    def _arm_timer(self) -> None:
        """Write the off state once the grace period has fully elapsed."""
        if self._unsub_timer is not None or not self._is_on_now():
            return

        @callback
        def _expired(_now) -> None:
            self._unsub_timer = None
            self.async_write_ha_state()
            if self._is_on_now():
                self._arm_timer()

        last_ok = getattr(self._runtime, "last_ok", 0.0)
        delay = max(0.0, ONLINE_GRACE_SECONDS - (time.monotonic() - last_ok)) + 0.2
        self._unsub_timer = async_call_later(self.hass, delay, _expired)

    @callback
    def _handle_coordinator_update(self) -> None:
        # The coordinator only notifies on success<->failure transitions, which
        # is exactly when the grace timer has to be armed or cancelled.
        self._cancel_timer()
        if not self.coordinator.last_update_success:
            self._arm_timer()
        self.async_write_ha_state()

    @property
    def available(self) -> bool:
        return True

    @property
    def is_on(self) -> bool:
        return self._is_on_now()

    @property
    def extra_state_attributes(self) -> dict[str, float]:
        last_ok = getattr(self._runtime, "last_ok", 0.0)
        if last_ok <= 0:
            return {}
        return {"last_seen_seconds_ago": round(max(0.0, time.monotonic() - last_ok), 1)}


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
