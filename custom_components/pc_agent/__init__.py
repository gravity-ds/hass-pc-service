"""PC Agent integration."""

from __future__ import annotations

import asyncio
import logging
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from homeassistant.components.http import StaticPathConfig
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import Platform
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryNotReady
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.dispatcher import async_dispatcher_send

from .api import (
    PCAgentAPIError,
    PCAgentAuthError,
    PCAgentClient,
    PCAgentConnectionError,
    PCAgentError,
)
from .const import (
    CARD_DIRECTORY,
    CARD_URL,
    CONF_DEVICE_ID,
    CONF_HOST,
    CONF_MIC_SCAN_INTERVAL,
    CONF_PORT,
    CONF_SCAN_INTERVAL,
    CONF_TOKEN,
    DEFAULT_ACTIVITY_SCAN_INTERVAL,
    DEFAULT_MIC_SCAN_INTERVAL,
    DEFAULT_SCAN_INTERVAL,
    DOMAIN,
    INTEGRATION_VERSION,
)
from .coordinator import (
    PCAgentActivityCoordinator,
    PCAgentCoordinator,
    PCAgentMicrophoneCoordinator,
)

_LOGGER = logging.getLogger(__name__)

CARD_PATH = Path(__file__).parent / "www"
CARD_REGISTERED = f"{DOMAIN}_card_registered"

PLATFORMS: list[Platform] = [
    Platform.SENSOR,
    Platform.BINARY_SENSOR,
    Platform.BUTTON,
    Platform.NUMBER,
    Platform.SWITCH,
    Platform.NOTIFY,
    Platform.EVENT,
    Platform.SELECT,
]


@dataclass
class SteamSelection:
    """Shared selection between the Steam select and launch button."""

    games: list[dict[str, Any]]
    selected_name: str | None = None

    def select(self, name: str) -> None:
        self.selected_name = name

    def app_id(self) -> int | None:
        for game in self.games:
            if game.get("name") == self.selected_name:
                try:
                    return int(game["app_id"])
                except (KeyError, TypeError, ValueError):
                    return None
        return None


@dataclass
class PCAgentRuntimeData:
    """Runtime objects for one configured PC."""

    client: PCAgentClient
    coordinator: PCAgentCoordinator
    mic_coordinator: PCAgentMicrophoneCoordinator | None
    activity_coordinator: PCAgentActivityCoordinator | None
    apps: list[dict[str, Any]]
    rdp_configured: bool
    steam: SteamSelection
    info: dict[str, Any]
    device_info: DeviceInfo


PCAgentConfigEntry = ConfigEntry


async def async_setup(hass: HomeAssistant, config: dict[str, Any]) -> bool:
    """Register the bundled Lovelace card when the integration is loaded."""
    await _async_register_card(hass)
    return True


async def _async_register_card(hass: HomeAssistant) -> None:
    """Serve the PC Agent card and make it available to the frontend."""
    if hass.data.get(CARD_REGISTERED):
        return
    hass.data[CARD_REGISTERED] = True

    try:
        await hass.http.async_register_static_paths(
            [StaticPathConfig(CARD_DIRECTORY, str(CARD_PATH), False)]
        )
    except Exception as err:  # noqa: BLE001 - never fail setup for a card
        _LOGGER.warning("Could not serve the PC Agent card: %s", err)
        return

    try:
        from homeassistant.components.frontend import add_extra_js_url

        add_extra_js_url(hass, f"{CARD_URL}?v={INTEGRATION_VERSION}")
    except Exception as err:  # noqa: BLE001 - frontend may be disabled
        _LOGGER.debug("Could not register the PC Agent card module: %s", err)


