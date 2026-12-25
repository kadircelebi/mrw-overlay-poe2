//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps the tests away from the real home folder and keyring.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "app-test")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		_ = os.Setenv(name, home)
	}
	_ = os.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(home, "no-bus"))
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
