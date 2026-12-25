//go:build linux

package app

import "os"

// configureDisplayBackend selects X11/XWayland for GTK4 and Wails global
// shortcuts when DISPLAY is available. Using X11/XWayland hotkeys (XGrabKey)
// avoids the KDE/Wayland GlobalShortcuts portal confirmation dialog on every
// launch while keeping XWayland surfaces (always-on-top, exact positioning,
// XFixes click-through). Set MRW_WAYLAND_PORTAL_HOTKEYS=1 to keep the Wayland
// GlobalShortcuts portal instead.
func configureDisplayBackend() {
	if os.Getenv("DISPLAY") == "" {
		return
	}
	if os.Getenv("GDK_BACKEND") == "" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	if os.Getenv("MRW_WAYLAND_PORTAL_HOTKEYS") != "1" {
		_ = os.Setenv("XDG_SESSION_TYPE", "x11")
	}
}
