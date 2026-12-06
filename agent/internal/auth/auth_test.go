package auth

import (
	"strings"
	"testing"
)

func TestTokenHash(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
	hash := HashToken(token)
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}
	if !EqualHash(hash, HashToken(token)) {
		t.Fatal("equal tokens produced different hashes")
	}
	if EqualHash(hash, HashToken(token+"x")) {
		t.Fatal("different tokens produced equal hashes")
	}
}

func TestDeviceID(t *testing.T) {
	id := GenerateDeviceID()
	parts := strings.Split(id, "-")
	if len(parts) != 5 {
		t.Fatalf("device id %q is not UUID-shaped", id)
	}
	if id == GenerateDeviceID() {
		t.Fatal("device ids should be unique")
	}
}
