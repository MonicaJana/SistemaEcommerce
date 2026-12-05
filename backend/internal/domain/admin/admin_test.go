package admin

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestAdminProtectsPasswordHash(t *testing.T) {
	hash := []byte("bcrypt-hash")
	value, err := NewAdmin("a-1", " admin ", hash)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	hash[0] = 'X'
	if !bytes.Equal(value.PasswordHash(), []byte("bcrypt-hash")) {
		t.Fatal("New() retained the caller's mutable hash slice")
	}
	returned := value.PasswordHash()
	returned[0] = 'X'
	if !bytes.Equal(value.PasswordHash(), []byte("bcrypt-hash")) {
		t.Fatal("PasswordHash() exposed the internal hash slice")
	}
	if err := value.ChangePasswordHash(nil); !errors.Is(err, ErrInvalidAdmin) {
		t.Fatalf("ChangePasswordHash(empty) error = %v, want ErrInvalidAdmin", err)
	}
	if err := value.Deactivate(); err != nil {
		t.Fatal(err)
	}
	if value.Active() {
		t.Fatal("Deactivate() left admin active")
	}
	if err := value.Activate(); err != nil {
		t.Fatal(err)
	}
	if !value.Active() {
		t.Fatal("Activate() left admin inactive")
	}
}

func TestZeroValueAdminCannotBeMutated(t *testing.T) {
	var value Admin
	if err := value.Activate(); !errors.Is(err, ErrInvalidAdmin) {
		t.Fatalf("Activate() error = %v, want ErrInvalidAdmin", err)
	}
}

func TestAdminRejectsMissingRequiredValues(t *testing.T) {
	for _, test := range []struct {
		id       ID
		username string
		hash     []byte
	}{
		{id: "a-1", username: "admin"},
		{id: "a-1", hash: []byte("hash")},
		{username: "admin", hash: []byte("hash")},
	} {
		if _, err := NewAdmin(test.id, test.username, test.hash); !errors.Is(err, ErrInvalidAdmin) {
			t.Fatalf("New(%q, %q) error = %v, want ErrInvalidAdmin", test.id, test.username, err)
		}
	}
}

func TestSessionExpiresAfterAbsoluteEightHours(t *testing.T) {
	createdAt := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	session, err := NewSession("hashed-id", "a-1", "csrf", createdAt)
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}
	if !session.ExpiresAt().Equal(createdAt.Add(8 * time.Hour)) {
		t.Fatalf("ExpiresAt() = %v, want createdAt + 8h", session.ExpiresAt())
	}
	if err := session.EnsureActiveAt(session.ExpiresAt().Add(-time.Nanosecond)); err != nil {
		t.Fatalf("session expired before deadline: %v", err)
	}
	if err := session.EnsureActiveAt(session.ExpiresAt()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("EnsureActiveAt(deadline) error = %v, want ErrSessionExpired", err)
	}
}

func TestSessionRequiresIdentifiersAndCSRF(t *testing.T) {
	if _, err := NewSession("", "a-1", "csrf", time.Now()); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("NewSession(empty id hash) error = %v, want ErrInvalidSession", err)
	}
	if _, err := NewSession("hash", "a-1", "", time.Now()); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("NewSession(empty CSRF) error = %v, want ErrInvalidSession", err)
	}
}
