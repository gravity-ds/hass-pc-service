"""PC Agent integration."""

from __future__ import annotations

import asyncio
import logging
import secrets
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from aiohttp import web
from homeassistant.components.http import HomeAssistantView, StaticPathConfig
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import Platform
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryAuthFailed  # noqa: F401
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.dispatcher import async_dispatcher_send

from .api import (
    PCAgentAuthError,
    PCAgentClient,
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
from .helpers import stored_info, stored_wol

_LOGGER = logging.getLogger(__name__)

CARD_PATH = Path(__file__).parent / "www"
CARD_REGISTERED = f"{DOMAIN}_card_registered"
ARTWORK_VIEW_REGISTERED = f"{DOMAIN}_artwork_view_registered"

ALLOWED_ARTWORK_MIME = {
    "image/jpeg",
    "image/png",
    "image/webp",
    "image/gif",
}
EVENT_RETRY_INITIAL = 5.0
EVENT_RETRY_MAX = 300.0

ACTIVITY_SENSORS = {
    "active_app",
    "active_window_title",
    "fullscreen",
    "microphone_in_use",
    "audio_output",
    "headphones",
    "media",
}

PLATFORMS: list[Platform] = [
    Platform.SENSOR,
    Platform.BINARY_SENSOR,
    Platform.BUTTON,
    Platform.NUMBER,
    Platform.SWITCH,
    Platform.NOTIFY,
    Platform.EVENT,
    Platform.SELECT,
    Platform.MEDIA_PLAYER,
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
    rdp_profiles: list[dict[str, Any]]
    steam: SteamSelection
    info: dict[str, Any]
    device_info: DeviceInfo
    media_presets: list[dict[str, Any]] = field(default_factory=list)
    artwork_token: str = ""
    artwork_cache: dict[str, tuple[bytes, str]] = field(default_factory=dict)
    last_ok: float = 0.0


PCAgentConfigEntry = ConfigEntry


async def async_setup(hass: HomeAssistant, config: dict[str, Any]) -> bool:
    """Register the bundled Lovelace card and the artwork proxy."""
    await _async_register_card(hass)
    _async_register_artwork_view(hass)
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


def _async_register_artwork_view(hass: HomeAssistant) -> None:
    if hass.data.get(ARTWORK_VIEW_REGISTERED):
        return
    hass.data[ARTWORK_VIEW_REGISTERED] = True
    hass.http.register_view(PCAgentArtworkView(hass))


class PCAgentArtworkView(HomeAssistantView):
    """Proxy cover art from the agent using an unguessable per-entry token."""

    url = "/api/pc_agent/artwork/{entry_id}/{token}/{hash}"
    name = "api:pc_agent:artwork"
    requires_auth = False

    def __init__(self, hass: HomeAssistant) -> None:
        self.hass = hass

    async def get(
        self, request: web.Request, entry_id: str, token: str, hash: str
    ) -> web.StreamResponse:
        entry = self.hass.config_entries.async_get_entry(entry_id)
        if entry is None or entry.domain != DOMAIN:
            return web.Response(status=404)
        runtime = getattr(entry, "runtime_data", None)
        if (
            runtime is None
            or not getattr(runtime, "artwork_token", "")
            or not secrets.compare_digest(runtime.artwork_token, token)
        ):
            return web.Response(status=404)

        cached = runtime.artwork_cache.get(hash)
        if cached is None:
            try:
                data, mime = await runtime.client.get_artwork(hash)
            except PCAgentError:
                return web.Response(status=404)
            if not data or len(data) > 4 * 1024 * 1024:
                return web.Response(status=404)
            normalized = str(mime or "").split(";", 1)[0].strip().lower()
            if normalized == "image/jpg":
                normalized = "image/jpeg"
            if normalized not in ALLOWED_ARTWORK_MIME:
                return web.Response(status=404)
            cached = (data, normalized)
            runtime.artwork_cache = {hash: cached}
        data, mime = cached
        return web.Response(
            body=data,
            content_type=mime or "image/jpeg",
            headers={
                "Cache-Control": "public, max-age=86400",
                "X-Content-Type-Options": "nosniff",
            },
        )


async def async_setup_entry(hass: HomeAssistant, entry: PCAgentConfigEntry) -> bool:
    """Set up PC Agent from a config entry.

    The setup is resilient: if the PC is powered off or unreachable, entities
    are still created from the capabilities cached in the entry, normal
    entities become unavailable, the online sensor reports off and the
    Wake-on-LAN button stays available.
    """
    await _async_register_card(hass)
    _async_register_artwork_view(hass)

    host = entry.data[CONF_HOST]
    port = entry.data[CONF_PORT]
    client = PCAgentClient(
        async_get_clientsession(hass),
        host,
        port,
        entry.data.get(CONF_TOKEN),
    )

    stored = entry.data.get("info") if isinstance(entry.data.get("info"), dict) else {}
    live_info: dict[str, Any] | None = None
    try:
        live_info = await client.get_info()
        client.assert_compatible(live_info)
    except PCAgentError as err:
        _LOGGER.warning("PC Agent %s is not reachable right now: %s", entry.title, err)
    info: dict[str, Any] = live_info if isinstance(live_info, dict) else stored

    device_id = entry.unique_id or entry.data.get(CONF_DEVICE_ID) or entry.entry_id
    device_kwargs: dict[str, Any] = {
        "identifiers": {(DOMAIN, device_id)},
        "name": info.get("name") or entry.title,
        "manufacturer": "PC Agent",
    }
    model = _model(info)
    if model != "PC":
        device_kwargs["model"] = model
    if info.get("agent_version"):
        device_kwargs["sw_version"] = info["agent_version"]
    device_info = DeviceInfo(**device_kwargs)

    sensors = set((info.get("capabilities") or {}).get("sensors", []))
    coordinator = PCAgentCoordinator(
        hass,
        client,
        entry.options.get(CONF_SCAN_INTERVAL, DEFAULT_SCAN_INTERVAL),
        entry,
    )
    await coordinator.async_refresh()

    mic_coordinator: PCAgentMicrophoneCoordinator | None = None
    if "microphone" in sensors:
        mic_coordinator = PCAgentMicrophoneCoordinator(
            hass,
            client,
            entry.options.get(
                CONF_MIC_SCAN_INTERVAL, DEFAULT_MIC_SCAN_INTERVAL
            ),
            entry,
        )
        await mic_coordinator.async_refresh()

    activity_coordinator: PCAgentActivityCoordinator | None = None
    if sensors & ACTIVITY_SENSORS:
        activity_coordinator = PCAgentActivityCoordinator(
            hass,
            client,
            DEFAULT_ACTIVITY_SCAN_INTERVAL,
            entry,
        )
        await activity_coordinator.async_refresh()

    online = live_info is not None and coordinator.last_update_success
    apps: list[dict[str, Any]] = []
    rdp_profiles: list[dict[str, Any]] = []
    steam_games: list[dict[str, Any]] = []
    media_presets: list[dict[str, Any]] = []
    if online:
        try:
            apps_payload = await client.get_apps()
            apps = list(apps_payload.get("apps") or [])
            rdp_profiles = list(apps_payload.get("rdp_profiles") or [])
            if not rdp_profiles and apps_payload.get("rdp_configured"):
                # Compatibility with agents before named RDP profiles.
                rdp_profiles = [{"id": "", "name": "RDP"}]
        except PCAgentError as err:
            _LOGGER.debug("Could not load allowlisted apps: %s", err)
        try:
            steam_payload = await client.get_steam_games()
            steam_games = list(steam_payload.get("games") or [])
        except PCAgentError as err:
            _LOGGER.debug("Could not load Steam games: %s", err)
        try:
            presets_payload = await client.get_media_presets()
            media_presets = list(presets_payload.get("presets") or [])
        except PCAgentError as err:
            _LOGGER.debug("Could not load media presets: %s", err)

    runtime = PCAgentRuntimeData(
        client=client,
        coordinator=coordinator,
        mic_coordinator=mic_coordinator,
        activity_coordinator=activity_coordinator,
        apps=apps,
        rdp_profiles=rdp_profiles,
        steam=SteamSelection(steam_games),
        info=info,
        device_info=device_info,
        media_presets=media_presets,
        last_ok=time.monotonic() if coordinator.last_update_success else 0.0,
    )
    entry.runtime_data = runtime

    # Persist what future offline startups need: capabilities, the WoL target
    # and the artwork proxy token. Once stored, subsequent startups see no
    # difference and no extra reload happens.
    new_data = dict(entry.data)
    changed = False
    if live_info is not None:
        live_snapshot = stored_info(live_info)
        if live_snapshot and new_data.get("info") != live_snapshot:
            new_data["info"] = live_snapshot
            changed = True
    if not new_data.get("artwork_token"):
        new_data["artwork_token"] = secrets.token_urlsafe(16)
        changed = True
    runtime.artwork_token = str(new_data["artwork_token"])
    if coordinator.last_update_success:
        wol_payload = stored_wol((coordinator.data or {}).get("wake_on_lan"))
        if wol_payload and new_data.get("wol") != wol_payload:
            new_data["wol"] = wol_payload
            changed = True
    if changed:
        hass.config_entries.async_update_entry(entry, data=new_data)

    offline_setup = not coordinator.last_update_success
    connection_state = {"reloaded": False}

    def _track_connection() -> None:
        ok = coordinator.last_update_success
        if ok:
            runtime.last_ok = time.monotonic()
            if offline_setup and not connection_state["reloaded"]:
                connection_state["reloaded"] = True
                hass.async_create_task(
                    hass.config_entries.async_reload(entry.entry_id)
                )

    entry.async_on_unload(coordinator.async_add_listener(_track_connection))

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
    delay = EVENT_RETRY_INITIAL
    failures = 0
    _LOGGER.debug("PC Agent event listener started for %s", entry.title)
    while True:
        try:
            payload = await client.get_events(cursor, wait=25)
        except PCAgentAuthError as err:
            _LOGGER.warning("PC Agent event listener auth failed: %s", err)
            return
        except PCAgentError as err:
            failures += 1
            if failures == 1 or failures % 10 == 0:
                _LOGGER.warning(
                    "PC Agent event listener error: %s (retrying in %.0f s)",
                    err,
                    delay,
                )
            else:
                _LOGGER.debug(
                    "PC Agent event listener error: %s (retrying in %.0f s)",
                    err,
                    delay,
                )
            await asyncio.sleep(delay)
            delay = min(delay * 2, EVENT_RETRY_MAX)
            continue

        failures = 0
        delay = EVENT_RETRY_INITIAL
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
