// Package launcher starts allowlisted applications and URIs.
package launcher

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const timeout = 15 * time.Second

// Run executes an allowlisted command without a shell.
func Run(command string, args []string) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return fmt.Errorf("command is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s timed out", command)
	}
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return fmt.Errorf("%s: %w", command, err)
		}
		return fmt.Errorf("%s: %w: %s", command, err, text)
	}
	return nil
}

// LaunchSteam starts a game through the steam:// URL handler.
func LaunchSteam(appID int) error {
	if appID <= 0 {
		return fmt.Errorf("invalid Steam app id")
	}
	uri := fmt.Sprintf("steam://rungameid/%d", appID)
	switch runtime.GOOS {
	case "darwin":
		return Run("open", []string{uri})
	case "windows":
		return Run("cmd", []string{"/c", "start", "", uri})
	default:
		return Run("xdg-open", []string{uri})
	}
}

// LaunchRDP opens the configured RDP client. An empty host only opens the
// client; a host opens a connection/profile.
func LaunchRDP(host string) error {
	host = strings.TrimSpace(host)
	if strings.ContainsAny(host, "\r\n") {
		return fmt.Errorf("invalid RDP host")
	}
	switch runtime.GOOS {
	case "darwin":
		if host == "" {
			return Run("open", []string{"-b", "com.microsoft.rdc.macos"})
		}
		file, err := os.CreateTemp("", "pc-agent-*.rdp")
		if err != nil {
			return err
		}
		path := file.Name()
		if _, err := fmt.Fprintf(file, "full address:s:%s\n", host); err != nil {
			file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
		return Run("open", []string{"-b", "com.microsoft.rdc.macos", path})
	case "windows":
		if host == "" {
			return Run("mstsc", nil)
		}
		return Run("mstsc", []string{"/v:" + host})
	default:
		if host == "" {
			return Run("remmina", nil)
		}
		return Run("xfreerdp", []string{"/v:" + host})
	}
}
