"""HTTP client for the PC Agent local API."""

from __future__ import annotations

import asyncio
from typing import Any

import aiohttp

from .const import API_VERSION


class PCAgentError(Exception):
    """Base error for PC Agent communication."""


class PCAgentConnectionError(PCAgentError):
    """The agent could not be reached."""


class PCAgentAuthError(PCAgentError):
    """The bearer token was rejected."""


class PCAgentAPIError(PCAgentError):
    """The agent returned an error response."""

    def __init__(self, status: int, code: str, message: str) -> None:
        super().__init__(message)
        self.status = status
        self.code = code
        self.message = message


class PCAgentClient:
    """Small client for the PC Agent local API."""

    def __init__(
        self,
        session: aiohttp.ClientSession,
        host: str,
        port: int,
        token: str | None = None,
    ) -> None:
        self._session = session
        self._host = host
        self._port = port
        self._token = token

    @property
    def _base_url(self) -> str:
        return f"http://{self._host}:{self._port}/api/v1"

    def _headers(self) -> dict[str, str]:
        if not self._token:
            return {}
        return {"Authorization": f"Bearer {self._token}"}

    async def _request(
        self,
        method: str,
        path: str,
        *,
        json: dict[str, Any] | None = None,
        params: dict[str, Any] | None = None,
        timeout: float = 10,
    ) -> Any:
        try:
            async with asyncio.timeout(timeout):
                response = await self._session.request(
                    method,
                    f"{self._base_url}{path}",
                    headers=self._headers(),
                    json=json,
                    params=params,
                )
        except (TimeoutError, aiohttp.ClientError) as err:
            raise PCAgentConnectionError(str(err)) from err

        if response.status == 401:
            raise PCAgentAuthError("PC Agent rejected the token")

        try:
            payload = await response.json(content_type=None)
        except (ValueError, aiohttp.ContentTypeError) as err:
            raise PCAgentAPIError(
                response.status, "invalid_response", "PC Agent returned invalid JSON"
            ) from err

        if response.status >= 400:
            error = payload.get("error", {}) if isinstance(payload, dict) else {}
            raise PCAgentAPIError(
                response.status,
                error.get("code", "api_error"),
                error.get("message", f"PC Agent returned HTTP {response.status}"),
            )
        return payload

    async def get_info(self) -> dict[str, Any]:
        """Return public device information."""
        return await self._request("GET", "/info")

    async def pair(self, code: str, client_name: str = "Home Assistant") -> dict[str, Any]:
        """Exchange a pairing code for a bearer token."""
        return await self._request(
            "POST",
            "/pair",
            json={"code": code, "client_name": client_name},
        )

    async def get_state(self) -> dict[str, Any]:
        """Return the latest state snapshot."""
        return await self._request("GET", "/state")

    async def get_microphone(self) -> dict[str, Any]:
        """Return the live microphone level."""
        return await self._request("GET", "/microphone", timeout=5)

    async def get_activity(self) -> dict[str, Any]:
        """Return active window, audio and microphone activity."""
        return await self._request("GET", "/activity", timeout=5)

    async def get_apps(self) -> dict[str, Any]:
        """Return the allowlisted applications and RDP configuration."""
        return await self._request("GET", "/apps", timeout=10)

    async def get_steam_games(self) -> dict[str, Any]:
        """Return installed Steam games."""
        return await self._request("GET", "/steam/games", timeout=10)

    async def get_media_presets(self) -> dict[str, Any]:
        """Return configured media presets."""
        return await self._request("GET", "/media/presets", timeout=10)

    async def get_artwork(self, hash_value: str) -> tuple[bytes, str]:
        """Fetch cached cover art bytes for a media hash."""
        headers = self._headers()
        try:
            async with asyncio.timeout(10):
                response = await self._session.get(
                    f"{self._base_url}/media/artwork",
                    headers=headers,
                    params={"hash": hash_value},
                )
                async with response:
                    if response.status == 401:
                        raise PCAgentAuthError("PC Agent rejected the token")
                    if response.status >= 400:
                        raise PCAgentAPIError(
                            response.status,
                            "artwork_unavailable",
                            f"PC Agent returned HTTP {response.status}",
                        )
                    data = await response.read()
                    mime = response.headers.get("Content-Type", "image/jpeg")
                    return data, mime.split(";")[0].strip() or "image/jpeg"
        except (TimeoutError, aiohttp.ClientError) as err:
            raise PCAgentConnectionError(str(err)) from err

    async def get_events(self, since: int, wait: int = 25) -> dict[str, Any]:
        """Long-poll for events since a cursor."""
        return await self._request(
            "GET",
            "/events",
            params={"since": since, "wait": wait},
            timeout=wait + 10,
        )

    async def post_action(
        self, action: str, params: dict[str, Any] | None = None
    ) -> dict[str, Any]:
        """Run an action on the agent."""
        return await self._request(
            "POST",
            f"/actions/{action}",
            json={"params": params or {}},
        )

    async def send_notification(self, title: str, message: str) -> dict[str, Any]:
        """Show a notification on the PC."""
        return await self._request(
            "POST",
            "/notify",
            json={"title": title, "message": message},
        )

    def assert_compatible(self, info: dict[str, Any]) -> None:
        """Raise if the agent speaks a different API version."""
        version = info.get("api_version")
        if version != API_VERSION:
            raise PCAgentAPIError(
                0,
                "incompatible_api",
                f"PC Agent API version {version} is not supported (expected {API_VERSION})",
            )
