package session

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/collect"
	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/launcher"
	"github.com/gravity-ds/hass-pc-service/agent/internal/platform"
)

const (
	stateInterval = time.Second
	dialTimeout   = 3 * time.Second
	retryDelay    = 3 * time.Second
	maxLineBytes  = 1 << 20
)

// errShutdown tells Run to stop instead of reconnecting.
var errShutdown = errors.New("host requested shutdown")

// Helper runs inside one interactive user session and reports session state to
// the host service.
type Helper struct {
	logger    *slog.Logger
	address   string
	token     string
	version   string
	sessionID int
	user      string
	collector *collect.Collector
	bus       *events.Bus

	mu     sync.Mutex
	stream *stream

	lastArtwork string
}

type stream struct {
	mu   sync.Mutex
	enc  *json.Encoder
	conn net.Conn
}

func (s *stream) send(msg message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return s.enc.Encode(msg)
}

// NewHelper wires the helper to the local collector.
func NewHelper(logger *slog.Logger, address, token, version string, collector *collect.Collector, bus *events.Bus) *Helper {
	return &Helper{
		logger:    logger,
		address:   address,
		token:     token,
		version:   version,
		sessionID: currentSessionID(),
		user:      currentUserName(),
		collector: collector,
		bus:       bus,
	}
}

func currentUserName() string {
	if user := os.Getenv("USER"); user != "" {
		return user
	}
	return os.Getenv("USERNAME")
}

// Run connects to the host and reconnects until ctx is cancelled.
func (h *Helper) Run(ctx context.Context) {
	release, ok := acquireInstanceMutex(10 * time.Second)
	if !ok {
		h.logger.Info("another session helper is already running")
		return
	}
	defer release()

	h.bus.Subscribe(func(event events.Event) {
		h.forward(events.Event{Type: event.Type, Data: event.Data})
	})
	failures := 0
	for {
		connected, err := h.session(ctx)
		if errors.Is(err, errShutdown) {
			h.logger.Info("host stopped the session helper")
			return
		}
		if connected {
			failures = 0
		}
		if err != nil {
			h.logger.Warn("session helper disconnected", "error", err)
		}
		failures++
		if failures > 60 {
			h.logger.Warn("giving up on the host; start the helper again after the service is up")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryDelay):
		}
	}
}

func (h *Helper) session(ctx context.Context) (bool, error) {
	conn, err := net.DialTimeout("tcp4", h.address, dialTimeout)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	active := &stream{enc: json.NewEncoder(conn), conn: conn}
	if err := active.send(message{
		Kind:    kindHello,
		Secret:  h.token,
		Session: h.sessionID,
		User:    h.user,
		Version: h.version,
	}); err != nil {
		return false, err
	}

	h.mu.Lock()
	h.stream = active
	h.lastArtwork = ""
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.stream == active {
			h.stream = nil
		}
		h.mu.Unlock()
	}()

	done := make(chan struct{})
	defer close(done)
	go h.sendStates(active, done)

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	for {
		// The host may stay silent for minutes; writes carry the liveness and
		// the host closes the socket when this helper disappears.
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return true, err
			}
			return true, context.Canceled
		}
		var msg message
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			continue
		}
		switch msg.Kind {
		case kindShutdown:
			return true, errShutdown
		case kindSettings:
			if msg.Settings != nil {
				h.applySettings(*msg.Settings)
			}
		case kindAction:
			action := msg.Action
			params := msg.Params
			id := msg.ID
			go func() {
				err := h.perform(action, params)
				result := message{Kind: kindResult, ID: id}
				if err != nil {
					result.Error = err.Error()
					h.logger.Warn("session action failed", "action", action, "error", err)
				}
				if sendErr := active.send(result); sendErr != nil {
					h.logger.Warn("could not send action result", "error", sendErr)
				}
			}()
		}
	}
}

func (h *Helper) sendStates(active *stream, done <-chan struct{}) {
	ticker := time.NewTicker(stateInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			snapshot := h.snapshot()
			if err := active.send(message{Kind: kindState, State: snapshot}); err != nil {
				return
			}
			h.forwardArtwork(active, snapshot)
		}
	}
}

