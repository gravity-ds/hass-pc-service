// Package config loads and persists the agent's local configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/auth"
)

const (
	DefaultAPIPort = 8765
	DefaultUIPort  = 8766
)

// Application is one allowlisted local program.
type Application struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Icon    string   `json:"icon,omitempty"`
}

// TokenRecord describes one paired Home Assistant instance. Only a hash of the
// bearer token is stored.
type TokenRecord struct {
	Name      string    `json:"name"`
	Hash      string    `json:"hash"`
	CreatedAt time.Time `json:"created_at"`
}

// MediaPreset is a named media target (track, playlist, URL or local file)
// that Home Assistant may start. Content is only executed locally.
type MediaPreset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	App     string `json:"app,omitempty"`
	Content string `json:"content"`
}

// RDPProfile is a named Remote Desktop target. The host is resolved by the
// agent; Home Assistant only sends the profile ID.
type RDPProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
}

// Config is the on-disk configuration.
type Config struct {
	DeviceID    string                 `json:"device_id"`
	DeviceName  string                 `json:"device_name"`
	APIPort     int                    `json:"api_port"`
	UIPort      int                    `json:"ui_port"`
	BindAddress string                 `json:"bind_address"`
	Tokens      map[string]TokenRecord `json:"tokens"`
	// DangerousActions gates actions that can disrupt the session. Volume and
	// mute are always allowed when the platform supports them.
	DangerousActions map[string]bool `json:"dangerous_actions"`

	// MicrophoneEnabled keeps the microphone open to report an input level.
	// Off by default because it is privacy-sensitive.
	MicrophoneEnabled bool `json:"microphone_enabled"`

	// WindowAppEnabled exposes the foreground application, and
	// WindowTitleEnabled also reads its window title. Both are off by default.
	WindowAppEnabled   bool `json:"window_app_enabled"`
	WindowTitleEnabled bool `json:"window_title_enabled"`

	// Applications are the only programs HA may launch by id.
	Applications []Application `json:"applications,omitempty"`
	// MediaPresets are the only non-URL media targets HA may start.
	MediaPresets []MediaPreset `json:"media_presets,omitempty"`
	// RDPProfiles are named Remote Desktop targets. RDPHost is kept only for
	// migration from configs written by earlier releases.
	RDPProfiles []RDPProfile `json:"rdp_profiles,omitempty"`
	RDPHost     string       `json:"rdp_host,omitempty"`

	// Language is the local UI language: "en" or "ru".
	Language string `json:"language,omitempty"`

	// SessionToken authenticates helpers that run inside a user session when
	// the agent runs as a service. It is written to session.token next to the
	// config and never leaves the machine.
	SessionToken string `json:"session_token,omitempty"`
}

// Store provides concurrency-safe access to Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultPath returns the per-user config path.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "pc-agent", "config.json"), nil
}

// DefaultServicePath returns the machine-wide config path used by the service.
// On Windows it lives under ProgramData so every user session shares one
// pairing and one device identity.
func DefaultServicePath() (string, error) {
	if shared := os.Getenv("ProgramData"); shared != "" {
		return filepath.Join(shared, "pc-agent", "config.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve shared config dir: %w", err)
	}
	return filepath.Join(dir, "pc-agent", "config.json"), nil
}

// TokenPath returns the helper token file next to a config file.
func TokenPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "session.token")
}

// DefaultTokenPath returns the helper token next to the machine-wide config.
func DefaultTokenPath() (string, error) {
	path, err := DefaultServicePath()
	if err != nil {
		return "", err
	}
	return TokenPath(path), nil
}

