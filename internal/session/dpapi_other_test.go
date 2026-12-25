//go:build !windows

package session

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain keeps every test here away from the real keyring and key files:
// the tests that need one put their own in place.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "session-test")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_STATE_HOME", home)
	_ = os.Setenv("XDG_CONFIG_HOME", home)
	keyringLoad = func() ([]byte, error) { return nil, errKeyringUnavailable }
	keyringStore = func([]byte) error { return errKeyringUnavailable }
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

func stubKeyring(t *testing.T, load func() ([]byte, error), store func([]byte) error) {
	t.Helper()
	origLoad, origStore := keyringLoad, keyringStore
	keyringLoad, keyringStore = load, store
	restartApp()
	t.Cleanup(func() {
		keyringLoad, keyringStore = origLoad, origStore
		restartApp()
	})
}

// restartApp drops what the running app remembers of the key.
func restartApp() {
	secretKeyMu.Lock()
	defer secretKeyMu.Unlock()
	knownKey, keyringRefused = nil, time.Time{}
}

// fakeKeyring is a keyring that can be locked or gone.
type fakeKeyring struct {
	key   []byte
	err   error // what every call answers instead, when set
	loads int
}

func (k *fakeKeyring) load() ([]byte, error) {
	k.loads++
	if k.err != nil {
		return nil, k.err
	}
	if k.key == nil {
		return nil, errKeyNotFound
	}
	return k.key, nil
}

func (k *fakeKeyring) store(key []byte) error {
	if k.err != nil {
		return k.err
	}
	k.key = bytes.Clone(key)
	return nil
}

