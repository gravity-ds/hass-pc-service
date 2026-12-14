package config

import (
	"encoding/json"
	"os"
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

func TestUpdateApplicationKeepsID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	app, err := store.AddApplication("Browser", "C:\\browser.exe", []string{"--new"}, "mdi:web")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateApplication(app.ID, "Work browser", "C:\\new-browser.exe", []string{"--profile", "work"}, "mdi:briefcase"); err != nil {
		t.Fatal(err)
	}
	updated, ok := store.Application(app.ID)
	if !ok {
		t.Fatal("application disappeared")
	}
	if updated.ID != app.ID || updated.Name != "Work browser" || updated.Command != "C:\\new-browser.exe" {
		t.Fatalf("unexpected update: %+v", updated)
	}
	if len(updated.Args) != 2 || updated.Args[1] != "work" || updated.Icon != "mdi:briefcase" {
		t.Fatalf("args/icon not updated: %+v", updated)
	}
	reloaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.Application(app.ID); !ok || got.Name != "Work browser" {
		t.Fatalf("update was not persisted: %+v ok=%v", got, ok)
	}
	if err := store.UpdateApplication("missing", "x", "y", nil, ""); err == nil {
		t.Fatal("unknown application should fail")
	}
}

func TestRDPProfilesAndLegacyMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	legacy := Config{RDPHost: "legacy.example:3389"}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	profiles := store.RDPProfiles()
	if len(profiles) != 1 || profiles[0].Host != "legacy.example:3389" || profiles[0].Name == "" {
		t.Fatalf("legacy RDP host was not migrated: %+v", profiles)
	}
	if store.Snapshot().RDPHost != "" {
		t.Fatal("legacy RDP host should be cleared after migration")
	}
	office, err := store.AddRDPProfile("Office", "office.example:3389")
	if err != nil {
		t.Fatal(err)
	}
	if office.ID != "office" {
		t.Fatalf("unexpected id: %q", office.ID)
	}
	if err := store.UpdateRDPProfile(office.ID, "Office PC", "10.0.0.5:3389"); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.RDPProfile("office pc"); !ok || got.Host != "10.0.0.5:3389" {
		t.Fatalf("profile not updated: %+v ok=%v", got, ok)
	}
	if err := store.UpdateRDPProfile("missing", "x", "y"); err == nil {
		t.Fatal("unknown RDP profile should fail")
	}
	if _, err := store.AddRDPProfile("", "host"); err == nil {
		t.Fatal("empty profile name should fail")
	}
	if _, err := store.AddRDPProfile("Bad", ""); err == nil {
		t.Fatal("empty host should fail")
	}
	if err := store.RemoveRDPProfile(office.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.RDPProfile(office.ID); ok {
		t.Fatal("profile was not removed")
	}
	reloaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.RDPProfiles()) != 1 {
		t.Fatalf("unexpected persisted profiles: %+v", reloaded.RDPProfiles())
	}
}

func TestEditApplicationAndRDPProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	app, err := store.AddApplication("YouTube", "https://www.youtube.com/", nil, "mdi:youtube")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateApplication(app.ID, "YouTube Music", "https://music.youtube.com/", []string{"--profile", "music"}, "mdi:music"); err != nil {
		t.Fatal(err)
	}
	edited, ok := store.Application(app.ID)
	if !ok || edited.Name != "YouTube Music" || edited.Command != "https://music.youtube.com/" {
		t.Fatalf("application not updated: %+v ok=%v", edited, ok)
	}
	if len(edited.Args) != 2 || edited.Args[0] != "--profile" || edited.Icon != "mdi:music" {
		t.Fatalf("application args/icon not updated: %+v", edited)
	}
	if err := store.UpdateApplication("missing", "x", "y", nil, ""); err == nil {
		t.Fatal("updating a missing application should fail")
	}

	profile, err := store.AddRDPProfile("Office", "office.example:3389")
	if err != nil {
		t.Fatal(err)
	}
	if profile.ID != "office" {
		t.Fatalf("unexpected RDP id: %q", profile.ID)
	}
	if err := store.UpdateRDPProfile(profile.ID, "Office PC", "office2.example:3389"); err != nil {
		t.Fatal(err)
	}
	editedProfile, ok := store.RDPProfile("office pc")
	if !ok || editedProfile.Host != "office2.example:3389" {
		t.Fatalf("RDP profile not updated: %+v ok=%v", editedProfile, ok)
	}
	if _, err := store.AddRDPProfile("", "host"); err == nil {
		t.Fatal("empty RDP name should fail")
	}
	if _, err := store.AddRDPProfile("Duplicate", "host"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRDPProfile("Duplicate", "host2"); err != nil {
		t.Fatal(err)
	}
	if len(store.RDPProfiles()) != 3 {
		t.Fatalf("unexpected profiles: %+v", store.RDPProfiles())
	}
	if err := store.RemoveRDPProfile(profile.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.RDPProfile(profile.ID); ok {
		t.Fatal("RDP profile was not removed")
	}
}

func TestLegacyRDPHostMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"rdp_host":"legacy.example:3389"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Snapshot()
	if cfg.RDPHost != "" {
		t.Fatalf("legacy host should be cleared: %q", cfg.RDPHost)
	}
	if len(cfg.RDPProfiles) != 1 || cfg.RDPProfiles[0].Host != "legacy.example:3389" {
		t.Fatalf("legacy host was not migrated: %+v", cfg.RDPProfiles)
	}
	reloaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.RDPProfiles()) != 1 {
		t.Fatal("migrated profile was not persisted")
	}
}
