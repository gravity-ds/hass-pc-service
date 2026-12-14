"""Select entities for PC Agent."""

from __future__ import annotations

from homeassistant.components.select import SelectEntity
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from . import PCAgentRuntimeData, SteamSelection


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up the Steam selector and the audio output selector."""
    runtime: PCAgentRuntimeData = entry.runtime_data
    entities: list = []
    if runtime.steam.games:
        entities.append(
            PCAgentSteamSelect(entry, runtime.steam, runtime.device_info)
        )
    actions = set((runtime.info.get("capabilities") or {}).get("actions", []))
    if "set_audio_output" in actions and runtime.activity_coordinator is not None:
        entities.append(PCAgentAudioOutputSelect(runtime, entry))
    if entities:
        async_add_entities(entities)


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


class PCAgentAudioOutputSelect(CoordinatorEntity, SelectEntity):
    """Switch the default audio output device on the PC."""

    _attr_has_entity_name = True
    _attr_name = "Audio output"
    _attr_icon = "mdi:speakers"

    def __init__(self, runtime: PCAgentRuntimeData, entry: ConfigEntry) -> None:
        super().__init__(runtime.activity_coordinator)
        self._runtime = runtime
        self._attr_unique_id = f"{entry.unique_id}_audio_output"
        self._attr_device_info = runtime.device_info

    def _outputs(self) -> list[dict]:
        data = self.coordinator.data or {}
        outputs = data.get("audio_outputs")
        if isinstance(outputs, list) and outputs:
            return [item for item in outputs if isinstance(item, dict)]
        audio = data.get("audio_output")
        return [audio] if isinstance(audio, dict) else []

    def _labels(self) -> dict[str, str]:
        """Map display labels to stable device ids, disambiguating duplicates."""
        outputs = self._outputs()
        name_counts: dict[str, int] = {}
        for output in outputs:
            name = str(output.get("name") or "")
            name_counts[name] = name_counts.get(name, 0) + 1
        labels: dict[str, str] = {}
        used: dict[str, int] = {}
        for output in outputs:
            name = str(output.get("name") or "")
            device_id = str(output.get("id") or name)
            if not name:
                continue
            label = name
            if name_counts.get(name, 0) > 1:
                transport = str(output.get("transport") or "other")
                label = f"{name} ({transport})"
            used[label] = used.get(label, 0) + 1
            if used[label] > 1:
                label = f"{label} #{used[label]}"
            labels[label] = device_id
        return labels

    @property
    def options(self) -> list[str]:
        return list(self._labels().keys())

    @property
    def current_option(self) -> str | None:
        labels = self._labels()
        outputs = self._outputs()
        default = next(
            (item for item in outputs if item.get("default")), None
        )
        current_id = str((default or {}).get("id") or "")
        for label, device_id in labels.items():
            if device_id == current_id:
                return label
        if default and not current_id:
            name = str(default.get("name") or "")
            for label in labels:
                if label.split(" (", 1)[0] == name:
                    return label
        return None

    @property
    def extra_state_attributes(self) -> dict[str, str] | None:
        outputs = self._outputs()
        default = next((item for item in outputs if item.get("default")), None)
        if not default:
            return None
        attributes: dict[str, str] = {}
        if default.get("transport"):
            attributes["transport"] = str(default["transport"])
        if default.get("id"):
            attributes["device_id"] = str(default["id"])
        return attributes

    async def async_select_option(self, option: str) -> None:
        device_id = self._labels().get(option)
        if not device_id:
            return
        await self._runtime.coordinator.async_execute(
            "set_audio_output", {"id": device_id}
        )
        await self.coordinator.async_request_refresh()
