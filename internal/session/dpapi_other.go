//go:build !windows

package session

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/prices"
)

var (
	sessionMagic   = []byte("MRW1")
	sessionEntropy = []byte("MrW POE2 Filter / pathofexile.com session")

	errKeyNotFound        = errors.New("session key not found in keyring")
	errKeyringUnavailable = errors.New("system keyring unavailable")

	keyringLoad  = loadKeyringSecret
	keyringStore = storeKeyringSecret

	secretKeyMu    sync.Mutex
	knownKey       []byte
	keyringRefused time.Time
)

const (
	secretKeySize = 32
	// refusalHolds is how long a keyring that did not open is left alone.
	refusalHolds = time.Minute
)

func protect(plain []byte) ([]byte, error) {
	key, err := deriveSessionKey(true)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, sessionEntropy)
	out := make([]byte, 0, len(sessionMagic)+len(nonce)+len(ciphertext))
	out = append(out, sessionMagic...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func unprotect(sealed []byte) ([]byte, error) {
	if len(sealed) < len(sessionMagic) || string(sealed[:len(sessionMagic)]) != string(sessionMagic) {
		return nil, errors.New("invalid session payload")
	}
	key, err := deriveSessionKey(false)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rest := sealed[len(sessionMagic):]
	if len(rest) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("truncated session payload")
	}
	nonce := rest[:gcm.NonceSize()]
	ciphertext := rest[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, sessionEntropy)
}

// deriveSessionKey binds the stored key to this machine and user. create
// makes the key when there is none yet.
func deriveSessionKey(create bool) ([]byte, error) {
	secret, err := secretKey(create)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	h.Write(sessionEntropy)
	h.Write([]byte{0})
	h.Write(secret)
	h.Write([]byte{0})
	h.Write([]byte(readMachineID()))
	h.Write([]byte{0})
	h.Write([]byte(strconv.Itoa(os.Getuid())))
	sum := h.Sum(nil)
	return sum, nil
}

// secretKey returns the key everything is sealed with, kept in memory once it
// is known: every other look at it would go to the keyring again, and could
// ask the player for the password again.
func secretKey(create bool) ([]byte, error) {
	secretKeyMu.Lock()
	defer secretKeyMu.Unlock()
	if knownKey != nil {
		return knownKey, nil
	}
	// After the player closed the password prompt, only saving something asks
	// again at once.
	if !create && !keyringRefused.IsZero() && time.Since(keyringRefused) < refusalHolds {
		return nil, ErrLocked
	}
	key, err := findSecretKey(create)
	if err != nil {
		if errors.Is(err, ErrLocked) {
			keyringRefused = time.Now()
			log.Printf("session: %v", err)
		}
		return nil, err
	}
	knownKey = key
	return key, nil
}

// findSecretKey reads the key from the system keyring, or from a private file
// on a system without one. A keyring that is there but does not open gives
// ErrLocked, never another key: nothing sealed before would open with it.
func findSecretKey(create bool) ([]byte, error) {
	key, err := keyringLoad()
	if err == nil {
		noteKeyInKeyring()
		return key, nil
	}
	fileKey := readKeyFiles()
	switch {
	case errors.Is(err, errKeyNotFound):
		// The keyring is open and has no key: the file's key moves into it.
		key := fileKey
		if key == nil {
			if !create {
				return nil, err
			}
			if key, err = generateSecretKey(); err != nil {
				return nil, err
			}
		}
		storeErr := keyringStore(key)
		if storeErr == nil {
			noteKeyInKeyring()
			removeKeyFiles()
			return key, nil
		}
		log.Printf("session: the keyring did not take the key, it stays in a file: %v", storeErr)
		if fileKey != nil {
			return fileKey, nil
		}
		return key, writeKeyFile(key)
	case errors.Is(err, errKeyringUnavailable) && keyIsInKeyring():
		return nil, fmt.Errorf("%w: it is not running", ErrLocked)
	case keyIsInKeyring():
		return nil, err
	case fileKey != nil:
		return fileKey, nil
	case errors.Is(err, errKeyringUnavailable):
		if !create {
			return nil, errKeyNotFound
		}
		if key, err = generateSecretKey(); err != nil {
			return nil, err
		}
		return key, writeKeyFile(key)
	}
	return nil, err
}

func generateSecretKey() ([]byte, error) {
	key := make([]byte, secretKeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

func legacyKeyPath() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return ""
	}
	return filepath.Join(cfgDir, "PoE2Filtre", "data", ".session.key")
}

// keyFolder is the app's private folder for its key file.
func keyFolder() (string, error) {
	if stateHome := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); stateHome != "" && filepath.IsAbs(stateHome) {
		return filepath.Join(stateHome, "PoE2Filtre", "keys"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("cannot determine private user directory for session key")
	}
	return filepath.Join(home, ".local", "state", "PoE2Filtre", "keys"), nil
}

const (
	keyFileName = "session.key"
	// inKeyringName marks that the key is in the keyring, so that a session
	// started without the keyring does not get another key.
	inKeyringName = "in-keyring"
)

func keyFiles() []string {
	var files []string
	if dir, err := keyFolder(); err == nil {
		files = append(files, filepath.Join(dir, keyFileName))
	}
	if p := legacyKeyPath(); p != "" {
		files = append(files, p)
	}
	return files
}

// readKeyFiles returns the key kept in a file, or nil. One found beside the
// encrypted session moves to the key folder.
func readKeyFiles() []byte {
	for _, p := range keyFiles() {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) != secretKeySize {
			continue
		}
		if p == legacyKeyPath() && writeKeyFile(raw) == nil {
			_ = os.Remove(p)
		}
		return raw
	}
	return nil
}

func removeKeyFiles() {
	for _, p := range keyFiles() {
		_ = os.Remove(p)
	}
}

func makeKeyFolder() (string, error) {
	dir, err := keyFolder()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o700)
}

func writeKeyFile(key []byte) error {
	dir, err := makeKeyFolder()
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(filepath.Join(dir, keyFileName), key)
}

func noteKeyInKeyring() {
	if keyIsInKeyring() {
		return
	}
	dir, err := makeKeyFolder()
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, inKeyringName), nil, 0o600)
	}
	if err != nil {
		log.Printf("session: %v", err)
	}
}

func keyIsInKeyring() bool {
	dir, err := keyFolder()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, inKeyringName))
	return err == nil
}

func readMachineID() string {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if raw, err := os.ReadFile(p); err == nil {
			if id := strings.TrimSpace(string(raw)); id != "" {
				return id
			}
		}
	}
	return ""
}
