//go:build linux

package session

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	secretServiceBus  = "org.freedesktop.secrets"
	secretServicePath = dbus.ObjectPath("/org/freedesktop/secrets")
	secretPromptNone  = dbus.ObjectPath("/")
	secretKeyLabel    = "MrW Overlay for POE 2 Session Key"
	kwalletAppID      = "mrw-overlay-poe2"
	kwalletFolder     = "MrW Overlay for POE 2"
	kwalletEntryKey   = "session-master-key"

	// keyringCallWait bounds a question to the keyring, keyringAskWait the
	// player's answer to its password prompt.
	keyringCallWait = 10 * time.Second
	keyringAskWait  = time.Minute
)

var secretKeyAttrs = map[string]string{
	"application": "mrw-overlay-poe2",
	"key":         "session-master-key",
}

type dbusSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// loadKeyringSecret returns the key from the system keyring. The error tells
// apart a keyring that has no key (errKeyNotFound), a system without a keyring
// (errKeyringUnavailable) and one that does not open (ErrLocked).
func loadKeyringSecret() ([]byte, error) {
	key, err := loadSecretServiceKey()
	if errors.Is(err, errKeyringUnavailable) {
		return loadKWalletKey()
	}
	return key, err
}

func storeKeyringSecret(key []byte) error {
	err := storeSecretServiceKey(key)
	if errors.Is(err, errKeyringUnavailable) {
		return storeKWalletKey(key)
	}
	return err
}

// keyringError sorts out a failed call: when nothing answers to the name there
// is no keyring here, anything else is one that does not open.
func keyringError(err error) error {
	var answer dbus.Error
	if errors.As(err, &answer) {
		switch {
		case answer.Name == "org.freedesktop.DBus.Error.ServiceUnknown",
			answer.Name == "org.freedesktop.DBus.Error.NameHasNoOwner",
			strings.HasPrefix(answer.Name, "org.freedesktop.DBus.Error.Spawn."):
			return fmt.Errorf("%w: %v", errKeyringUnavailable, err)
		}
	}
	return fmt.Errorf("%w: %v", ErrLocked, err)
}

func sessionBus() (*dbus.Conn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errKeyringUnavailable, err)
	}
	return conn, nil
}

// ask calls a method and waits no longer than keyringCallWait for the answer.
func ask(obj dbus.BusObject, method string, args ...any) *dbus.Call {
	return askFor(keyringCallWait, obj, method, args...)
}

func askFor(wait time.Duration, obj dbus.BusObject, method string, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	return obj.CallWithContext(ctx, method, 0, args...)
}

// decodeHexKey reads the stored key; one that is damaged counts as none.
func decodeHexKey(raw string) ([]byte, error) {
	b, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(b) != secretKeySize {
		return nil, errKeyNotFound
	}
	return b, nil
}

func openSecretServiceSession(conn *dbus.Conn) (dbus.ObjectPath, error) {
	svc := conn.Object(secretServiceBus, secretServicePath)
	var out dbus.Variant
	var sessionPath dbus.ObjectPath
	if err := ask(svc, "org.freedesktop.Secret.Service.OpenSession", "plain", dbus.MakeVariant("")).Store(&out, &sessionPath); err != nil {
		return "", err
	}
	if sessionPath == "" || sessionPath == secretPromptNone {
		return "", errors.New("secret service returned empty session")
	}
	return sessionPath, nil
}

func closeSecretServiceSession(conn *dbus.Conn, sessionPath dbus.ObjectPath) {
	if sessionPath != "" && sessionPath != secretPromptNone {
		_ = ask(conn.Object(secretServiceBus, sessionPath), "org.freedesktop.Secret.Session.Close").Err
	}
}

