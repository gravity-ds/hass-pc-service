"""Config flow tests for PC Agent."""

from ipaddress import IPv4Address
from unittest.mock import AsyncMock, patch

import pytest
from homeassistant import config_entries
from homeassistant.data_entry_flow import FlowResultType
from pytest_homeassistant_custom_component.common import MockConfigEntry

try:
    from homeassistant.helpers.service_info.zeroconf import ZeroconfServiceInfo
except ImportError:  # pragma: no cover - older Home Assistant
    from homeassistant.components.zeroconf import ZeroconfServiceInfo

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
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.get_state",
            new=AsyncMock(
                return_value={
                    "wake_on_lan": {
                        "supported": True,
                        "enabled": True,
                        "mac": "AA:BB:CC:DD:EE:FF",
                        "broadcast": "192.168.1.255",
                    }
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
    assert result["data"]["wol"]["mac"] == "AA:BB:CC:DD:EE:FF"
    assert result["data"]["info"]["capabilities"]["sensors"] == []
    assert result["data"]["artwork_token"]


@pytest.mark.asyncio
async def test_zeroconf_flow_creates_entry(hass):
    """A discovered PC Agent is added after entering its pairing code."""
    discovery = ZeroconfServiceInfo(
        ip_address=IPv4Address("192.168.1.50"),
        ip_addresses=[IPv4Address("192.168.1.50")],
        port=8765,
        hostname="desktop.local.",
        type="_pcagent._tcp.local.",
        name="Desktop._pcagent._tcp.local.",
        properties={
            "device_id": "device-1",
            "name": "Desktop",
            "ui_port": "8766",
            "version": "0.4.1",
        },
    )
    result = await hass.config_entries.flow.async_init(
        DOMAIN,
        context={"source": config_entries.SOURCE_ZEROCONF},
        data=discovery,
    )
    assert result["type"] is FlowResultType.FORM
    assert result["step_id"] == "zeroconf_confirm"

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
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.get_state",
            new=AsyncMock(return_value={}),
        ),
    ):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"], {CONF_CODE: "123456"}
        )

    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert result["title"] == "Desktop"
    assert result["data"][CONF_HOST] == "192.168.1.50"
    assert result["data"][CONF_PORT] == 8765
    assert result["data"][CONF_TOKEN] == "test-token"
    assert result["data"]["artwork_token"]


@pytest.mark.asyncio
async def test_zeroconf_flow_skips_known_device(hass):
    """Discovery refreshes the address of an already configured device."""
    entry = MockConfigEntry(
        domain=DOMAIN,
        data={
            CONF_HOST: "192.168.1.10",
            CONF_PORT: 8765,
            CONF_TOKEN: "token",
            "device_id": "device-1",
        },
        unique_id="device-1",
        title="Desktop",
    )
    entry.add_to_hass(hass)

    discovery = ZeroconfServiceInfo(
        ip_address=IPv4Address("192.168.1.50"),
        ip_addresses=[IPv4Address("192.168.1.50")],
        port=8765,
        hostname="desktop.local.",
        type="_pcagent._tcp.local.",
        name="Desktop._pcagent._tcp.local.",
        properties={"device_id": "device-1", "name": "Desktop"},
    )
    result = await hass.config_entries.flow.async_init(
        DOMAIN,
        context={"source": config_entries.SOURCE_ZEROCONF},
        data=discovery,
    )
    assert result["type"] is FlowResultType.ABORT
    assert result["reason"] == "already_configured"
    # Unauthenticated mDNS discovery must not rewrite an existing entry.
    assert entry.data[CONF_HOST] == "192.168.1.10"
    assert entry.data[CONF_PORT] == 8765


@pytest.mark.asyncio
async def test_reconfigure_requires_valid_token(hass):
    """Reconfigure must not switch hosts unless the stored token is accepted."""
    from custom_components.pc_agent.api import PCAgentAuthError

    entry = MockConfigEntry(
        domain=DOMAIN,
        data={
            CONF_HOST: "192.168.1.10",
            CONF_PORT: 8765,
            CONF_TOKEN: "token",
            "device_id": "device-1",
        },
        unique_id="device-1",
        title="Desktop",
    )
    entry.add_to_hass(hass)
    result = await hass.config_entries.flow.async_init(
        DOMAIN,
        context={
            "source": config_entries.SOURCE_RECONFIGURE,
            "entry_id": entry.entry_id,
        },
    )
    assert result["type"] is FlowResultType.FORM

    with (
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.get_info",
            new=AsyncMock(return_value=INFO),
        ),
        patch(
            "custom_components.pc_agent.config_flow.PCAgentClient.get_state",
            new=AsyncMock(side_effect=PCAgentAuthError("rejected")),
        ),
    ):
        failed = await hass.config_entries.flow.async_configure(
            result["flow_id"],
            {CONF_HOST: "192.168.1.99", CONF_PORT: 8765},
        )
    assert failed["type"] is FlowResultType.FORM
    assert failed["errors"] == {"base": "invalid_auth"}
    assert entry.data[CONF_HOST] == "192.168.1.10"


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
