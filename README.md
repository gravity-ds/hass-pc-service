<img src="docs/images/icon.png" width="96" align="right" alt="PC Agent icon">

# HASS PC Service

**Turn a macOS, Windows or Linux computer into a first-class Home Assistant device.**

[English](README.md) · [Русский](README.ru.md)

[![CI](https://github.com/gravity-ds/hass-pc-service/actions/workflows/ci.yml/badge.svg)](https://github.com/gravity-ds/hass-pc-service/actions/workflows/ci.yml)
[![Release](https://github.com/gravity-ds/hass-pc-service/actions/workflows/release.yml/badge.svg)](https://github.com/gravity-ds/hass-pc-service/actions/workflows/release.yml)
[![License](https://img.shields.io/github/license/gravity-ds/hass-pc-service)](LICENSE)
[![HACS Custom](https://img.shields.io/badge/HACS-Custom-41BDF5.svg)](https://hacs.xyz)

> **Status: alpha.** macOS and Windows both expose the full sensor, control
> and event set; Linux can already run applications, Steam games and the RDP
> client, while its platform adapters are still being filled in. APIs and
> entity IDs may change before 1.0.

![PC Agent settings on desktop](docs/images/ui-desktop.jpg)

<details>
<summary>Mobile layout (Russian UI)</summary>

![PC Agent settings on mobile](docs/images/ui-mobile.jpg)

</details>

HASS PC Service is a small Go agent plus a native Home Assistant integration.
Home Assistant polls the agent over your LAN; the agent never needs Home
Assistant credentials. Pairing uses a short-lived code from the local settings
UI. There is no MQTT broker and no cloud dependency.

## Features

- **Always-on on Windows** — the agent runs as a service from boot, while a
  per-user helper adds window, audio, microphone and notification data after
  logon. See [docs/SERVICE.md](docs/SERVICE.md).
- **Discovery & card** — the agent advertises itself over mDNS, so Home Assistant offers it on the discovered list, and the integration ships a `custom:pc-agent-card` dashboard card with live gauges and quick actions.
- **Sensors** — CPU, memory, uptime, disks, network throughput, battery,
  presence/idle, volume, microphone level, active app, active window title,
  fullscreen, microphone-in-use, audio output, headphones, network type
  (Wi-Fi/Ethernet) and Wi-Fi SSID.
- **Controls** — lock, sleep, display off, volume and mute. Shutdown, restart
  and logout are opt-in.
- **Events** — lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.
- **Native device triggers** — use events such as “Screen locked”,
  “Application started” or “Headphones connected” directly in automations.
- **Launchers** — allowlisted apps, installed Steam games and an RDP client
  profile. Home Assistant only sends an ID; arbitrary commands are not accepted.
- **Bilingual UI** — English and Russian, with the choice persisted locally.

## Platform support

| Capability | macOS | Windows | Linux |
| --- | :---: | :---: | :---: |
| CPU, memory, disks, network, battery | ✅ | ✅ | ✅ |
| Lock / sleep / display / volume | ✅ | ✅ | ⚠️ partial |
| Active app, title, fullscreen | ✅ | ✅ | — |
| Microphone level / in-use | ✅ | ✅ | — |
| Audio output / headphones / events | ✅ | ✅ | — |
| Allowlisted apps, Steam, RDP | ✅ | ✅ | ✅ |
| Wi-Fi / Ethernet + SSID | ✅ | ✅ | — |
| Notifications | ✅ | ✅ | ⚠️ `notify-send` |

“—” means the platform adapter is not implemented yet, not that the operating
system cannot do it. Contributions are welcome.

## How it works

```text
┌──────────────────────────────┐        HTTP (LAN)        ┌────────────────────────────┐
│ PC Agent (Go)                │ ◀──── poll / commands ── │ Home Assistant             │
│  API 0.0.0.0:8765            │                          │ custom_components/pc_agent │
│  UI  127.0.0.1:8766          │ ───── state / events ──▶ │ HACS integration           │
└──────────────────────────────┘                          └────────────────────────────┘
             │
             ├─ OS sensors / controls / events
             ├─ allowlisted app launcher
             ├─ local Steam library → steam://rungameid/<id>
             └─ RDP client (Windows App, mstsc, xfreerdp)
```

- Home Assistant polls `/api/v1/state`; the microphone and activity data use
  faster dedicated endpoints.
- Events are delivered by a long poll with a cursor, so device triggers arrive
  without waiting for the general sensor interval.
- One Home Assistant config entry creates one device and all entities.
- The agent binds the API to IPv4 so it also works from Docker-based Home
  Assistant instances.

## Installation

### 1. Install the agent

Download the archive for your OS and architecture from
[Releases](https://github.com/gravity-ds/hass-pc-service/releases).

**macOS**

```bash
tar -xzf pc-agent-macos-arm64.tar.gz
./pc-agent
```

On Intel Macs use `pc-agent-macos-amd64.tar.gz`. For Wi-Fi SSID and battery
details, also launch `SSIDHelper.app` and allow Location Services for
**PC Agent SSID**. The helper stays local and writes only the current network
name to the agent's config directory.

The release is not notarized yet. If macOS blocks the first launch, allow
`pc-agent` in **System Settings → Privacy & Security**, or remove the quarantine
attribute:

```bash
xattr -d com.apple.quarantine ./pc-agent
```

**Windows**

Download `pc-agent-setup-<version>.exe` from
[Releases](https://github.com/gravity-ds/hass-pc-service/releases) and run it.
Approve the UAC prompt: the installer copies the agent to
`C:\Program Files\PC Agent`, registers the **PC Agent** service, allows TCP
8765 through the firewall, enables the session helper for every user and starts
it right away. The settings page opens for pairing; the pairing code is also
printed when using `-install` from an elevated prompt.

```powershell
# unattended install for images and scripts
.\pc-agent-setup-<version>.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

The service keeps answering Home Assistant before anyone logs in; helpers add
the active window, volume, audio output, microphone, display and notification
data after logon. SmartScreen may warn about the unsigned installer; choose
**More info → Run anyway**. Manual installation, firewall and upgrade details
are in [docs/SERVICE.md](docs/SERVICE.md).

**Linux**

```bash
tar -xzf pc-agent-linux-amd64.tar.gz
./pc-agent
```

Open <http://127.0.0.1:8766> and leave the agent running. The default config
lives in:

- macOS: `~/Library/Application Support/pc-agent/config.json`
- Linux: `~/.config/pc-agent/config.json`
- Windows: `%AppData%\pc-agent\config.json`

### 2. Install the Home Assistant integration

**HACS (recommended)**

1. Open **HACS → Integrations → ⋮ → Custom repositories**.
2. Add `https://github.com/gravity-ds/hass-pc-service` with category
   **Integration**.
3. Install **HASS PC Service** and restart Home Assistant.
4. Go to **Settings → Devices & services → Add integration → PC Agent**.
5. Enter the PC's LAN address, port `8765`, and the pairing code from the
   agent's local UI.

If Home Assistant runs in Docker Desktop on the same Mac, use
`host.docker.internal` as the host. If it runs on another machine, use the PC's
LAN IP and allow TCP `8765` in the PC firewall.

**Manual install**

Copy `custom_components/pc_agent` into your Home Assistant
`config/custom_components/` directory, restart, and add the integration.

## Pairing

1. Open <http://127.0.0.1:8766>.
2. Go to **Connection** and press **Generate pairing code**.
3. Enter the code in Home Assistant. Codes expire after 30 minutes and are
   rate-limited.
4. Paired instances can be revoked from the same page at any time.

## Configuration

The local settings UI has these sections:

- **General** — language, device information and live status.
- **Sensors** — microphone capture, window tracking and privacy controls.
- **Applications** — allowlisted programs. Add a name, command and one argument
  per line. After adding or removing an entry, reload the PC Agent integration
  in Home Assistant so buttons appear/disappear.
- **Remote Desktop** — optional RDP host. The button opens Windows App on
  macOS, `mstsc` on Windows and `xfreerdp` on Linux. The RDP *server* is not
  enabled by the agent.
- **Actions** — opt-in destructive actions.
- **Connection** — pairing and paired instances.
- **Security** — local-only UI, token storage and network guidance.

Steam games are discovered from the local Steam library automatically. The
agent exposes a game selector and a launch button; `steam://rungameid/<appid>`
is used, so Steam must be installed and logged in.

## Home Assistant entities and triggers

The integration creates a single device with:

- sensors: CPU, memory, uptime, disk, network rates, battery, battery state,
  presence, volume, microphone level, active app/title, audio output, network
  type, Wi-Fi SSID;
- binary sensors: locked, display on, charging, fullscreen, microphone in use,
  headphones connected;
- buttons: lock, sleep, display off, allowlisted apps, RDP, Steam launch;
- number/switch: volume, mute;
- select: Steam game;
- event entities: session, app, audio, power;
- notify: desktop toast (macOS, Windows);
- device triggers: lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.

### Discovery and dashboard card

The agent advertises `_pcagent._tcp` over mDNS, so Home Assistant offers it as
a discovered device (the pairing code is still required). The integration also
serves the bundled `custom:pc-agent-card`, which appears in the dashboard card
picker without any manual resource setup: live CPU/memory/disk gauges, network
rates, uptime, active window, lock/sleep/display buttons, volume and mute.
When Home Assistant runs in Docker without host networking, Docker does not
forward mDNS; use **Add integration** with `host.docker.internal` instead.

Example automation using an app trigger:

```yaml
triggers:
  - trigger: device
    domain: pc_agent
    device_id: <your-device-id>
    type: app_started

conditions:
  - condition: template
    value_template: "{{ trigger.app_id == 'us.zoom.xos' }}"

actions:
  - action: light.turn_on
    target:
      entity_id: light.desk
```

Ready-made composite templates for “On Air”, “Meeting”, “Gaming” and
“Rendering” are in [`docs/templates/pc_activity.yaml`](docs/templates/pc_activity.yaml).

## Agent API

All state/action endpoints require `Authorization: Bearer <token>`.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/health` | Liveness |
| `GET` | `/api/v1/info` | Device info and capabilities |
| `POST` | `/api/v1/pair` | Exchange a pairing code for a token |
| `GET` | `/api/v1/state` | Latest full snapshot |
| `GET` | `/api/v1/activity` | Active window, audio and microphone activity |
| `GET` | `/api/v1/microphone` | Live microphone level |
| `GET` | `/api/v1/apps` | Allowlisted apps and RDP configuration |
| `GET` | `/api/v1/steam/games` | Installed Steam games |
| `GET` | `/api/v1/events?since=&wait=` | Long-poll events |
| `POST` | `/api/v1/actions/{action}` | Run an action |
| `POST` | `/api/v1/notify` | Show a notification |

Example:

```bash
curl -s http://192.168.1.50:8765/api/v1/info
curl -s -X POST http://192.168.1.50:8765/api/v1/pair \
  -H 'Content-Type: application/json' \
  -d '{"code":"123456","client_name":"Home Assistant"}'
curl -s http://192.168.1.50:8765/api/v1/state \
  -H "Authorization: Bearer $TOKEN"
```

## Security

- LAN API: bearer token, SHA-256 at rest, constant-time comparison.
- Settings UI: bound to `127.0.0.1` only, with cross-site POST protection.
- Pairing: expiring codes, attempt limit, revocable tokens.
- No arbitrary shell from Home Assistant: only named apps/IDs in the agent's
  allowlist.
- Dangerous actions are disabled by default.
- Microphone capture is opt-in; `microphone_in_use` itself does not open the mic.
- Window titles are privacy-sensitive and opt-in.
- Never expose the API port directly to the internet; use a trusted LAN or VPN.
- TLS with certificate pinning is planned. Until then the API uses HTTP on the
  local network.

## Development

Requirements: Go 1.26+, Python 3.13 for integration tests.

```bash
cd agent
go test ./...
go vet ./...
```

Or from the repository root:

```bash
make test
make lint
make build
```

Integration tests:

```bash
cd ..
uv venv --python 3.13 .venv
uv pip install --python .venv/bin/python pytest-homeassistant-custom-component ruff
.venv/bin/ruff check custom_components tests
.venv/bin/pytest -q
```

Build the macOS SSID helper:

```bash
./scripts/build-ssid-helper.sh --run
```

## Repository layout

```text
agent/                       Go agent
custom_components/pc_agent/  Home Assistant integration (HACS)
docs/                        Architecture, templates, screenshots
installer/                   Inno Setup program for Windows
scripts/                     Local install and helper build scripts
.github/workflows/           CI and release workflows
```

## Roadmap

- [x] macOS sensors, controls, events, device triggers
- [x] Windows sensors, controls, events, device triggers
- [x] Windows service mode with per-user session helpers
- [x] mDNS discovery and the bundled PC Agent dashboard card
- [x] Allowlisted apps, Steam games, RDP client
- [x] Wi-Fi/Ethernet + SSID helper
- [x] Bilingual settings UI
- [ ] Tray icon and autostart on all platforms
- [ ] macOS/Linux service equivalents (LaunchAgent/systemd user unit)
- [ ] One-click pairing without entering the code
- [ ] `media_player`, TTS, cover art
- [ ] Full Linux activity adapters
- [ ] TLS and signed installers

## Contributing

Bug reports, feature requests and pull requests are welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) and
[SECURITY.md](SECURITY.md).

## License

MIT — see [LICENSE](LICENSE).