// newFakeKeyring puts an empty, open keyring and empty key folders in place.
func newFakeKeyring(t *testing.T) (k *fakeKeyring, keyFile string) {
	t.Helper()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	k = &fakeKeyring{}
	stubKeyring(t, k.load, k.store)
	return k, filepath.Join(state, "PoE2Filtre", "keys", "session.key")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestKeyringThatDoesNotOpenLosesNothing(t *testing.T) {
	for name, failure := range map[string]error{
		"locked":      fmt.Errorf("%w: prompt dismissed", ErrLocked),
		"not running": errKeyringUnavailable,
	} {
		t.Run(name, func(t *testing.T) {
			keyring, keyFile := newFakeKeyring(t)
			s := New(t.TempDir())
			if err := s.Save(fake); err != nil {
				t.Fatal(err)
			}
			sealed, err := ProtectSecret([]byte("install key"))
			if err != nil {
				t.Fatal(err)
			}

			restartApp()
			keyring.err = failure
			if got := s.Load(); got != "" {
				t.Fatalf("Load() = %q without the key", got)
			}
			if _, err := UnprotectSecret(sealed); !errors.Is(err, ErrLocked) {
				t.Fatalf("UnprotectSecret() error = %v, want ErrLocked", err)
			}
			if err := s.Save(fake); !errors.Is(err, ErrLocked) {
				t.Fatalf("Save() error = %v, want ErrLocked", err)
			}
			if exists(keyFile) {
				t.Fatal("another key was made while the keyring did not open")
			}

			restartApp()
			keyring.err = nil
			if got := s.Load(); got != fake {
				t.Fatalf("Load() = %q once the keyring opens again", got)
			}
			if plain, err := UnprotectSecret(sealed); err != nil || string(plain) != "install key" {
				t.Fatalf("UnprotectSecret() = %q, %v once the keyring opens again", plain, err)
			}
		})
	}
}

func TestFileKeyMovesIntoAKeyringThatComesLater(t *testing.T) {
	keyring, keyFile := newFakeKeyring(t)
	keyring.err = errKeyringUnavailable
	s := New(t.TempDir())
	if err := s.Save(fake); err != nil {
		t.Fatal(err)
	}
	if !exists(keyFile) {
		t.Fatal("no key file on a system without a keyring")
	}

	restartApp()
	keyring.err = nil
	if got := s.Load(); got != fake {
		t.Fatalf("Load() = %q, want %q", got, fake)
	}
	if keyring.key == nil || exists(keyFile) {
		t.Fatalf("key in keyring: %t, key file left: %t", keyring.key != nil, exists(keyFile))
	}
}

func TestLegacyKeyLeavesTheDataFolderWithoutAKeyring(t *testing.T) {
	keyring, keyFile := newFakeKeyring(t)
	keyring.err = errKeyringUnavailable
	legacy := legacyKeyPath()
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	want := bytes.Repeat([]byte{0x42}, secretKeySize)
	if err := os.WriteFile(legacy, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := secretKey(false); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("secretKey() = %x, %v", got, err)
	}
	if exists(legacy) || !exists(keyFile) {
		t.Fatalf("left beside the session: %t, in the key folder: %t", exists(legacy), exists(keyFile))
	}
}

func TestKeyringIsAskedOnce(t *testing.T) {
	keyring, _ := newFakeKeyring(t)
	s := New(t.TempDir())
	if err := s.Save(fake); err != nil {
		t.Fatal(err)
	}
	restartApp()
	keyring.loads = 0
	for range 5 {
		s.Load()
	}
	if keyring.loads != 1 {
		t.Fatalf("%d looks into the open keyring, want 1", keyring.loads)
	}

	restartApp()
	keyring.err, keyring.loads = ErrLocked, 0
	for range 5 {
		s.Load()
	}
	if keyring.loads != 1 {
		t.Fatalf("%d password prompts after a refusal, want 1", keyring.loads)
	}
	// Saving is the player's own doing, so it asks again.
	if _ = s.Save(fake); keyring.loads != 2 {
		t.Fatalf("saving did not ask the keyring again (%d)", keyring.loads)
	}
}

func TestSessionKeyUsesSystemKeyringWhenAvailable(t *testing.T) {
	var stored []byte
	stubKeyring(t,
		func() ([]byte, error) {
			if len(stored) == 32 {
				return stored, nil
			}
			return nil, errKeyNotFound
		},
		func(k []byte) error {
			stored = append([]byte(nil), k...)
			return nil
		},
	)

	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	s := New(t.TempDir())
	if err := s.Save(fake); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if len(stored) != 32 {
		t.Fatalf("expected 32-byte key stored in keyring, got %d", len(stored))
	}
	if got := s.Load(); got != fake {
		t.Fatalf("Load() = %q, want %q", got, fake)
	}
	fallbackPath := filepath.Join(stateDir, "PoE2Filtre", "keys", "session.key")
	if _, err := os.Stat(fallbackPath); !os.IsNotExist(err) {
		t.Fatalf("fallback key file %q should not be created when keyring works", fallbackPath)
	}
}

func TestSessionKeyMigratesLegacyFileIntoKeyring(t *testing.T) {
	var stored []byte
	stubKeyring(t,
		func() ([]byte, error) {
			if len(stored) == 32 {
				return stored, nil
			}
			return nil, errKeyNotFound
		},
		func(k []byte) error {
			stored = append([]byte(nil), k...)
			return nil
		},
	)

	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	legacyPath := filepath.Join(cfgDir, "PoE2Filtre", "data", ".session.key")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	legacyKey := bytes.Repeat([]byte{0x42}, 32)
	if err := os.WriteFile(legacyPath, legacyKey, 0o600); err != nil {
		t.Fatal(err)
	}

	gotKey, err := secretKey(false)
	if err != nil {
		t.Fatalf("secretKey() error = %v", err)
	}
	if !bytes.Equal(gotKey, legacyKey) {
		t.Fatalf("migrated key mismatch")
	}
	if !bytes.Equal(stored, legacyKey) {
		t.Fatalf("legacy key was not saved into keyring")
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy key file %q was not removed after migration", legacyPath)
	}
}

func TestSessionKeyFallbackUsesPrivateStateDirNotConfigOrTmp(t *testing.T) {
	stubKeyring(t,
		func() ([]byte, error) { return nil, errKeyringUnavailable },
		func([]byte) error { return errKeyringUnavailable },
	)

	cfgDir := t.TempDir()
	stateDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("XDG_STATE_HOME", stateDir)

	s := New(filepath.Join(cfgDir, "PoE2Filtre"))
	if err := s.Save(fake); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if got := s.Load(); got != fake {
		t.Fatalf("Load() = %q, want %q", got, fake)
	}

	keyPath := filepath.Join(stateDir, "PoE2Filtre", "keys", "session.key")
	fi, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("expected fallback key at %q: %v", keyPath, err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("fallback key permissions = %o, want 0600", perm)
	}
	if strings.HasPrefix(keyPath, filepath.Dir(s.path)) {
		t.Fatalf("fallback key %q sits beside session file %q", keyPath, s.path)
	}
}

func TestSessionKeyRefusesTempDirFallback(t *testing.T) {
	stubKeyring(t,
		func() ([]byte, error) { return nil, errKeyringUnavailable },
		func([]byte) error { return errKeyringUnavailable },
	)

	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")

	if _, err := secretKey(true); err == nil {
		t.Fatal("expected error when no keyring and no private user directory are available")
	}
}
