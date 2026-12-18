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
  (Wi-Fi/Ethernet) and Wi-Fi SSID. An always-available **Online** connectivity
  binary sensor shows whether the PC is powered on and reachable (15 s grace).
- **Controls** — lock, sleep, display off, volume, mute, default **audio output**
  selection, a **Wake on LAN** button, and a **media player** with
  play/pause/stop/next/previous/seek, track metadata, source presets and cover
  art. Shutdown, restart and logout are opt-in.
- **Media presets** — save tracks, playlists, URLs or local files as named
  sources in the agent UI (Yandex Music, Spotify, Apple Music, browser or
  direct http(s) URL). Home Assistant only receives the preset name; arbitrary
  app URIs and local paths are never accepted from Home Assistant directly.
- **Wake on LAN** — the agent reports the primary adapter MAC, subnet broadcast
  and WoL setting; Home Assistant sends the magic packet from its own host, so
  the button works while the PC is off.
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
| Audio output switching | ✅ | ✅ | — |
| Media player (play/pause/seek) | ✅ | ✅ | — |
| Album art | ✅ | ⚠️ not yet | — |
| Wake on LAN info + HA button | ✅ | ✅ | — |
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

Download the installer for your OS and architecture from
[Releases](https://github.com/gravity-ds/hass-pc-service/releases).

**macOS**

Download `pc-agent-setup-<version>-arm64.pkg` (Apple Silicon) or
`pc-agent-setup-<version>-amd64.pkg` (Intel) from
[Releases](https://github.com/gravity-ds/hass-pc-service/releases) and open it.
The installer copies the agent to `/usr/local/bin/pc-agent`, installs the
background LaunchAgent `org.pcagent.agent` in `/Library/LaunchAgents` (started
right away and automatically at every login, without a terminal window), and
puts `PC Agent SSID.app` in Applications. Open <http://127.0.0.1:8766> to pair;
the log is `~/Library/Application Support/pc-agent/agent.log`.

```bash
# unattended install from a terminal
sudo installer -pkg pc-agent-setup-<version>-arm64.pkg -target /
```

For Wi-Fi SSID and battery details, launch **PC Agent SSID** once and allow
Location Services for it. Upgrades keep the config and pairing; install the
new package over the old one. To remove it:

```bash
launchctl bootout gui/$(id -u)/org.pcagent.agent 2>/dev/null || true
sudo rm -rf /Library/LaunchAgents/org.pcagent.agent.plist /usr/local/bin/pc-agent \
  /usr/local/lib/pc-agent "/Applications/PC Agent SSID.app"
```

**Gatekeeper warning (unsigned package).** The package is not signed with an
Apple Developer ID or notarized, so macOS may say it cannot verify the file.
This is expected; use any of these free ways to install it:

```bash
# Terminal (recommended): remove the quarantine flag and run the installer
xattr -d com.apple.quarantine ~/Downloads/pc-agent-setup-<version>-arm64.pkg 2>/dev/null || true
sudo installer -pkg ~/Downloads/pc-agent-setup-<version>-arm64.pkg -target /
```

- **GUI (macOS 15+):** click **Done** in the warning, open
  **System Settings → Privacy & Security**, scroll to **Security**, click
  **Open Anyway** next to the package and confirm your password.
- **Older macOS:** right-click the package in Finder, choose **Open**, then
  **Open** again in the dialog.
- Downloading with `curl` (instead of a browser) also skips the quarantine
  attribute, after which `sudo installer -pkg ... -target /` works directly.

To run the agent without installing, build it from source (see Linux below).
Removing the warning completely requires paid Apple Developer ID signing and
notarization.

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

Build from source (Go 1.26+):

```bash
git clone https://github.com/gravity-ds/hass-pc-service.git
cd hass-pc-service/agent
CGO_ENABLED=0 go build -trimpath -o pc-agent ./cmd/pc-agent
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
- **Applications** — allowlisted programs. Add or edit the name, command,
  arguments and icon. After adding, editing or removing an entry, reload the PC
  Agent integration in Home Assistant so buttons appear/disappear or pick up
  the new name.
- **Media** — named media presets shown as sources in the Home Assistant media
  player. Each preset also gets a **Play &lt;name&gt;** button on the device page.
  Content can be a plain `http(s)` URL, an app URI handled by the OS (for
  example `spotify:playlist:...`), or `playlist:Name` / `track:Name` for the
  macOS Music/Spotify adapters. Reload the integration after adding presets to
  refresh the source list and buttons.
- **Remote Desktop** — a list of named RDP connections with a host each; add,
  edit or remove entries. Every saved connection has its own **Launch
  &lt;name&gt;** button in Home Assistant.
- **Wake-on-LAN options** - the integration options hold the Wake-on-LAN
  broadcast address (optional, defaults to the address reported by the agent)
  and UDP port (default 9).
- **Actions** - opt-in destructive actions.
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
- binary sensors: online (PC on/off, debounced 15 s), locked, display on,
  charging, fullscreen, microphone in use, headphones connected;
- buttons: lock, sleep, display off, Wake on LAN, allowlisted apps, one button
  per RDP connection, Steam launch, and one **Play &lt;preset&gt;** button per
  media preset;
- number/switch: volume, mute;
- select: Steam game, default audio output;
- media player: state, title/artist/album/app, position/duration, cover art
  (macOS), play/pause/stop/next/previous/seek, source list from presets,
  `play_media` for preset names or http(s) URLs;
- event entities: session, app, audio, power;
- notify: desktop toast (macOS, Windows);
- device triggers: lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.

### Wake on LAN and offline entities

Capabilities, the adapter MAC/broadcast and the artwork proxy token are stored
in the configuration entry during pairing. When Home Assistant starts while the
PC is off, the integration still creates the same entities from that cache:
normal entities become unavailable, the **Online** sensor reports `off`, and
the **Wake on LAN** button stays available. The magic packet is sent by the
Home Assistant host itself (set a directed broadcast address in the integration
options if the default does not reach the PC). Home Assistant running in Docker
on the same PC cannot wake that PC after shutdown — run HA on another always-on
host for Wake on LAN to work.

Enable "Wake on Magic Packet" (and usually "Wake on LAN" / PME) in the adapter
settings and BIOS/UEFI. The agent reports the adapter MAC, broadcast address
and WoL flag in `/state`; it does not change adapter settings.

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
| `GET` | `/api/v1/state` | Latest full snapshot (WoL info, media, audio outputs) |
| `GET` | `/api/v1/activity` | Active window, audio outputs, media and microphone activity |
| `GET` | `/api/v1/microphone` | Live microphone level |
| `GET` | `/api/v1/apps` | Allowlisted apps and RDP configuration |
| `GET` | `/api/v1/steam/games` | Installed Steam games |
| `GET` | `/api/v1/media/presets` | Configured media presets (id, name, app) |
| `GET` | `/api/v1/media/artwork?hash=` | Cached cover art bytes (macOS today) |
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
installer/                   Windows Inno Setup and macOS pkg installer files
scripts/                     Local install, helper and macOS pkg build scripts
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
- [x] macOS background LaunchAgent and `.pkg` installer
- [ ] Linux service equivalent (systemd user unit)
- [ ] One-click pairing without entering the code
- [x] `media_player`, media presets, audio output switching, Wake on LAN
- [ ] Windows cover art, TTS
- [ ] Full Linux activity adapters
- [ ] TLS and signed installers

## Contributing

Bug reports, feature requests and pull requests are welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) and
[SECURITY.md](SECURITY.md).

## License

MIT — see [LICENSE](LICENSE).
