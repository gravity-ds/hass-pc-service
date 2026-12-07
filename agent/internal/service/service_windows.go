//go:build windows

// Package service installs and runs the Windows service wrapper.
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
)

// Name is the Windows service name. The display name is "PC Agent".
const Name = "PCAgent"

const (
	displayName     = "PC Agent"
	description     = "Local API, sensors and session helpers for the Home Assistant PC Agent integration."
	runKey          = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue        = "PCAgentSession"
	detachedProcess = 0x00000008
)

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
	if err := ensureSharedDir(); err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager (run as administrator): %w", err)
	}
	defer manager.Disconnect()

	if existing, err := manager.OpenService(Name); err == nil {
		existing.Close()
		return fmt.Errorf("service %s is already installed", Name)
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
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			status, err := service.Query()
			if err != nil || status.State == svc.Stopped {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	if err := service.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	return nil
}

// InstallSession starts the helper at logon for the current user and launches
// it now. The per-user Run key needs no elevation, unlike a scheduled task that
// would have to embed a quoted command line.
func InstallSession(executable string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open the per-user Run key: %w", err)
	}
	defer key.Close()
	command := fmt.Sprintf(`"%s" -mode session`, executable)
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
