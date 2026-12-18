package session

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
)

const (
	actionTimeout   = 20 * time.Second
	readTimeout     = 30 * time.Second
	writeTimeout    = 5 * time.Second
	snapshotStale   = 15 * time.Second
	maxMessageBytes = 1 << 20
)

var errNoSession = errors.New("no interactive session is connected")

// Host accepts helper connections and keeps the latest session snapshot.
type Host struct {
	logger   *slog.Logger
	token    string
	bus      *events.Bus
	listener net.Listener

	mu       sync.RWMutex
	conns    map[int]*helperConn
	settings Settings
	nextID   atomic.Int64

	artworkMu sync.Mutex
	artwork   map[string]artworkBlob
}

type artworkBlob struct {
	mime string
	data []byte
}

type helperResult struct {
	err error
}

type helperConn struct {
	session  int
	user     string
	version  string
	snapshot Snapshot
	updated  time.Time
	conn     net.Conn

	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[int64]chan helperResult
}

// NewHost creates the session side of the service. token is the shared secret
// written to the helper token file.
func NewHost(token string, bus *events.Bus, logger *slog.Logger) *Host {
	return &Host{
		logger:  logger,
		token:   token,
		bus:     bus,
		conns:   map[int]*helperConn{},
		artwork: map[string]artworkBlob{},
	}
}

// Listen binds the loopback listener used by helpers.
func (h *Host) Listen(address string) error {
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return fmt.Errorf("listen for session helpers: %w", err)
	}
	h.listener = listener
	return nil
}

// Addr returns the bound helper address.
func (h *Host) Addr() string {
	if h.listener == nil {
		return ""
	}
	return h.listener.Addr().String()
}

// Serve accepts helpers until ctx is cancelled.
func (h *Host) Serve(ctx context.Context) {
	if h.listener == nil {
		return
	}
	go func() {
		<-ctx.Done()
		_ = h.listener.Close()
	}()
	for {
		conn, err := h.listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				h.logger.Warn("session helper accept failed", "error", err)
				continue
			}
		}
		go h.handle(conn)
	}
}

func (h *Host) handle(conn net.Conn) {
	defer conn.Close()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 64*1024), maxMessageBytes)
	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	if !scanner.Scan() {
		return
	}
	var hello message
	if err := json.Unmarshal(scanner.Bytes(), &hello); err != nil || hello.Kind != kindHello {
		h.logger.Warn("session helper sent an invalid hello", "error", err)
		return
	}
	if subtle.ConstantTimeCompare([]byte(hello.Secret), []byte(h.token)) != 1 {
		h.logger.Warn("session helper failed authentication", "session", hello.Session)
		return
	}
	if hello.Session <= 0 || hello.Session > 0xFFFF {
		h.logger.Warn("session helper sent an invalid session id", "session", hello.Session)
		return
	}

	client := &helperConn{
		session: hello.Session,
		user:    hello.User,
		version: hello.Version,
		conn:    conn,
		pending: map[int64]chan helperResult{},
	}
	h.register(client)
	h.bus.Publish("logged_in", map[string]any{"session": client.session, "user": client.user})
	h.logger.Info("session helper connected", "session", client.session, "version", client.version)
	h.sendSettings(client)

	defer h.unregister(client)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				h.logger.Warn("session helper read failed", "session", client.session, "error", err)
			}
			return
		}
		var msg message
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			continue
		}
		switch msg.Kind {
		case kindState:
			if msg.State == nil {
				continue
			}
			h.mu.Lock()
			client.snapshot = *msg.State
			client.snapshot.Session = client.session
			client.updated = time.Now()
			h.mu.Unlock()
		case kindEvent:
			if msg.Event != nil {
				h.bus.Publish(msg.Event.Type, msg.Event.Data)
			}
		case kindArtwork:
			if msg.Hash == "" || msg.Data == "" {
				continue
			}
			data, err := base64.StdEncoding.DecodeString(msg.Data)
			if err != nil || len(data) == 0 || len(data) > 512*1024 {
				continue
			}
			mime, ok := normalizeArtworkMime(msg.Mime)
			if !ok {
				continue
			}
			h.artworkMu.Lock()
			if len(h.artwork) >= 6 {
				h.artwork = map[string]artworkBlob{}
			}
			h.artwork[msg.Hash] = artworkBlob{mime: mime, data: data}
			h.artworkMu.Unlock()
		case kindResult:
			client.pendingMu.Lock()
			waiter, ok := client.pending[msg.ID]
			delete(client.pending, msg.ID)
			client.pendingMu.Unlock()
			if ok {
				result := helperResult{}
				if msg.Error != "" {
					result.err = errors.New(msg.Error)
				}
				waiter <- result
			}
		}
	}
}

func (h *Host) register(client *helperConn) {
	h.mu.Lock()
	previous := h.conns[client.session]
	h.conns[client.session] = client
	h.mu.Unlock()
	if previous != nil {
		_ = previous.conn.Close()
	}
}

