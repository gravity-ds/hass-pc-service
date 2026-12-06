"""Select entities for PC Agent."""

from __future__ import annotations

from homeassistant.components.select import SelectEntity
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from . import SteamSelection


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up the Steam game selector when games are installed."""
    runtime = entry.runtime_data
    if runtime.steam.games:
        async_add_entities(
            [PCAgentSteamSelect(entry, runtime.steam, runtime.device_info)]
        )


class PCAgentSteamSelect(SelectEntity):
    """Select which installed Steam game the launch button should start."""

    _attr_has_entity_name = True
    _attr_name = "Steam game"
    _attr_icon = "mdi:steam"

    def __init__(
        self,
        entry: ConfigEntry,
        steam: SteamSelection,
        device_info,
    ) -> None:
        self._attr_unique_id = f"{entry.unique_id}_steam_game"
        self._attr_device_info = device_info
        self._attr_options = [
            str(game.get("name"))
            for game in steam.games
            if game.get("name")
        ]
        self._steam = steam

    @property
    def current_option(self) -> str | None:
        return self._steam.selected_name

    @property
    def extra_state_attributes(self) -> dict[str, int] | None:
        app_id = self._steam.app_id()
        if app_id is None:
            return None
        return {"app_id": app_id}

    async def async_select_option(self, option: str) -> None:
        if option not in self._attr_options:
            return
        self._steam.select(option)
        self.async_write_ha_state()
