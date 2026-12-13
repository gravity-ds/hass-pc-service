# PC Agent architecture

## Decision

Use a **dedicated Home Assistant custom integration** (distributed via HACS) and
a **Go desktop agent**. Home Assistant polls the agent over the local network;
the agent does not store Home Assistant credentials.

This was chosen over MQTT discovery because the goal is a native integration
card, one device, a real `media_player` entity, config/diagnostics/repairs, and
device triggers/actions. MQTT is simpler on the HA side but cannot provide a
`media_player` entity and puts the device under the MQTT integration.

## Topology

```text
┌────────────────────┐         HTTP (LAN)          ┌──────────────────────┐
│ PC Agent (Go)      │ ◀──── poll / commands ───── │ Home Assistant       │
│  API :8765         │                             │ custom_components/   │
│  UI 127.0.0.1:8766 │ ───── state / events ─────▶ │ pc_agent             │
└────────────────────┘                             └──────────────────────┘
```

- HA → agent: `GET /state`, `POST /actions/*`, `POST /notify`, long-poll
  `GET /events`.
- Agent → HA: nothing initiated; HA polls.
- Pairing: user opens the localhost UI, generates a 6-digit code, enters it in
  the HA config flow. The agent returns a bearer token; only its hash is stored.
- mDNS (`_pcagent._tcp`) is planned; manual host/port works today.

### Why polling, not push?

Commands need an HA → PC path anyway, so the PC must be reachable. Local polling
is the standard HA pattern, survives restarts, and keeps HA credentials off the
PC. Long-polling `/events` provides near-real-time triggers without a WebSocket.

## Agent (Go)

- Single binary, no Electron/Tauri. Local settings UI is embedded HTML.
- Sampling intervals: fast (presence/idle), normal (CPU/memory/network), slow
  (disk/battery). Session, app, audio and display changes are pushed to the
  event bus immediately.
- Platform code is split by build tags:
  - `platform_darwin.go`: CoreGraphics idle/lock/display, `pmset`, `osascript`.
  - `platform_linux.go`: `logind`, `systemctl`, `xset`, `notify-send`.
  - `platform_windows.go`: `GetLastInputInfo`, WTS session flags for lock,
    `LockWorkStation`, `SetSuspendState`, `shutdown.exe`, Core Audio volume and
    mute, toast notifications.
  - `power_windows.go`: `GUID_CONSOLE_DISPLAY_STATE` listener for display state.
  - `activity_windows.go`: foreground window, fullscreen bounds, microphone
    consent store, default render endpoint.
  - `network_windows.go`: `GetAdaptersAddresses` for type/gateway/VPN and
    `netsh wlan` for the SSID.
- The Windows microphone level is captured through WASAPI directly
  (`internal/microphone/monitor_windows.go`), so release builds keep
  `CGO_ENABLED=0`; macOS uses miniaudio/malgo.
- State model lives in `internal/state`; the collector replaces snapshots under
  a mutex, so API reads are cheap and race-free.
- `internal/discovery` advertises `_pcagent._tcp` over mDNS with the device id,
  name, API version and UI port, so Home Assistant can offer the agent as a
  discovered integration. Pairing still needs the code from the local UI.
- Microphone level uses `internal/microphone` (malgo/miniaudio): 16 kHz mono
  S16, RMS mapped from -60..0 dBFS to 0..100%, fast attack/slow release. It is
  started only when enabled.
- Pairing manager: 6 digits, 10 min TTL, 5 attempts, constant-time compare.
- Config: JSON, 0600, atomic rename; device UUID and token hashes only.

### Planned agent work

1. Tray icon and autostart per OS.
2. mDNS/zeroconf advertisement.
3. Volume/mute on Linux (PulseAudio/PipeWire).
4. Media metadata/control: MPRIS, SMTC, MediaRemote.
5. Suspend/resume events and full session coverage on Linux; suspend/resume on
   Windows and macOS.
6. Toast notifications with actions on Linux.
7. TLS with self-signed cert + pinning.
8. Installers, code signing/notarization, update checks.

## Service mode (Windows)

Automations must work before a user logs in, but the foreground window, audio
endpoints, lock state and microphone only exist inside a desktop session. The
Windows agent therefore runs in two roles:

- `pc-agent -mode service` (or `host` outside the SCM): one process as
  LocalSystem. It owns the config under `%ProgramData%\pc-agent`, pairing, the
  API, the localhost UI and machine-wide metrics. It starts at boot.
- `pc-agent -mode session`: a helper inside the interactive session. It opens
  no ports, connects to `127.0.0.1:8767` with the shared token from
  `session.token`, pushes a session snapshot every second, forwards events and
  executes session-bound actions and privacy settings.
- `internal/session` merges helper state into the machine snapshot
  (`Snapshot.Apply`). Capabilities stay stable, so Home Assistant creates the
  same entities whether or not someone is logged in; session actions answer
  `no interactive session is connected` while no helper is attached.
- Actions routed to the session: lock, display off, logout, volume/mute,
  allowlisted apps, Steam games, RDP and notifications. Sleep, shutdown and
  restart stay in the service.
- The service is registered with `-install-service`; each user enables the
  helper with `-install-session`, which writes the per-user `Run` entry. The
  service config directory gets an explicit ACL in the installer.
- `standalone` remains the default mode and the only one used on macOS and
  Linux today.

