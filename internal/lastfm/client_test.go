package lastfm

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ytmx/internal/youtube"
)

func TestNewFromEnvironmentDisabledWithoutConfiguration(t *testing.T) {
	t.Setenv(apiKeyEnv, "")
	t.Setenv(apiSecretEnv, "")
	t.Setenv(sessionKeyEnv, "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	client, err := NewFromEnvironment()
	if err != nil || client != nil {
		t.Fatalf("NewFromEnvironment() = (%v, %v), want disabled", client, err)
	}
}

func TestNewFromEnvironmentUsesSavedSessionKey(t *testing.T) {
	t.Setenv(apiKeyEnv, "key")
	t.Setenv(apiSecretEnv, "secret")
	t.Setenv(sessionKeyEnv, "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := writeSessionKey("session"); err != nil {
		t.Fatal(err)
	}

	client, err := NewFromEnvironment()
	if err != nil {
		t.Fatalf("NewFromEnvironment() error = %v", err)
	}
	if client == nil || client.client.SessionKey != "session" {
		t.Fatalf("NewFromEnvironment() client = %+v", client)
	}
}

func TestWriteSessionKeyUsesPrivatePermissions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := writeSessionKey("session"); err != nil {
		t.Fatal(err)
	}
	path, err := sessionKeyPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("session key permissions = %o, want 600", got)
	}
	if filepath.Base(path) != "lastfm-session-key" {
		t.Fatalf("session key path = %q", path)
	}
}

func TestNewAllowsDisconnectedClient(t *testing.T) {
	client, err := New("key", "secret", "")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client.Connected() {
		t.Fatal("client without session key should be disconnected")
	}
	if err := client.Scrobble(youtube.Track{}, time.Now()); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("Scrobble() error = %v", err)
	}
}

func TestDisconnectRemovesSavedSession(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(sessionKeyEnv, "")
	if err := writeSessionKey("session"); err != nil {
		t.Fatal(err)
	}
	client, err := New("key", "secret", "session")
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if client.Connected() {
		t.Fatal("client should be disconnected")
	}
	if _, err := readSessionKey(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("saved session should be removed: %v", err)
	}
}

func TestDisconnectExplainsSessionEnvironmentOverride(t *testing.T) {
	t.Setenv(sessionKeyEnv, "session")
	client, err := New("key", "secret", "session")
	if err != nil {
		t.Fatal(err)
	}

	err = client.Disconnect()
	if err == nil || !strings.Contains(err.Error(), "unset LASTFM_SESSION_KEY") {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if !client.Connected() {
		t.Fatal("failed disconnect should preserve connection")
	}
}
