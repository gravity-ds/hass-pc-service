package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitForPairingCodeUsesLatestCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.log")
	content := "level=INFO msg=\"pairing code\" code=111111\n" +
		"level=INFO msg=\"pairing code\" code=222222\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := waitForPairingCode(path, time.Second); code != "222222" {
		t.Fatalf("got %q, want the latest code", code)
	}
}

func TestWaitForPairingCodeTimesOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.log")
	if err := os.WriteFile(path, []byte("nothing here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if code := waitForPairingCode(path, 200*time.Millisecond); code != "" {
		t.Fatalf("unexpected code %q", code)
	}
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Fatalf("returned too early: %s", elapsed)
	}
}

func TestCopyExecutable(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.exe")
	target := filepath.Join(dir, "target", "pc-agent.exe")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("binary")
	if err := os.WriteFile(source, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyExecutable(source, target); err != nil {
		t.Fatalf("copy: %v", err)
	}
	copied, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(payload) {
		t.Fatalf("copied content %q, want %q", copied, payload)
	}
}

func TestWaitForPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.token")
	if waitForPath(path, 100*time.Millisecond) {
		t.Fatal("missing file reported as present")
	}
	if err := os.WriteFile(path, []byte("token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !waitForPath(path, time.Second) {
		t.Fatal("created file not detected")
	}
}
