//go:build linux && cgo

package overlay

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/jezek/xgb/xproto"
)

var portalSeq atomic.Uint64

// MoveCursor moves the pointer to screen pixel (x, y). On Wayland it uses a
// virtual /dev/uinput absolute pointer (which compositors honour even when the
// app does not hold focus) and falls back to xproto.WarpPointer.
func MoveCursor(x, y int) bool {
	if isWaylandDesktop() {
		sw, sh := 0, 0
		if wa, ok := x11WorkArea(); ok {
			sw, sh = wa.Dx(), wa.Dy()
		} else if gc, ok := GameClient(); ok {
			sw, sh = gc.Max.X, gc.Max.Y
		}
		if movePointerAbs(x, y, sw, sh) == nil {
			return true
		}
	}
	cl := getX11()
	if cl != nil && xproto.WarpPointerChecked(cl.conn, xproto.WindowNone, cl.root, 0, 0, 0, 0, int16(x), int16(y)).Check() == nil {
		return true
	}
	return movePointerAbs(x, y, 0, 0) == nil
}

// ExcludeFromCapture is a no-op on Linux: X11/Wayland do not provide a
// per-window display affinity API equivalent to SetWindowDisplayAffinity.
func ExcludeFromCapture(uintptr, bool) bool { return false }

// CaptureGameClient captures the game's client area as RGBA and returns its
// screen rectangle.
func CaptureGameClient() (*image.RGBA, image.Rectangle, error) {
	area, ok := GameClient()
	if !ok || area.Empty() {
		return nil, image.Rectangle{}, errors.New("game window not found")
	}
	img, err := CaptureScreenRect(area)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	return img, area, nil
}

// CaptureScreenRect captures screen rectangle r as RGBA.
// It first reads directly from the game's X11/XWayland window (~25ms in memory,
// zero disk/PNG files, excludes overlays). On pure X11 it can also read from
// the root window, falling back to grim/spectacle/gnome-screenshot/scrot/Portal.
func CaptureScreenRect(r image.Rectangle) (*image.RGBA, error) {
	if r.Empty() {
		return nil, errors.New("empty area")
	}
	if g := gameWindow(); g != 0 {
		if client, ok := x11WindowRect(g); ok && r.In(client) {
			local := r.Sub(client.Min)
			if img, err := captureX11WindowRect(xproto.Window(g), local); err == nil {
				return img, nil
			}
		}
	}
	if !isWaylandDesktop() {
		if cl := getX11(); cl != nil {
			if img, err := captureX11WindowRect(cl.root, r); err == nil {
				return img, nil
			}
		}
	}
	if img, err := captureWaylandOrTool(r); err == nil {
		return img, nil
	} else if isWaylandDesktop() {
		if cl := getX11(); cl != nil {
			if ximg, xerr := captureX11WindowRect(cl.root, r); xerr == nil {
				return ximg, nil
			}
		}
		return nil, err
	}
	return nil, errors.New("screen capture failed (install grim, spectacle, gnome-screenshot, or scrot)")
}

func captureX11WindowRect(win xproto.Window, r image.Rectangle) (*image.RGBA, error) {
	cl := getX11()
	if cl == nil {
		return nil, errors.New("x11 connection unavailable")
	}
	rep, err := xproto.GetImage(
		cl.conn,
		xproto.ImageFormatZPixmap,
		xproto.Drawable(win),
		int16(r.Min.X),
		int16(r.Min.Y),
		uint16(r.Dx()),
		uint16(r.Dy()),
		0xffffffff,
	).Reply()
	if err != nil || rep == nil || len(rep.Data) < r.Dx()*r.Dy()*4 {
		if err == nil {
			err = errors.New("x11 GetImage returned incomplete data")
		}
		return nil, err
	}
	w, h := r.Dx(), r.Dy()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	src := rep.Data
	for i := 0; i+3 < len(src) && i+3 < len(img.Pix); i += 4 {
		// ZPixmap 32bpp is BGRX on little-endian X11.
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img, nil
}

func captureWaylandOrTool(r image.Rectangle) (*image.RGBA, error) {
	if _, err := exec.LookPath("grim"); err == nil {
		geom := fmt.Sprintf("%d,%d %dx%d", r.Min.X, r.Min.Y, r.Dx(), r.Dy())
		cmd := exec.Command("grim", "-g", geom, "-")
		if out, err := cmd.Output(); err == nil {
			if src, err := png.Decode(bytes.NewReader(out)); err == nil {
				return cropToRGBA(src, src.Bounds()), nil
			}
		}
	}

	type shotTool struct {
		bin  string
		args func(tmp string) []string
	}
	tools := []shotTool{
		{bin: "spectacle", args: func(tmp string) []string { return []string{"-b", "-n", "-o", tmp} }},
		{bin: "gnome-screenshot", args: func(tmp string) []string { return []string{"-f", tmp} }},
		{bin: "scrot", args: func(tmp string) []string { return []string{"-o", tmp} }},
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool.bin); err != nil {
			continue
		}
		if img, err := captureWithScreenshotTool(tool.bin, tool.args, r); err == nil {
			return img, nil
		}
	}

	return capturePortalScreenshot(r)
}

