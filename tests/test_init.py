"""Setup tests for PC Agent."""

import asyncio
from unittest.mock import AsyncMock, patch

import pytest
from homeassistant.core import callback
from homeassistant.helpers import device_registry as dr
from homeassistant.helpers.dispatcher import async_dispatcher_send
from pytest_homeassistant_custom_component.common import MockConfigEntry

from custom_components.pc_agent.const import (
    CONF_DEVICE_ID,
    CONF_HOST,
    CONF_PORT,
    CONF_TOKEN,
    DOMAIN,
)

INFO = {
    "api_version": 1,
    "agent_version": "0.1.0",
    "device_id": "device-1",
    "name": "Desktop",
    "os": "darwin",
    "arch": "arm64",
    "api_port": 8765,
    "ui_port": 8766,
    "pairing": False,
    "capabilities": {
        "sensors": [
            "cpu",
            "memory",
            "uptime",
            "disk",
            "network",
            "battery",
            "presence",
            "volume",
            "locked",
            "display",
            "microphone",
            "active_app",
            "active_window_title",
            "fullscreen",
            "microphone_in_use",
            "audio_output",
            "headphones",
            "network_type",
            "wifi_ssid",
        ],
        "actions": ["lock", "sleep", "monitor_off", "set_volume", "set_mute"],
        "features": ["notify"],
    },
}

STATE = {
    "updated_at": "2026-12-06T00:00:00Z",
    "cpu_percent": 12.3,
    "memory_percent": 45.6,
    "memory_used_bytes": 1,
    "memory_total_bytes": 2,
    "uptime_seconds": 100,
    "disks": [{"mount": "/", "used_percent": 50.0}],
    "network": {
        "rx_bytes_per_second": 100,
        "tx_bytes_per_second": 200,
        "type": "wifi",
        "interface": "en0",
        "ssid": "Home",
        "gateway": "192.168.1.1",
        "vpn": False,
    },
    "battery": {"percent": 80, "state": "Charging"},
    "presence": {"present": True, "idle_seconds": 1},
    "volume": {"level": 42, "muted": False},
    "microphone": {"level_percent": 37.5, "dbfs": -37.5},
    "locked": False,
    "display_on": True,
}

ACTIVITY = {
    "active_app": "Safari",
    "active_app_id": "com.apple.Safari",
    "active_window_title": "Inbox",
    "fullscreen": False,
    "accessibility_granted": True,
    "microphone_in_use": True,
    "microphone_agent_capture": False,
    "audio_output": {
        "name": "AirPods",
        "transport": "bluetooth",
        "headphones": True,
    },
}


async def _empty_events(*args, **kwargs):
    await asyncio.sleep(0.05)
    return {"events": [], "cursor": 0}


