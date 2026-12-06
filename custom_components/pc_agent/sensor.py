"""Sensor entities for PC Agent."""

from __future__ import annotations

from typing import Any

from homeassistant.components.sensor import (
    SensorDeviceClass,
    SensorEntity,
    SensorEntityDescription,
    SensorStateClass,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import PERCENTAGE, UnitOfTime
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .entity import PCAgentEntity

BASE_SENSORS: tuple[SensorEntityDescription, ...] = (
    SensorEntityDescription(
        key="cpu_percent",
        name="CPU usage",
        native_unit_of_measurement=PERCENTAGE,
        state_class=SensorStateClass.MEASUREMENT,
        suggested_display_precision=1,
        icon="mdi:cpu-64-bit",
    ),
    SensorEntityDescription(
        key="memory_percent",
        name="Memory usage",
        native_unit_of_measurement=PERCENTAGE,
        state_class=SensorStateClass.MEASUREMENT,
        suggested_display_precision=1,
        icon="mdi:memory",
    ),
    SensorEntityDescription(
        key="uptime_seconds",
        name="Uptime",
        native_unit_of_measurement=UnitOfTime.SECONDS,
        device_class=SensorDeviceClass.DURATION,
        state_class=SensorStateClass.TOTAL_INCREASING,
        suggested_display_precision=0,
        icon="mdi:clock-outline",
    ),
    SensorEntityDescription(
        key="disk_used_percent",
        name="Disk usage",
        native_unit_of_measurement=PERCENTAGE,
        state_class=SensorStateClass.MEASUREMENT,
        suggested_display_precision=1,
        icon="mdi:harddisk",
    ),
    SensorEntityDescription(
        key="network_rx",
        name="Network received",
        native_unit_of_measurement="B/s",
        device_class=SensorDeviceClass.DATA_RATE,
        state_class=SensorStateClass.MEASUREMENT,
        suggested_display_precision=0,
        icon="mdi:download-network",
    ),
    SensorEntityDescription(
        key="network_tx",
        name="Network sent",
        native_unit_of_measurement="B/s",
        device_class=SensorDeviceClass.DATA_RATE,
        state_class=SensorStateClass.MEASUREMENT,
        suggested_display_precision=0,
        icon="mdi:upload-network",
    ),
)

BATTERY_SENSOR = SensorEntityDescription(
    key="battery_percent",
    name="Battery",
    native_unit_of_measurement=PERCENTAGE,
    device_class=SensorDeviceClass.BATTERY,
    state_class=SensorStateClass.MEASUREMENT,
    suggested_display_precision=0,
    icon="mdi:battery",
)

BATTERY_STATE_SENSOR = SensorEntityDescription(
    key="battery_state",
    name="Battery state",
    icon="mdi:battery-heart-variant",
)

VOLUME_SENSOR = SensorEntityDescription(
    key="volume_level",
    name="Volume",
    native_unit_of_measurement=PERCENTAGE,
    state_class=SensorStateClass.MEASUREMENT,
    suggested_display_precision=0,
    icon="mdi:volume-high",
)

MICROPHONE_SENSOR = SensorEntityDescription(
    key="microphone_level",
    name="Microphone level",
    native_unit_of_measurement=PERCENTAGE,
    state_class=SensorStateClass.MEASUREMENT,
    suggested_display_precision=0,
    icon="mdi:microphone",
)

ACTIVE_APP_SENSOR = SensorEntityDescription(
    key="active_app",
    name="Active app",
    icon="mdi:application",
)

ACTIVE_WINDOW_SENSOR = SensorEntityDescription(
    key="active_window_title",
    name="Active window title",
    icon="mdi:window-maximize",
)

AUDIO_OUTPUT_SENSOR = SensorEntityDescription(
    key="audio_output_name",
    name="Audio output",
    icon="mdi:speaker",
)

NETWORK_TYPE_SENSOR = SensorEntityDescription(
    key="network_type",
    name="Network type",
    icon="mdi:lan",
)

WIFI_SSID_SENSOR = SensorEntityDescription(
    key="wifi_ssid",
    name="Wi-Fi SSID",
    icon="mdi:wifi",
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up sensors based on the agent's capabilities."""
    runtime = entry.runtime_data
    capabilities = runtime.info.get("capabilities", {})
    advertised = set(capabilities.get("sensors", []))
    descriptions = list(BASE_SENSORS)
    if "battery" in advertised:
        descriptions.extend([BATTERY_SENSOR, BATTERY_STATE_SENSOR])
    if "volume" in advertised:
        descriptions.append(VOLUME_SENSOR)
    if "network_type" in advertised:
        descriptions.append(NETWORK_TYPE_SENSOR)
    if "wifi_ssid" in advertised:
        descriptions.append(WIFI_SSID_SENSOR)

    entities = [
        PCAgentSensor(
            runtime.coordinator,
            entry,
            description,
            runtime.device_info,
        )
        for description in descriptions
    ]
    if "microphone" in advertised and runtime.mic_coordinator is not None:
        entities.append(
            PCAgentSensor(
                runtime.mic_coordinator,
                entry,
                MICROPHONE_SENSOR,
                runtime.device_info,
            )
        )

    if runtime.activity_coordinator is not None:
        activity_descriptions = []
        if "active_app" in advertised:
            activity_descriptions.append(ACTIVE_APP_SENSOR)
        if "active_window_title" in advertised:
            activity_descriptions.append(ACTIVE_WINDOW_SENSOR)
        if "audio_output" in advertised:
            activity_descriptions.append(AUDIO_OUTPUT_SENSOR)
        entities.extend(
            PCAgentSensor(
                runtime.activity_coordinator,
                entry,
                description,
                runtime.device_info,
            )
            for description in activity_descriptions
        )

    async_add_entities(entities)


class PCAgentSensor(PCAgentEntity, SensorEntity):
    """One sensor backed by the agent state snapshot."""

    entity_description: SensorEntityDescription

    def __init__(
        self,
        coordinator,
        entry: ConfigEntry,
        description: SensorEntityDescription,
        device_info,
    ) -> None:
        super().__init__(coordinator, entry, description.key, device_info)
        self.entity_description = description

    @property
    def icon(self) -> str | None:
        if self.entity_description.key == "network_type":
            return {
                "wifi": "mdi:wifi",
                "ethernet": "mdi:ethernet",
            }.get(str(self.native_value), "mdi:lan")
        return self.entity_description.icon

    @property
    def native_value(self) -> float | int | str | None:
        return _value(self.entity_description.key, self.data)

    @property
    def extra_state_attributes(self) -> dict[str, float | str] | None:
        key = self.entity_description.key
        if key == "microphone_level":
            microphone = self.data.get("microphone") or {}
            dbfs = microphone.get("dbfs")
            if not isinstance(dbfs, (int, float)):
                return None
            return {"dbfs": round(float(dbfs), 1)}
        if key in ("active_app", "active_window_title"):
            app_id = self.data.get("active_app_id")
            if isinstance(app_id, str) and app_id:
                return {"app_id": app_id}
            return None
        if key == "audio_output_name":
            output = self.data.get("audio_output") or {}
            transport = output.get("transport")
            if isinstance(transport, str) and transport:
                return {"transport": transport}
            return None
        if key == "network_type":
            network = self.data.get("network") or {}
            attributes: dict[str, str | bool] = {}
            for source, target in (
                ("interface", "interface"),
                ("gateway", "gateway"),
            ):
                value = network.get(source)
                if isinstance(value, str) and value:
                    attributes[target] = value
            attributes["vpn"] = bool(network.get("vpn"))
            return attributes
        if key == "wifi_ssid":
            network = self.data.get("network") or {}
            interface = network.get("interface")
            if isinstance(interface, str) and interface:
                return {"interface": interface}
            return None
        return None


def _value(key: str, data: dict[str, Any]) -> float | int | None:
    if key == "cpu_percent":
        return _round(data.get("cpu_percent"), 1)
    if key == "memory_percent":
        return _round(data.get("memory_percent"), 1)
    if key == "uptime_seconds":
        return data.get("uptime_seconds")
    if key == "disk_used_percent":
        disks = data.get("disks") or []
        return _round(disks[0].get("used_percent"), 1) if disks else None
    if key == "network_rx":
        return _round((data.get("network") or {}).get("rx_bytes_per_second"), 0)
    if key == "network_tx":
        return _round((data.get("network") or {}).get("tx_bytes_per_second"), 0)
    if key == "battery_percent":
        battery = data.get("battery") or {}
        return _round(battery.get("percent"), 0)
    if key == "battery_state":
        return (data.get("battery") or {}).get("state") or None
    if key == "volume_level":
        volume = data.get("volume") or {}
        return volume.get("level")
    if key == "microphone_level":
        microphone = data.get("microphone") or {}
        return _round(microphone.get("level_percent"), 0)
    if key == "active_app":
        return data.get("active_app") or None
    if key == "active_window_title":
        return data.get("active_window_title") or None
    if key == "audio_output_name":
        return (data.get("audio_output") or {}).get("name") or None
    if key == "network_type":
        return (data.get("network") or {}).get("type") or None
    if key == "wifi_ssid":
        return (data.get("network") or {}).get("ssid") or None
    return None


def _round(value: Any, digits: int) -> float | None:
    if not isinstance(value, (int, float)):
        return None
    return round(float(value), digits)
