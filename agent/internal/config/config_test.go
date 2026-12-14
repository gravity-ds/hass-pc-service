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

func TestMediaPresetsAndActionGates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{
		"set_audio_output", "media_play", "media_pause", "media_stop",
		"media_next", "media_previous", "media_seek", "media_play_preset",
		"media_play_content",
	} {
		if !store.ActionAllowed(action) {
			t.Fatalf("%s should be allowed without a danger gate", action)
		}
	}
	if _, err := store.AddMediaPreset("", "spotify", "spotify:track:1"); err == nil {
		t.Fatal("empty preset name should fail")
	}
	if _, err := store.AddMediaPreset("Bad", "unknown-app", "x"); err == nil {
		t.Fatal("unknown preset type should fail")
	}
	preset, err := store.AddMediaPreset("Focus Mix", "Spotify", "spotify:playlist:abc")
	if err != nil {
		t.Fatal(err)
	}
	if preset.ID != "focus_mix" || preset.App != "spotify" {
		t.Fatalf("unexpected preset: %+v", preset)
	}
	second, err := store.AddMediaPreset("Focus Mix", "auto", "https://example.com/stream")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == preset.ID {
		t.Fatalf("duplicate ids: %q", second.ID)
	}
	reloaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	found, ok := reloaded.MediaPreset("focus mix")
	if !ok || found.Content != "spotify:playlist:abc" {
		t.Fatalf("preset not found by name: %+v ok=%v", found, ok)
	}
	if found, ok := reloaded.MediaPreset(second.ID); !ok || found.ID != second.ID {
		t.Fatalf("preset not found by id: %+v ok=%v", found, ok)
	}
	if err := reloaded.RemoveMediaPreset(preset.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.MediaPreset(preset.ID); ok {
		t.Fatal("preset was not removed")
	}
}
