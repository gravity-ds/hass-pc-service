# Changelog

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
