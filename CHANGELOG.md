# Changelog

## 0.6.0 - 2026-12-18

- New macOS installer `pc-agent-setup-<version>-<arch>.pkg`: installs the
  agent to `/usr/local/bin/pc-agent`, registers the background LaunchAgent
  `org.pcagent.agent` in `/Library/LaunchAgents` (starts right away and at
  every login in the user's GUI session), installs `PC Agent SSID.app` in
  Applications and keeps the per-user config/pairing on upgrades. The release
  workflow now builds the package for arm64 and amd64.
- GitHub release assets now contain only the installers: the Windows setup
  `.exe` and the macOS `.pkg` packages for arm64 and amd64. GitHub's automatic
  source code archives cover source builds; binary tar/zip archives, the HACS
  zip and `checksums.txt` are no longer attached to releases.
- Security: Home Assistant zeroconf discovery no longer updates the address of
  an already configured agent from unauthenticated mDNS advertisements, so a
  spoofed advertisement cannot redirect the stored bearer token.
- Security: the integration reconfigure flow verifies the stored token with an
  authenticated request to the new address before switching host/port, and
  reports `invalid_auth` otherwise.
- Security: the localhost settings UI now validates the Host header, rejects
  cross-site `Origin`/`Sec-Fetch-Site` requests, and requires a SameSite=Strict
  per-process CSRF cookie on POST. The GET catch-all no longer serves the
  settings page for arbitrary paths.
- Security: cover art MIME types are restricted to JPEG/PNG/WebP/GIF in the
  agent API, session host and HA artwork proxy (with `nosniff`), preventing
  HTML/SVG content from being served under the Home Assistant origin.
- Security: the Windows service config file and service log are restricted to
  SYSTEM and Administrators, so other local users cannot read token records
  (or the session secret) from `config.json` or pairing codes from `agent.log`.
  The UI no longer writes generated pairing codes to the log, and pairing codes
  now expire after 10 minutes as documented.
- Integration event listener now uses exponential backoff (5 s to 300 s) for
  unreachable agents instead of logging a warning every 5 seconds.
- Integration and agent version bumped to 0.6.0.

## 0.5.2 - 2026-12-17

- The Windows session helper now starts at logon through the GUI-subsystem
  launcher `pc-agent-session.exe`, which starts `pc-agent.exe -mode session`
  with `CREATE_NO_WINDOW`. This fixes a visible Windows Terminal window left on
  the desktop when Windows Terminal is the default terminal application; hiding
  the helper console with `ShowWindow` only hid a pseudo console window there.
- The helper also detaches from its own console with `FreeConsole` when it is
  the only attached process, closing the terminal window from older direct
  `-mode session` logon entries.
- The Windows installer and release zip now ship both `pc-agent.exe` and
  `pc-agent-session.exe`; in-place `-install` copies the launcher as well.
- Integration and agent version bumped to 0.5.2.

## 0.5.1 - 2026-12-14

- Applications can now be edited from the local settings UI without changing
  their ID, so existing Home Assistant buttons, dashboards and automations stay
  valid.
- Remote Desktop settings are now a list of named connections instead of one
  host field. Existing `rdp_host` configs are migrated automatically. Each
  connection appears as its own `Launch <name>` button in Home Assistant.
- Media presets now appear as `Play <name>` buttons on the Home Assistant
  device page (in addition to the media player source list), making playlists
  and tracks easy to start without opening the media player dialog.
- `GET /apps` returns the named RDP profiles; `launch_rdp` accepts a profile id
  and resolves the host on the agent, so Home Assistant never stores or sends
  the connection address.
- Integration and agent version bumped to 0.5.1.

## 0.5.0 - 2026-12-14

- New `media_player` entity: state, title/artist/album, app name, position,
  duration, play/pause/stop/next/previous/seek and cover art (macOS).
  Windows uses SMTC metadata and transport through a hidden PowerShell WinRT
  worker; Windows album art is not available yet.
- Media presets in the agent UI (Media section) and `/api/v1/media/presets`:
  named tracks, playlists, URLs or local files appear as sources in Home
  Assistant. Presets are resolved on the host; HA sends only a preset id/name,
  and direct `media_play_content` from HA is limited to http(s) URLs.
- Default audio output can be switched from Home Assistant through a new
  select entity (Windows `IPolicyConfig::SetDefaultEndpoint`, macOS Core Audio)
  and the `/state` snapshot now lists all active output devices.
- Wake-on-LAN: the agent reports the primary adapter MAC, subnet broadcast and
  WoL flag; the integration adds a Wake on LAN button that sends the magic
  packet from the Home Assistant host, plus broadcast/port options.
- New always-available connectivity binary sensor `Online` (PC on/off) with a
  15 s grace period. The integration caches capabilities, WoL target and the
  artwork token in the config entry, so it sets up cleanly while the PC is
  off, keeps the Wake on LAN button available, marks normal entities
  unavailable, and reloads once when the PC first comes online.
- Cover art is proxied through an unguessable per-entry URL served by the
  integration, so the frontend can load `entity_picture` without the API token.
- Windows session helpers forward media/audio state and artwork messages to
  the host, and route media/audio-output actions inside the user session.
- Linux keeps building with stubs: media, artwork and audio-output switching
  are reported as unsupported capabilities.
- Integration version bumped to 0.5.0; agent version bumped to 0.5.0.

## 0.4.3 — 2026-12-14

- The session helper hides its own console window when Windows starts it from
  the logon Run entry, so no terminal stays open on the desktop after reboot.
  Launched from an existing terminal it keeps the console for debugging.

## 0.4.2 — 2026-12-13

- The agent advertises `_pcagent._tcp` over mDNS, so Home Assistant lists it as
  a discovered device; only the pairing code has to be entered.
- The integration now ships `custom:pc-agent-card` and registers it with the
  frontend automatically: live CPU/memory/disk gauges, network rates, uptime,
  active window, lock/sleep/display actions, volume and mute, plus a visual
  editor. No manual Lovelace resource is needed.
- Added a zeroconf config flow with English/Russian strings and tests.
- Docker Desktop does not forward mDNS from the Windows host; HA in bridge mode
  still uses `host.docker.internal` for manual setup.

## 0.4.1 — 2026-12-13

- The service now writes `agent.log`: the log writer no longer stops at the
  invalid stdout handle inherited from the Service Control Manager.
- `-install` is idempotent for in-place upgrades and keeps the paired tokens.

## 0.4.0 — 2026-12-13

- Added a one-step Windows setup program built with Inno Setup: it stops an
  older install, copies the agent to `C:\Program Files\PC Agent`, installs the
  service, opens TCP 8765 in the firewall, enables the machine-wide session
  helper and starts it, then opens the pairing page.
- New `-install` / `-uninstall` commands reproduce the same setup from an
  elevated shell; `-purge` also removes pairing data on uninstall.
- `-install` migrates an existing per-user config so the device identity and
  paired tokens survive the move to service mode.
- Session helpers exit when the service stops and allow only one helper per
  session.
- The release workflow now publishes `pc-agent-setup-<version>.exe`.

## 0.3.0 — 2026-12-07

- Windows can now run as an always-on service with one helper per interactive
  session, so Home Assistant keeps working before and after logon.
- The host owns pairing, config under `%ProgramData%\pc-agent`, the API and
  machine-wide metrics; helpers stream session state and run desktop actions.
- Added `-mode host|service|session`, `-install-service`, `-uninstall-service`,
  `-install-session` and `-uninstall-session`.
- Session helpers authenticate with a random token and reconnect automatically;
  `logged_in`/`logged_out` events now follow helper connections.
- Capabilities stay stable without a helper, and session actions report a clear
  error instead of silently doing nothing.
- Added [docs/SERVICE.md](docs/SERVICE.md) with install, firewall and
  troubleshooting steps.

## 0.2.0 — 2026-12-07

- Windows reaches feature parity with macOS.
- Volume, mute and the default audio output now use Core Audio; the volume
  number, mute switch, audio output sensor and headphone events work.
- Lock state (WTS session flags) and display state (power notifications) are
  reported as binary sensors and transitions.
- Active app, window title and fullscreen use the foreground window, with the
  executable's FileDescription as the friendly app name.
- Microphone level is captured through WASAPI without cgo, and microphone-in-use
  reads the Windows consent store.
- Network type, gateway, VPN flag and Wi-Fi SSID come from
  `GetAdaptersAddresses` and `netsh wlan`.
- Desktop notifications are shown as PC Agent toasts.
- Lock, sleep, display off and volume are exposed as actions; app
  started/closed events are emitted for windowed applications.

## 0.1.1 — 2026-12-07

- Added the PC Agent app icon, Home Assistant brand assets and local UI favicon.
- Added the icon to the macOS SSID helper bundle.
- Aligned the Go module path with the GitHub repository.
- Documented macOS Gatekeeper and Windows SmartScreen prompts.
- Grouped Dependabot updates to reduce PR noise.

## 0.1.0 — 2026-12-07

Initial public alpha.

- Go agent with local HTTP API, localhost settings UI and bearer-token pairing.
- Home Assistant integration with config flow, options, reauth and diagnostics.
- macOS sensors: CPU, memory, disk, network, battery, presence, volume,
  microphone level, active app/title, fullscreen, microphone-in-use, audio
  output, headphones, Wi-Fi/Ethernet and SSID.
- Controls: lock, sleep, display off, volume, mute; opt-in shutdown/restart/logout.
- Events and native device triggers: lock/unlock, login/logout, app
  started/activated/closed, headphones, audio output, display.
- Allowlisted applications, local Steam library games and RDP client launch.
- Bilingual settings UI (English/Russian).
- macOS SSID helper with Location Services permission.
- CI and release workflows for macOS (Intel/Apple Silicon), Linux and Windows.
