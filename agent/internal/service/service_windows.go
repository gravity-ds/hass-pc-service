//go:build windows

// Package service installs and runs the Windows service wrapper.
package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
)

// Name is the Windows service name. The display name is "PC Agent".
const Name = "PCAgent"

const (
	displayName         = "PC Agent"
	description         = "Local API, sensors and session helpers for the Home Assistant PC Agent integration."
	runKey              = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue            = "PCAgentSession"
	detachedProcess     = 0x00000008
	sessionLauncherName = "pc-agent-session.exe"
)

// sessionLauncherPath returns the GUI-subsystem launcher installed next to the
// agent. It starts pc-agent.exe -mode session with CREATE_NO_WINDOW, so the
// logon Run entry does not open a visible Windows Terminal window.
func sessionLauncherPath(executable string) string {
	return filepath.Join(filepath.Dir(executable), sessionLauncherName)
}

func sessionAutostartCommand(executable string) (string, error) {
	launcher := sessionLauncherPath(executable)
	if _, err := os.Stat(launcher); err != nil {
		return "", fmt.Errorf("session launcher %s is missing: %w", launcher, err)
	}
	return fmt.Sprintf(`"%s"`, launcher), nil
}

// Run starts the SCM dispatcher. It blocks until the service stops.
func Run(run func(context.Context) error) error {
	return svc.Run(Name, &handler{run: run})
}

type handler struct {
	run func(context.Context) error
}

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.run(ctx) }()

	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				status <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			cancel()
			if err != nil {
				return false, 1
			}
			return false, 0
		}
	}
}

// Install registers the service, enables restart-on-failure and starts it.
func Install(executable string) error {
	migrateUserConfig()
	if err := ensureSharedDir(); err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager (run as administrator): %w", err)
	}
	defer manager.Disconnect()

	if existing, err := manager.OpenService(Name); err == nil {
		// Upgrade path: stop and remove the old registration first.
		if _, err := existing.Control(svc.Stop); err == nil {
			waitForState(existing, svc.Stopped)
		}
		_ = existing.Delete()
		existing.Close()
	}

	service, err := manager.CreateService(Name, executable, mgr.Config{
		DisplayName: displayName,
		Description: description,
		StartType:   mgr.StartAutomatic,
	}, "-mode", "service")
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer service.Close()

	_ = service.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
	}, 86400)

	if err := service.Start(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	return nil
}

// Uninstall stops and removes the service.
func Uninstall() error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager (run as administrator): %w", err)
	}
	defer manager.Disconnect()

	service, err := manager.OpenService(Name)
	if err != nil {
		return fmt.Errorf("service %s is not installed: %w", Name, err)
	}
	defer service.Close()

	if _, err := service.Control(svc.Stop); err == nil {
		waitForState(service, svc.Stopped)
	}
	if err := service.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	return nil
}

func waitForState(service *mgr.Service, wanted svc.State) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		status, err := service.Query()
		if err != nil || status.State == wanted {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// InstallSession starts the helper at logon for the current user and launches
// it now. The per-user Run key needs no elevation, unlike a scheduled task that
// would have to embed a quoted command line.
func InstallSession(executable string) error {
	command, err := sessionAutostartCommand(executable)
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open the per-user Run key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(runValue, command); err != nil {
		return fmt.Errorf("register the session helper: %w", err)
	}

	helper := exec.Command(executable, "-mode", "session")
	helper.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess}
	if err := helper.Start(); err != nil {
		return fmt.Errorf("start the session helper: %w", err)
	}
	go func() { _ = helper.Wait() }()
	return nil
}

// UninstallSession removes the per-user logon entry.
func UninstallSession() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	if err := key.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("remove the session helper entry: %w", err)
	}
	return nil
}

// SessionTaskRunning reports whether the current user starts the helper at logon.
func SessionTaskRunning() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(runValue)
	return err == nil && strings.TrimSpace(value) != ""
}

