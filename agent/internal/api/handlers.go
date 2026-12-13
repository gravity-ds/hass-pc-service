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
	})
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
	writeJSON(w, http.StatusOK, map[string]any{
		"apps":           apps,
		"rdp_configured": strings.TrimSpace(cfg.RDPHost) != "",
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
	case "set_volume", "set_mute":
		s.collector.RefreshSlow()
	case "lock", "monitor_off":
		s.collector.Refresh()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "action": action})
}

func (s *Server) performAction(action string, params map[string]any) error {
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
			host := s.store.Snapshot().RDPHost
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
		host := s.store.Snapshot().RDPHost
		if err := launcher.LaunchRDP(host); err != nil {
			return err
		}
		s.events.Publish("rdp_launched", nil)
		return nil
	default:
		return platform.Perform(action, params)
	}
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