async def async_setup_entry(hass: HomeAssistant, entry: PCAgentConfigEntry) -> bool:
    """Set up PC Agent from a config entry."""
    await _async_register_card(hass)
    host = entry.data[CONF_HOST]
    port = entry.data[CONF_PORT]
    client = PCAgentClient(
        async_get_clientsession(hass),
        host,
        port,
        entry.data.get(CONF_TOKEN),
    )

    try:
        info = await client.get_info()
        client.assert_compatible(info)
    except PCAgentConnectionError as err:
        raise ConfigEntryNotReady(f"Could not reach PC Agent at {host}:{port}") from err
    except PCAgentAPIError as err:
        raise ConfigEntryNotReady(str(err)) from err

    device_id = entry.unique_id or entry.data.get(CONF_DEVICE_ID) or entry.entry_id
    device_info = DeviceInfo(
        identifiers={(DOMAIN, device_id)},
        name=info.get("name") or entry.title,
        manufacturer="PC Agent",
        model=_model(info),
        sw_version=info.get("agent_version"),
    )

    coordinator = PCAgentCoordinator(
        hass,
        client,
        entry.options.get(CONF_SCAN_INTERVAL, DEFAULT_SCAN_INTERVAL),
        entry,
    )
    await coordinator.async_config_entry_first_refresh()

    mic_coordinator: PCAgentMicrophoneCoordinator | None = None
    if "microphone" in set(info.get("capabilities", {}).get("sensors", [])):
        mic_coordinator = PCAgentMicrophoneCoordinator(
            hass,
            client,
            entry.options.get(
                CONF_MIC_SCAN_INTERVAL, DEFAULT_MIC_SCAN_INTERVAL
            ),
            entry,
        )
        await mic_coordinator.async_refresh()

    sensors = set(info.get("capabilities", {}).get("sensors", []))
    activity_coordinator: PCAgentActivityCoordinator | None = None
    if sensors & {
        "active_app",
        "active_window_title",
        "fullscreen",
        "microphone_in_use",
        "audio_output",
        "headphones",
    }:
        activity_coordinator = PCAgentActivityCoordinator(
            hass,
            client,
            DEFAULT_ACTIVITY_SCAN_INTERVAL,
            entry,
        )
        await activity_coordinator.async_refresh()

    apps: list[dict[str, Any]] = []
    rdp_configured = False
    try:
        apps_payload = await client.get_apps()
        apps = list(apps_payload.get("apps") or [])
        rdp_configured = bool(apps_payload.get("rdp_configured"))
    except PCAgentError as err:
        _LOGGER.debug("Could not load allowlisted apps: %s", err)

    steam_games: list[dict[str, Any]] = []
    try:
        steam_payload = await client.get_steam_games()
        steam_games = list(steam_payload.get("games") or [])
    except PCAgentError as err:
        _LOGGER.debug("Could not load Steam games: %s", err)

    entry.runtime_data = PCAgentRuntimeData(
        client=client,
        coordinator=coordinator,
        mic_coordinator=mic_coordinator,
        activity_coordinator=activity_coordinator,
        apps=apps,
        rdp_configured=rdp_configured,
        steam=SteamSelection(steam_games),
        info=info,
        device_info=device_info,
    )

    entry.async_create_background_task(
        hass,
        _event_listener(hass, entry, client),
        f"{DOMAIN}_events_{entry.entry_id}",
    )
    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)
    entry.async_on_unload(entry.add_update_listener(_async_update_listener))
    return True


async def _event_listener(
    hass: HomeAssistant, entry: PCAgentConfigEntry, client: PCAgentClient
) -> None:
    """Long-poll agent events and dispatch them to event entities/triggers."""
    cursor = -1
    _LOGGER.debug("PC Agent event listener started for %s", entry.title)
    while True:
        try:
            payload = await client.get_events(cursor, wait=25)
        except PCAgentAuthError as err:
            _LOGGER.warning("PC Agent event listener auth failed: %s", err)
            return
        except PCAgentError as err:
            _LOGGER.warning("PC Agent event listener error: %s", err)
            await asyncio.sleep(5)
            continue

        cursor = int(payload.get("cursor", cursor))
        events = payload.get("events") or []
        if events:
            _LOGGER.debug(
                "PC Agent received %d event(s), cursor=%s",
                len(events),
                cursor,
            )
        for event in events:
            async_dispatcher_send(
                hass, f"{DOMAIN}_event_{entry.entry_id}", event
            )


async def async_unload_entry(hass: HomeAssistant, entry: PCAgentConfigEntry) -> bool:
    """Unload a config entry."""
    return await hass.config_entries.async_unload_platforms(entry, PLATFORMS)


async def _async_update_listener(
    hass: HomeAssistant, entry: PCAgentConfigEntry
) -> None:
    """Reload when options change."""
    await hass.config_entries.async_reload(entry.entry_id)


def _model(info: dict[str, Any]) -> str:
    parts = [info.get("os"), info.get("arch")]
    return " · ".join(str(part) for part in parts if part) or "PC"