// EnsureMachineAutostart starts one helper at logon for every user. The
// machine-wide Run key is writable only by administrators.
func EnsureMachineAutostart(executable string) error {
	command, err := sessionAutostartCommand(executable)
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open the machine Run key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(runValue, command); err != nil {
		return fmt.Errorf("register the machine-wide helper entry: %w", err)
	}
	return nil
}

// RemoveMachineAutostart removes the machine-wide logon entry.
func RemoveMachineAutostart() error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, runKey, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	if err := key.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// StartSessionHelper launches a helper in the current session right away.
func StartSessionHelper(executable string) error {
	helper := exec.Command(executable, "-mode", "session")
	helper.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess}
	if err := helper.Start(); err != nil {
		return err
	}
	go func() { _ = helper.Wait() }()
	return nil
}

// EnsureFirewall allows Home Assistant to reach the API port. PowerShell is
// used instead of netsh because netsh reparses its own command line and breaks
// on paths with spaces.
func EnsureFirewall(executable string) error {
	escaped := strings.ReplaceAll(executable, "'", "''")
	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
  Remove-NetFirewallRule -DisplayName 'PC Agent' -ErrorAction SilentlyContinue
  New-NetFirewallRule -DisplayName 'PC Agent' -Direction Inbound -Protocol TCP -LocalPort 8765 -Action Allow -Program '%s' -Profile Any -Enabled True | Out-Null
} catch {
  Write-Output $_.Exception.Message
  exit 1
}`, escaped)
	output, err := runPowerShell(script)
	if err != nil {
		return fmt.Errorf("add firewall rule: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// RemoveFirewall deletes the inbound rule created by EnsureFirewall.
func RemoveFirewall() error {
	script := `$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
  Remove-NetFirewallRule -DisplayName 'PC Agent' -ErrorAction SilentlyContinue
} catch {
  Write-Output $_.Exception.Message
  exit 1
}`
	output, err := runPowerShell(script)
	if err != nil {
		return fmt.Errorf("remove firewall rule: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

func runPowerShell(script string) (string, error) {
	encoded := base64.StdEncoding.EncodeToString(utf16LE(script))
	return runTool("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
}

func utf16LE(value string) []byte {
	units := utf16.Encode([]rune(value))
	out := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return out
}

// ProtectFile restricts an existing file to SYSTEM and Administrators. It is
// used for the service log, which can contain pairing codes.
func ProtectFile(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "icacls.exe", path,
		"/inheritance:r",
		"/grant:r", "*S-1-5-18:F",
		"/grant:r", "*S-1-5-32-544:F",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("restrict ACL on %s: %w: %s", path, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// IsElevated reports whether the process runs with an administrator token.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func runTool(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, name, args...)
	output, err := command.CombinedOutput()
	return string(output), err
}

// migrateUserConfig preserves the device identity and paired tokens when the
// agent previously ran standalone as the user installing the service.
func migrateUserConfig() {
	target, err := config.DefaultServicePath()
	if err != nil {
		return
	}
	if _, err := os.Stat(target); err == nil {
		return
	}
	source, err := config.DefaultPath()
	if err != nil || strings.EqualFold(source, target) {
		return
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return
	}
	_ = os.WriteFile(target, data, 0o600)
}

// Executable returns the absolute path of the running agent.
func Executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return path, nil
}

// ensureSharedDir creates %ProgramData%\pc-agent with an explicit ACL so an
// unprivileged user cannot pre-create or rewrite the service config. SIDs are
// used instead of localized group names.
func ensureSharedDir() error {
	configPath, err := config.DefaultServicePath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "icacls.exe", dir,
		"/inheritance:r",
		"/grant:r", "*S-1-5-18:(OI)(CI)F",
		"/grant:r", "*S-1-5-32-544:(OI)(CI)F",
		"/grant:r", "*S-1-5-32-545:(OI)(CI)RX",
	)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("restrict ACL on %s: %w: %s", dir, err, strings.TrimSpace(string(output)))
	}
	return nil
}
