# Changelog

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
