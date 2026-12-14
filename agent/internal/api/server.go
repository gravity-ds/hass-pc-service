// Package api implements the local HTTP API consumed by the Home Assistant
// integration.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/collect"
	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/pairing"
	"github.com/gravity-ds/hass-pc-service/agent/internal/platform"
	"github.com/gravity-ds/hass-pc-service/agent/internal/session"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

const APIVersion = 1

type Server struct {
	store     *config.Store
	collector *collect.Collector
	pairing   *pairing.Manager
	events    *events.Bus
	sessions  session.Source
	version   string
	logger    *slog.Logger
	started   time.Time
}

func New(store *config.Store, collector *collect.Collector, pairingManager *pairing.Manager, bus *events.Bus, version string, logger *slog.Logger, sessions session.Source) *Server {
	server := &Server{
		store:     store,
		collector: collector,
		pairing:   pairingManager,
		events:    bus,
		sessions:  sessions,
		version:   version,
		logger:    logger,
		started:   time.Now().UTC(),
	}
	server.events.Publish("agent_started", map[string]any{"version": version})
	return server
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/info", s.info)
	mux.HandleFunc("POST /api/v1/pair", s.pair)
	mux.HandleFunc("GET /api/v1/state", s.auth(s.state))
	mux.HandleFunc("GET /api/v1/activity", s.auth(s.activity))
	mux.HandleFunc("GET /api/v1/media/artwork", s.auth(s.mediaArtwork))
	mux.HandleFunc("GET /api/v1/media/presets", s.auth(s.mediaPresets))
	mux.HandleFunc("GET /api/v1/microphone", s.auth(s.microphone))
	mux.HandleFunc("GET /api/v1/apps", s.auth(s.apps))
	mux.HandleFunc("GET /api/v1/steam/games", s.auth(s.steamGames))
	mux.HandleFunc("GET /api/v1/events", s.auth(s.eventsHandler))
	mux.HandleFunc("POST /api/v1/notify", s.auth(s.notify))
	mux.HandleFunc("POST /api/v1/actions/{action}", s.auth(s.action))
	return s.withCommon(mux)
}

type Capabilities struct {
	Sensors  []string `json:"sensors"`
	Actions  []string `json:"actions"`
	Features []string `json:"features"`
}

type Info struct {
	APIVersion     int          `json:"api_version"`
	AgentVersion   string       `json:"agent_version"`
	DeviceID       string       `json:"device_id"`
	Name           string       `json:"name"`
	OS             string       `json:"os"`
	Arch           string       `json:"arch"`
	Hostname       string       `json:"hostname"`
	APIPort        int          `json:"api_port"`
	UIPort         int          `json:"ui_port"`
	Pairing        bool         `json:"pairing"`
	PairingExpires *time.Time   `json:"pairing_expires,omitempty"`
	Capabilities   Capabilities `json:"capabilities"`
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Snapshot()
	active, expires := s.pairing.Status()
	info := Info{
		APIVersion:   APIVersion,
		AgentVersion: s.version,
		DeviceID:     cfg.DeviceID,
		Name:         cfg.DeviceName,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Hostname:     cfg.DeviceName,
		APIPort:      cfg.APIPort,
		UIPort:       cfg.UIPort,
		Pairing:      active,
		Capabilities: s.capabilities(),
	}
	if active {
		info.PairingExpires = &expires
	}
	writeJSON(w, http.StatusOK, info)
}

// machineState merges machine-wide metrics with the interactive session.
func (s *Server) machineState() state.State {
	snapshot := s.collector.Snapshot()
	if s.sessions != nil {
		if sess, ok := s.sessions.Snapshot(); ok {
			sess.Apply(&snapshot)
		}
	}
	return snapshot
}

func (s *Server) capabilities() Capabilities {
	snapshot := s.machineState()
	hosted := s.sessions != nil
	sensors := []string{"cpu", "memory", "uptime", "disk", "network"}
	if snapshot.Battery != nil {
		sensors = append(sensors, "battery")
	}
	if hosted || snapshot.Presence != nil {
		sensors = append(sensors, "presence")
	}
	if hosted || snapshot.Volume != nil {
		sensors = append(sensors, "volume")
	}
	if hosted || snapshot.Locked != nil {
		sensors = append(sensors, "locked")
	}
	if hosted || snapshot.DisplayOn != nil {
		sensors = append(sensors, "display")
	}
	if s.collector.MicrophoneSupported() {
		sensors = append(sensors, "microphone")
	}
	if platform.ActiveWindowSupported() {
		sensors = append(sensors, "active_app", "active_window_title", "fullscreen")
	}
	if platform.MicrophoneInUseSupported() {
		sensors = append(sensors, "microphone_in_use")
	}
	if platform.AudioOutputSupported() {
		sensors = append(sensors, "audio_output", "headphones")
	}
	if platform.NetworkInfoSupported() {
		sensors = append(sensors, "network_type", "wifi_ssid")
	}
	if platform.MediaSupported() {
		sensors = append(sensors, "media")
	}
	if platform.WakeOnLANSupported() {
		sensors = append(sensors, "wake_on_lan")
	}

	actions := make([]string, 0, len(platform.Actions()))
	for _, action := range platform.Actions() {
		if s.store.ActionAllowed(action) {
			actions = append(actions, action)
		}
	}

	features := []string{"notify"}
	if hosted || snapshot.Volume != nil {
		features = append(features, "volume")
	}
	if hosted || snapshot.Presence != nil {
		features = append(features, "presence")
	}
	if platform.MediaSupported() || snapshot.Media != nil {
		features = append(features, "media")
	}
	if s.collector.MicrophoneSupported() {
		features = append(features, "microphone")
	}
	features = append(features, "events", "apps", "steam", "rdp")

	return Capabilities{Sensors: sensors, Actions: actions, Features: features}
}

type clientContextKey struct{}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		clientID, ok := s.store.Authenticate(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
			return
		}
		ctx := context.WithValue(r.Context(), clientContextKey{}, clientID)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic in API handler", "path", r.URL.Path, "panic", recovered)
				writeError(w, http.StatusInternalServerError, "internal", "internal server error")
			}
		}()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}
