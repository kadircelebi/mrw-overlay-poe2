//go:build linux

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func autostartPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "autostart", "mrw-overlay-poe2.desktop"), nil
}

// Startup reports or toggles the XDG autostart desktop entry for this app.
func Startup(change *bool) (StartupStatus, error) {
	path, err := autostartPath()
	if err != nil {
		return StartupStatus{State: "unsupported"}, err
	}
	if change != nil {
		if *change {
			exe, err := os.Executable()
			if err != nil {
				return StartupStatus{State: "error"}, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return StartupStatus{State: "error"}, err
			}
			entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=MrW Overlay for POE 2\nExec=%q\nX-GNOME-Autostart-enabled=true\n", strings.TrimSpace(exe))
			if err := os.WriteFile(path, []byte(entry), 0o644); err != nil {
				return StartupStatus{State: "error"}, err
			}
		} else {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return StartupStatus{State: "error"}, err
			}
		}
	}
	_, statErr := os.Stat(path)
	enabled := statErr == nil
	state := "disabled"
	if enabled {
		state = "enabled"
	}
	return StartupStatus{Enabled: enabled, CanChange: true, State: state}, nil
}

// OpenStartupSettings opens the user's XDG autostart directory.
func OpenStartupSettings() error {
	path, err := autostartPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0o755)
	return exec.Command("xdg-open", dir).Start()
}
