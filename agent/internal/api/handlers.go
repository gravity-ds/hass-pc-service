package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/auth"
	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/launcher"
	"github.com/gravity-ds/hass-pc-service/agent/internal/pairing"
	"github.com/gravity-ds/hass-pc-service/agent/internal/platform"
	"github.com/gravity-ds/hass-pc-service/agent/internal/session"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
	"github.com/gravity-ds/hass-pc-service/agent/internal/steam"
)

const maxBodyBytes = 64 * 1024

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
		"uptime":  int64(time.Since(s.started).Seconds()),
	})
}

type pairRequest struct {
	Code       string `json:"code"`
	ClientName string `json:"client_name"`
}

type pairResponse struct {
	Token      string `json:"token"`
	DeviceID   string `json:"device_id"`
	Name       string `json:"name"`
	APIVersion int    `json:"api_version"`
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var req pairRequest
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.pairing.Validate(req.Code); err != nil {
		switch {
		case errors.Is(err, pairing.ErrInvalid):
			writeError(w, http.StatusForbidden, "invalid_code", "invalid pairing code")
		case errors.Is(err, pairing.ErrExpired), errors.Is(err, pairing.ErrDisabled):
			writeError(w, http.StatusForbidden, "pairing_disabled", "pairing is not active or has expired")
		case errors.Is(err, pairing.ErrTooMany):
			writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many pairing attempts")
		default:
			writeError(w, http.StatusInternalServerError, "internal", err.Error())
		}
		return
	}

	clientName := strings.TrimSpace(req.ClientName)
	if clientName == "" {
		clientName = "Home Assistant"
	}
	if len(clientName) > 80 {
		clientName = clientName[:80]
	}

	token, err := auth.GenerateToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "could not generate token")
		return
	}
	clientID := auth.GenerateClientID()
	if err := s.store.AddToken(clientID, clientName, auth.HashToken(token)); err != nil {
		s.logger.Error("persist paired client", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "could not persist paired client")
		return
	}
	s.events.Publish("paired", map[string]any{"client": clientName})
	s.logger.Info("paired new client", "client", clientName, "client_id", clientID)
	cfg := s.store.Snapshot()
	writeJSON(w, http.StatusOK, pairResponse{
		Token:      token,
		DeviceID:   cfg.DeviceID,
		Name:       cfg.DeviceName,
		APIVersion: APIVersion,
	})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.machineState())
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	snapshot := s.machineState()
	writeJSON(w, http.StatusOK, map[string]any{
		"active_app":               snapshot.ActiveApp,
		"active_app_id":            snapshot.ActiveAppID,
		"active_window_title":      snapshot.ActiveWindowTitle,
		"fullscreen":               snapshot.Fullscreen,
		"accessibility_granted":    snapshot.AccessibilityGranted,
		"microphone_in_use":        snapshot.MicrophoneInUse,
		"microphone_agent_capture": s.microphoneRunning(),
		"audio_output":             snapshot.AudioOutput,
		"audio_outputs":            snapshot.AudioOutputs,
		"media":                    snapshot.Media,
		"updated_at":               snapshot.UpdatedAt,
	})
}

func (s *Server) mediaPresets(w http.ResponseWriter, r *http.Request) {
	presets := s.store.MediaPresets()
	out := make([]map[string]string, 0, len(presets))
	for _, preset := range presets {
		out = append(out, map[string]string{
			"id":   preset.ID,
			"name": preset.Name,
			"app":  preset.App,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": out})
}

// mediaArtwork serves cached cover art for the hash reported in the state.
func (s *Server) mediaArtwork(w http.ResponseWriter, r *http.Request) {
	hash := strings.TrimSpace(r.URL.Query().Get("hash"))
	if hash == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "hash is required")
		return
	}
	var data []byte
	var mime string
	var ok bool
	if s.sessions != nil {
		data, mime, ok = s.sessions.Artwork(hash)
	} else {
		var err error
		data, mime, err = platform.MediaArtwork(hash)
		if err == nil && len(data) > 0 {
			ok = true
		}
	}
	if !ok || len(data) == 0 {
		writeError(w, http.StatusNotFound, "not_found", "artwork not available")
		return
	}
	mime, ok = normalizeArtworkMime(mime)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "artwork not available")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("ETag", `"`+hash+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func normalizeArtworkMime(value string) (string, bool) {
	mime := strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
	switch mime {
	case "":
		return "image/jpeg", true
	case "image/jpg":
		return "image/jpeg", true
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return mime, true
	default:
		return "", false
	}
}

// microphoneRunning reports capture from the session helper when hosted.
func (s *Server) microphoneRunning() bool {
	if s.sessions != nil {
		if snapshot, ok := s.sessions.Snapshot(); ok {
			return snapshot.MicrophoneRunning
		}
		return false
	}
	return s.collector.MicrophoneRunning()
}

type appView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
}

func (s *Server) apps(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Snapshot()
	apps := make([]appView, 0, len(cfg.Applications))
	for _, app := range cfg.Applications {
		apps = append(apps, appView{ID: app.ID, Name: app.Name, Icon: app.Icon})
	}
	profiles := make([]map[string]string, 0, len(cfg.RDPProfiles))
	for _, profile := range cfg.RDPProfiles {
		profiles = append(profiles, map[string]string{
			"id":   profile.ID,
			"name": profile.Name,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps":           apps,
		"rdp_profiles":   profiles,
		"rdp_configured": len(profiles) > 0,
	})
}

func (s *Server) steamGames(w http.ResponseWriter, r *http.Request) {
	games, err := steam.Games()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "steam_error", err.Error())
		return
	}
	if games == nil {
		games = []steam.Game{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games})
}

