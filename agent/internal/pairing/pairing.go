// Package pairing implements short-lived, rate-limited pairing codes.
package pairing

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

var (
	ErrDisabled = errors.New("pairing is not active")
	ErrExpired  = errors.New("pairing code expired")
	ErrInvalid  = errors.New("invalid pairing code")
	ErrTooMany  = errors.New("too many pairing attempts")
)

const (
	codeTTL     = 30 * time.Minute
	maxAttempts = 5
	codeLength  = 6
)

// Manager owns the current pairing code.
type Manager struct {
	mu       sync.Mutex
	code     string
	expires  time.Time
	attempts int
}

func NewManager() *Manager { return &Manager{} }

// Start creates a new code, replacing any existing one.
func (m *Manager) Start() (string, time.Time) {
	code := randomCode()
	m.mu.Lock()
	m.code = code
	m.expires = time.Now().Add(codeTTL)
	m.attempts = 0
	m.mu.Unlock()
	return code, m.expires
}

// Status reports whether pairing is currently available.
func (m *Manager) Status() (bool, time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.code == "" || time.Now().After(m.expires) {
		return false, time.Time{}
	}
	return true, m.expires
}

// Code returns the active pairing code, if any. It is intended for the
// localhost-only settings page.
func (m *Manager) Code() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.code == "" || time.Now().After(m.expires) {
		return "", false
	}
	return m.code, true
}

// Validate checks and consumes a pairing code.
func (m *Manager) Validate(code string) error {
	code = strings.TrimSpace(code)
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.code == "" {
		return ErrDisabled
	}
	if time.Now().After(m.expires) {
		m.code = ""
		return ErrExpired
	}
	if m.attempts >= maxAttempts {
		m.code = ""
		return ErrTooMany
	}
	m.attempts++
	if subtle.ConstantTimeCompare([]byte(code), []byte(m.code)) != 1 {
		return ErrInvalid
	}
	m.code = ""
	return nil
}

func randomCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(fmt.Sprintf("crypto/rand unavailable: %v", err))
	}
	return fmt.Sprintf("%0*d", codeLength, n.Int64())
}
