"""Tests for media, audio output switching, Wake-on-LAN and the online sensor."""

import asyncio
from unittest.mock import AsyncMock, patch

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry

from custom_components.pc_agent.api import PCAgentConnectionError
from custom_components.pc_agent.const import (
    CONF_DEVICE_ID,
    CONF_HOST,
    CONF_PORT,
    CONF_TOKEN,
    DOMAIN,
)
from custom_components.pc_agent.wol import build_magic_packet

BASE_INFO = {
    "api_version": 1,
    "agent_version": "0.5.0",
    "device_id": "device-1",
    "name": "Desktop",
    "os": "windows",
    "arch": "amd64",
    "api_port": 8765,
    "ui_port": 8766,
    "pairing": False,
    "capabilities": {
        "sensors": ["cpu", "memory", "uptime", "disk", "network", "media", "active_app", "audio_output"],
        "actions": [
            "lock",
            "sleep",
            "monitor_off",
            "set_volume",
            "set_mute",
            "set_audio_output",
            "media_play",
            "media_pause",
            "media_stop",
            "media_next",
            "media_previous",
            "media_seek",
        ],
        "features": ["notify", "media"],
    },
}

STATE = {
    "updated_at": "2026-12-14T12:00:00Z",
    "cpu_percent": 10.0,
    "memory_percent": 20.0,
    "uptime_seconds": 100,
    "disks": [{"mount": "C:\\", "used_percent": 50.0}],
    "network": {"rx_bytes_per_second": 1, "tx_bytes_per_second": 2},
    "wake_on_lan": {
        "supported": True,
        "enabled": True,
        "mac": "AA:BB:CC:DD:EE:FF",
        "interface": "Ethernet",
        "broadcast": "192.168.1.255",
    },
}

ACTIVITY = {
    "active_app": "Spotify",
    "audio_output": {
        "id": "dev-airpods",
        "name": "AirPods",
        "transport": "bluetooth",
        "headphones": True,
        "default": True,
    },
    "audio_outputs": [
        {"id": "dev-speakers", "name": "Speakers", "transport": "built-in", "default": False},
        {"id": "dev-airpods", "name": "AirPods", "transport": "bluetooth", "headphones": True, "default": True},
    ],
    "media": {
        "state": "playing",
        "app": "Spotify",
        "title": "Song",
        "artist": "Artist",
        "album": "Album",
        "position_sec": 42,
        "duration_sec": 200,
        "can_seek": True,
        "can_next": True,
        "can_prev": True,
        "artwork_hash": "abc123",
    },
    "updated_at": "2026-12-14T12:00:00Z",
}


async def _empty_events(*args, **kwargs):
    await asyncio.sleep(0.05)
    return {"events": [], "cursor": 0}


def _entry(data_extra=None):
    data = {
        CONF_HOST: "192.168.1.50",
        CONF_PORT: 8765,
        CONF_TOKEN: "test-token",
        CONF_DEVICE_ID: "device-1",
    }
    if data_extra:
        data.update(data_extra)
    return MockConfigEntry(
        domain=DOMAIN,
        title="Desktop",
        unique_id="device-1",
        data=data,
        options={},
    )


def test_magic_packet():
    packet = build_magic_packet("AA:BB:CC:DD:EE:FF")
    assert len(packet) == 102
    assert packet[:6] == b"\xff" * 6
    assert packet[6:12] == bytes.fromhex("aabbccddeeff")
    assert packet.count(b"\xff") >= 6
    with pytest.raises(ValueError):
        build_magic_packet("not-a-mac")


@pytest.mark.asyncio
async def test_online_sensor_and_wol_when_pc_is_off(hass):
    """Stored capabilities keep entities alive while the PC is unreachable."""
    entry = _entry(
        {
            "info": {
                "name": "Desktop",
                "os": "windows",
                "arch": "amd64",
                "agent_version": "0.5.0",
                "capabilities": {"sensors": ["cpu"], "actions": [], "features": []},
            },
            "wol": {"mac": "AA:BB:CC:DD:EE:FF", "broadcast": "192.168.1.255"},
            "artwork_token": "token-1",
        }
    )
    entry.add_to_hass(hass)

    offline = AsyncMock(side_effect=PCAgentConnectionError("offline"))
    with (
        patch("custom_components.pc_agent.PCAgentClient.get_info", new=offline),
        patch("custom_components.pc_agent.PCAgentClient.get_state", new=offline),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_events",
            new=AsyncMock(side_effect=_empty_events),
        ),
    ):
        assert await hass.config_entries.async_setup(entry.entry_id)
        await hass.async_block_till_done()

    online = hass.states.get("binary_sensor.desktop_online")
    assert online is not None
    assert online.state == "off"

    button = hass.states.get("button.desktop_wake_on_lan")
    assert button is not None
    assert button.state != "unavailable"


