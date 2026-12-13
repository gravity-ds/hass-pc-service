"""Config flow for PC Agent."""

from __future__ import annotations

from typing import Any

import voluptuous as vol

try:  # Home Assistant 2025.1+
    from homeassistant.helpers.service_info.zeroconf import ZeroconfServiceInfo
except ImportError:  # pragma: no cover - older Home Assistant
    from homeassistant.components.zeroconf import ZeroconfServiceInfo
from homeassistant.config_entries import ConfigEntry, ConfigFlow, ConfigFlowResult, OptionsFlow
from homeassistant.core import callback
from homeassistant.helpers.aiohttp_client import async_get_clientsession

from .api import (
    PCAgentAPIError,
    PCAgentAuthError,
    PCAgentClient,
    PCAgentConnectionError,
)
from .const import (
    CONF_CODE,
    CONF_DEVICE_ID,
    CONF_HOST,
    CONF_MIC_SCAN_INTERVAL,
    CONF_PORT,
    CONF_SCAN_INTERVAL,
    CONF_TOKEN,
    DEFAULT_MIC_SCAN_INTERVAL,
    DEFAULT_PORT,
    DEFAULT_SCAN_INTERVAL,
    DOMAIN,
    MAX_MIC_SCAN_INTERVAL,
    MAX_SCAN_INTERVAL,
    MIN_MIC_SCAN_INTERVAL,
    MIN_SCAN_INTERVAL,
)


def _user_schema(host: str = "", port: int = DEFAULT_PORT) -> vol.Schema:
    return vol.Schema(
        {
            vol.Required(CONF_HOST, default=host): str,
            vol.Optional(CONF_PORT, default=port): vol.All(
                vol.Coerce(int), vol.Range(min=1, max=65535)
            ),
            vol.Required(CONF_CODE): str,
        }
    )


def _code_schema() -> vol.Schema:
    return vol.Schema({vol.Required(CONF_CODE): str})


def _connection_schema(host: str, port: int) -> vol.Schema:
    return vol.Schema(
        {
            vol.Required(CONF_HOST, default=host): str,
            vol.Optional(CONF_PORT, default=port): vol.All(
                vol.Coerce(int), vol.Range(min=1, max=65535)
            ),
        }
    )


