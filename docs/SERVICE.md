# Windows service mode

Home Assistant automations should work before anyone logs in, but most sensors
only exist inside a desktop session. The agent therefore splits into two roles:

```text
┌───────────────────────────────────────────┐      TCP 127.0.0.1:8767      ┌──────────────────────────────┐
│ PC Agent service (LocalSystem, session 0) │ ◀──── state / actions ───── │ Session helper (user session)│
│  API 0.0.0.0:8765                         │                              │  foreground window           │
│  UI  127.0.0.1:8766                       │ ───── settings / commands ─▶ │  Core Audio, lock, display   │
│  CPU, memory, disks, network, uptime      │                              │  microphone, toasts, apps    │
└───────────────────────────────────────────┘                              └──────────────────────────────┘
```

- The **service** owns the device identity, pairing, config, the HTTP API and
  the local UI. It keeps running at boot and survives sign-out.
- The **helper** starts at logon inside the user's desktop and reports the
  session-bound half of the state over loopback. It reconnects automatically.
- Home Assistant sees one device. When no helper is connected, the API keeps
  answering with machine-wide metrics; session sensors are simply absent.

Roles are selected with `-mode`:

| Mode | Purpose |
| --- | --- |
| `standalone` (default) | One process, exactly like earlier releases. macOS and Linux use this. |
| `host` | Always-on API without installing a service (useful for testing). |
| `service` | Same as `host`, but started by the Windows Service Control Manager. |
| `session` | Desktop helper, started at logon. No listening ports. |

Do not run `standalone` while the service is installed: both would try to bind
ports 8765 and 8766.

## Install with the setup program

Download `pc-agent-setup-<version>.exe` from the releases page and run it. The
installer asks for elevation once and then:

1. stops an old `PCAgent` service and any running helper;
2. copies `pc-agent.exe` and the GUI logon launcher `pc-agent-session.exe` to
   `%ProgramFiles%\PC Agent`;
3. runs `pc-agent.exe -install`, which creates `%ProgramData%\pc-agent` with an
   explicit ACL, migrates an existing per-user config (device identity and
   pairing tokens), registers the service for automatic start with
   restart-on-failure, adds the inbound firewall rule for TCP 8765, writes the
   machine-wide `Run` entry that starts a helper for every user at logon and
   starts a helper in the current session;
4. opens <http://127.0.0.1:8766> for pairing.

The logon entry points to `pc-agent-session.exe`, a GUI-subsystem launcher that
starts `pc-agent.exe -mode session` with `CREATE_NO_WINDOW`. A console binary
started directly from the `Run` key would get a visible Windows Terminal window
on Windows 11 even if it hides its console afterwards.

Unattended install for images and deployment scripts:

```powershell
.\pc-agent-setup-<version>.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

`-install` from an elevated shell does the same without the setup wrapper and
prints the pairing code when the device is not paired yet:

```powershell
& "C:\Program Files\PC Agent\pc-agent.exe" -install
```

## Manual install

The granular commands remain available for debugging:

```powershell
& "C:\Program Files\PC Agent\pc-agent.exe" -install-service   # elevated
& "C:\Program Files\PC Agent\pc-agent.exe" -install-session   # optional, per user
```

`-install-service` only registers the service. `-install-session` writes a
per-user `Run` entry pointing to `pc-agent-session.exe` and is useful when the
machine-wide entry was skipped. Keep both binaries in `%ProgramFiles%\PC Agent`.
Either way, open <http://127.0.0.1:8766>, generate a pairing code and add the
integration in Home Assistant.

## Upgrade

Run the setup program of the new version. It stops the service and helpers,
replaces the binary and reinstalls the service; the config and pairing stay in
`%ProgramData%\pc-agent`.

To upgrade by hand:

```powershell
& "C:\Program Files\PC Agent\pc-agent.exe" -uninstall     # elevated, keeps data
copy /Y pc-agent.exe "C:\Program Files\PC Agent\pc-agent.exe"
copy /Y pc-agent-session.exe "C:\Program Files\PC Agent\pc-agent-session.exe"
& "C:\Program Files\PC Agent\pc-agent.exe" -install       # elevated
```

## Uninstall

Use **Settings → Apps → PC Agent → Uninstall**. The uninstaller runs
`pc-agent.exe -uninstall`, which stops the service, removes the firewall rule
and the autostart entry.

For a clean removal including the device identity and paired tokens:

```powershell
& "C:\Program Files\PC Agent\pc-agent.exe" -uninstall -purge   # elevated
```

`%ProgramData%\pc-agent\` is kept by default so a reinstall keeps the pairing.

## Security

- The helper token is a random 32-byte secret in
  `%ProgramData%\pc-agent\session.token`. `%ProgramData%\pc-agent` is restricted
  to SYSTEM and Administrators for writing; `Users` can read the token, which is
  required for helpers running as an ordinary user. Helpers authenticate with
  constant-time comparison.
- The helper listener binds `127.0.0.1` only. The API port is the only service
  exposed to the LAN, and it requires a bearer token from pairing.
- The settings UI is unauthenticated by design and listens on `127.0.0.1:8766`
  for every local user. This assumes a trusted, usually single-user PC.
- Session-bound actions are only available while a helper is connected;
  otherwise the API answers with `no interactive session is connected`.

## Troubleshooting

- `Get-Content "$env:ProgramData\pc-agent\agent.log" -Tail 50` — service log.
- `sc.exe query PCAgent` — service state.
- `Get-ItemProperty "HKLM:\Software\Microsoft\Windows\CurrentVersion\Run"` —
  machine-wide helper autostart entry (`PCAgentSession`) should point to
  `pc-agent-session.exe`. A stale per-user entry is removed by `-install`.
- `Get-Process pc-agent` — the service and one helper per logged-in session.
- If the start fails with "Access is denied", the command was not run elevated.
- If Home Assistant cannot connect, check the firewall rule and that nothing
  else owns TCP 8765 (`Get-NetTCPConnection -LocalPort 8765`).
- Discovery uses UDP 5353 (mDNS). Docker Desktop does not forward multicast
  from the Windows host into a bridge network, so add the integration manually
  with `host.docker.internal` in that setup.
- A helper without a token logs `read helper token ... is the service
  installed?` — install the service first or pass `-token-file`.

## macOS background agent

The macOS package `pc-agent-setup-<version>-<arch>.pkg` installs:

- `/usr/local/bin/pc-agent` — the agent binary;
- `/usr/local/lib/pc-agent/launch.sh` — log wrapper (per-user log in
  `~/Library/Application Support/pc-agent/agent.log`, rotated at 5 MB);
- `/Library/LaunchAgents/org.pcagent.agent.plist` — runs the agent in the
  logged-in user's GUI session at every login (`LimitLoadToSessionType Aqua`,
  `KeepAlive`), so Core Audio, window, lock, display and media sensors work;
- `/Applications/PC Agent SSID.app` — optional Wi-Fi SSID helper.

The postinstall script starts the LaunchAgent for the console user right away.
The preinstall script unloads the LaunchAgent and stops an old `pc-agent`
process before replacing files, so upgrades keep the per-user config and
pairing in `~/Library/Application Support/pc-agent/`.

Unattended install and upgrade:

```bash
sudo installer -pkg pc-agent-setup-<version>-<arch>.pkg -target /
```

Useful commands for troubleshooting:

```bash
launchctl print gui/$(id -u)/org.pcagent.agent | head -40
tail -n 50 "$HOME/Library/Application Support/pc-agent/agent.log"
curl -s http://127.0.0.1:8765/api/v1/health
```

The package is not signed with an Apple Developer ID or notarized, so
Gatekeeper may refuse to open it after a browser download. Free workarounds:

```bash
# Recommended: remove quarantine and install from Terminal
xattr -d com.apple.quarantine ~/Downloads/pc-agent-setup-<version>-<arch>.pkg 2>/dev/null || true
sudo installer -pkg ~/Downloads/pc-agent-setup-<version>-<arch>.pkg -target /
```

In the GUI (macOS 15+), click **Done**, open **System Settings → Privacy &
Security → Security**, and choose **Open Anyway** for the package. On older
macOS, right-click → **Open** → **Open**. Downloading with `curl` avoids the
quarantine attribute altogether. Removing the warning entirely requires paid
Apple Developer ID signing and notarization. Build a package locally with
`scripts/build-macos-pkg.sh`.