func (h *Host) unregister(client *helperConn) {
	h.mu.Lock()
	current, ok := h.conns[client.session]
	if ok && current == client {
		delete(h.conns, client.session)
	}
	h.mu.Unlock()
	if ok && current == client {
		h.bus.Publish("logged_out", map[string]any{"session": client.session, "user": client.user})
		h.logger.Info("session helper disconnected", "session", client.session)
	}
}

// Snapshot returns the state of the session HA should be looking at.
func (h *Host) Snapshot() (*Snapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	client := h.primaryLocked()
	if client == nil {
		return nil, false
	}
	snapshot := client.snapshot
	snapshot.Session = client.session
	return &snapshot, true
}

// Sessions lists connected helper sessions.
func (h *Host) Sessions() []int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]int, 0, len(h.conns))
	for id := range h.conns {
		out = append(out, id)
	}
	return out
}

// Run executes an action inside the interactive session.
func (h *Host) Run(action string, params map[string]any) error {
	h.mu.RLock()
	client := h.primaryLocked()
	h.mu.RUnlock()
	if client == nil {
		return errNoSession
	}

	id := h.nextID.Add(1)
	waiter := make(chan helperResult, 1)
	client.pendingMu.Lock()
	client.pending[id] = waiter
	client.pendingMu.Unlock()

	if err := client.send(message{Kind: kindAction, Action: action, Params: params, ID: id}); err != nil {
		client.pendingMu.Lock()
		delete(client.pending, id)
		client.pendingMu.Unlock()
		return fmt.Errorf("send to session: %w", err)
	}

	select {
	case result := <-waiter:
		return result.err
	case <-time.After(actionTimeout):
		client.pendingMu.Lock()
		delete(client.pending, id)
		client.pendingMu.Unlock()
		return fmt.Errorf("session did not answer %q in time", action)
	}
}

// Notify shows a notification in the interactive session.
func (h *Host) Notify(title, message string) error {
	return h.Run("notify", map[string]any{"title": title, "message": message})
}

// normalizeArtworkMime restricts cover art to safe image types. A helper (or
// a compromised agent process) must not be able to make the API serve HTML or
// SVG under the Home Assistant origin.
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

// Artwork returns the cached cover art bytes for a media hash.
func (h *Host) Artwork(hash string) ([]byte, string, bool) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return nil, "", false
	}
	h.artworkMu.Lock()
	defer h.artworkMu.Unlock()
	blob, ok := h.artwork[hash]
	if !ok || len(blob.data) == 0 {
		return nil, "", false
	}
	return append([]byte(nil), blob.data...), blob.mime, true
}

// UpdateSettings pushes privacy switches to every connected helper.
func (h *Host) UpdateSettings(settings Settings) {
	h.mu.Lock()
	h.settings = settings
	clients := make([]*helperConn, 0, len(h.conns))
	for _, client := range h.conns {
		clients = append(clients, client)
	}
	h.mu.Unlock()
	for _, client := range clients {
		_ = client.send(message{Kind: kindSettings, Settings: &settings})
	}
}

// Close tells every helper to exit and stops accepting new ones. It is used
// when the service stops, so helpers do not linger after an uninstall.
func (h *Host) Close() {
	if h.listener != nil {
		_ = h.listener.Close()
	}
	h.mu.RLock()
	clients := make([]*helperConn, 0, len(h.conns))
	for _, client := range h.conns {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	for _, client := range clients {
		_ = client.send(message{Kind: kindShutdown})
		_ = client.conn.Close()
	}
}

func (h *Host) sendSettings(client *helperConn) {
	h.mu.RLock()
	settings := h.settings
	h.mu.RUnlock()
	if err := client.send(message{Kind: kindSettings, Settings: &settings}); err != nil {
		h.logger.Warn("could not send settings to session helper", "session", client.session, "error", err)
	}
}

func (h *Host) primaryLocked() *helperConn {
	var best *helperConn
	for _, client := range h.conns {
		if time.Since(client.updated) > snapshotStale {
			continue
		}
		if best == nil {
			best = client
			continue
		}
		if preferSession(client, best) {
			best = client
		}
	}
	return best
}

// preferSession keeps the session an occupant is actually using: a present
// user wins over an idle one, then the freshest snapshot wins.
func preferSession(candidate, current *helperConn) bool {
	candidatePresent := candidate.snapshot.Presence != nil && candidate.snapshot.Presence.Present
	currentPresent := current.snapshot.Presence != nil && current.snapshot.Presence.Present
	if candidatePresent != currentPresent {
		return candidatePresent
	}
	return candidate.updated.After(current.updated)
}

func (c *helperConn) send(msg message) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	if _, err := c.conn.Write(payload); err != nil {
		return err
	}
	return nil
}