func (s *Server) microphone(w http.ResponseWriter, r *http.Request) {
	if s.sessions != nil {
		level := (*state.Microphone)(nil)
		if snapshot, ok := s.sessions.Snapshot(); ok {
			level = snapshot.Microphone
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"microphone": level,
			"updated_at": time.Now().UTC(),
		})
		return
	}
	level, ok := s.collector.MicrophoneLevel()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"microphone": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"microphone": level,
		"updated_at": time.Now().UTC(),
	})
}

func (s *Server) eventsHandler(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	if since < 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"events": []any{},
			"cursor": s.events.Latest(),
		})
		return
	}
	waitSeconds, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	if waitSeconds < 0 {
		waitSeconds = 0
	}
	if waitSeconds > 25 {
		waitSeconds = 25
	}
	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		found, cursor := s.events.Since(since)
		if len(found) > 0 || time.Now().After(deadline) {
			if found == nil {
				found = []events.Event{}
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"events": found,
				"cursor": cursor,
			})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

type notifyRequest struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

func (s *Server) notify(w http.ResponseWriter, r *http.Request) {
	var req notifyRequest
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "message is required")
		return
	}
	var notifyErr error
	if s.sessions != nil {
		notifyErr = s.sessions.Notify(req.Title, req.Message)
	} else {
		notifyErr = platform.Notify(req.Title, req.Message)
	}
	if notifyErr != nil {
		s.logger.Warn("notification failed", "error", notifyErr)
		writeError(w, http.StatusNotImplemented, "not_supported", notifyErr.Error())
		return
	}
	s.events.Publish("notification", map[string]any{"title": req.Title})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type actionRequest struct {
	Params map[string]any `json:"params"`
}

func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if action == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "action is required")
		return
	}
	if !s.store.ActionAllowed(action) {
		writeError(w, http.StatusForbidden, "action_disabled", fmt.Sprintf("action %q is disabled in the agent settings", action))
		return
	}
	var req actionRequest
	if r.ContentLength > 0 {
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}
	if err := s.performAction(action, req.Params); err != nil {
		s.logger.Warn("action failed", "action", action, "error", err)
		writeError(w, http.StatusInternalServerError, "action_failed", err.Error())
		return
	}
	s.events.Publish("action", map[string]any{"action": action, "client": clientIDFrom(r.Context())})
	switch action {
	case "set_volume", "set_mute", "set_audio_output":
		s.collector.RefreshSlow()
	case "lock", "monitor_off":
		s.collector.Refresh()
	case "media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_content":
		s.collector.Refresh()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "action": action})
}

// resolveMediaAction validates media actions and turns a configured preset
// into concrete media_play_content. Presets live in the agent config and are
// resolved on the host so the helper only ever receives the content string.
func (s *Server) resolveMediaAction(action string, params map[string]any) (string, map[string]any, error) {
	if action != "media_play_preset" && action != "media_play_content" {
		return action, params, nil
	}
	fromPreset := false
	if action == "media_play_preset" {
		key, _ := stringParam(params, "id")
		if strings.TrimSpace(key) == "" {
			key, _ = stringParam(params, "name")
		}
		preset, ok := s.store.MediaPreset(key)
		if !ok {
			return "", nil, fmt.Errorf("unknown media preset %q", key)
		}
		params = map[string]any{"content": preset.Content, "app": preset.App}
		action = "media_play_content"
		fromPreset = true
	}
	if params == nil {
		params = map[string]any{}
	}
	content, _ := stringParam(params, "content")
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 4096 || strings.ContainsAny(content, "\r\n\x00") {
		return "", nil, fmt.Errorf("media_play_content: invalid content")
	}
	if !fromPreset && !isHTTPURL(content) {
		return "", nil, fmt.Errorf("media_play_content: only http(s) URLs or configured presets are allowed")
	}
	params["content"] = content
	return action, params, nil
}