func (h *Helper) forwardArtwork(active *stream, snapshot *Snapshot) {
	hash := ""
	if snapshot.Media != nil {
		hash = snapshot.Media.ArtworkHash
	}
	if hash == h.lastArtwork {
		return
	}
	if hash == "" {
		h.lastArtwork = ""
		return
	}
	data, mime, err := platform.MediaArtwork(hash)
	if err != nil || len(data) == 0 || len(data) > 512*1024 {
		return
	}
	message := message{
		Kind: kindArtwork,
		Hash: hash,
		Mime: mime,
		Data: base64.StdEncoding.EncodeToString(data),
	}
	if err := active.send(message); err != nil {
		return
	}
	h.lastArtwork = hash
}

func (h *Helper) snapshot() *Snapshot {
	base := h.collector.Snapshot()
	out := &Snapshot{
		UpdatedAt:            time.Now().UTC(),
		Session:              h.sessionID,
		Presence:             base.Presence,
		Volume:               base.Volume,
		Locked:               base.Locked,
		DisplayOn:            base.DisplayOn,
		ActiveApp:            base.ActiveApp,
		ActiveAppID:          base.ActiveAppID,
		ActiveWindowTitle:    base.ActiveWindowTitle,
		Fullscreen:           base.Fullscreen,
		AccessibilityGranted: base.AccessibilityGranted,
		MicrophoneInUse:      base.MicrophoneInUse,
		AudioOutput:          base.AudioOutput,
		AudioOutputs:         base.AudioOutputs,
		Media:                base.Media,
		Microphone:           base.Microphone,
		Supports: Supports{
			Presence:        base.Presence != nil,
			Volume:          base.Volume != nil,
			Locked:          base.Locked != nil,
			Display:         base.DisplayOn != nil,
			ActiveWindow:    platform.ActiveWindowSupported(),
			MicrophoneInUse: platform.MicrophoneInUseSupported(),
			AudioOutput:     platform.AudioOutputSupported(),
			AudioOutputs:    platform.AudioOutputsSupported(),
			Microphone:      h.collector.MicrophoneSupported(),
			Media:           platform.MediaSupported(),
		},
	}
	out.MicrophoneRunning, out.MicrophoneError = h.collector.MicrophoneStatus()
	return out
}

func (h *Helper) applySettings(settings Settings) {
	h.collector.SetWindowTracking(settings.WindowApp, settings.WindowTitle)
	if err := h.collector.SetMicrophoneEnabled(settings.Microphone); err != nil {
		h.logger.Warn("could not apply microphone setting", "error", err)
	}
}

func (h *Helper) forward(incoming events.Event) {
	h.mu.Lock()
	active := h.stream
	h.mu.Unlock()
	if active == nil {
		return
	}
	event := Event{Type: incoming.Type, Data: incoming.Data}
	if err := active.send(message{Kind: kindEvent, Event: &event}); err != nil {
		h.logger.Warn("could not forward event", "type", event.Type, "error", err)
	}
}

func (h *Helper) perform(action string, params map[string]any) error {
	switch action {
	case "notify":
		title, _ := params["title"].(string)
		message, _ := params["message"].(string)
		return platform.Notify(title, message)
	case "launch_app":
		command, _ := params["command"].(string)
		return launcher.Run(command, stringArgs(params["args"]))
	case "launch_steam_game":
		appID, ok := intParam(params, "app_id")
		if !ok {
			return fmt.Errorf("launch_steam_game: missing or invalid app_id")
		}
		return launcher.LaunchSteam(appID)
	case "launch_rdp":
		host, _ := params["host"].(string)
		return launcher.LaunchRDP(host)
	default:
		if err := platform.Perform(action, params); err != nil {
			return err
		}
		switch action {
		case "set_volume", "set_mute", "set_audio_output":
			h.collector.RefreshSlow()
		case "lock", "monitor_off":
			h.collector.Refresh()
		case "media_play", "media_pause", "media_stop", "media_next", "media_previous", "media_seek", "media_play_content":
			h.collector.Refresh()
		}
		return nil
	}
}

func stringArgs(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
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