class PCAgentConfigFlow(ConfigFlow, domain=DOMAIN):
    """Handle a PC Agent config flow."""

    VERSION = 1

    _discovered: dict[str, Any] | None = None

    async def async_step_zeroconf(
        self, discovery_info: ZeroconfServiceInfo
    ) -> ConfigFlowResult:
        """Offer a PC Agent found on the local network."""
        properties = discovery_info.properties or {}
        device_id = str(properties.get("device_id") or "").strip()
        name = str(properties.get("name") or "").strip()
        if not name:
            name = discovery_info.name.split(".")[0]
        host = discovery_info.host
        try:
            port = int(discovery_info.port or DEFAULT_PORT)
        except (TypeError, ValueError):
            port = DEFAULT_PORT
        ui_port = str(properties.get("ui_port") or "8766")

        self._discovered = {
            "host": host,
            "port": port,
            "name": name or "PC Agent",
            "ui": f"http://{host}:{ui_port}",
        }
        if device_id:
            await self.async_set_unique_id(device_id)
            self._abort_if_unique_id_configured(
                updates={CONF_HOST: host, CONF_PORT: port}
            )
        self.context["title_placeholders"] = {"name": name or "PC Agent"}
        return await self.async_step_zeroconf_confirm()

    async def async_step_zeroconf_confirm(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Confirm a discovered PC Agent with its pairing code."""
        errors: dict[str, str] = {}
        discovered = self._discovered or {}
        host = str(discovered.get("host", ""))
        port = int(discovered.get("port", DEFAULT_PORT))
        name = str(discovered.get("name", "PC Agent"))
        placeholders = {
            "name": name,
            "host": host,
            "port": str(port),
            "ui": str(discovered.get("ui", f"http://{host}:8766")),
        }

        if user_input is not None:
            code = str(user_input[CONF_CODE]).strip()
            client = PCAgentClient(async_get_clientsession(self.hass), host, port)
            try:
                info = await client.get_info()
                pair = await client.pair(code, "Home Assistant")
            except PCAgentConnectionError:
                errors["base"] = "cannot_connect"
            except PCAgentAuthError:
                errors["base"] = "unknown"
            except PCAgentAPIError as err:
                if err.code in ("invalid_code", "pairing_disabled"):
                    errors["base"] = "invalid_code"
                elif err.status == 429:
                    errors["base"] = "too_many_attempts"
                else:
                    errors["base"] = "unknown"
            else:
                await self.async_set_unique_id(pair["device_id"])
                self._abort_if_unique_id_configured()
                return self.async_create_entry(
                    title=pair.get("name") or info.get("name") or name,
                    data={
                        CONF_HOST: host,
                        CONF_PORT: port,
                        CONF_TOKEN: pair["token"],
                        CONF_DEVICE_ID: pair["device_id"],
                    },
                )

        return self.async_show_form(
            step_id="zeroconf_confirm",
            data_schema=_code_schema(),
            description_placeholders=placeholders,
            errors=errors,
        )

    async def async_step_user(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        if user_input is not None:
            host = str(user_input[CONF_HOST]).strip()
            port = int(user_input[CONF_PORT])
            code = str(user_input[CONF_CODE]).strip()
            client = PCAgentClient(async_get_clientsession(self.hass), host, port)
            try:
                info = await client.get_info()
                pair = await client.pair(code, "Home Assistant")
            except PCAgentConnectionError:
                errors["base"] = "cannot_connect"
            except PCAgentAuthError:
                errors["base"] = "unknown"
            except PCAgentAPIError as err:
                if err.code in ("invalid_code", "pairing_disabled"):
                    errors["base"] = "invalid_code"
                elif err.status == 429:
                    errors["base"] = "too_many_attempts"
                else:
                    errors["base"] = "unknown"
            else:
                await self.async_set_unique_id(pair["device_id"])
                self._abort_if_unique_id_configured()
                return self.async_create_entry(
                    title=pair.get("name") or info.get("name") or "PC Agent",
                    data={
                        CONF_HOST: host,
                        CONF_PORT: port,
                        CONF_TOKEN: pair["token"],
                        CONF_DEVICE_ID: pair["device_id"],
                    },
                )
        return self.async_show_form(
            step_id="user",
            data_schema=_user_schema(),
            errors=errors,
        )

    async def async_step_reauth(self, entry_data: dict[str, Any]) -> ConfigFlowResult:
        """Start reauthentication after a rejected token."""
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        entry = self._get_reauth_entry()
        if user_input is not None:
            host = entry.data[CONF_HOST]
            port = entry.data[CONF_PORT]
            code = str(user_input[CONF_CODE]).strip()
            client = PCAgentClient(async_get_clientsession(self.hass), host, port)
            try:
                pair = await client.pair(code, "Home Assistant")
            except PCAgentConnectionError:
                errors["base"] = "cannot_connect"
            except PCAgentAPIError as err:
                if err.code in ("invalid_code", "pairing_disabled"):
                    errors["base"] = "invalid_code"
                elif err.status == 429:
                    errors["base"] = "too_many_attempts"
                else:
                    errors["base"] = "unknown"
            except PCAgentAuthError:
                errors["base"] = "unknown"
            else:
                await self.async_set_unique_id(pair["device_id"])
                self._abort_if_unique_id_mismatch(reason="wrong_device")
                return self.async_update_reload_and_abort(
                    entry,
                    data_updates={
                        CONF_TOKEN: pair["token"],
                        CONF_DEVICE_ID: pair["device_id"],
                    },
                )
        return self.async_show_form(
            step_id="reauth_confirm",
            data_schema=_code_schema(),
            description_placeholders={"host": entry.data[CONF_HOST]},
            errors=errors,
        )

    async def async_step_reconfigure(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Change the agent host/port without re-pairing."""
        errors: dict[str, str] = {}
        entry = self._get_reconfigure_entry()
        if user_input is not None:
            host = str(user_input[CONF_HOST]).strip()
            port = int(user_input[CONF_PORT])
            client = PCAgentClient(
                async_get_clientsession(self.hass),
                host,
                port,
                entry.data.get(CONF_TOKEN),
            )
            try:
                info = await client.get_info()
            except PCAgentConnectionError:
                errors["base"] = "cannot_connect"
            except PCAgentAPIError:
                errors["base"] = "unknown"
            else:
                await self.async_set_unique_id(info.get("device_id"))
                self._abort_if_unique_id_mismatch(reason="wrong_device")
                return self.async_update_reload_and_abort(
                    entry,
                    data_updates={CONF_HOST: host, CONF_PORT: port},
                )
        return self.async_show_form(
            step_id="reconfigure",
            data_schema=_connection_schema(entry.data[CONF_HOST], entry.data[CONF_PORT]),
            errors=errors,
        )

    @staticmethod
    @callback
    def async_get_options_flow(config_entry: ConfigEntry) -> OptionsFlow:
        return PCAgentOptionsFlow()


class PCAgentOptionsFlow(OptionsFlow):
    """Options for polling."""

    async def async_step_init(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        if user_input is not None:
            return self.async_create_entry(data=user_input)
        current = self.config_entry.options.get(
            CONF_SCAN_INTERVAL, DEFAULT_SCAN_INTERVAL
        )
        current_mic = self.config_entry.options.get(
            CONF_MIC_SCAN_INTERVAL, DEFAULT_MIC_SCAN_INTERVAL
        )
        return self.async_show_form(
            step_id="init",
            data_schema=vol.Schema(
                {
                    vol.Optional(CONF_SCAN_INTERVAL, default=current): vol.All(
                        vol.Coerce(int),
                        vol.Range(min=MIN_SCAN_INTERVAL, max=MAX_SCAN_INTERVAL),
                    ),
                    vol.Optional(CONF_MIC_SCAN_INTERVAL, default=current_mic): vol.All(
                        vol.Coerce(int),
                        vol.Range(
                            min=MIN_MIC_SCAN_INTERVAL, max=MAX_MIC_SCAN_INTERVAL
                        ),
                    ),
                }
            ),
        )