// LoadOrCreate reads the config at path, creating defaults when needed.
func LoadOrCreate(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create config directory: %w", err)
	}

	cfg := Config{}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		// defaults below
	default:
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	changed := ensureDefaults(&cfg)
	store := &Store{path: path, cfg: cfg}
	// Tighten an existing service config on upgrade as well.
	protectConfigFile(path)
	if changed {
		if err := store.saveLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func ensureDefaults(cfg *Config) bool {
	changed := false
	if cfg.DeviceID == "" {
		cfg.DeviceID = auth.GenerateDeviceID()
		changed = true
	}
	if cfg.DeviceName == "" {
		name, err := os.Hostname()
		if err != nil || strings.TrimSpace(name) == "" {
			name = "PC"
		}
		name = strings.TrimSuffix(name, ".local")
		cfg.DeviceName = name
		changed = true
	}
	if cfg.APIPort == 0 {
		cfg.APIPort = DefaultAPIPort
		changed = true
	}
	if cfg.UIPort == 0 {
		cfg.UIPort = DefaultUIPort
		changed = true
	}
	if cfg.BindAddress == "" {
		cfg.BindAddress = "0.0.0.0"
		changed = true
	}
	if cfg.Tokens == nil {
		cfg.Tokens = map[string]TokenRecord{}
		changed = true
	}
	if cfg.Language == "" {
		cfg.Language = "en"
		changed = true
	} else if cfg.Language != "en" && cfg.Language != "ru" {
		cfg.Language = "en"
		changed = true
	}
	if cfg.DangerousActions == nil {
		cfg.DangerousActions = map[string]bool{}
		changed = true
	}
	if cfg.SessionToken == "" {
		token, err := auth.GenerateToken()
		if err == nil {
			cfg.SessionToken = token
			changed = true
		}
	}
	for _, action := range []string{"lock", "sleep", "monitor_off"} {
		if _, ok := cfg.DangerousActions[action]; !ok {
			cfg.DangerousActions[action] = true
			changed = true
		}
	}
	for _, action := range []string{"logout", "shutdown", "restart"} {
		if _, ok := cfg.DangerousActions[action]; !ok {
			cfg.DangerousActions[action] = false
			changed = true
		}
	}
	// Earlier releases stored one RDP host. Turn it into the first named
	// profile so existing installations keep a working button.
	if strings.TrimSpace(cfg.RDPHost) != "" && len(cfg.RDPProfiles) == 0 {
		host := strings.TrimSpace(cfg.RDPHost)
		cfg.RDPProfiles = []RDPProfile{{ID: "rdp", Name: "RDP", Host: host}}
		cfg.RDPHost = ""
		changed = true
	}
	return changed
}

// Path returns the config file path.
func (s *Store) Path() string { return s.path }

// Snapshot returns a deep copy safe to use after the lock is released.
func (s *Store) Snapshot() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.cfg)
}

func clone(cfg Config) Config {
	out := cfg
	out.Tokens = make(map[string]TokenRecord, len(cfg.Tokens))
	for k, v := range cfg.Tokens {
		out.Tokens[k] = v
	}
	out.DangerousActions = make(map[string]bool, len(cfg.DangerousActions))
	for k, v := range cfg.DangerousActions {
		out.DangerousActions[k] = v
	}
	out.Applications = append([]Application(nil), cfg.Applications...)
	for index := range out.Applications {
		out.Applications[index].Args = append([]string(nil), cfg.Applications[index].Args...)
	}
	out.MediaPresets = append([]MediaPreset(nil), cfg.MediaPresets...)
	out.RDPProfiles = append([]RDPProfile(nil), cfg.RDPProfiles...)
	return out
}

// Tokens returns a copy of the paired clients.
func (s *Store) Tokens() map[string]TokenRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]TokenRecord, len(s.cfg.Tokens))
	for k, v := range s.cfg.Tokens {
		out[k] = v
	}
	return out
}

// AddToken stores a new paired client and persists the config.
func (s *Store) AddToken(clientID, name, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Tokens[clientID] = TokenRecord{Name: name, Hash: hash, CreatedAt: time.Now().UTC()}
	return s.saveLocked()
}

// RemoveToken revokes a paired client.
func (s *Store) RemoveToken(clientID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cfg.Tokens, clientID)
	return s.saveLocked()
}

// Authenticate returns the client ID for a valid bearer token.
func (s *Store) Authenticate(token string) (string, bool) {
	hash := auth.HashToken(token)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, rec := range s.cfg.Tokens {
		if auth.EqualHash(rec.Hash, hash) {
			return id, true
		}
	}
	return "", false
}

// ActionAllowed reports whether an action may be executed.
func (s *Store) ActionAllowed(action string) bool {
	switch action {
	case "set_volume", "set_mute", "set_audio_output",
		"media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_preset", "media_play_content",
		"launch_app", "launch_steam_game", "launch_rdp":
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.DangerousActions[action]
}

// SetActionAllowed updates the danger gate for an action.
func (s *Store) SetActionAllowed(action string, allowed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.DangerousActions[action] = allowed
	return s.saveLocked()
}

// SetMicrophoneEnabled persists the microphone privacy setting.
func (s *Store) SetMicrophoneEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.MicrophoneEnabled = enabled
	return s.saveLocked()
}

