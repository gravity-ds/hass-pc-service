"""Config flow tests for PC Agent."""

from unittest.mock import AsyncMock, patch

import pytest
from homeassistant import config_entries
from homeassistant.data_entry_flow import FlowResultType

from custom_components.pc_agent.const import (
    CONF_CODE,
    CONF_HOST,
    CONF_PORT,
    CONF_TOKEN,
    DOMAIN,
)

INFO = {
    "api_version": 1,
    "agent_version": "0.1.0",
    "device_id": "device-1",
    "name": "Desktop",
    "os": "darwin",
    "arch": "arm64",
    "api_port": 8765,
    "ui_port": 8766,
    "pairing": True,
    "capabilities": {"sensors": [], "actions": [], "features": []},
}


@pytest.mark.asyncio
async def test_user_flow_creates_entry(hass):
    """A valid code creates a config entry."""
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": config_entries.SOURCE_USER}
    )
    assert result["type"] is FlowResultType.FORM

    with (
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.get_info",
            new=AsyncMock(return_value=INFO),
        ),
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.pair",
            new=AsyncMock(
                return_value={
                    "token": "test-token",
                    "device_id": "device-1",
                    "name": "Desktop",
                    "api_version": 1,
                }
            ),
        ),
    ):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"],
            {CONF_HOST: "192.168.1.50", CONF_PORT: 8765, CONF_CODE: "123456"},
        )

    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert result["title"] == "Desktop"
    assert result["data"][CONF_HOST] == "192.168.1.50"
    assert result["data"][CONF_PORT] == 8765
    assert result["data"][CONF_TOKEN] == "test-token"


@pytest.mark.asyncio
async def test_user_flow_cannot_connect(hass):
    """A connection error is shown in the form."""
    from custom_components.pc_agent.api import PCAgentConnectionError

    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": config_entries.SOURCE_USER}
    )
    with patch(
        "custom_components.pc_agent.config_flow.PCAgentClient.get_info",
        new=AsyncMock(side_effect=PCAgentConnectionError("boom")),
    ):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"],
            {CONF_HOST: "192.168.1.50", CONF_PORT: 8765, CONF_CODE: "123456"},
        )
    assert result["type"] is FlowResultType.FORM
    assert result["errors"] == {"base": "cannot_connect"}
