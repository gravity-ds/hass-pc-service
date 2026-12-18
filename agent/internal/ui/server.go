// Package ui serves the localhost-only settings and pairing page.
package ui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/collect"
	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
	"github.com/gravity-ds/hass-pc-service/agent/internal/pairing"
	"github.com/gravity-ds/hass-pc-service/agent/internal/session"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

const csrfCookieName = "pc_agent_ui_csrf"

type Server struct {
	store     *config.Store
	pairing   *pairing.Manager
	collector *collect.Collector
	sessions  session.Source
	version   string
	logger    *slog.Logger
	csrfToken string
}

func New(store *config.Store, pairingManager *pairing.Manager, collector *collect.Collector, version string, logger *slog.Logger, sessions session.Source) *Server {
	return &Server{
		store:     store,
		pairing:   pairingManager,
		collector: collector,
		sessions:  sessions,
		version:   version,
		logger:    logger,
		csrfToken: newCSRFToken(),
	}
}

func newCSRFToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.index)
	mux.HandleFunc("POST /pair/start", s.startPairing)
	mux.HandleFunc("POST /tokens/revoke", s.revokeToken)
	mux.HandleFunc("POST /actions", s.saveActions)
	mux.HandleFunc("POST /microphone", s.saveMicrophone)
	mux.HandleFunc("POST /window", s.saveWindow)
	mux.HandleFunc("POST /window/accessibility", s.requestAccessibility)
	mux.HandleFunc("POST /apps/add", s.addApplication)
	mux.HandleFunc("POST /apps/update", s.updateApplication)
	mux.HandleFunc("POST /apps/remove", s.removeApplication)
	mux.HandleFunc("POST /media/add", s.addMediaPreset)
	mux.HandleFunc("POST /media/remove", s.removeMediaPreset)
	mux.HandleFunc("POST /rdp/add", s.addRDPProfile)
	mux.HandleFunc("POST /rdp/update", s.updateRDPProfile)
	mux.HandleFunc("POST /rdp/remove", s.removeRDPProfile)
	mux.HandleFunc("POST /language", s.saveLanguage)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /favicon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(faviconPNG)
	})
	return s.withLocalOrigin(mux)
}

// formatUptime renders an uptime duration for the local UI.
func formatUptime(seconds uint64, lang string) string {
	if seconds == 0 {
		return "—"
	}
	day, hour, minute := translate(lang, "days_short"), translate(lang, "hours_short"), translate(lang, "minutes_short")
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60
	switch {
	case days > 0:
		return fmt.Sprintf("%d%s %d%s %d%s", days, day, hours, hour, minutes, minute)
	case hours > 0:
		return fmt.Sprintf("%d%s %d%s", hours, hour, minutes, minute)
	default:
		return fmt.Sprintf("%d%s", minutes, minute)
	}
}

func formatBattery(battery *state.Battery, lang string) string {
	if battery == nil {
		return "—"
	}
	key := "battery_" + strings.ToLower(strings.ReplaceAll(battery.State, " ", "_"))
	label := translate(lang, key)
	if label == key {
		label = battery.State
	}
	return fmt.Sprintf("%.0f%% · %s", battery.Percent, label)
}

func formatNetwork(network state.Network) string {
	label := ""
	switch network.Type {
	case "wifi":
		label = "Wi-Fi"
	case "ethernet":
		label = "Ethernet"
	case "other":
		label = "Other"
	}
	if label == "" {
		return "—"
	}
	if network.Type == "wifi" && network.SSID != "" {
		label += " · " + network.SSID
	}
	if network.VPN {
		label += " · VPN"
	}
	return label
}

