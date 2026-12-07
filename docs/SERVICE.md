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

## Install

1. Put `pc-agent.exe` somewhere permanent, for example
   `C:\Program Files\PC Agent\pc-agent.exe`.
2. Open an **elevated** PowerShell and register the service:

   ```powershell
   & "C:\Program Files\PC Agent\pc-agent.exe" -install-service
   sc.exe query PCAgent
   ```

   This creates `%ProgramData%\pc-agent\` with an explicit ACL, registers the
   service for automatic start, enables restart-on-failure and starts it. The
   config and logs live in that directory (`config.json`, `agent.log`,
   `session.token`).

3. Allow inbound TCP 8765 so Home Assistant can reach the agent:

   ```powershell
   New-NetFirewallRule -DisplayName "PC Agent" -Direction Inbound -Protocol TCP `
     -LocalPort 8765 -Action Allow -Program "C:\Program Files\PC Agent\pc-agent.exe"
   ```

4. As the **desktop user** (no elevation needed), enable the helper:

   ```powershell
   & "C:\Program Files\PC Agent\pc-agent.exe" -install-session
   ```

   The helper is added to the per-user `Run` key and started immediately.
   Repeat for every account that should report session data.

5. Open <http://127.0.0.1:8766>, generate a pairing code and add the
   integration in Home Assistant.

## Upgrade

Stop the service, replace the executable, start it again:

```powershell
sc.exe stop PCAgent
sc.exe start PCAgent
```

Run `-install-session` again only if the helper entry was removed. The Run key
stores the executable path, so moving the binary requires reinstalling the
helper entry.

## Uninstall

```powershell
& "C:\Program Files\PC Agent\pc-agent.exe" -uninstall-session   # as the user
& "C:\Program Files\PC Agent\pc-agent.exe" -uninstall-service   # elevated
Remove-NetFirewallRule -DisplayName "PC Agent"
```

The shared directory `%ProgramData%\pc-agent\` is kept; delete it manually to
remove the device identity and paired tokens.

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
- `Get-ItemProperty "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"` —
  helper autostart entry (`PCAgentSession`).
- If the start fails with "Access is denied", the service was installed from a
  non-elevated shell.
- If Home Assistant cannot connect, check the firewall rule and that nothing
  else owns TCP 8765 (`Get-NetTCPConnection -LocalPort 8765`).
- A helper without a token logs `read helper token ... is the service
  installed?` — install the service first or pass `-token-file`.