func (s *Server) performAction(action string, params map[string]any) error {
	resolved, resolvedParams, err := s.resolveMediaAction(action, params)
	if err != nil {
		return err
	}
	action, params = resolved, resolvedParams

	// RDP profiles are resolved on the host as well; Home Assistant only
	// sends the profile id so the connection address stays local.
	if action == "launch_rdp" {
		host, err := s.resolveRDPHost(params)
		if err != nil {
			return err
		}
		params = map[string]any{"host": host}
	}

	if s.sessions != nil && session.SessionActions()[action] {
		switch action {
		case "launch_app":
			appID, _ := stringParam(params, "app_id")
			app, ok := s.store.Application(appID)
			if !ok {
				return fmt.Errorf("unknown application %q", appID)
			}
			if err := s.sessions.Run("launch_app", map[string]any{
				"command": app.Command,
				"args":    app.Args,
			}); err != nil {
				return err
			}
			s.events.Publish("app_launched", map[string]any{
				"app_id":   app.ID,
				"app_name": app.Name,
			})
			return nil
		case "launch_steam_game":
			appID, ok := intParam(params, "app_id")
			if !ok {
				return fmt.Errorf("invalid Steam app id")
			}
			games, err := steam.Games()
			if err != nil {
				return err
			}
			for _, game := range games {
				if game.AppID == appID {
					if err := s.sessions.Run("launch_steam_game", map[string]any{"app_id": appID}); err != nil {
						return err
					}
					s.events.Publish("steam_game_launched", map[string]any{
						"app_id":   game.AppID,
						"app_name": game.Name,
					})
					return nil
				}
			}
			return fmt.Errorf("Steam game %d is not installed", appID)
		case "launch_rdp":
			host, _ := stringParam(params, "host")
			if err := s.sessions.Run("launch_rdp", map[string]any{"host": host}); err != nil {
				return err
			}
			s.events.Publish("rdp_launched", nil)
			return nil
		default:
			return s.sessions.Run(action, params)
		}
	}

	switch action {
	case "launch_app":
		appID, _ := stringParam(params, "app_id")
		app, ok := s.store.Application(appID)
		if !ok {
			return fmt.Errorf("unknown application %q", appID)
		}
		if err := launcher.Run(app.Command, app.Args); err != nil {
			return err
		}
		s.events.Publish("app_launched", map[string]any{
			"app_id":   app.ID,
			"app_name": app.Name,
		})
		return nil
	case "launch_steam_game":
		appID, ok := intParam(params, "app_id")
		if !ok {
			return fmt.Errorf("invalid Steam app id")
		}
		games, err := steam.Games()
		if err != nil {
			return err
		}
		for _, game := range games {
			if game.AppID == appID {
				if err := launcher.LaunchSteam(appID); err != nil {
					return err
				}
				s.events.Publish("steam_game_launched", map[string]any{
					"app_id":   game.AppID,
					"app_name": game.Name,
				})
				return nil
			}
		}
		return fmt.Errorf("Steam game %d is not installed", appID)
	case "launch_rdp":
		host, _ := stringParam(params, "host")
		if err := launcher.LaunchRDP(host); err != nil {
			return err
		}
		s.events.Publish("rdp_launched", nil)
		return nil
	default:
		return platform.Perform(action, params)
	}
}

func (s *Server) resolveRDPHost(params map[string]any) (string, error) {
	key, _ := stringParam(params, "id")
	key = strings.TrimSpace(key)
	if key != "" {
		profile, ok := s.store.RDPProfile(key)
		if !ok {
			return "", fmt.Errorf("unknown RDP profile %q", key)
		}
		return profile.Host, nil
	}
	profiles := s.store.RDPProfiles()
	switch len(profiles) {
	case 0:
		// Compatibility with the old single-host configuration: no target
		// just opens the RDP client.
		return "", nil
	case 1:
		return profiles[0].Host, nil
	default:
		return "", errors.New("RDP profile id is required when multiple profiles are configured")
	}
}

func isHTTPURL(value string) bool {
	lower := strings.ToLower(value)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func stringParam(params map[string]any, key string) (string, bool) {
	value, ok := params[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func intParam(params map[string]any, key string) (int, bool) {
	value, ok := params[key]
	if !ok {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		return int(typed), true
	case int:
		return typed, true
	case string:
		number, err := strconv.Atoi(typed)
		return number, err == nil
	default:
		return 0, false
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(value); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("empty request body")
		}
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func clientIDFrom(ctx context.Context) string {
	if id, ok := ctx.Value(clientContextKey{}).(string); ok {
		return id
	}
	return ""
}
