//go:build linux

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartupXDGAutostart(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)

	st, err := Startup(nil)
	if err != nil {
		t.Fatalf("initial Startup(nil) err: %v", err)
	}
	if st.Enabled || !st.CanChange || st.State != "disabled" {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	enable := true
	st, err = Startup(&enable)
	if err != nil {
		t.Fatalf("Startup(true) err: %v", err)
	}
	if !st.Enabled || st.State != "enabled" {
		t.Fatalf("expected enabled after Startup(true), got %+v", st)
	}
	desktopPath := filepath.Join(cfgDir, "autostart", "mrw-overlay-poe2.desktop")
	if _, err := os.Stat(desktopPath); err != nil {
		t.Fatalf("expected desktop entry at %s: %v", desktopPath, err)
	}

	disable := false
	st, err = Startup(&disable)
	if err != nil {
		t.Fatalf("Startup(false) err: %v", err)
	}
	if st.Enabled || st.State != "disabled" {
		t.Fatalf("expected disabled after Startup(false), got %+v", st)
	}
	if _, err := os.Stat(desktopPath); !os.IsNotExist(err) {
		t.Fatalf("expected desktop entry removed, stat err = %v", err)
	}
}
