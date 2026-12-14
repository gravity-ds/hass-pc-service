package session

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

func testHost(t *testing.T, token string) (*Host, context.CancelFunc) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	host := NewHost(token, events.NewBus(), logger)
	if err := host.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go host.Serve(ctx)
	t.Cleanup(cancel)
	return host, cancel
}

func dialHelper(t *testing.T, host *Host, token string, sessionID int) (net.Conn, *json.Decoder) {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", host.Addr(), time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	encoder := json.NewEncoder(conn)
	if err := encoder.Encode(message{Kind: kindHello, Secret: token, Session: sessionID, Version: "test"}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	return conn, json.NewDecoder(conn)
}

func TestHostMergesSessionStateAndRoutesActions(t *testing.T) {
	host, _ := testHost(t, "secret")
	host.UpdateSettings(Settings{WindowApp: true, WindowTitle: true})

	conn, decoder := dialHelper(t, host, "secret", 1)
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	var settings message
	if err := decoder.Decode(&settings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings.Kind != kindSettings || settings.Settings == nil || !settings.Settings.WindowApp {
		t.Fatalf("unexpected settings message: %+v", settings)
	}

	encoder := json.NewEncoder(conn)
	present := true
	locked := false
	display := true
	snapshot := &Snapshot{
		Presence:          &state.Presence{IdleSeconds: 1, Present: present},
		Volume:            &state.Volume{Level: 42, Muted: false},
		Locked:            &locked,
		DisplayOn:         &display,
		ActiveApp:         "Chrome",
		ActiveWindowTitle: "Inbox",
		Microphone:        &state.Microphone{LevelPercent: 12, DBFS: -50},
	}
	if err := encoder.Encode(message{Kind: kindState, State: snapshot}); err != nil {
		t.Fatalf("state: %v", err)
	}

	merged := state.State{CPUPercent: 7}
	waitFor(t, func() bool {
		sessionSnapshot, ok := host.Snapshot()
		if !ok {
			return false
		}
		merged = state.State{CPUPercent: 7}
		sessionSnapshot.Apply(&merged)
		return merged.Volume != nil && merged.ActiveApp == "Chrome"
	})
	if merged.CPUPercent != 7 || merged.Volume.Level != 42 || merged.ActiveWindowTitle != "Inbox" {
		t.Fatalf("unexpected merged state: %+v", merged)
	}
	if merged.Microphone == nil || merged.Microphone.LevelPercent != 12 {
		t.Fatalf("microphone not merged: %+v", merged.Microphone)
	}

	actionDone := make(chan error, 1)
	go func() { actionDone <- host.Run("set_volume", map[string]any{"value": 30}) }()

	var action message
	if err := decoder.Decode(&action); err != nil {
		t.Fatalf("action message: %v", err)
	}
	if action.Kind != kindAction || action.Action != "set_volume" || action.ID == 0 {
		t.Fatalf("unexpected action: %+v", action)
	}
	if err := encoder.Encode(message{Kind: kindResult, ID: action.ID}); err != nil {
		t.Fatalf("result: %v", err)
	}
	select {
	case err := <-actionDone:
		if err != nil {
			t.Fatalf("action failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("action timed out")
	}

	if sessions := host.Sessions(); len(sessions) != 1 || sessions[0] != 1 {
		t.Fatalf("unexpected sessions: %v", sessions)
	}
}

func TestHostRejectsWrongSecret(t *testing.T) {
	host, _ := testHost(t, "secret")
	conn, _ := dialHelper(t, host, "wrong", 1)
	_ = conn

	waitFor(t, func() bool {
		// A rejected helper never registers; give the accept loop a moment,
		// then ensure nothing is exposed.
		time.Sleep(50 * time.Millisecond)
		return true
	})
	if sessions := host.Sessions(); len(sessions) != 0 {
		t.Fatalf("unauthorized helper registered: %v", sessions)
	}
	if _, ok := host.Snapshot(); ok {
		t.Fatal("state exposed without a helper")
	}
	if err := host.Run("lock", nil); err == nil {
		t.Fatal("action should fail without a helper")
	}
}

func TestHostCloseSendsShutdown(t *testing.T) {
	host, _ := testHost(t, "secret")
	conn, decoder := dialHelper(t, host, "secret", 1)
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	var settings message
	if err := decoder.Decode(&settings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings.Kind != kindSettings {
		t.Fatalf("got %q, want the settings greeting", settings.Kind)
	}

	host.Close()

	var msg message
	if err := decoder.Decode(&msg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if msg.Kind != kindShutdown {
		t.Fatalf("got %q, want %q", msg.Kind, kindShutdown)
	}
}

func TestSnapshotApplyKeepsMachineFields(t *testing.T) {
	base := state.State{CPUPercent: 12, MemoryPercent: 34}
	locked := true
	snapshot := &Snapshot{
		Presence: &state.Presence{IdleSeconds: 5, Present: false},
		Locked:   &locked,
		Volume:   &state.Volume{Level: 10, Muted: true},
	}
	snapshot.Apply(&base)
	if base.CPUPercent != 12 || base.MemoryPercent != 34 {
		t.Fatalf("machine fields changed: %+v", base)
	}
	if base.Presence == nil || base.Presence.Present {
		t.Fatalf("presence not applied: %+v", base.Presence)
	}
	if base.Locked == nil || !*base.Locked || base.Volume == nil || !base.Volume.Muted {
		t.Fatalf("session booleans not applied: %+v", base)
	}
}

func TestHostStoresArtworkAndAppliesMedia(t *testing.T) {
	host, _ := testHost(t, "secret")
	conn, decoder := dialHelper(t, host, "secret", 1)
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var settings message
	if err := decoder.Decode(&settings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	encoder := json.NewEncoder(conn)
	audio := []state.AudioOutput{{ID: "dev-1", Name: "Speakers", Default: true}}
	snapshot := &Snapshot{
		AudioOutput:  &audio[0],
		AudioOutputs: audio,
		Media: &state.Media{
			State: "playing", App: "Spotify", Title: "Song", ArtworkHash: "hash-1",
		},
	}
	if err := encoder.Encode(message{Kind: kindState, State: snapshot}); err != nil {
		t.Fatalf("state: %v", err)
	}
	if err := encoder.Encode(message{Kind: kindArtwork, Hash: "hash-1", Mime: "image/png", Data: "aGVsbG8="}); err != nil {
		t.Fatalf("artwork: %v", err)
	}
	waitFor(t, func() bool {
		_, _, ok := host.Artwork("hash-1")
		return ok
	})
	data, mime, ok := host.Artwork("hash-1")
	if !ok || string(data) != "hello" || mime != "image/png" {
		t.Fatalf("unexpected artwork: %q %q %v", data, mime, ok)
	}
	sessionSnapshot, ok := host.Snapshot()
	if !ok {
		t.Fatal("snapshot missing")
	}
	merged := state.State{}
	sessionSnapshot.Apply(&merged)
	if merged.Media == nil || merged.Media.Title != "Song" || merged.Media.ArtworkHash != "hash-1" {
		t.Fatalf("media not applied: %+v", merged.Media)
	}
	if len(merged.AudioOutputs) != 1 || merged.AudioOutput == nil || merged.AudioOutput.ID != "dev-1" {
		t.Fatalf("audio outputs not applied: %+v", merged.AudioOutputs)
	}
	if _, _, ok := host.Artwork(""); ok {
		t.Fatal("empty hash should not resolve")
	}
}

func TestPreferSession(t *testing.T) {
	idle := &helperConn{snapshot: Snapshot{Presence: &state.Presence{Present: false}}}
	present := &helperConn{snapshot: Snapshot{Presence: &state.Presence{Present: true}}}
	if preferSession(idle, present) {
		t.Error("an idle session should not win over a present one")
	}
	if !preferSession(present, idle) {
		t.Error("a present session should win over an idle one")
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
