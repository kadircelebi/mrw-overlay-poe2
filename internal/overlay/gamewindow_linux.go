//go:build linux && cgo

package overlay

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var initialSessionType = strings.ToLower(os.Getenv("XDG_SESSION_TYPE"))

// isWaylandDesktop reports whether the real desktop session is Wayland,
// independent of XDG_SESSION_TYPE overrides used to select X11/XWayland
// hotkeys. Used for /dev/uinput pointer movement and Wayland screen capture.
func isWaylandDesktop() bool {
	switch initialSessionType {
	case "wayland":
		return true
	case "x11":
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

// PersistentGlobalShortcuts reports whether Wails is using Wayland's XDG
// GlobalShortcuts portal (where dynamic rebinding on every Alt-Tab or Escape
// press triggers repeated portal interactions).
func PersistentGlobalShortcuts() bool {
	switch strings.ToLower(os.Getenv("XDG_SESSION_TYPE")) {
	case "wayland":
		return true
	case "x11":
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

var warmupLinuxInputOnce sync.Once

func warmupLinuxInput() {
	warmupLinuxInputOnce.Do(func() {
		go func() {
			startClipboardWatcher()
			_, _ = getUinputKeyboard()
			if isWaylandDesktop() {
				sw, sh := 0, 0
				if wa, ok := x11WorkArea(); ok {
					sw, sh = wa.Dx(), wa.Dy()
				}
				_, _ = getUinputPointer(sw, sh)
			}
		}()
	})
}

// RegisterWindow binds a GTK4 window handle to its underlying X11 window and
// optionally applies XFixes click-through input shaping, overlay stacking,
// and GTK4 CSS transparency. Must be called on the UI thread.
func RegisterWindow(hwnd uintptr, clickThrough, alwaysOnTop, transparent bool) {
	warmupLinuxInput()
	x11RegisterGtkWindow(hwnd, clickThrough, alwaysOnTop, transparent)
}

// SyncWindowSize updates GTK4's requested/default size so the WebKitWebView
// expands to match X11 ConfigureWindow resizes. Must be called on the UI thread.
func SyncWindowSize(hwnd uintptr, width, height int) {
	x11SyncGtkWindowSize(hwnd, width, height)
}

// SetClickThrough toggles XFixes click-through input shaping on hwnd so
// overlay boxes can accept mouse clicks while being positioned/dragged.
func SetClickThrough(hwnd uintptr, clickThrough bool) {
	if hwnd == 0 {
		return
	}
	winMapMu.Lock()
	gtkClickThrough[hwnd] = clickThrough
	xid := gtkToXid[hwnd]
	winMapMu.Unlock()
	if xid != 0 {
		x11SetClickThrough(xid, clickThrough)
	}
}

type linuxGameCache struct {
	game bool
	at   time.Time
}

const linuxGameCacheFor = 5 * time.Second

var (
	linuxGameMu    sync.Mutex
	linuxGameWins  = map[uintptr]linuxGameCache{}
	reSteamVDFPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)
)

// ForegroundWindow returns the currently focused window handle: the registered
// GtkWindow* for our own windows (matching Wails' NativeWindow()) or the X11
// window ID for external windows.
func ForegroundWindow() uintptr {
	xid := x11ActiveWindow()
	if xid == 0 {
		return 0
	}
	winMapMu.RLock()
	gtkPtr, ok := xidToGtk[xid]
	winMapMu.RUnlock()
	if ok && gtkPtr != 0 {
		return gtkPtr
	}
	return uintptr(xid)
}

// WindowPID returns the process ID that owns hwnd, or 0.
func WindowPID(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	winMapMu.RLock()
	xid, isGtk := gtkToXid[hwnd]
	winMapMu.RUnlock()
	if isGtk {
		if pid := x11WindowPID(xid); pid != 0 {
			return pid
		}
		return uint32(os.Getpid())
	}
	return x11WindowPID(uint32(hwnd))
}

// IsGameWindow reports whether hwnd belongs to Path of Exile 2 (Steam/Proton,
// Flatpak Steam, Lutris, Heroic, Bottles, or standalone Wine).
func IsGameWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	winMapMu.RLock()
	_, isOwn := gtkToXid[hwnd]
	winMapMu.RUnlock()
	if isOwn {
		return false
	}

	linuxGameMu.Lock()
	if c, ok := linuxGameWins[hwnd]; ok && time.Since(c.at) < linuxGameCacheFor {
		linuxGameMu.Unlock()
		return c.game
	}
	linuxGameMu.Unlock()

	xid := uint32(hwnd)
	resName, resClass := x11WindowClass(xid)
	steamGameID := x11WindowSteamGame(xid)
	pid := x11WindowPID(xid)
	args := readProcCmdlineArgs(pid)
	matched := isGameWindowMatch(resName, resClass, steamGameID, args)

	linuxGameMu.Lock()
	linuxGameWins[hwnd] = linuxGameCache{game: matched, at: time.Now()}
	linuxGameMu.Unlock()
	return matched
}

const steamAppIDPoE2 uint32 = 2694490

func isGameWindowMatch(resName, resClass string, steamGameID uint32, cmdlineArgs []string) bool {
	if steamGameID == steamAppIDPoE2 {
		return true
	}
	for _, s := range []string{resName, resClass} {
		low := strings.ToLower(strings.TrimSpace(s))
		if low == "steam_app_2694490" || isGameExeName(low) {
			return true
		}
	}
	return hasGameExeArg(cmdlineArgs)
}

func isGameExeName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" || strings.ContainsAny(low, `/\ `) {
		return false
	}
	return strings.HasPrefix(low, "pathofexile") && strings.HasSuffix(low, ".exe")
}