@pytest.mark.asyncio
async def test_setup_entry_creates_entities(hass):
    """The coordinator creates the expected entities."""
    entry = MockConfigEntry(
        domain=DOMAIN,
        title="Desktop",
        unique_id="device-1",
        data={
            CONF_HOST: "192.168.1.50",
            CONF_PORT: 8765,
            CONF_TOKEN: "test-token",
            CONF_DEVICE_ID: "device-1",
        },
        options={},
    )
    entry.add_to_hass(hass)

    with (
        patch(
            "custom_components.pc_agent.PCAgentClient.get_info",
            new=AsyncMock(return_value=INFO),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_state",
            new=AsyncMock(return_value=STATE),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_microphone",
            new=AsyncMock(
                return_value={
                    "microphone": {"level_percent": 37.5, "dbfs": -37.5}
                }
            ),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_activity",
            new=AsyncMock(return_value=ACTIVITY),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_events",
            new=AsyncMock(side_effect=_empty_events),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_apps",
            new=AsyncMock(
                return_value={
                    "apps": [
                        {
                            "id": "chrome",
                            "name": "Google Chrome",
                            "icon": "mdi:google-chrome",
                        }
                    ],
                    "rdp_configured": True,
                }
            ),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_steam_games",
            new=AsyncMock(
                return_value={
                    "games": [{"app_id": 730, "name": "Counter-Strike 2"}]
                }
            ),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_media_presets",
            new=AsyncMock(return_value={"presets": []}),
        ),
    ):
        assert await hass.config_entries.async_setup(entry.entry_id)
        await hass.async_block_till_done()

    cpu = hass.states.get("sensor.desktop_cpu_usage")
    assert cpu is not None
    assert cpu.state == "12.3"

    memory = hass.states.get("sensor.desktop_memory_usage")
    assert memory is not None
    assert memory.state == "45.6"

    assert hass.states.get("binary_sensor.desktop_presence") is not None
    assert hass.states.get("binary_sensor.desktop_locked") is not None
    battery_state = hass.states.get("sensor.desktop_battery_state")
    assert battery_state is not None
    assert battery_state.state == "Charging"
    assert hass.states.get("button.desktop_lock") is not None
    assert hass.states.get("number.desktop_volume") is not None
    assert hass.states.get("switch.desktop_mute") is not None
    assert hass.states.get("notify.desktop_notification") is not None
    mic = hass.states.get("sensor.desktop_microphone_level")
    assert mic is not None
    assert mic.state == "38.0"
    assert mic.attributes["dbfs"] == -37.5

    active_app = hass.states.get("sensor.desktop_active_app")
    assert active_app is not None
    assert active_app.state == "Safari"
    assert active_app.attributes["app_id"] == "com.apple.Safari"

    window = hass.states.get("sensor.desktop_active_window_title")
    assert window is not None
    assert window.state == "Inbox"

    network_type = hass.states.get("sensor.desktop_network_type")
    assert network_type is not None
    assert network_type.state == "wifi"
    assert network_type.attributes["interface"] == "en0"
    ssid = hass.states.get("sensor.desktop_wi_fi_ssid")
    assert ssid is not None
    assert ssid.state == "Home"

    assert hass.states.get("binary_sensor.desktop_fullscreen") is not None
    microphone = hass.states.get("binary_sensor.desktop_microphone_in_use")
    assert microphone is not None
    assert microphone.state == "on"
    assert microphone.attributes["agent_capture"] is False
    headphones = hass.states.get("binary_sensor.desktop_headphones_connected")
    assert headphones is not None
    assert headphones.state == "on"
    assert hass.states.get("event.desktop_session_event") is not None
    assert hass.states.get("event.desktop_app_event") is not None
    assert hass.states.get("button.desktop_launch_google_chrome") is not None
    assert hass.states.get("button.desktop_launch_rdp") is not None
    assert hass.states.get("button.desktop_launch_steam_game") is not None
    steam = hass.states.get("select.desktop_steam_game")
    assert steam is not None
    assert steam.attributes["options"] == ["Counter-Strike 2"]
    online = hass.states.get("binary_sensor.desktop_online")
    assert online is not None
    assert online.state == "on"

    async_dispatcher_send(
        hass,
        f"{DOMAIN}_event_{entry.entry_id}",
        {"type": "locked", "data": {}},
    )
    await hass.async_block_till_done()
    session_event = hass.states.get("event.desktop_session_event")
    assert session_event is not None
    assert session_event.attributes["event_type"] == "locked"


@pytest.mark.asyncio
async def test_device_triggers(hass):
    """Device triggers are exposed and receive agent events."""
    entry = MockConfigEntry(
        domain=DOMAIN,
        title="Desktop",
        unique_id="device-1",
        data={
            CONF_HOST: "192.168.1.50",
            CONF_PORT: 8765,
            CONF_TOKEN: "test-token",
            CONF_DEVICE_ID: "device-1",
        },
        options={},
    )
    entry.add_to_hass(hass)

    with (
        patch(
            "custom_components.pc_agent.PCAgentClient.get_info",
            new=AsyncMock(return_value=INFO),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_state",
            new=AsyncMock(return_value=STATE),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_microphone",
            new=AsyncMock(return_value={"microphone": None}),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_activity",
            new=AsyncMock(return_value=ACTIVITY),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_events",
            new=AsyncMock(side_effect=_empty_events),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_apps",
            new=AsyncMock(return_value={"apps": [], "rdp_configured": False}),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_steam_games",
            new=AsyncMock(return_value={"games": []}),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_media_presets",
            new=AsyncMock(return_value={"presets": []}),
        ),
    ):
        assert await hass.config_entries.async_setup(entry.entry_id)
        await hass.async_block_till_done()

    device = dr.async_get(hass).async_get_device(
        identifiers={(DOMAIN, "device-1")}
    )
    assert device is not None

    from custom_components.pc_agent.device_trigger import (
        async_attach_trigger,
        async_get_triggers,
    )

    triggers = await async_get_triggers(hass, device.id)
    types = {trigger["type"] for trigger in triggers}
    assert "locked" in types
    assert "headphones_connected" in types
    assert "app_started" in types

    received: list[dict] = []

    @callback
    def action(payload: dict) -> None:
        received.append(payload)

    unsubscribe = await async_attach_trigger(
        hass,
        {
            "platform": "device",
            "domain": DOMAIN,
            "device_id": device.id,
            "type": "app_started",
        },
        action,
        {},
    )
    assert unsubscribe is not None

    async_dispatcher_send(
        hass,
        f"{DOMAIN}_event_{entry.entry_id}",
        {
            "type": "app_started",
            "data": {"app_id": "com.example.App", "app_name": "Example"},
        },
    )
    await hass.async_block_till_done()
    assert received
    assert received[0]["app_id"] == "com.example.App"
    unsubscribe()