func privateShotBaseDir() (string, error) {
	if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" && filepath.IsAbs(runtimeDir) {
		if fi, err := os.Stat(runtimeDir); err == nil && fi.IsDir() {
			base := filepath.Join(runtimeDir, "mrw-overlay-poe2", "shots")
			if err := os.MkdirAll(base, 0o700); err == nil {
				_ = os.Chmod(base, 0o700)
				return base, nil
			}
		}
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		base := filepath.Join(cacheDir, "PoE2Filtre", "shots")
		if err := os.MkdirAll(base, 0o700); err == nil {
			_ = os.Chmod(base, 0o700)
			return base, nil
		}
	}
	return "", errors.New("no private user directory available for temporary screenshots")
}

func createPrivateShotDir() (string, error) {
	base, err := privateShotBaseDir()
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "shot-*")
}

func captureWithScreenshotTool(bin string, args func(tmp string) []string, r image.Rectangle) (*image.RGBA, error) {
	tmpDir, err := createPrivateShotDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tmp := filepath.Join(tmpDir, "shot.png")
	if err := exec.Command(bin, args(tmp)...).Run(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(tmp)
	if err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return cropToRGBA(src, r), nil
}

const (
	// portalWait is how long a capture waits for the portal's picture.
	portalWait = 5 * time.Second
	// portalLateWait is how long a picture that did not come in time is still
	// waited for, to remove it: the desktop may be asking the player first.
	portalLateWait = 2 * time.Minute
)

// portalShot is the portal's answer: where it saved the picture.
type portalShot struct {
	uri string
	err error
}

func capturePortalScreenshot(r image.Rectangle) (*image.RGBA, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	token := fmt.Sprintf("mrw_shot_%d", portalSeq.Add(1))
	reqPath := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)

	sigs := make(chan *dbus.Signal, 4)
	conn.Signal(sigs)
	_ = conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response"),
	)

	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"interactive":  dbus.MakeVariant(false),
	}
	var handle dbus.ObjectPath
	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	if err := obj.Call("org.freedesktop.portal.Screenshot.Screenshot", 0, "", opts).Store(&handle); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if handle != "" {
		reqPath = handle
	}

	answer := make(chan portalShot, 1)
	go func() {
		defer conn.Close()
		uri, err := waitPortalShot(sigs, reqPath, portalWait+portalLateWait)
		if errors.Is(err, errPortalSilent) {
			_ = conn.Object("org.freedesktop.portal.Desktop", reqPath).Call("org.freedesktop.portal.Request.Close", 0).Err
		}
		answer <- portalShot{uri, err}
	}()
	return takePortalShot(answer, portalWait, r)
}

// takePortalShot reads the picture when it comes within wait. One that comes
// later is only removed.
func takePortalShot(answer <-chan portalShot, wait time.Duration, r image.Rectangle) (*image.RGBA, error) {
	select {
	case shot := <-answer:
		if shot.err != nil {
			return nil, shot.err
		}
		return readAndRemovePortalScreenshot(shot.uri, r)
	case <-time.After(wait):
		go func() {
			if shot := <-answer; shot.err == nil {
				removePortalScreenshot(shot.uri)
			}
		}()
		return nil, errPortalSilent
	}
}

var errPortalSilent = errors.New("timed out waiting for portal screenshot")

// waitPortalShot waits for the answer to the request at reqPath.
func waitPortalShot(sigs <-chan *dbus.Signal, reqPath dbus.ObjectPath, wait time.Duration) (string, error) {
	deadline := time.After(wait)
	for {
		select {
		case sig, open := <-sigs:
			if !open {
				return "", errors.New("portal connection closed")
			}
			if sig == nil || sig.Path != reqPath || !strings.HasSuffix(sig.Name, ".Response") {
				continue
			}
			if len(sig.Body) < 2 {
				return "", errors.New("portal screenshot returned malformed response")
			}
			code, _ := sig.Body[0].(uint32)
			if code != 0 {
				return "", fmt.Errorf("portal screenshot refused (code %d)", code)
			}
			results, _ := sig.Body[1].(map[string]dbus.Variant)
			uriVar, ok := results["uri"]
			if !ok {
				return "", errors.New("portal screenshot returned no uri")
			}
			uri, _ := uriVar.Value().(string)
			return uri, nil
		case <-deadline:
			return "", errPortalSilent
		}
	}
}

// portalScreenshotPath is the file a portal answer names, or "".
func portalScreenshotPath(uriStr string) string {
	u, err := url.Parse(uriStr)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	return u.Path
}

func removePortalScreenshot(uriStr string) {
	if path := portalScreenshotPath(uriStr); path != "" {
		_ = os.Remove(path)
	}
}

func readAndRemovePortalScreenshot(uriStr string, r image.Rectangle) (*image.RGBA, error) {
	path := portalScreenshotPath(uriStr)
	if path == "" {
		return nil, fmt.Errorf("unsupported portal screenshot uri: %q", uriStr)
	}
	defer os.Remove(path)

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return cropToRGBA(src, r), nil
}

func cropToRGBA(src image.Image, r image.Rectangle) *image.RGBA {
	bounds := r.Intersect(src.Bounds())
	if bounds.Empty() {
		bounds = src.Bounds()
	}
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)
	return dst
}
