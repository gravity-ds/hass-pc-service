// Package session connects the always-on host (a Windows service) with one
// lightweight helper process inside each interactive user session.
//
// The host owns the API, the pairing state and global metrics. The helper owns
// everything that only exists inside a desktop session: the foreground window,
// Core Audio endpoints, session lock and display state, microphone capture,
// notifications and desktop-bound actions.
package session

import (
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// Wire message kinds.
const (
	kindHello    = "hello"
	kindState    = "state"
	kindEvent    = "event"
	kindAction   = "action"
	kindResult   = "result"
	kindSettings = "settings"
	kindShutdown = "shutdown"
	kindArtwork  = "artwork"
)

// Settings are the privacy switches the host pushes to a helper.
type Settings struct {
	WindowApp   bool `json:"window_app"`
	WindowTitle bool `json:"window_title"`
	Microphone  bool `json:"microphone"`
}

// Supports reports which session capabilities a helper can provide.
type Supports struct {
	Presence        bool `json:"presence"`
	Volume          bool `json:"volume"`
	Locked          bool `json:"locked"`
	Display         bool `json:"display"`
	ActiveWindow    bool `json:"active_window"`
	MicrophoneInUse bool `json:"microphone_in_use"`
	AudioOutput     bool `json:"audio_output"`
	AudioOutputs    bool `json:"audio_outputs"`
	Microphone      bool `json:"microphone"`
	Media           bool `json:"media"`
}

// Snapshot is the session-bound part of the agent state.
type Snapshot struct {
	UpdatedAt time.Time `json:"updated_at"`
	Session   int       `json:"session"`
	Supports  Supports  `json:"supports"`

	Presence             *state.Presence     `json:"presence,omitempty"`
	Volume               *state.Volume       `json:"volume,omitempty"`
	Locked               *bool               `json:"locked,omitempty"`
	DisplayOn            *bool               `json:"display_on,omitempty"`
	ActiveApp            string              `json:"active_app,omitempty"`
	ActiveAppID          string              `json:"active_app_id,omitempty"`
	ActiveWindowTitle    string              `json:"active_window_title,omitempty"`
	Fullscreen           *bool               `json:"fullscreen,omitempty"`
	AccessibilityGranted *bool               `json:"accessibility_granted,omitempty"`
	MicrophoneInUse      *bool               `json:"microphone_in_use,omitempty"`
	AudioOutput          *state.AudioOutput  `json:"audio_output,omitempty"`
	AudioOutputs         []state.AudioOutput `json:"audio_outputs,omitempty"`
	Media                *state.Media        `json:"media,omitempty"`
	Microphone           *state.Microphone   `json:"microphone,omitempty"`
	MicrophoneRunning    bool                `json:"microphone_running"`
	MicrophoneError      string              `json:"microphone_error,omitempty"`
}

// Apply overlays the session fields onto a full machine snapshot.
func (s *Snapshot) Apply(target *state.State) {
	if s == nil {
		return
	}
	if s.Presence != nil {
		target.Presence = s.Presence
	}
	if s.Volume != nil {
		target.Volume = s.Volume
	}
	if s.Locked != nil {
		target.Locked = s.Locked
	}
	if s.DisplayOn != nil {
		target.DisplayOn = s.DisplayOn
	}
	target.ActiveApp = s.ActiveApp
	target.ActiveAppID = s.ActiveAppID
	target.ActiveWindowTitle = s.ActiveWindowTitle
	if s.Fullscreen != nil {
		target.Fullscreen = s.Fullscreen
	}
	if s.AccessibilityGranted != nil {
		target.AccessibilityGranted = s.AccessibilityGranted
	}
	if s.MicrophoneInUse != nil {
		target.MicrophoneInUse = s.MicrophoneInUse
	}
	if s.AudioOutput != nil {
		target.AudioOutput = s.AudioOutput
	}
	if len(s.AudioOutputs) > 0 {
		target.AudioOutputs = s.AudioOutputs
	}
	if s.Media != nil {
		target.Media = s.Media
	}
	target.Microphone = s.Microphone
}

// Event is a machine event forwarded by a helper.
type Event struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data,omitempty"`
}

// Source is what the API and UI use to reach the interactive session.
type Source interface {
	Snapshot() (*Snapshot, bool)
	Run(action string, params map[string]any) error
	Notify(title, message string) error
	UpdateSettings(settings Settings)
	Artwork(hash string) ([]byte, string, bool)
}

type message struct {
	Kind     string         `json:"kind"`
	Secret   string         `json:"secret,omitempty"`
	Session  int            `json:"session,omitempty"`
	User     string         `json:"user,omitempty"`
	Version  string         `json:"version,omitempty"`
	State    *Snapshot      `json:"state,omitempty"`
	Event    *Event         `json:"event,omitempty"`
	Settings *Settings      `json:"settings,omitempty"`
	Action   string         `json:"action,omitempty"`
	Params   map[string]any `json:"params,omitempty"`
	ID       int64          `json:"id,omitempty"`
	Error    string         `json:"error,omitempty"`
	Hash     string         `json:"hash,omitempty"`
	Mime     string         `json:"mime,omitempty"`
	Data     string         `json:"data,omitempty"`
}

// SessionActions lists the actions that must run inside the user session.
func SessionActions() map[string]bool {
	return map[string]bool{
		"lock":               true,
		"monitor_off":        true,
		"logout":             true,
		"set_volume":         true,
		"set_mute":           true,
		"set_audio_output":   true,
		"launch_app":         true,
		"launch_steam_game":  true,
		"launch_rdp":         true,
		"media_play":         true,
		"media_pause":        true,
		"media_stop":         true,
		"media_next":         true,
		"media_previous":     true,
		"media_seek":         true,
		"media_play_preset":  true,
		"media_play_content": true,
	}
}

// CurrentSessionID reports the interactive session this process runs in.
func CurrentSessionID() int { return currentSessionID() }