// withLocalOrigin protects the unauthenticated localhost UI from browser-based
// attacks. A random per-process cookie is required on every state-changing
// request (SameSite=Strict prevents cross-site forms from sending it), the
// Host header must be loopback with the configured UI port (blocks DNS
// rebinding), and cross-site Origin/Sec-Fetch-Site requests are rejected.
func (s *Server) withLocalOrigin(next http.Handler) http.Handler {
	port := s.store.Snapshot().UIPort
	allowedHosts := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
		fmt.Sprintf("[::1]:%d", port):     true,
	}
	allowedOrigins := map[string]bool{
		fmt.Sprintf("http://127.0.0.1:%d", port): true,
		fmt.Sprintf("http://localhost:%d", port): true,
		fmt.Sprintf("http://[::1]:%d", port):     true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHosts[strings.ToLower(strings.TrimSpace(r.Host))] {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !allowedOrigins[origin] {
			http.Error(w, "cross-origin request blocked", http.StatusForbidden)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "cross-site request blocked", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			cookie, err := r.Cookie(csrfCookieName)
			if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.csrfToken)) != 1 {
				http.SetCookie(w, &http.Cookie{
					Name:     csrfCookieName,
					Value:    s.csrfToken,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
			}
		} else if r.Method == http.MethodPost {
			cookie, err := r.Cookie(csrfCookieName)
			if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.csrfToken)) != 1 {
				http.Error(w, "invalid CSRF token", http.StatusForbidden)
				return
			}
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type clientView struct {
	ID      string
	Name    string
	Created string
}

type actionView struct {
	Key     string
	Label   string
	Enabled bool
}

type applicationView struct {
	ID      string
	Name    string
	Command string
	Args    string
	Icon    string
}

type mediaPresetView struct {
	ID      string
	Name    string
	App     string
	Content string
}

type rdpProfileView struct {
	ID   string
	Name string
	Host string
}

var actionDefinitions = []struct {
	Key      string
	LabelKey string
}{
	{"lock", "action_lock"},
	{"sleep", "action_sleep"},
	{"monitor_off", "action_monitor_off"},
	{"logout", "action_logout"},
	{"shutdown", "action_shutdown"},
	{"restart", "action_restart"},
}

type pageData struct {
	Lang            string
	T               map[string]string
	DeviceID        string
	DeviceName      string
	Version         string
	APIPort         int
	UIPort          int
	PairingActive   bool
	PairingCode     string
	PairingExpires  string
	Clients         []clientView
	Actions         []actionView
	Applications    []applicationView
	MediaPresets    []mediaPresetView
	RDPProfiles     []rdpProfileView
	EditApplication *applicationView
	EditRDP         *rdpProfileView
	State           state.State
	Uptime          string
	Battery         string
	Network         string
	Now             string

	MicrophoneSupported bool
	MicrophoneEnabled   bool
	MicrophoneRunning   bool
	MicrophoneError     string

	WindowAppEnabled     bool
	WindowTitleEnabled   bool
	AccessibilityGranted bool
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	cfg := s.store.Snapshot()
	active, expires := s.pairing.Status()
	clients := make([]clientView, 0, len(cfg.Tokens))
	for id, record := range cfg.Tokens {
		clients = append(clients, clientView{
			ID:      id,
			Name:    record.Name,
			Created: record.CreatedAt.Local().Format("2006-01-02 15:04"),
		})
	}

	lang := cfg.Language
	actions := make([]actionView, 0, len(actionDefinitions))
	for _, definition := range actionDefinitions {
		actions = append(actions, actionView{
			Key:     definition.Key,
			Label:   translate(lang, definition.LabelKey),
			Enabled: cfg.DangerousActions[definition.Key],
		})
	}
	applications := make([]applicationView, 0, len(cfg.Applications))
	for _, app := range cfg.Applications {
		applications = append(applications, applicationView{
			ID:      app.ID,
			Name:    app.Name,
			Command: app.Command,
			Args:    strings.Join(app.Args, "\n"),
			Icon:    app.Icon,
		})
	}
	mediaPresets := make([]mediaPresetView, 0, len(cfg.MediaPresets))
	for _, preset := range cfg.MediaPresets {
		mediaPresets = append(mediaPresets, mediaPresetView{
			ID:      preset.ID,
			Name:    preset.Name,
			App:     preset.App,
			Content: preset.Content,
		})
	}
	rdpProfiles := make([]rdpProfileView, 0, len(cfg.RDPProfiles))
	for _, profile := range cfg.RDPProfiles {
		rdpProfiles = append(rdpProfiles, rdpProfileView{
			ID:   profile.ID,
			Name: profile.Name,
			Host: profile.Host,
		})
	}
	var editApplication *applicationView
	if id := strings.TrimSpace(r.URL.Query().Get("edit_app")); id != "" {
		if app, ok := s.store.Application(id); ok {
			editApplication = &applicationView{
				ID:      app.ID,
				Name:    app.Name,
				Command: app.Command,
				Args:    strings.Join(app.Args, "\n"),
				Icon:    app.Icon,
			}
		}
	}
	var editRDP *rdpProfileView
	if id := strings.TrimSpace(r.URL.Query().Get("edit_rdp")); id != "" {
		if profile, ok := s.store.RDPProfile(id); ok {
			editRDP = &rdpProfileView{ID: profile.ID, Name: profile.Name, Host: profile.Host}
		}
	}

	microphoneRunning, microphoneErr := s.collector.MicrophoneStatus()
	if queryErr := r.URL.Query().Get("mic_error"); queryErr != "" {
		microphoneErr = queryErr
	}
	_, _, accessibility := s.collector.WindowTrackingStatus()
	snapshot := s.collector.Snapshot()
	if s.sessions != nil {
		if sess, ok := s.sessions.Snapshot(); ok {
			microphoneRunning = sess.MicrophoneRunning
			microphoneErr = sess.MicrophoneError
			if sess.AccessibilityGranted != nil {
				accessibility = *sess.AccessibilityGranted
			}
			sess.Apply(&snapshot)
		} else {
			microphoneRunning = false
			microphoneErr = ""
		}
	}
	data := pageData{
		Lang:            lang,
		T:               translations(lang),
		DeviceID:        cfg.DeviceID,
		DeviceName:      cfg.DeviceName,
		Version:         s.version,
		APIPort:         cfg.APIPort,
		UIPort:          cfg.UIPort,
		PairingActive:   active,
		Clients:         clients,
		Actions:         actions,
		Applications:    applications,
		MediaPresets:    mediaPresets,
		RDPProfiles:     rdpProfiles,
		EditApplication: editApplication,
		EditRDP:         editRDP,
		State:           snapshot,
		Uptime:          formatUptime(snapshot.UptimeSeconds, lang),
		Battery:         formatBattery(snapshot.Battery, lang),
		Network:         formatNetwork(snapshot.Network),
		Now:             time.Now().Format("2006-01-02 15:04:05"),

		MicrophoneSupported: s.collector.MicrophoneSupported(),
		MicrophoneEnabled:   cfg.MicrophoneEnabled,
		MicrophoneRunning:   microphoneRunning,
		MicrophoneError:     microphoneErr,

		WindowAppEnabled:     cfg.WindowAppEnabled,
		WindowTitleEnabled:   cfg.WindowTitleEnabled,
		AccessibilityGranted: accessibility,
	}
	if active {
		data.PairingExpires = expires.Local().Format("15:04:05")
		if code, ok := s.pairing.Code(); ok {
			data.PairingCode = code
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplate.Execute(w, data); err != nil {
		s.logger.Error("render UI", "error", err)
	}
}

func (s *Server) startPairing(w http.ResponseWriter, r *http.Request) {
	_, expires := s.pairing.Start()
	s.logger.Info("pairing code generated", "expires", expires.Format(time.RFC3339))
	http.Redirect(w, r, "/#connection", http.StatusSeeOther)
}

func (s *Server) addApplication(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if _, err := s.store.AddApplication(
		r.FormValue("name"),
		r.FormValue("command"),
		formArgs(r.FormValue("args")),
		r.FormValue("icon"),
	); err != nil {
		s.logger.Error("add application", "error", err)
		http.Error(w, "could not add application: "+err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#applications", http.StatusSeeOther)
}

func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if err := s.store.UpdateApplication(
		r.FormValue("id"),
		r.FormValue("name"),
		r.FormValue("command"),
		formArgs(r.FormValue("args")),
		r.FormValue("icon"),
	); err != nil {
		s.logger.Error("update application", "error", err)
		http.Error(w, "could not update application: "+err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#applications", http.StatusSeeOther)
}

func formArgs(value string) []string {
	var args []string
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			args = append(args, line)
		}
	}
	return args
}

func (s *Server) removeApplication(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if id := r.FormValue("id"); id != "" {
		if err := s.store.RemoveApplication(id); err != nil {
			s.logger.Error("remove application", "error", err)
			http.Error(w, "could not remove application", http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/#applications", http.StatusSeeOther)
}

func (s *Server) addMediaPreset(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if _, err := s.store.AddMediaPreset(
		r.FormValue("name"),
		r.FormValue("app"),
		r.FormValue("content"),
	); err != nil {
		s.logger.Error("add media preset", "error", err)
		http.Error(w, "could not add media preset: "+err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#media", http.StatusSeeOther)
}

func (s *Server) removeMediaPreset(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if id := r.FormValue("id"); id != "" {
		if err := s.store.RemoveMediaPreset(id); err != nil {
			s.logger.Error("remove media preset", "error", err)
			http.Error(w, "could not remove media preset", http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/#media", http.StatusSeeOther)
}

func (s *Server) addRDPProfile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if _, err := s.store.AddRDPProfile(r.FormValue("name"), r.FormValue("host")); err != nil {
		s.logger.Error("add RDP profile", "error", err)
		http.Error(w, "could not add RDP profile: "+err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#remote", http.StatusSeeOther)
}

func (s *Server) updateRDPProfile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if err := s.store.UpdateRDPProfile(
		r.FormValue("id"),
		r.FormValue("name"),
		r.FormValue("host"),
	); err != nil {
		s.logger.Error("update RDP profile", "error", err)
		http.Error(w, "could not update RDP profile: "+err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#remote", http.StatusSeeOther)
}

func (s *Server) removeRDPProfile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if id := r.FormValue("id"); id != "" {
		if err := s.store.RemoveRDPProfile(id); err != nil {
			s.logger.Error("remove RDP profile", "error", err)
			http.Error(w, "could not remove RDP profile", http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/#remote", http.StatusSeeOther)
}

func (s *Server) saveWindow(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	appEnabled := r.FormValue("app") == "on"
	titleEnabled := r.FormValue("title") == "on"
	if titleEnabled {
		appEnabled = true
	}
	if s.sessions != nil {
		cfg := s.store.Snapshot()
		s.sessions.UpdateSettings(session.Settings{
			WindowApp:   appEnabled,
			WindowTitle: titleEnabled,
			Microphone:  cfg.MicrophoneEnabled,
		})
	} else {
		s.collector.SetWindowTracking(appEnabled, titleEnabled)
	}
	if err := s.store.SetWindowTracking(appEnabled, titleEnabled); err != nil {
		s.logger.Error("save window tracking", "error", err)
		http.Error(w, "could not save window tracking", http.StatusInternalServerError)
		return
	}
	if titleEnabled && !s.collector.AccessibilityGranted() {
		s.collector.RequestAccessibility()
	}
	http.Redirect(w, r, "/#sensors", http.StatusSeeOther)
}

func (s *Server) requestAccessibility(w http.ResponseWriter, r *http.Request) {
	s.collector.RequestAccessibility()
	http.Redirect(w, r, "/#sensors", http.StatusSeeOther)
}

func (s *Server) saveMicrophone(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	enabled := r.FormValue("enabled") == "on"
	if s.sessions != nil {
		cfg := s.store.Snapshot()
		s.sessions.UpdateSettings(session.Settings{
			WindowApp:   cfg.WindowAppEnabled,
			WindowTitle: cfg.WindowTitleEnabled,
			Microphone:  enabled,
		})
	} else if err := s.collector.SetMicrophoneEnabled(enabled); err != nil {
		http.Redirect(w, r, "/?mic_error="+url.QueryEscape(err.Error())+"#sensors", http.StatusSeeOther)
		return
	}
	if err := s.store.SetMicrophoneEnabled(enabled); err != nil {
		s.logger.Error("save microphone setting", "error", err)
		http.Error(w, "could not save microphone setting", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/#sensors", http.StatusSeeOther)
}

func (s *Server) saveActions(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	selected := map[string]bool{}
	for _, action := range r.Form["action"] {
		selected[action] = true
	}
	for _, definition := range actionDefinitions {
		if err := s.store.SetActionAllowed(definition.Key, selected[definition.Key]); err != nil {
			s.logger.Error("save action setting", "action", definition.Key, "error", err)
			http.Error(w, "could not save action settings", http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/#actions", http.StatusSeeOther)
}

func (s *Server) saveLanguage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if err := s.store.SetLanguage(r.FormValue("lang")); err != nil {
		s.logger.Error("save language", "error", err)
		http.Error(w, "could not save language", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/#general", http.StatusSeeOther)
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	id := r.FormValue("id")
	if id != "" {
		if err := s.store.RemoveToken(id); err != nil {
			s.logger.Error("revoke token", "error", err)
			http.Error(w, "could not revoke token", http.StatusInternalServerError)
			return
		}
		s.logger.Info("revoked paired client", "client_id", id)
	}
	http.Redirect(w, r, "/#connection", http.StatusSeeOther)
}