// Applications returns a copy of the allowlisted applications.
func (s *Store) Applications() []Application {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Application(nil), s.cfg.Applications...)
}

// AddApplication appends an allowlisted program.
func (s *Store) AddApplication(name, command string, args []string, icon string) (Application, error) {
	name = strings.TrimSpace(name)
	command = strings.TrimSpace(command)
	if name == "" {
		return Application{}, errors.New("application name is required")
	}
	if command == "" {
		return Application{}, errors.New("application command is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	app := Application{
		ID:      uniqueAppID(s.cfg.Applications, name),
		Name:    name,
		Command: command,
		Args:    append([]string(nil), args...),
		Icon:    strings.TrimSpace(icon),
	}
	s.cfg.Applications = append(s.cfg.Applications, app)
	return app, s.saveLocked()
}

// UpdateApplication edits an allowlisted program while keeping its ID, so
// Home Assistant entity IDs stay stable across edits.
func (s *Store) UpdateApplication(id, name, command string, args []string, icon string) error {
	name = strings.TrimSpace(name)
	command = strings.TrimSpace(command)
	if name == "" {
		return errors.New("application name is required")
	}
	if command == "" {
		return errors.New("application command is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.cfg.Applications {
		if s.cfg.Applications[index].ID != id {
			continue
		}
		s.cfg.Applications[index].Name = name
		s.cfg.Applications[index].Command = command
		s.cfg.Applications[index].Args = append([]string(nil), args...)
		s.cfg.Applications[index].Icon = strings.TrimSpace(icon)
		return s.saveLocked()
	}
	return fmt.Errorf("unknown application %q", id)
}

// RemoveApplication removes an allowlisted program.
func (s *Store) RemoveApplication(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.cfg.Applications[:0]
	for _, app := range s.cfg.Applications {
		if app.ID != id {
			filtered = append(filtered, app)
		}
	}
	s.cfg.Applications = filtered
	return s.saveLocked()
}

// Application returns one allowlisted program by id.
func (s *Store) Application(id string) (Application, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, app := range s.cfg.Applications {
		if app.ID == id {
			return app, true
		}
	}
	return Application{}, false
}

// MediaPresets returns a copy of the configured media presets.
func (s *Store) MediaPresets() []MediaPreset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]MediaPreset(nil), s.cfg.MediaPresets...)
}

// AddMediaPreset appends a named media target.
func (s *Store) AddMediaPreset(name, app, content string) (MediaPreset, error) {
	name = strings.TrimSpace(name)
	content = strings.TrimSpace(content)
	if name == "" {
		return MediaPreset{}, errors.New("media preset name is required")
	}
	if content == "" {
		return MediaPreset{}, errors.New("media preset content is required")
	}
	app = strings.ToLower(strings.TrimSpace(app))
	switch app {
	case "", "auto", "url", "spotify", "music", "yandex":
	default:
		return MediaPreset{}, fmt.Errorf("unsupported media preset app %q", app)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base := slug(name)
	if base == "" {
		base = "preset"
	}
	ids := map[string]bool{}
	for _, preset := range s.cfg.MediaPresets {
		ids[preset.ID] = true
	}
	id := base
	for index := 2; ids[id]; index++ {
		id = fmt.Sprintf("%s_%d", base, index)
	}
	preset := MediaPreset{ID: id, Name: name, App: app, Content: content}
	s.cfg.MediaPresets = append(s.cfg.MediaPresets, preset)
	return preset, s.saveLocked()
}

// RemoveMediaPreset removes a media preset by id.
func (s *Store) RemoveMediaPreset(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.cfg.MediaPresets[:0]
	for _, preset := range s.cfg.MediaPresets {
		if preset.ID != id {
			filtered = append(filtered, preset)
		}
	}
	s.cfg.MediaPresets = filtered
	return s.saveLocked()
}

// MediaPreset finds a preset by id or by display name.
func (s *Store) MediaPreset(key string) (MediaPreset, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return MediaPreset{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, preset := range s.cfg.MediaPresets {
		if strings.EqualFold(preset.ID, key) || strings.EqualFold(preset.Name, key) {
			return preset, true
		}
	}
	return MediaPreset{}, false
}

// RDPProfiles returns a copy of the configured Remote Desktop profiles.
func (s *Store) RDPProfiles() []RDPProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]RDPProfile(nil), s.cfg.RDPProfiles...)
}