The Inno Setup program in `installer/` copies the binary to `%ProgramFiles%`,
runs `pc-agent.exe -install`, opens the firewall, registers the machine-wide
logon helper and opens the local UI. Silent install is supported with Inno's
`/VERYSILENT` switch.

See [SERVICE.md](SERVICE.md) for installation, firewall, upgrades and
troubleshooting.

## Home Assistant integration

- `DataUpdateCoordinator` polling `/state`; default 2 s, configurable 1–60 s.
  A second, fast coordinator polls `/microphone` every 1 s (1–10 s) so the
  microphone level is not limited by the general state cadence.
- One device: `identifiers={(DOMAIN, device_id)}`, manufacturer `PC Agent`,
  model `os · arch`, `configuration_url` to the local UI.
- Platforms: `sensor`, `binary_sensor`, `button`, `number`, `switch`, `notify`,
  `select`, `event`; `device_trigger` provides native triggers. `media_player`,
  `update` and `device_action` are planned.
- Capabilities from `/info` decide which entities are created; hardware changes
  trigger an entry reload.
- Zeroconf discovery: the manifest declares `_pcagent._tcp.local.`; the config
  flow shows the discovered device name and asks only for the pairing code.
- The integration serves `www/pc-agent-card.js` and registers it with
  `frontend.add_extra_js_url`, so `custom:pc-agent-card` is available in the
  card picker and has a visual editor.
- Config flow: host, port, pairing code. Reauth uses a new code. Reconfigure
  changes the address without pairing again. Options: poll and microphone
  intervals.
- Diagnostics redact the token.

### Events and device triggers

The agent keeps a 200-event ring buffer and serves `GET /events?since=&wait=`.
HA starts with `since=-1` to get the latest cursor without replaying history,
then long-polls. Event entities group the streams (`session`, `app`, `audio`,
`power`), and `device_trigger.py` exposes native automation triggers such as
`locked`, `app_started`, and `headphones_connected`. App events carry
`app_id`/`app_name`; title content is never put in events.

### Entity plan

| Entity | Source | Notes |
| --- | --- | --- |
| CPU / memory / disk / network | agent | measurement sensors |
| uptime | agent | duration, total_increasing |
| battery | agent | percentage + charging binary sensor |
| presence | idle time | occupancy, key for lighting/media automations |
| locked / display on | WTS / power broadcast (Windows) | binary sensors |
| volume / mute | Core Audio (Windows) | number + switch |
| microphone level | WASAPI (Windows), miniaudio (macOS) | opt-in RMS %, dBFS attribute; keeps the mic open |
| active app / window title | `GetForegroundWindow` + version resources (Windows) | opt-in; exe path as app_id, FileDescription as name |
| fullscreen | monitor bounds (Windows) | opt-in with window tracking |
| microphone in use | consent store (Windows) | does not open the mic |
| audio output / headphones | default render endpoint form factor (Windows) | state + transition events |
| network type | `GetAdaptersAddresses` (Windows) | wifi/ethernet, gateway, VPN flag |
| Wi-Fi SSID | `netsh wlan show interfaces` (Windows) | UTF-8 console output |
| allowlisted apps | `exec` without shell | buttons/services only by app id |
| Steam games | local `appmanifest_*.acf` | `steam://rungameid/<id>` |
| RDP client | Windows App / mstsc / xfreerdp | client launch only; no server enable |
| lock/sleep/shutdown/restart/display off | platform | buttons, dangerous actions opt-in |
| notification | toast (Windows), `osascript` (macOS) | notify entity |
| media_player | platform | planned; play/pause/next/prev/metadata/cover art |
| session/power/display events | platform | event entities + native device triggers |
| update | GitHub releases | planned |

## Security model

- API: bearer token, SHA-256 at rest, constant-time compare; pairing code
  rate-limited and expiring.
- UI: localhost only; LAN API should be restricted by firewall/VLAN.
- Dangerous actions disabled by default; named actions only, no arbitrary shell
  from Home Assistant.
- Microphone capture is opt-in, off by default, and controlled from the
  localhost UI. It keeps the capture device open while enabled.
- Agent runs as the logged-in user; no elevation.
- TLS + certificate pinning planned; until then use a trusted LAN or VPN.

## Milestones

- **M0 (done):** Go API, pairing, macOS sensors/controls, HA config flow,
  coordinator, sensors/binary sensors/buttons/number/switch/notify, tests.
- **M1 (in progress):** Windows parity for sensors/controls/events and the
  service + session helper split (done); Windows setup program; Linux parity;
  mDNS; tray; CI; HACS custom release.
- **M2:** `media_player`, notification actions, device triggers/actions,
  diagnostics/repairs polish, TLS, macOS beta hardening.
- **M3:** cover art/TTS, active app, update entity, HACS default.

## Known limitations

- HA must reach the PC; remote/Nabu Casa setups need VPN or a route.
- macOS: shutdown/restart may prompt or require a helper; Accessibility
  permissions are needed for some future sensors; notarization is required for
  smooth distribution.
- Windows service: before a user logs in only machine-wide metrics are
  available; session sensors, actions and notifications need the helper.
- Windows service: the localhost settings UI is unauthenticated for every local
  user, which assumes a trusted, usually single-user PC.
- Wayland active-window detection is compositor-specific; not in M0.
- Windows: display state is event-driven — it reads "on" until the first
  power broadcast, then tracks the display exactly.
- Temperatures/GPU/fans often require elevated helpers; deferred.
- No control before a user logs in; a service/session helper is future work.
