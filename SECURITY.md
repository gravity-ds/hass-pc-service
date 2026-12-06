# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems.

Use GitHub's **Security → Report a vulnerability** flow for this repository, or
contact the maintainer privately. Include the affected version, platform, steps
to reproduce and any relevant logs with secrets removed.

## Scope

The agent is designed for a trusted local network or VPN:

- The LAN API uses bearer tokens. The settings UI is bound to `127.0.0.1`.
- Pairing codes expire and are rate-limited.
- Home Assistant can launch only allowlisted application IDs and installed
  Steam app IDs; it cannot send arbitrary command lines.
- Dangerous system actions are opt-in.
- TLS with certificate pinning is not implemented yet. Do not expose TCP `8765`
  directly to the internet.

If you find a way to bypass these boundaries, please report it privately.
