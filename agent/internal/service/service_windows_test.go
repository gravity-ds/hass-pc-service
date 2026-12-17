//go:build windows

package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionAutostartCommandUsesLauncher(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "pc-agent.exe")
	launcher := filepath.Join(dir, "pc-agent-session.exe")
	if err := os.WriteFile(launcher, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	command, err := sessionAutostartCommand(executable)
	if err != nil {
		t.Fatalf("sessionAutostartCommand: %v", err)
	}
	want := `"` + launcher + `"`
	if command != want {
		t.Fatalf("command = %q, want %q", command, want)
	}
}

func TestSessionAutostartCommandRequiresLauncher(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "pc-agent.exe")
	if _, err := sessionAutostartCommand(executable); err == nil {
		t.Fatal("expected an error when the session launcher is missing")
	}
}