// AddRDPProfile appends a named Remote Desktop target.
func (s *Store) AddRDPProfile(name, host string) (RDPProfile, error) {
	name = strings.TrimSpace(name)
	host = strings.TrimSpace(host)
	if name == "" {
		return RDPProfile{}, errors.New("RDP profile name is required")
	}
	if host == "" {
		return RDPProfile{}, errors.New("RDP host is required")
	}
	if len(name) > 120 || len(host) > 255 || strings.ContainsAny(host, "\r\n") {
		return RDPProfile{}, errors.New("invalid RDP profile")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	profile := RDPProfile{
		ID:   uniqueRDPID(s.cfg.RDPProfiles, name),
		Name: name,
		Host: host,
	}
	s.cfg.RDPProfiles = append(s.cfg.RDPProfiles, profile)
	return profile, s.saveLocked()
}

// UpdateRDPProfile edits a named Remote Desktop target.
func (s *Store) UpdateRDPProfile(id, name, host string) error {
	name = strings.TrimSpace(name)
	host = strings.TrimSpace(host)
	if name == "" {
		return errors.New("RDP profile name is required")
	}
	if host == "" {
		return errors.New("RDP host is required")
	}
	if len(name) > 120 || len(host) > 255 || strings.ContainsAny(host, "\r\n") {
		return errors.New("invalid RDP profile")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.cfg.RDPProfiles {
		if s.cfg.RDPProfiles[index].ID != id {
			continue
		}
		s.cfg.RDPProfiles[index].Name = name
		s.cfg.RDPProfiles[index].Host = host
		return s.saveLocked()
	}
	return fmt.Errorf("unknown RDP profile %q", id)
}

// RemoveRDPProfile deletes a named Remote Desktop target.
func (s *Store) RemoveRDPProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.cfg.RDPProfiles[:0]
	for _, profile := range s.cfg.RDPProfiles {
		if profile.ID != id {
			filtered = append(filtered, profile)
		}
	}
	s.cfg.RDPProfiles = filtered
	return s.saveLocked()
}

// RDPProfile finds a profile by id or display name.
func (s *Store) RDPProfile(key string) (RDPProfile, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return RDPProfile{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, profile := range s.cfg.RDPProfiles {
		if strings.EqualFold(profile.ID, key) || strings.EqualFold(profile.Name, key) {
			return profile, true
		}
	}
	return RDPProfile{}, false
}

// SetLanguage persists the local UI language.
func (s *Store) SetLanguage(language string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if language != "en" && language != "ru" {
		language = "en"
	}
	s.cfg.Language = language
	return s.saveLocked()
}

// SetWindowTracking persists the privacy settings for window tracking.
func (s *Store) SetWindowTracking(appEnabled, titleEnabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if titleEnabled {
		appEnabled = true
	}
	s.cfg.WindowAppEnabled = appEnabled
	s.cfg.WindowTitleEnabled = titleEnabled
	return s.saveLocked()
}

// SetDeviceName changes the advertised device name.
func (s *Store) SetDeviceName(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.DeviceName = strings.TrimSpace(name)
	return s.saveLocked()
}

func uniqueRDPID(existing []RDPProfile, name string) string {
	base := slug(name)
	if base == "" {
		base = "rdp"
	}
	ids := map[string]bool{}
	for _, profile := range existing {
		ids[profile.ID] = true
	}
	id := base
	for index := 2; ids[id]; index++ {
		id = fmt.Sprintf("%s_%d", base, index)
	}
	return id
}

func uniqueAppID(existing []Application, name string) string {
	base := slug(name)
	if base == "" {
		base = "app"
	}
	ids := map[string]bool{}
	for _, app := range existing {
		ids[app.ID] = true
	}
	id := base
	for index := 2; ids[id]; index++ {
		id = fmt.Sprintf("%s_%d", base, index)
	}
	return id
}

func slug(value string) string {
	var builder strings.Builder
	lastUnderscore := false
	for _, char := range strings.ToLower(strings.TrimSpace(value)) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
			lastUnderscore = false
		case !lastUnderscore:
			builder.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(builder.String(), "_")
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".config-*.json")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp config: %w", err)
	}
	protectConfigFile(tmpName)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	protectConfigFile(s.path)
	return nil
}
