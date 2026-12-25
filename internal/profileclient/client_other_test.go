//go:build !windows

package profileclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"poe2filter/internal/session"
)

// The key that owns the published profiles stays when the keyring that opens
// it does not answer.
func TestInstallKeySurvivesALockedKeyring(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(state, "no-bus"))
	keys := filepath.Join(state, "PoE2Filtre", "keys")
	if err := os.MkdirAll(keys, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keys, "in-keyring"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the server was asked for %s", r.URL.Path)
	}))
	defer srv.Close()
	c := New(t.TempDir())
	c.Base = srv.URL
	const sealed = "MRW1 sealed with the key in the keyring"
	if err := os.WriteFile(c.keyPath, []byte(sealed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Mine(t.Context()); !errors.Is(err, session.ErrLocked) {
		t.Fatalf("Mine() error = %v, want ErrLocked", err)
	}
	if left, err := os.ReadFile(c.keyPath); err != nil || string(left) != sealed {
		t.Fatalf("the install key was replaced: %q, %v", left, err)
	}
}
