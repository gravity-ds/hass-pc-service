"""Buttons for PC Agent."""

from __future__ import annotations

from homeassistant.components.button import ButtonEntity, ButtonEntityDescription
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import CONF_WOL_BROADCAST, CONF_WOL_PORT, DEFAULT_WOL_PORT
from .entity import PCAgentEntity
from .wol import async_send_magic_packet

ACTIONS: dict[str, ButtonEntityDescription] = {
    "lock": ButtonEntityDescription(key="lock", name="Lock", icon="mdi:lock"),
    "sleep": ButtonEntityDescription(key="sleep", name="Sleep", icon="mdi:power-sleep"),
    "shutdown": ButtonEntityDescription(
        key="shutdown", name="Shut down", icon="mdi:power"
    ),
    "restart": ButtonEntityDescription(
        key="restart", name="Restart", icon="mdi:restart"
    ),
    "logout": ButtonEntityDescription(
        key="logout", name="Log out", icon="mdi:logout"
    ),
    "monitor_off": ButtonEntityDescription(
        key="monitor_off", name="Turn off display", icon="mdi:monitor-off"
    ),
}


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Create buttons for enabled actions, apps, RDP, Steam and media."""
    runtime = entry.runtime_data
    enabled = set(runtime.info.get("capabilities", {}).get("actions", []))
    entities = [
        PCAgentButton(
            runtime.coordinator,
            entry,
            description,
            runtime.device_info,
        )
        for action, description in ACTIONS.items()
        if action in enabled
    ]
    entities.extend(
        PCAgentAppButton(
            runtime.coordinator,
            entry,
            app,
            runtime.device_info,
        )
        for app in runtime.apps
        if app.get("id")
    )
    entities.extend(
        PCAgentMediaPresetButton(
            runtime.coordinator,
            entry,
            preset,
            runtime.device_info,
        )
        for preset in runtime.media_presets
        if preset.get("id")
    )
    entities.extend(
        PCAgentRDPButton(
            runtime.coordinator,
            entry,
            profile,
            runtime.device_info,
        )
        for profile in runtime.rdp_profiles
        if profile.get("name")
    )
    if runtime.steam.games:
        entities.append(
            PCAgentSteamButton(
                runtime.coordinator,
                entry,
                runtime.steam,
                runtime.device_info,
            )
        )
    wol = entry.data.get("wol")
    if isinstance(wol, dict) and wol.get("mac"):
        entities.append(PCAgentWakeOnLanButton(runtime, entry))
    async_add_entities(entities)


class PCAgentWakeOnLanButton(ButtonEntity):
    """Send a Wake-on-LAN magic packet from the Home Assistant host."""

    _attr_has_entity_name = True
    _attr_name = "Wake on LAN"
    _attr_icon = "mdi:lan-connect"

    def __init__(self, runtime, entry: ConfigEntry) -> None:
        self._runtime = runtime
        self._entry = entry
        self._attr_unique_id = f"{entry.unique_id}_wake_on_lan"
        self._attr_device_info = runtime.device_info

    def _wol_settings(self) -> tuple[str, str, int]:
        wol = self._entry.data.get("wol") or {}
        mac = str(wol.get("mac") or "").strip()
        if not mac:
            raise HomeAssistantError("No MAC address is stored for this PC")
        broadcast = (
            str(self._entry.options.get(CONF_WOL_BROADCAST, "") or "").strip()
            or str(wol.get("broadcast") or "").strip()
            or "255.255.255.255"
        )
        try:
            port = int(self._entry.options.get(CONF_WOL_PORT, DEFAULT_WOL_PORT))
        except (TypeError, ValueError):
            port = DEFAULT_WOL_PORT
        return mac, broadcast, port

    @property
    def available(self) -> bool:
        return True

    @property
    def extra_state_attributes(self) -> dict[str, str | int]:
        mac, broadcast, port = self._wol_settings()
        return {"mac": mac, "broadcast": broadcast, "port": port}

    async def async_press(self) -> None:
        mac, broadcast, port = self._wol_settings()
        await async_send_magic_packet(self.hass, mac, broadcast, port)


class PCAgentButton(PCAgentEntity, ButtonEntity):
    """Run one agent action."""

    entity_description: ButtonEntityDescription

    def __init__(
        self,
        coordinator,
        entry: ConfigEntry,
        description: ButtonEntityDescription,
        device_info,
    ) -> None:
        super().__init__(coordinator, entry, description.key, device_info)
        self.entity_description = description
        self._attr_name = description.name
        self._attr_icon = description.icon

    async def async_press(self) -> None:
        await self.async_execute(self.entity_description.key)


class PCAgentAppButton(PCAgentEntity, ButtonEntity):
    """Launch one allowlisted application."""

    def __init__(self, coordinator, entry: ConfigEntry, app: dict, device_info) -> None:
        super().__init__(coordinator, entry, f"app_{app['id']}", device_info)
        self._app_id = str(app["id"])
        self._attr_name = f"Launch {app.get('name') or app['id']}"
        self._attr_icon = app.get("icon") or "mdi:application"

    async def async_press(self) -> None:
        await self.async_execute("launch_app", {"app_id": self._app_id})


class PCAgentMediaPresetButton(PCAgentEntity, ButtonEntity):
    """Start one configured media preset (playlist, track or URL)."""

    _attr_icon = "mdi:playlist-play"

    def __init__(self, coordinator, entry: ConfigEntry, preset: dict, device_info) -> None:
        super().__init__(
            coordinator,
            entry,
            f"media_preset_{preset['id']}",
            device_info,
        )
        self._preset_id = str(preset["id"])
        self._attr_name = f"Play {preset.get('name') or preset['id']}"

    async def async_press(self) -> None:
        await self.async_execute("media_play_preset", {"id": self._preset_id})


class PCAgentRDPButton(PCAgentEntity, ButtonEntity):
    """Open one configured RDP connection."""

    _attr_icon = "mdi:remote-desktop"

    def __init__(self, coordinator, entry: ConfigEntry, profile: dict, device_info) -> None:
        profile_id = str(profile.get("id") or "")
        suffix = f"rdp_{profile_id}" if profile_id else "launch_rdp"
        super().__init__(coordinator, entry, suffix, device_info)
        self._profile_id = profile_id
        self._attr_name = f"Launch {profile.get('name') or 'RDP'}"

    async def async_press(self) -> None:
        params = {"id": self._profile_id} if self._profile_id else {}
        await self.async_execute("launch_rdp", params)


class PCAgentSteamButton(PCAgentEntity, ButtonEntity):
    """Launch the game selected in the Steam select entity."""

    _attr_name = "Launch Steam game"
    _attr_icon = "mdi:steam"

    def __init__(self, coordinator, entry: ConfigEntry, steam, device_info) -> None:
        super().__init__(coordinator, entry, "launch_steam_game", device_info)
        self._steam = steam

    async def async_press(self) -> None:
        app_id = self._steam.app_id()
        if app_id is None:
            raise HomeAssistantError("Select a Steam game first")
        await self.async_execute("launch_steam_game", {"app_id": app_id})