@pytest.mark.asyncio
async def test_media_audio_output_and_wake_entities(hass):
    """Media player, audio output select and WoL button are wired to actions."""
    entry = _entry()
    entry.add_to_hass(hass)

    post_action = AsyncMock(return_value={"ok": True})
    send_magic = AsyncMock()

    with (
        patch(
            "custom_components.pc_agent.PCAgentClient.get_info",
            new=AsyncMock(return_value=BASE_INFO),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_state",
            new=AsyncMock(return_value=STATE),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_activity",
            new=AsyncMock(return_value=ACTIVITY),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_media_presets",
            new=AsyncMock(
                return_value={"presets": [{"id": "chill", "name": "Chill", "app": "spotify"}]}
            ),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_apps",
            new=AsyncMock(
                return_value={
                    "apps": [],
                    "rdp_profiles": [{"id": "office", "name": "Office"}],
                    "rdp_configured": True,
                }
            ),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_steam_games",
            new=AsyncMock(return_value={"games": []}),
        ),
        patch(
            "custom_components.pc_agent.PCAgentClient.get_events",
            new=AsyncMock(side_effect=_empty_events),
        ),
        patch("custom_components.pc_agent.PCAgentClient.post_action", new=post_action),
        patch("custom_components.pc_agent.button.async_send_magic_packet", new=send_magic),
    ):
        assert await hass.config_entries.async_setup(entry.entry_id)
        await hass.async_block_till_done()
        await hass.async_block_till_done()

        media = hass.states.get("media_player.desktop_media")
        assert media is not None
        assert media.state == "playing"
        assert media.attributes["media_title"] == "Song"
        assert media.attributes["media_artist"] == "Artist"
        assert media.attributes["app_name"] == "Spotify"
        assert "abc123" in media.attributes["entity_picture"]
        assert media.attributes["source_list"] == ["Chill"]

        audio = hass.states.get("select.desktop_audio_output")
        assert audio is not None
        assert audio.state == "AirPods"
        assert set(audio.attributes["options"]) == {"Speakers", "AirPods"}

        media_preset = hass.states.get("button.desktop_play_chill")
        assert media_preset is not None
        await hass.services.async_call(
            "button",
            "press",
            {"entity_id": "button.desktop_play_chill"},
            blocking=True,
        )
        post_action.assert_any_await("media_play_preset", {"id": "chill"})

        rdp = hass.states.get("button.desktop_launch_office")
        assert rdp is not None
        await hass.services.async_call(
            "button",
            "press",
            {"entity_id": "button.desktop_launch_office"},
            blocking=True,
        )
        post_action.assert_any_await("launch_rdp", {"id": "office"})

        play_preset = hass.states.get("button.desktop_play_chill")
        assert play_preset is not None
        await hass.services.async_call(
            "button",
            "press",
            {"entity_id": "button.desktop_play_chill"},
            blocking=True,
        )
        post_action.assert_any_await("media_play_preset", {"id": "chill"})

        rdp = hass.states.get("button.desktop_launch_office")
        assert rdp is not None
        await hass.services.async_call(
            "button",
            "press",
            {"entity_id": "button.desktop_launch_office"},
            blocking=True,
        )
        post_action.assert_any_await("launch_rdp", {"id": "office"})

        button = hass.states.get("button.desktop_wake_on_lan")
        assert button is not None
        assert button.attributes["mac"] == "AA:BB:CC:DD:EE:FF"

        await hass.services.async_call(
            "media_player",
            "media_pause",
            {"entity_id": "media_player.desktop_media"},
            blocking=True,
        )
        post_action.assert_any_await("media_pause", {})

        await hass.services.async_call(
            "media_player",
            "select_source",
            {"entity_id": "media_player.desktop_media", "source": "Chill"},
            blocking=True,
        )
        post_action.assert_any_await("media_play_preset", {"id": "chill"})

        await hass.services.async_call(
            "select",
            "select_option",
            {"entity_id": "select.desktop_audio_output", "option": "Speakers"},
            blocking=True,
        )
        post_action.assert_any_await("set_audio_output", {"id": "dev-speakers"})

        await hass.services.async_call(
            "button",
            "press",
            {"entity_id": "button.desktop_wake_on_lan"},
            blocking=True,
        )
        send_magic.assert_awaited_once_with(
            hass, "AA:BB:CC:DD:EE:FF", "192.168.1.255", 9
        )
