"""Tests for the artwork proxy and Wake-on-LAN options."""

from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry

from custom_components.pc_agent import PCAgentArtworkView
from custom_components.pc_agent.const import (
    CONF_DEVICE_ID,
    CONF_HOST,
    CONF_PORT,
    CONF_TOKEN,
    CONF_WOL_BROADCAST,
    CONF_WOL_PORT,
    DOMAIN,
)
from custom_components.pc_agent.media_player import PCAgentMediaPlayer
from custom_components.pc_agent.wol import async_send_magic_packet, build_magic_packet


@pytest.mark.asyncio
async def test_artwork_view_proxies_and_caches(hass):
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
    )
    entry.add_to_hass(hass)
    client = SimpleNamespace(get_artwork=AsyncMock(return_value=(b"jpeg-bytes", "image/jpeg")))
    entry.runtime_data = SimpleNamespace(
        client=client, artwork_token="secret-token", artwork_cache={}
    )
    view = PCAgentArtworkView(hass)

    response = await view.get(None, entry.entry_id, "secret-token", "hash-1")
    assert response.status == 200
    assert response.body == b"jpeg-bytes"
    assert response.content_type == "image/jpeg"
    assert "max-age" in response.headers["Cache-Control"]
    assert client.get_artwork.await_count == 1

    cached = await view.get(None, entry.entry_id, "secret-token", "hash-1")
    assert cached.status == 200
    assert client.get_artwork.await_count == 1

    denied = await view.get(None, entry.entry_id, "wrong-token", "hash-1")
    assert denied.status == 404

    missing = await view.get(None, "no-such-entry", "secret-token", "hash-1")
    assert missing.status == 404


@pytest.mark.asyncio
async def test_artwork_view_rejects_non_image_mime(hass):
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
    )
    entry.add_to_hass(hass)
    client = SimpleNamespace(
        get_artwork=AsyncMock(return_value=(b"<html><script>alert(1)</script></html>", "text/html"))
    )
    entry.runtime_data = SimpleNamespace(
        client=client, artwork_token="secret-token", artwork_cache={}
    )
    view = PCAgentArtworkView(hass)

    response = await view.get(None, entry.entry_id, "secret-token", "hash-1")
    assert response.status == 404


def test_magic_packet_accepts_common_mac_formats():
    expected = build_magic_packet("AA:BB:CC:DD:EE:FF")
    assert build_magic_packet("aa-bb-cc-dd-ee-ff") == expected
    assert build_magic_packet("aabbccddeeff") == expected


@pytest.mark.asyncio
async def test_send_magic_packet_uses_broadcast_and_port(hass, monkeypatch):
    calls = []

    def fake_send(packet, broadcast, port):
        calls.append((packet, broadcast, port))

    import custom_components.pc_agent.wol as wol_module

    monkeypatch.setattr(wol_module, "_send_packet", fake_send)
    await async_send_magic_packet(hass, "AA:BB:CC:DD:EE:FF", "192.168.1.255", 7)
    assert len(calls) == 1
    packet, broadcast, port = calls[0]
    assert len(packet) == 102
    assert broadcast == "192.168.1.255"
    assert port == 7


@pytest.mark.asyncio
async def test_wake_button_options_override_defaults(hass):
    from custom_components.pc_agent.button import PCAgentWakeOnLanButton

    entry = MockConfigEntry(
        domain=DOMAIN,
        title="Desktop",
        unique_id="device-1",
        data={
            CONF_HOST: "192.168.1.50",
            CONF_PORT: 8765,
            CONF_TOKEN: "test-token",
            CONF_DEVICE_ID: "device-1",
            "wol": {"mac": "AA:BB:CC:DD:EE:FF", "broadcast": "192.168.1.255"},
        },
        options={CONF_WOL_BROADCAST: "10.0.0.255", CONF_WOL_PORT: 7},
    )
    entry.add_to_hass(hass)
    button = PCAgentWakeOnLanButton(SimpleNamespace(device_info=None), entry)
    assert button._wol_settings() == ("AA:BB:CC:DD:EE:FF", "10.0.0.255", 7)


@pytest.mark.asyncio
async def test_media_player_rejects_unknown_content(hass):
    from homeassistant.exceptions import HomeAssistantError

    runtime = SimpleNamespace(
        media_presets=[{"id": "chill", "name": "Chill"}],
        coordinator=SimpleNamespace(async_execute=AsyncMock()),
        artwork_token="tok",
        device_info=None,
    )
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
    )
    entry.add_to_hass(hass)
    coordinator = SimpleNamespace(data={}, config_entry=entry, async_request_refresh=AsyncMock())
    player = PCAgentMediaPlayer.__new__(PCAgentMediaPlayer)
    player.coordinator = coordinator
    player._runtime = runtime
    player._attr_source = None
    player.hass = hass
    player.async_write_ha_state = lambda: None

    with pytest.raises(HomeAssistantError):
        await player.async_play_media("music", "file:///etc/passwd")
    runtime.coordinator.async_execute.assert_not_awaited()

    await player.async_play_media("music", "https://example.com/stream.mp3")
    runtime.coordinator.async_execute.assert_awaited_with(
        "media_play_content", {"content": "https://example.com/stream.mp3"}
    )

    await player.async_play_media("music", "chill")
    runtime.coordinator.async_execute.assert_awaited_with(
        "media_play_preset", {"id": "chill"}
    )
