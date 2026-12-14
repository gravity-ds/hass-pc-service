"""Data coordinator for PC Agent."""

from __future__ import annotations

import logging
from datetime import timedelta
from typing import Any

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed

from .api import (
    PCAgentAPIError,
    PCAgentAuthError,
    PCAgentClient,
    PCAgentConnectionError,
)
from .const import DOMAIN

_LOGGER = logging.getLogger(__name__)


class PCAgentMicrophoneCoordinator(DataUpdateCoordinator[dict[str, Any]]):
    """Poll the live microphone level at a higher rate than other sensors."""

    def __init__(
        self,
        hass: HomeAssistant,
        client: PCAgentClient,
        update_interval: int,
        config_entry: ConfigEntry,
    ) -> None:
        super().__init__(
            hass,
            _LOGGER,
            name=f"{DOMAIN}_microphone",
            update_interval=timedelta(seconds=update_interval),
            config_entry=config_entry,
        )
        self.client = client

    async def _async_update_data(self) -> dict[str, Any]:
        try:
            return await self.client.get_microphone()
        except PCAgentAuthError as err:
            raise ConfigEntryAuthFailed("PC Agent token was rejected") from err
        except PCAgentConnectionError as err:
            raise UpdateFailed(f"Could not reach PC Agent: {err}") from err
        except PCAgentAPIError as err:
            raise UpdateFailed(f"PC Agent error: {err}") from err


class PCAgentActivityCoordinator(DataUpdateCoordinator[dict[str, Any]]):
    """Poll the fast-changing window/audio/microphone activity."""

    def __init__(
        self,
        hass: HomeAssistant,
        client: PCAgentClient,
        update_interval: int,
        config_entry: ConfigEntry,
    ) -> None:
        super().__init__(
            hass,
            _LOGGER,
            name=f"{DOMAIN}_activity",
            update_interval=timedelta(seconds=update_interval),
            config_entry=config_entry,
        )
        self.client = client

    async def _async_update_data(self) -> dict[str, Any]:
        try:
            return await self.client.get_activity()
        except PCAgentAuthError as err:
            raise ConfigEntryAuthFailed("PC Agent token was rejected") from err
        except PCAgentConnectionError as err:
            raise UpdateFailed(f"Could not reach PC Agent: {err}") from err
        except PCAgentAPIError as err:
            raise UpdateFailed(f"PC Agent error: {err}") from err


class PCAgentCoordinator(DataUpdateCoordinator[dict[str, Any]]):
    """Poll one PC Agent instance."""

    config_entry: ConfigEntry

    def __init__(
        self,
        hass: HomeAssistant,
        client: PCAgentClient,
        update_interval: int,
        config_entry: ConfigEntry,
    ) -> None:
        super().__init__(
            hass,
            _LOGGER,
            name=DOMAIN,
            update_interval=timedelta(seconds=update_interval),
            config_entry=config_entry,
        )
        self.client = client

    async def _async_update_data(self) -> dict[str, Any]:
        try:
            return await self.client.get_state()
        except PCAgentAuthError as err:
            raise ConfigEntryAuthFailed("PC Agent token was rejected") from err
        except PCAgentConnectionError as err:
            raise UpdateFailed(f"Could not reach PC Agent: {err}") from err
        except PCAgentAPIError as err:
            raise UpdateFailed(f"PC Agent error: {err}") from err

    async def async_execute(
        self, action: str, params: dict[str, Any] | None = None
    ) -> None:
        """Run an action and refresh entity state."""
        await self.client.post_action(action, params or {})
        await self.async_request_refresh()

    async def async_notify(self, title: str, message: str) -> None:
        """Show a notification on the PC."""
        await self.client.send_notification(title, message)
