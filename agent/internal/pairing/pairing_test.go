package pairing

import (
	"errors"
	"testing"
	"time"
)

func TestPairingLifecycle(t *testing.T) {
	manager := NewManager()
	if active, _ := manager.Status(); active {
		t.Fatal("pairing should be inactive initially")
	}
	code, expires := manager.Start()
	if len(code) != codeLength {
		t.Fatalf("code length = %d, want %d", len(code), codeLength)
	}
	if !expires.After(time.Now()) {
		t.Fatal("expiry should be in the future")
	}
	if err := manager.Validate("000000"); !errors.Is(err, ErrInvalid) && code != "000000" {
		t.Fatalf("wrong code error = %v, want ErrInvalid", err)
	}
	if err := manager.Validate(code); err != nil {
		t.Fatalf("valid code rejected: %v", err)
	}
	if err := manager.Validate(code); !errors.Is(err, ErrDisabled) {
		t.Fatalf("reused code error = %v, want ErrDisabled", err)
	}
}

func TestPairingExpiry(t *testing.T) {
	manager := NewManager()
	code, _ := manager.Start()
	manager.mu.Lock()
	manager.expires = time.Now().Add(-time.Second)
	manager.mu.Unlock()
	if err := manager.Validate(code); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired code error = %v, want ErrExpired", err)
	}
}

func TestPairingAttemptLimit(t *testing.T) {
	manager := NewManager()
	code, _ := manager.Start()
	for i := 0; i < maxAttempts; i++ {
		if err := manager.Validate("not-the-code"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("attempt %d error = %v, want ErrInvalid", i, err)
		}
	}
	if err := manager.Validate(code); !errors.Is(err, ErrTooMany) {
		t.Fatalf("after max attempts error = %v, want ErrTooMany", err)
	}
}