func runSecretPrompt(conn *dbus.Conn, promptPath dbus.ObjectPath) error {
	if promptPath == "" || promptPath == secretPromptNone {
		return nil
	}
	matchOpts := []dbus.MatchOption{
		dbus.WithMatchObjectPath(promptPath),
		dbus.WithMatchInterface("org.freedesktop.Secret.Prompt"),
		dbus.WithMatchMember("Completed"),
	}
	if err := conn.AddMatchSignal(matchOpts...); err != nil {
		return err
	}
	defer func() { _ = conn.RemoveMatchSignal(matchOpts...) }()

	sigs := make(chan *dbus.Signal, 2)
	conn.Signal(sigs)
	defer conn.RemoveSignal(sigs)

	if err := ask(conn.Object(secretServiceBus, promptPath), "org.freedesktop.Secret.Prompt.Prompt", "").Err; err != nil {
		return err
	}

	timer := time.NewTimer(keyringAskWait)
	defer timer.Stop()
	for {
		select {
		case sig := <-sigs:
			if sig == nil || sig.Path != promptPath || !strings.HasSuffix(sig.Name, ".Completed") {
				continue
			}
			if len(sig.Body) < 1 {
				return errors.New("malformed secret service prompt signal")
			}
			if dismissed, _ := sig.Body[0].(bool); dismissed {
				return errors.New("secret service prompt dismissed")
			}
			return nil
		case <-timer.C:
			_ = ask(conn.Object(secretServiceBus, promptPath), "org.freedesktop.Secret.Prompt.Dismiss")
			return errors.New("secret service prompt timed out")
		}
	}
}

func unlockSecretObjects(conn *dbus.Conn, objs []dbus.ObjectPath) error {
	svc := conn.Object(secretServiceBus, secretServicePath)
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := ask(svc, "org.freedesktop.Secret.Service.Unlock", objs).Store(&unlocked, &prompt); err != nil {
		return err
	}
	return runSecretPrompt(conn, prompt)
}

func findSecretItems(conn *dbus.Conn) (unlocked, locked []dbus.ObjectPath, err error) {
	svc := conn.Object(secretServiceBus, secretServicePath)
	err = ask(svc, "org.freedesktop.Secret.Service.SearchItems", secretKeyAttrs).Store(&unlocked, &locked)
	return unlocked, locked, err
}

// defaultCollection is where new secrets go, or "" in a keyring that has not
// been set up.
func defaultCollection(conn *dbus.Conn) dbus.ObjectPath {
	svc := conn.Object(secretServiceBus, secretServicePath)
	var path dbus.ObjectPath
	if err := ask(svc, "org.freedesktop.Secret.Service.ReadAlias", "default").Store(&path); err != nil {
		return "/org/freedesktop/secrets/aliases/default"
	}
	if path == secretPromptNone {
		return ""
	}
	return path
}

func collectionLocked(conn *dbus.Conn, path dbus.ObjectPath) bool {
	if path == "" {
		return false
	}
	var locked dbus.Variant
	err := ask(conn.Object(secretServiceBus, path), "org.freedesktop.DBus.Properties.Get",
		"org.freedesktop.Secret.Collection", "Locked").Store(&locked)
	is, _ := locked.Value().(bool)
	return err == nil && is
}

func loadSecretServiceKey() ([]byte, error) {
	conn, err := sessionBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	sessionPath, err := openSecretServiceSession(conn)
	if err != nil {
		return nil, keyringError(err)
	}
	defer closeSecretServiceSession(conn, sessionPath)

	unlocked, locked, err := findSecretItems(conn)
	if err != nil {
		return nil, keyringError(err)
	}
	if len(unlocked)+len(locked) == 0 {
		// Some keyrings show nothing of what they hold until they are open.
		if path := defaultCollection(conn); collectionLocked(conn, path) {
			if err := unlockSecretObjects(conn, []dbus.ObjectPath{path}); err != nil {
				return nil, keyringError(err)
			}
			if unlocked, locked, err = findSecretItems(conn); err != nil {
				return nil, keyringError(err)
			}
		}
	}

	var itemPath dbus.ObjectPath
	switch {
	case len(unlocked) > 0:
		itemPath = unlocked[0]
	case len(locked) > 0:
		if err := unlockSecretObjects(conn, locked[:1]); err != nil {
			return nil, keyringError(err)
		}
		itemPath = locked[0]
	default:
		return nil, errKeyNotFound
	}

	var sec dbusSecret
	if err := ask(conn.Object(secretServiceBus, itemPath), "org.freedesktop.Secret.Item.GetSecret", sessionPath).Store(&sec); err != nil {
		return nil, keyringError(err)
	}
	return decodeHexKey(string(sec.Value))
}

