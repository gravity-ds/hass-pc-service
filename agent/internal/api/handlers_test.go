package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := config.LoadOrCreate(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{
		store:  store,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestMediaPlayContentValidation(t *testing.T) {
	server := testServer(t)
	if !isHTTPURL("https://example.com/a") || !isHTTPURL("HTTP://example.com") {
		t.Fatal("http(s) URLs should be accepted")
	}
	for _, content := range []string{"", "file:///etc/passwd", "spotify:track:1", "javascript:alert(1)"} {
		err := server.performAction("media_play_content", map[string]any{"content": content})
		if err == nil {
			t.Fatalf("content %q should be rejected", content)
		}
	}
	err := server.performAction("media_play_content", map[string]any{"content": "https://example.com/\nfoo"})
	if err == nil || !strings.Contains(err.Error(), "invalid content") {
		t.Fatalf("newline content should be rejected, got %v", err)
	}
	resolved, params, err := server.resolveMediaAction("media_play_content", map[string]any{"content": " https://example.com/a "})
	if err != nil || resolved != "media_play_content" || params["content"] != "https://example.com/a" {
		t.Fatalf("valid URL should resolve, got %q %v %v", resolved, params, err)
	}
}

func TestMediaPlayPresetResolution(t *testing.T) {
	server := testServer(t)
	if _, _, err := server.resolveMediaAction("media_play_preset", map[string]any{"id": "missing"}); err == nil ||
		!strings.Contains(err.Error(), "unknown media preset") {
		t.Fatalf("missing preset should fail, got %v", err)
	}
	if _, err := server.store.AddMediaPreset("Spotify", "spotify", "spotify:track:abc"); err != nil {
		t.Fatal(err)
	}
	resolved, params, err := server.resolveMediaAction("media_play_preset", map[string]any{"id": "spotify"})
	if err != nil {
		t.Fatal(err)
	}
	if resolved != "media_play_content" || params["content"] != "spotify:track:abc" || params["app"] != "spotify" {
		t.Fatalf("unexpected resolution: %q %v", resolved, params)
	}
	if _, _, err := server.resolveMediaAction("media_play_preset", map[string]any{"name": "Spotify"}); err != nil {
		t.Fatalf("presets should also resolve by name: %v", err)
	}
}

func TestResolveRDPHost(t *testing.T) {
	server := testServer(t)
	if host, err := server.resolveRDPHost(nil); err != nil || host != "" {
		t.Fatalf("no profiles should open the client: %q %v", host, err)
	}
	first, err := server.store.AddRDPProfile("Office", "office.example:3389")
	if err != nil {
		t.Fatal(err)
	}
	host, err := server.resolveRDPHost(map[string]any{"id": first.ID})
	if err != nil || host != "office.example:3389" {
		t.Fatalf("explicit profile should resolve: %q %v", host, err)
	}
	if host, err := server.resolveRDPHost(nil); err != nil || host != first.Host {
		t.Fatalf("single profile should be the default: %q %v", host, err)
	}
	if _, err := server.resolveRDPHost(map[string]any{"id": "missing"}); err == nil {
		t.Fatal("unknown RDP profile should fail")
	}
	second, err := server.store.AddRDPProfile("Home", "home.example:3389")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.resolveRDPHost(nil); err == nil {
		t.Fatal("multiple profiles need an explicit id")
	}
	host, err = server.resolveRDPHost(map[string]any{"id": second.ID})
	if err != nil || host != "home.example:3389" {
		t.Fatalf("second profile should resolve: %q %v", host, err)
	}
}

func TestStringParam(t *testing.T) {
	if _, ok := stringParam(map[string]any{"id": 5}, "id"); ok {
		t.Fatal("non-string should not parse")
	}
	if value, ok := stringParam(map[string]any{"id": "x"}, "id"); !ok || value != "x" {
		t.Fatalf("unexpected result: %q %v", value, ok)
	}
}
