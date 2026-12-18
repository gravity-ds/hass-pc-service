//go:build windows

package config

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// protectConfigFile restricts the shared service config (device tokens and the
// session secret) to SYSTEM and Administrators. Other local users only need
// read access to session.token, so the directory keeps its Users:RX grant.
func protectConfigFile(path string) {
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		return
	}
	sharedDir := filepath.Clean(filepath.Join(programData, "pc-agent"))
	if !strings.EqualFold(filepath.Clean(filepath.Dir(path)), sharedDir) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "icacls.exe", path,
		"/inheritance:r",
		"/grant:r", "*S-1-5-18:F",
		"/grant:r", "*S-1-5-32-544:F",
	)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = command.Run()
}