func storeSecretServiceKey(key []byte) error {
	conn, err := sessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()

	sessionPath, err := openSecretServiceSession(conn)
	if err != nil {
		return keyringError(err)
	}
	defer closeSecretServiceSession(conn, sessionPath)

	colPath := defaultCollection(conn)
	if colPath == "" {
		return errors.New("the keyring has no default collection")
	}
	if err := unlockSecretObjects(conn, []dbus.ObjectPath{colPath}); err != nil {
		return keyringError(err)
	}

	props := map[string]dbus.Variant{
		"org.freedesktop.Secret.Item.Label":      dbus.MakeVariant(secretKeyLabel),
		"org.freedesktop.Secret.Item.Attributes": dbus.MakeVariant(secretKeyAttrs),
	}
	sec := dbusSecret{
		Session:     sessionPath,
		Parameters:  []byte{},
		Value:       []byte(hex.EncodeToString(key)),
		ContentType: "text/plain",
	}
	var itemPath, prompt dbus.ObjectPath
	if err := ask(conn.Object(secretServiceBus, colPath), "org.freedesktop.Secret.Collection.CreateItem", props, sec, true).Store(&itemPath, &prompt); err != nil {
		return keyringError(err)
	}
	if err := runSecretPrompt(conn, prompt); err != nil {
		return keyringError(err)
	}
	return nil
}

type kwalletEndpoint struct {
	bus  string
	path dbus.ObjectPath
}

var kwalletEndpoints = []kwalletEndpoint{
	{bus: "org.kde.kwalletd6", path: "/modules/kwalletd6"},
	{bus: "org.kde.kwalletd5", path: "/modules/kwalletd5"},
}

func openKWallet(conn *dbus.Conn) (dbus.BusObject, int32, error) {
	for _, ep := range kwalletEndpoints {
		obj := conn.Object(ep.bus, ep.path)
		var on bool
		if err := ask(obj, "org.kde.KWallet.isEnabled").Store(&on); err != nil || !on {
			continue
		}
		var walletName string
		if err := ask(obj, "org.kde.KWallet.networkWallet").Store(&walletName); err != nil || walletName == "" {
			continue
		}
		var handle int32
		if err := askFor(keyringAskWait, obj, "org.kde.KWallet.open", walletName, int64(0), kwalletAppID).Store(&handle); err != nil {
			return nil, -1, keyringError(err)
		}
		if handle < 0 {
			return nil, -1, fmt.Errorf("%w: KWallet was not opened", ErrLocked)
		}
		return obj, handle, nil
	}
	return nil, -1, errKeyringUnavailable
}

func loadKWalletKey() ([]byte, error) {
	conn, err := sessionBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	obj, handle, err := openKWallet(conn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ask(obj, "org.kde.KWallet.close", handle, false, kwalletAppID).Err }()

	var has bool
	if err := ask(obj, "org.kde.KWallet.hasEntry", handle, kwalletFolder, kwalletEntryKey, kwalletAppID).Store(&has); err != nil {
		return nil, keyringError(err)
	}
	if !has {
		return nil, errKeyNotFound
	}
	var val string
	if err := ask(obj, "org.kde.KWallet.readPassword", handle, kwalletFolder, kwalletEntryKey, kwalletAppID).Store(&val); err != nil {
		return nil, keyringError(err)
	}
	return decodeHexKey(val)
}

func storeKWalletKey(key []byte) error {
	conn, err := sessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()

	obj, handle, err := openKWallet(conn)
	if err != nil {
		return err
	}
	defer func() { _ = ask(obj, "org.kde.KWallet.close", handle, false, kwalletAppID).Err }()

	var rc int32
	if err := ask(obj, "org.kde.KWallet.writePassword", handle, kwalletFolder, kwalletEntryKey, hex.EncodeToString(key), kwalletAppID).Store(&rc); err != nil || rc != 0 {
		return fmt.Errorf("%w: kwallet write failed (%v, rc=%d)", errKeyringUnavailable, err, rc)
	}
	return nil
}
