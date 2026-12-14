"""Media player entity for PC Agent."""

from __future__ import annotations

from typing import Any

from homeassistant.components.media_player import (
    MediaPlayerEntity,
    MediaPlayerEntityFeature,
    MediaPlayerState,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.network import get_url
from homeassistant.helpers.update_coordinator import CoordinatorEntity
from homeassistant.util import dt as dt_util

from . import PCAgentRuntimeData


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up the media player when the agent supports media sessions."""
    runtime: PCAgentRuntimeData = entry.runtime_data
    advertised = set((runtime.info.get("capabilities") or {}).get("sensors", []))
    if "media" not in advertised or runtime.activity_coordinator is None:
        return
    async_add_entities([PCAgentMediaPlayer(runtime, entry)])


class PCAgentMediaPlayer(CoordinatorEntity, MediaPlayerEntity):
    """Play/pause/skip/seek and metadata for the active PC media session."""

    _attr_has_entity_name = True
    _attr_name = "Media"

    def __init__(self, runtime: PCAgentRuntimeData, entry: ConfigEntry) -> None:
        super().__init__(runtime.activity_coordinator)
        self._runtime = runtime
        self._attr_unique_id = f"{entry.unique_id}_media"
        self._attr_device_info = runtime.device_info
        self._attr_source: str | None = None

    # ------------------------------------------------------------------ media

    @property
    def _media(self) -> dict[str, Any]:
        data = self.coordinator.data or {}
        media = data.get("media")
        return media if isinstance(media, dict) else {}

    def _presets(self) -> list[dict[str, Any]]:
        return [
            preset
            for preset in self._runtime.media_presets
            if isinstance(preset, dict) and preset.get("name")
        ]

    def _find_preset(self, key: str) -> dict[str, Any] | None:
        normalized = key.strip().lower()
        for preset in self._presets():
            if (
                str(preset.get("name", "")).strip().lower() == normalized
                or str(preset.get("id", "")).strip().lower() == normalized
            ):
                return preset
        return None

    @property
    def supported_features(self) -> MediaPlayerEntityFeature:
        features = (
            MediaPlayerEntityFeature.PLAY
            | MediaPlayerEntityFeature.PAUSE
            | MediaPlayerEntityFeature.STOP
            | MediaPlayerEntityFeature.NEXT_TRACK
            | MediaPlayerEntityFeature.PREVIOUS_TRACK
            | MediaPlayerEntityFeature.PLAY_MEDIA
        )
        if self._media.get("can_seek"):
            features |= MediaPlayerEntityFeature.SEEK
        if self._presets():
            features |= MediaPlayerEntityFeature.SELECT_SOURCE
        return features

    @property
    def state(self) -> MediaPlayerState:
        raw = str(self._media.get("state") or "").lower()
        if raw == "playing":
            return MediaPlayerState.PLAYING
        if raw == "paused":
            return MediaPlayerState.PAUSED
        if raw == "stopped":
            return MediaPlayerState.IDLE
        return MediaPlayerState.IDLE

    @property
    def media_title(self) -> str | None:
        return self._media.get("title") or None

    @property
    def media_artist(self) -> str | None:
        return self._media.get("artist") or None

    @property
    def media_album_name(self) -> str | None:
        return self._media.get("album") or None

    @property
    def app_name(self) -> str | None:
        return self._media.get("app") or None

    @property
    def media_duration(self) -> int | None:
        duration = self._media.get("duration_sec")
        return int(duration) if isinstance(duration, (int, float)) and duration > 0 else None

    @property
    def media_position(self) -> int | None:
        position = self._media.get("position_sec")
        return int(position) if isinstance(position, (int, float)) and position >= 0 else None

    @property
    def media_position_updated_at(self):
        raw = (self.coordinator.data or {}).get("updated_at")
        if isinstance(raw, str):
            parsed = dt_util.parse_datetime(raw)
            if parsed is not None:
                return parsed
        return dt_util.utcnow()

    @property
    def entity_picture(self) -> str | None:
        artwork_hash = self._media.get("artwork_hash")
        token = getattr(self._runtime, "artwork_token", "")
        if not artwork_hash or not token:
            return None
        path = (
            f"/api/pc_agent/artwork/{self.coordinator.config_entry.entry_id}"
            f"/{token}/{artwork_hash}"
        )
        try:
            base = get_url(
                self.hass,
                allow_internal=True,
                allow_external=False,
                allow_cloud=False,
                allow_ip=True,
            )
        except Exception:  # noqa: BLE001 - fall back to a relative URL
            base = ""
        return f"{base.rstrip('/')}{path}" if base else path

    @property
    def source_list(self) -> list[str] | None:
        presets = self._presets()
        if not presets:
            return None
        return [str(preset["name"]) for preset in presets]

    @property
    def source(self) -> str | None:
        return self._attr_source

    # ---------------------------------------------------------------- actions

    async def _execute(self, action: str, params: dict[str, Any] | None = None) -> None:
        await self._runtime.coordinator.async_execute(action, params)
        await self.coordinator.async_request_refresh()

    async def async_media_play(self) -> None:
        await self._execute("media_play")

    async def async_media_pause(self) -> None:
        await self._execute("media_pause")

    async def async_media_stop(self) -> None:
        await self._execute("media_stop")

    async def async_media_next_track(self) -> None:
        await self._execute("media_next")

    async def async_media_previous_track(self) -> None:
        await self._execute("media_previous")

    async def async_media_seek(self, position: float) -> None:
        await self._execute("media_seek", {"position": float(position)})

    async def async_select_source(self, source: str) -> None:
        preset = self._find_preset(source)
        if preset is None:
            raise HomeAssistantError(f"Unknown PC Agent media preset: {source}")
        await self._execute("media_play_preset", {"id": preset["id"]})
        self._attr_source = str(preset["name"])
        self.async_write_ha_state()

    async def async_play_media(self, media_type: str, media_id: str, **kwargs: Any) -> None:
        preset = self._find_preset(media_id)
        if preset is not None:
            await self._execute("media_play_preset", {"id": preset["id"]})
            self._attr_source = str(preset["name"])
            self.async_write_ha_state()
            return
        lower = media_id.strip().lower()
        if lower.startswith("http://") or lower.startswith("https://"):
            self._attr_source = None
            await self._execute("media_play_content", {"content": media_id.strip()})
            return
        raise HomeAssistantError(
            "PC Agent can play an http(s) URL or one of its configured media presets"
        )
