package config

import (
	"path/filepath"
	"testing"
)

func TestLoadOrCreateAndTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Snapshot()
	if cfg.DeviceID == "" || cfg.DeviceName == "" {
		t.Fatalf("defaults missing: %#v", cfg)
	}
	if cfg.APIPort != DefaultAPIPort || cfg.UIPort != DefaultUIPort {
		t.Fatalf("unexpected ports: %d/%d", cfg.APIPort, cfg.UIPort)
	}
	if !store.ActionAllowed("lock") {
		t.Fatal("lock should be allowed by default")
	}
	if store.ActionAllowed("shutdown") {
		t.Fatal("shutdown should be disabled by default")
	}

	tokenHash := "abc123"
	if err := store.AddToken("client-1", "HA", tokenHash); err != nil {
		t.Fatal(err)
	}
	if id, ok := store.Authenticate("not-the-token"); ok {
		t.Fatalf("unexpected auth for %q", id)
	}
	reloaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Tokens()["client-1"]; !ok {
		t.Fatal("token was not persisted")
	}
	if err := reloaded.RemoveToken("client-1"); err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Tokens()) != 0 {
		t.Fatal("token was not removed")
	}
}
