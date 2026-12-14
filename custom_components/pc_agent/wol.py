"""Wake-on-LAN helpers for PC Agent."""

from __future__ import annotations

import socket

from homeassistant.core import HomeAssistant


def build_magic_packet(mac: str) -> bytes:
    """Build the 102-byte Wake-on-LAN magic packet for a MAC address."""
    cleaned = mac.replace(":", "").replace("-", "").replace(".", "").strip()
    if len(cleaned) != 12:
        raise ValueError(f"invalid MAC address: {mac}")
    try:
        raw = bytes.fromhex(cleaned)
    except ValueError as err:
        raise ValueError(f"invalid MAC address: {mac}") from err
    return b"\xff" * 6 + raw * 16


def _send_packet(packet: bytes, broadcast: str, port: int) -> None:
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
        sock.sendto(packet, (broadcast, port))


async def async_send_magic_packet(
    hass: HomeAssistant,
    mac: str,
    broadcast: str = "255.255.255.255",
    port: int = 9,
) -> None:
    """Send a magic packet from the Home Assistant host."""
    packet = build_magic_packet(mac)
    await hass.async_add_executor_job(_send_packet, packet, broadcast, port)
