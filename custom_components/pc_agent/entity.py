"""Shared entity base for PC Agent."""

from __future__ import annotations

from typing import Any

from homeassistant.config_entries import ConfigEntry
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .api import PCAgentError
from .coordinator import PCAgentCoordinator


class PCAgentEntity(CoordinatorEntity[PCAgentCoordinator]):
    """Base class for all PC Agent entities."""

    _attr_has_entity_name = True

    def __init__(
        self,
        coordinator: PCAgentCoordinator,
        entry: ConfigEntry,
        key: str,
        device_info: DeviceInfo,
    ) -> None:
        super().__init__(coordinator)
        self._attr_unique_id = f"{entry.unique_id}_{key}"
        self._attr_device_info = device_info

    @property
    def available(self) -> bool:
        """Return whether the agent is reachable."""
        return super().available

    @property
    def data(self) -> dict[str, Any]:
        """Return the latest state payload."""
        return self.coordinator.data or {}

    async def async_execute(
        self, action: str, params: dict[str, Any] | None = None
    ) -> None:
        """Run an action and translate errors for Home Assistant."""
        try:
            await self.coordinator.async_execute(action, params)
        except PCAgentError as err:
            raise HomeAssistantError(f"PC Agent action failed: {err}") from err