func exeBaseName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.Contains(s, "://") {
		return ""
	}
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return strings.ToLower(s)
}

func isWineOrSteamRunner(base string) bool {
	switch base {
	case "wine", "wine64", "wine-preloader", "wine64-preloader", "steam.exe":
		return true
	}
	return false
}

func hasGameExeArg(args []string) bool {
	if len(args) == 0 {
		return false
	}
	first := exeBaseName(args[0])
	if isGameExeName(first) {
		return true
	}
	if !isWineOrSteamRunner(first) {
		return false
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		if isGameExeName(exeBaseName(arg)) {
			return true
		}
	}
	return false
}

func readProcCmdlineArgs(pid uint32) []string {
	if pid == 0 {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join("/proc", itoa(pid), "cmdline"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var args []string
	for _, part := range bytes.Split(raw, []byte{0}) {
		if len(part) > 0 {
			args = append(args, string(part))
		}
	}
	return args
}

func readProcEnviron(pid uint32) map[string]string {
	out := map[string]string{}
	if pid == 0 {
		return out
	}
	raw, err := os.ReadFile(filepath.Join("/proc", itoa(pid), "environ"))
	if err != nil {
		return out
	}
	for _, entry := range bytes.Split(raw, []byte{0}) {
		k, v, ok := strings.Cut(string(entry), "=")
		if ok {
			out[k] = v
		}
	}
	return out
}

func itoa(v uint32) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// GameLogPath locates Client.txt for the running Path of Exile 2 process.
func GameLogPath(hwnd uintptr) string {
	if custom := strings.TrimSpace(os.Getenv("POE2_CLIENT_LOG")); custom != "" {
		return custom
	}
	if gameDir := strings.TrimSpace(os.Getenv("POE2_GAME_DIR")); gameDir != "" {
		return filepath.Join(gameDir, "logs", "Client.txt")
	}

	pid := WindowPID(hwnd)
	if pid != 0 {
		args := readProcCmdlineArgs(pid)
		env := readProcEnviron(pid)
		if p := clientLogFromProc(args, env["WINEPREFIX"]); p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		if cwd, err := os.Readlink(filepath.Join("/proc", itoa(pid), "cwd")); err == nil && cwd != "" {
			candidate := filepath.Join(cwd, "logs", "Client.txt")
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
		}
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p := findSteamClientLog(home); p != "" {
			return p
		}
	}
	return ""
}

func clientLogFromProc(args []string, winePrefix string) string {
	for _, tok := range args {
		low := strings.ToLower(tok)
		if !strings.Contains(low, "pathofexile") || !strings.HasSuffix(low, ".exe") {
			continue
		}
		unixExe := winePathToUnix(tok, winePrefix)
		if unixExe == "" {
			continue
		}
		return filepath.Join(filepath.Dir(unixExe), "logs", "Client.txt")
	}
	return ""
}

func winePathToUnix(winPath, winePrefix string) string {
	p := strings.TrimSpace(winPath)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, `\`, `/`)
	if len(p) >= 2 && p[1] == ':' {
		drive := strings.ToLower(p[:1])
		rest := strings.TrimPrefix(p[2:], "/")
		if drive == "z" {
			return "/" + rest
		}
		if winePrefix != "" {
			return filepath.Join(winePrefix, "drive_"+drive, filepath.FromSlash(rest))
		}
		return ""
	}
	if strings.HasPrefix(p, "/") {
		return p
	}
	return ""
}

func findSteamClientLog(home string) string {
	steamRoots := []string{
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
	}
	var libs []string
	seen := map[string]bool{}
	addLib := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || seen[p] {
			return
		}
		seen[p] = true
		libs = append(libs, p)
	}
	for _, root := range steamRoots {
		addLib(root)
		raw, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, m := range reSteamVDFPath.FindAllStringSubmatch(string(raw), -1) {
			if len(m) > 1 {
				addLib(strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
	}
	for _, lib := range libs {
		candidate := filepath.Join(lib, "steamapps", "common", "Path of Exile 2", "logs", "Client.txt")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func gameWindow() uint32 {
	if fg := x11ActiveWindow(); fg != 0 && x11WindowVisible(fg) && IsGameWindow(uintptr(fg)) {
		return fg
	}
	var best uint32
	var bestArea int64
	for _, xid := range x11ClientList() {
		if !x11WindowVisible(xid) || !IsGameWindow(uintptr(xid)) {
			continue
		}
		if r, ok := x11WindowRect(xid); ok {
			if area := int64(r.Dx()) * int64(r.Dy()); area > bestArea {
				best, bestArea = xid, area
			}
		}
	}
	return best
}

// GameCenter returns the screen centre of the game window.
func GameCenter() (int, int, bool) {
	g := gameWindow()
	if g == 0 {
		return 0, 0, false
	}
	r, ok := x11WindowRect(g)
	if !ok {
		return 0, 0, false
	}
	return r.Min.X + r.Dx()/2, r.Min.Y + r.Dy()/2, true
}

// GameSize returns the size of the game window.
func GameSize() (int, int, bool) {
	g := gameWindow()
	if g == 0 {
		return 0, 0, false
	}
	r, ok := x11WindowRect(g)
	if !ok {
		return 0, 0, false
	}
	return r.Dx(), r.Dy(), true
}

// GameClient returns the game's client area on the screen.
func GameClient() (image.Rectangle, bool) {
	g := gameWindow()
	if g == 0 {
		return image.Rectangle{}, false
	}
	return x11WindowRect(g)
}

// WindowRect returns a window's place on the screen.
func WindowRect(hwnd uintptr) (image.Rectangle, bool) {
	return x11WindowRect(resolveXid(hwnd))
}

func linuxBounds() (image.Rectangle, bool) {
	if r, ok := GameClient(); ok {
		return r, true
	}
	return x11WorkArea()
}

func shiftRect(r image.Rectangle, b image.Rectangle) image.Rectangle {
	w, h := r.Dx(), r.Dy()
	x, y := r.Min.X, r.Min.Y
	switch {
	case w > b.Dx() || x < b.Min.X:
		x = b.Min.X
	case x+w > b.Max.X:
		x = b.Max.X - w
	}
	switch {
	case h > b.Dy() || y < b.Min.Y:
		y = b.Min.Y
	case y+h > b.Max.Y:
		y = b.Max.Y - h
	}
	return image.Rect(x, y, x+w, y+h)
}

// PlaceInGame moves hwnd inside the game window (centred when center is set)
// and shrinks it when the game window is smaller than it.
func PlaceInGame(hwnd uintptr, center bool) {
	xid := resolveXid(hwnd)
	if xid == 0 {
		return
	}
	r, ok := x11WindowRect(xid)
	if !ok {
		return
	}
	b, ok := linuxBounds()
	if !ok {
		return
	}
	w, h := min(r.Dx(), b.Dx()), min(r.Dy(), b.Dy())
	x, y := r.Min.X, r.Min.Y
	if center {
		x = b.Min.X + (b.Dx()-w)/2
		y = b.Min.Y + (b.Dy()-h)/2
	}
	target := shiftRect(image.Rect(x, y, x+w, y+h), b)
	x11MoveResize(xid, target)
}

// Confine is a no-op on Linux: GTK/WM handles window dragging directly.
func Confine(uintptr) {}

// FocusGame gives keyboard focus back to the game so synthesized shortcuts
// reach it instead of our own window.
func FocusGame() (switched, ok bool) {
	g := gameWindow()
	if g == 0 {
		return false, false
	}
	if x11ActiveWindow() == g {
		return false, true
	}
	x11ActivateWindow(g)
	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		if x11ActiveWindow() == g {
			time.Sleep(80 * time.Millisecond)
			return true, true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true, false
}

// ShowQuietly shows hwnd above other windows without stealing focus.
func ShowQuietly(hwnd uintptr) {
	xid := resolveXid(hwnd)
	if xid != 0 {
		x11ShowWindow(xid, true)
	}
}

// BringToFront raises and activates a window on X11/XWayland, applying
// _NET_WM_STATE_ABOVE only when the window was registered as always-on-top.
func BringToFront(hwnd uintptr) {
	xid := resolveXid(hwnd)
	if xid == 0 {
		return
	}
	x11ShowWindow(xid, isRegisteredAlwaysOnTop(hwnd))
	x11ActivateWindow(xid)
}

// WindowVisible reports whether hwnd is mapped and viewable on screen.
func WindowVisible(hwnd uintptr) bool {
	return x11WindowVisible(resolveXid(hwnd))
}

// ShowOver lays hwnd over screen rectangle r above other windows.
func ShowOver(hwnd uintptr, r image.Rectangle) {
	xid := resolveXid(hwnd)
	if xid == 0 || r.Empty() {
		return
	}
	x11MoveResize(xid, r)
	x11ShowWindow(xid, true)
}

// MoveTo moves hwnd to screen rectangle r without showing or restacking it.
func MoveTo(hwnd uintptr, r image.Rectangle) {
	xid := resolveXid(hwnd)
	if xid == 0 || r.Empty() {
		return
	}
	x11MoveResize(xid, r)
}

// KeepSeeThrough is a no-op on Linux.
func KeepSeeThrough(uintptr) bool { return false }

// Popup is a no-op on Linux (Wails frameless GTK windows already have no caption).
func Popup(uintptr) {}
