//go:build linux && cgo

package overlay

/*
#cgo pkg-config: gtk4
#include <stdint.h>
#include <gtk/gtk.h>
#include <gdk/x11/gdkx.h>

extern void goOnGtkWindowMapped(uintptr_t gtkWinPtr, uint32_t xid, gboolean clickThrough, gboolean alwaysOnTop);
extern void goOnGtkWindowDestroyed(uintptr_t gtkWinPtr);

static uint32_t mrw_gtk_window_xid(uintptr_t gtkWinPtr) {
	if (gtkWinPtr == 0) {
		return 0;
	}
	GtkWidget *widget = GTK_WIDGET((void *)gtkWinPtr);
	if (!GTK_IS_NATIVE(widget)) {
		return 0;
	}
	GdkSurface *surf = gtk_native_get_surface(GTK_NATIVE(widget));
	if (surf == NULL || !GDK_IS_X11_SURFACE(surf)) {
		return 0;
	}
	G_GNUC_BEGIN_IGNORE_DEPRECATIONS
	uint32_t xid = (uint32_t)gdk_x11_surface_get_xid(surf);
	G_GNUC_END_IGNORE_DEPRECATIONS
	return xid;
}

static void mrw_on_gtk_map(GtkWidget *widget, gpointer user_data) {
	(void)user_data;
	uintptr_t ptr = (uintptr_t)widget;
	uint32_t xid = mrw_gtk_window_xid(ptr);
	if (xid == 0) {
		return;
	}
	gboolean clickThrough = g_object_get_data(G_OBJECT(widget), "mrw-click-through") != NULL;
	gboolean alwaysOnTop = g_object_get_data(G_OBJECT(widget), "mrw-always-on-top") != NULL;
	goOnGtkWindowMapped(ptr, xid, clickThrough, alwaysOnTop);
}

static void mrw_on_gtk_destroy(GtkWidget *widget, gpointer user_data) {
	(void)user_data;
	goOnGtkWindowDestroyed((uintptr_t)widget);
}

static void mrw_ensure_transparent_css(GdkDisplay *display) {
	static gboolean registered = FALSE;
	if (registered || display == NULL) {
		return;
	}
	registered = TRUE;
	GtkCssProvider *provider = gtk_css_provider_new();
	gtk_css_provider_load_from_string(provider,
		"window.mrw-transparent,\n"
		"window.mrw-transparent > box,\n"
		"window.mrw-transparent > overlay,\n"
		"window.mrw-transparent box {\n"
		"  background-color: transparent;\n"
		"  background-image: none;\n"
		"  box-shadow: none;\n"
		"  border: none;\n"
		"}\n");
	gtk_style_context_add_provider_for_display(
		display,
		GTK_STYLE_PROVIDER(provider),
		GTK_STYLE_PROVIDER_PRIORITY_APPLICATION + 1);
	g_object_unref(provider);
}

static void mrw_connect_gtk_map(uintptr_t gtkWinPtr, gboolean clickThrough, gboolean alwaysOnTop, gboolean transparent) {
	if (gtkWinPtr == 0) {
		return;
	}
	GtkWidget *widget = GTK_WIDGET((void *)gtkWinPtr);
	g_object_set_data(G_OBJECT(widget), "mrw-click-through", clickThrough ? GINT_TO_POINTER(1) : NULL);
	g_object_set_data(G_OBJECT(widget), "mrw-always-on-top", alwaysOnTop ? GINT_TO_POINTER(1) : NULL);
	if (transparent) {
		mrw_ensure_transparent_css(gtk_widget_get_display(widget));
		gtk_widget_add_css_class(widget, "mrw-transparent");
	}
	if (g_object_get_data(G_OBJECT(widget), "mrw-map-connected") != NULL) {
		return;
	}
	g_object_set_data(G_OBJECT(widget), "mrw-map-connected", GINT_TO_POINTER(1));
	g_signal_connect(widget, "map", G_CALLBACK(mrw_on_gtk_map), NULL);
	g_signal_connect(widget, "destroy", G_CALLBACK(mrw_on_gtk_destroy), NULL);
}

static void mrw_gtk_window_set_size(uintptr_t gtkWinPtr, int width, int height) {
	if (gtkWinPtr == 0 || width <= 0 || height <= 0) {
		return;
	}
	GtkWidget *widget = GTK_WIDGET((void *)gtkWinPtr);
	if (!GTK_IS_WINDOW(widget)) {
		return;
	}
	gtk_widget_set_size_request(widget, width, height);
	gtk_window_set_default_size(GTK_WINDOW(widget), width, height);
}
*/
import "C"

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type x11Client struct {
	conn   *xgb.Conn
	root   xproto.Window
	screen *xproto.ScreenInfo

	hasXFixes bool
	hasShape  bool
	hasXTest  bool

	atomActiveWindow        xproto.Atom
	atomClientList          xproto.Atom
	atomWmPID               xproto.Atom
	atomWmState             xproto.Atom
	atomWmStateAbove        xproto.Atom
	atomWmStateSkipTB       xproto.Atom
	atomWmStateSkipPgr      xproto.Atom
	atomWmWindowType        xproto.Atom
	atomWmWindowTypeUtility xproto.Atom
	atomWorkArea            xproto.Atom
	atomClipboard           xproto.Atom
	atomSteamGame           xproto.Atom

	keysymMu  sync.Mutex
	keysymMap map[uint32][]xproto.Keycode
}

var (
	x11ClientOnce sync.Once
	x11Inst       *x11Client

	x11ClipOnce   sync.Once
	clipReadyOnce sync.Once
	clipReadyCh   = make(chan struct{})
	clipboardSeq  atomic.Uint32

	winMapMu        sync.RWMutex
	gtkToXid        = map[uintptr]uint32{}
	xidToGtk        = map[uint32]uintptr{}
	gtkAlwaysOnTop  = map[uintptr]bool{}
	gtkClickThrough = map[uintptr]bool{}
)

//export goOnGtkWindowMapped
func goOnGtkWindowMapped(gtkWinPtr C.uintptr_t, xid C.uint32_t, clickThrough, alwaysOnTop C.gboolean) {
	id := uint32(xid)
	ct := trackWindow(uintptr(gtkWinPtr), id, clickThrough != 0, alwaysOnTop != 0)
	if ct || alwaysOnTop != 0 {
		go x11ApplyOverlayProps(id, ct, alwaysOnTop != 0)
	}
}

//export goOnGtkWindowDestroyed
func goOnGtkWindowDestroyed(gtkWinPtr C.uintptr_t) { forgetWindow(uintptr(gtkWinPtr)) }

// trackWindow notes the X11 window behind a GTK window, and returns whether it
// lets clicks through: as SetClickThrough last set it, or else as it was made.
func trackWindow(ptr uintptr, xid uint32, clickThrough, alwaysOnTop bool) bool {
	winMapMu.Lock()
	defer winMapMu.Unlock()
	if old, ok := gtkToXid[ptr]; ok && old != xid {
		delete(xidToGtk, old)
	}
	gtkToXid[ptr] = xid
	xidToGtk[xid] = ptr
	gtkAlwaysOnTop[ptr] = alwaysOnTop
	if set, ok := gtkClickThrough[ptr]; ok {
		return set
	}
	gtkClickThrough[ptr] = clickThrough
	return clickThrough
}

// forgetWindow drops a window that is gone: GTK may give its address to the
// next one, which would otherwise let clicks through as this one did.
func forgetWindow(ptr uintptr) {
	winMapMu.Lock()
	defer winMapMu.Unlock()
	delete(xidToGtk, gtkToXid[ptr])
	delete(gtkToXid, ptr)
	delete(gtkAlwaysOnTop, ptr)
	delete(gtkClickThrough, ptr)
}

func internAtom(c *xgb.Conn, name string) xproto.Atom {
	reply, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
	if err != nil || reply == nil {
		return 0
	}
	return reply.Atom
}

func getX11() *x11Client {
	x11ClientOnce.Do(func() {
		conn, err := xgb.NewConn()
		if err != nil {
			return
		}
		setup := xproto.Setup(conn)
		if setup == nil || len(setup.Roots) == 0 {
			conn.Close()
			return
		}
		scr := setup.DefaultScreen(conn)
		cl := &x11Client{
			conn:                    conn,
			root:                    scr.Root,
			screen:                  scr,
			hasXFixes:               xfixes.Init(conn) == nil,
			hasShape:                shape.Init(conn) == nil,
			hasXTest:                xtest.Init(conn) == nil,
			atomActiveWindow:        internAtom(conn, "_NET_ACTIVE_WINDOW"),
			atomClientList:          internAtom(conn, "_NET_CLIENT_LIST"),
			atomWmPID:               internAtom(conn, "_NET_WM_PID"),
			atomWmState:             internAtom(conn, "_NET_WM_STATE"),
			atomWmStateAbove:        internAtom(conn, "_NET_WM_STATE_ABOVE"),
			atomWmStateSkipTB:       internAtom(conn, "_NET_WM_STATE_SKIP_TASKBAR"),
			atomWmStateSkipPgr:      internAtom(conn, "_NET_WM_STATE_SKIP_PAGER"),
			atomWmWindowType:        internAtom(conn, "_NET_WM_WINDOW_TYPE"),
			atomWmWindowTypeUtility: internAtom(conn, "_NET_WM_WINDOW_TYPE_UTILITY"),
			atomWorkArea:            internAtom(conn, "_NET_WORKAREA"),
			atomClipboard:           internAtom(conn, "CLIPBOARD"),
			atomSteamGame:           internAtom(conn, "STEAM_GAME"),
		}
		if cl.hasXFixes {
			_, _ = xfixes.QueryVersion(conn, 5, 0).Reply()
		}
		if cl.hasShape {
			_, _ = shape.QueryVersion(conn).Reply()
		}
		if cl.hasXTest {
			_, _ = xtest.GetVersion(conn, 2, 2).Reply()
		}
		x11Inst = cl
	})
	return x11Inst
}

func startClipboardWatcher() {
	x11ClipOnce.Do(func() {
		go func() {
			defer clipReadyOnce.Do(func() { close(clipReadyCh) })
			conn, err := xgb.NewConn()
			if err != nil {
				return
			}
			defer conn.Close()
			if err := xfixes.Init(conn); err != nil {
				return
			}
			if _, err := xfixes.QueryVersion(conn, 5, 0).Reply(); err != nil {
				return
			}
			clipAtom := internAtom(conn, "CLIPBOARD")
			if clipAtom == 0 {
				return
			}
			root := xproto.Setup(conn).DefaultScreen(conn).Root
			if err := xfixes.SelectSelectionInputChecked(
				conn,
				root,
				clipAtom,
				xfixes.SelectionEventMaskSetSelectionOwner,
			).Check(); err != nil {
				return
			}
			clipReadyOnce.Do(func() { close(clipReadyCh) })
			for {
				ev, err := conn.WaitForEvent()
				if ev == nil && err == nil {
					return // the connection is closed
				}
				if _, ok := ev.(xfixes.SelectionNotifyEvent); ok {
					clipboardSeq.Add(1)
				}
			}
		}()
	})
	select {
	case <-clipReadyCh:
	case <-time.After(500 * time.Millisecond):
	}
}

func x11RegisterGtkWindow(gtkWinPtr uintptr, clickThrough, alwaysOnTop, transparent bool) {
	if gtkWinPtr == 0 {
		return
	}
	ct := C.gboolean(0)
	if clickThrough {
		ct = 1
	}
	aot := C.gboolean(0)
	if alwaysOnTop {
		aot = 1
	}
	tr := C.gboolean(0)
	if transparent {
		tr = 1
	}
	C.mrw_connect_gtk_map(C.uintptr_t(gtkWinPtr), ct, aot, tr)
	xid := uint32(C.mrw_gtk_window_xid(C.uintptr_t(gtkWinPtr)))
	if xid == 0 {
		return
	}
	ctVal := trackWindow(gtkWinPtr, xid, clickThrough, alwaysOnTop)
	if ctVal || alwaysOnTop {
		go x11ApplyOverlayProps(xid, ctVal, alwaysOnTop)
	}
}

func x11SyncGtkWindowSize(gtkWinPtr uintptr, width, height int) {
	if gtkWinPtr == 0 || width <= 0 || height <= 0 {
		return
	}
	C.mrw_gtk_window_set_size(C.uintptr_t(gtkWinPtr), C.int(width), C.int(height))
}

func isRegisteredAlwaysOnTop(hwnd uintptr) bool {
	winMapMu.RLock()
	aot := gtkAlwaysOnTop[hwnd]
	winMapMu.RUnlock()
	return aot
}

func resolveXid(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	winMapMu.RLock()
	xid, ok := gtkToXid[hwnd]
	winMapMu.RUnlock()
	if ok {
		return xid
	}
	if hwnd > math.MaxUint32 {
		return 0 // a GTK window that is not tracked, no X11 window id
	}
	return uint32(hwnd)
}

func getProperty(c *xgb.Conn, win xproto.Window, prop, typ xproto.Atom, longLen uint32) (*xproto.GetPropertyReply, bool) {
	if prop == 0 {
		return nil, false
	}
	reply, err := xproto.GetProperty(c, false, win, prop, typ, 0, longLen).Reply()
	if err != nil || reply == nil || reply.ValueLen == 0 {
		return nil, false
	}
	return reply, true
}

func x11ActiveWindow() uint32 {
	cl := getX11()
	if cl == nil {
		return 0
	}
	rep, ok := getProperty(cl.conn, cl.root, cl.atomActiveWindow, xproto.AtomWindow, 1)
	if !ok || len(rep.Value) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(rep.Value[:4])
}

func x11ClientList() []uint32 {
	cl := getX11()
	if cl == nil {
		return nil
	}
	rep, ok := getProperty(cl.conn, cl.root, cl.atomClientList, xproto.AtomWindow, 4096)
	if !ok || len(rep.Value) < 4 {
		return nil
	}
	n := len(rep.Value) / 4
	out := make([]uint32, n)
	for i := range n {
		out[i] = binary.LittleEndian.Uint32(rep.Value[i*4 : i*4+4])
	}
	return out
}

func x11WindowPID(xid uint32) uint32 {
	cl := getX11()
	if cl == nil || xid == 0 {
		return 0
	}
	rep, ok := getProperty(cl.conn, xproto.Window(xid), cl.atomWmPID, xproto.AtomCardinal, 1)
	if !ok || len(rep.Value) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(rep.Value[:4])
}

func x11WindowSteamGame(xid uint32) uint32 {
	cl := getX11()
	if cl == nil || xid == 0 || cl.atomSteamGame == 0 {
		return 0
	}
	rep, ok := getProperty(cl.conn, xproto.Window(xid), cl.atomSteamGame, xproto.AtomCardinal, 1)
	if !ok || len(rep.Value) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(rep.Value[:4])
}

func x11WindowClass(xid uint32) (resName, resClass string) {
	cl := getX11()
	if cl == nil || xid == 0 {
		return "", ""
	}
	win := xproto.Window(xid)
	if rep, ok := getProperty(cl.conn, win, xproto.AtomWmClass, xproto.AtomString, 256); ok {
		parts := bytes.Split(bytes.TrimRight(rep.Value, "\x00"), []byte{0})
		if len(parts) > 0 {
			resName = string(parts[0])
		}
		if len(parts) > 1 {
			resClass = string(parts[1])
		}
	}
	return resName, resClass
}

func x11WindowVisible(xid uint32) bool {
	cl := getX11()
	if cl == nil || xid == 0 {
		return false
	}
	attr, err := xproto.GetWindowAttributes(cl.conn, xproto.Window(xid)).Reply()
	if err != nil || attr == nil {
		return false
	}
	return attr.MapState == xproto.MapStateViewable
}

func x11WindowRect(xid uint32) (image.Rectangle, bool) {
	cl := getX11()
	if cl == nil || xid == 0 {
		return image.Rectangle{}, false
	}
	win := xproto.Window(xid)
	geom, err := xproto.GetGeometry(cl.conn, xproto.Drawable(win)).Reply()
	if err != nil || geom == nil || geom.Width == 0 || geom.Height == 0 {
		return image.Rectangle{}, false
	}
	tr, err := xproto.TranslateCoordinates(cl.conn, win, cl.root, 0, 0).Reply()
	if err != nil || tr == nil {
		return image.Rectangle{}, false
	}
	x, y := int(tr.DstX), int(tr.DstY)
	return image.Rect(x, y, x+int(geom.Width), y+int(geom.Height)), true
}

func x11WorkArea() (image.Rectangle, bool) {
	cl := getX11()
	if cl == nil {
		return image.Rectangle{}, false
	}
	if rep, ok := getProperty(cl.conn, cl.root, cl.atomWorkArea, xproto.AtomCardinal, 4); ok && len(rep.Value) >= 16 {
		x := int(int32(binary.LittleEndian.Uint32(rep.Value[0:4])))
		y := int(int32(binary.LittleEndian.Uint32(rep.Value[4:8])))
		w := int(binary.LittleEndian.Uint32(rep.Value[8:12]))
		h := int(binary.LittleEndian.Uint32(rep.Value[12:16]))
		if w > 0 && h > 0 {
			return image.Rect(x, y, x+w, y+h), true
		}
	}
	w, h := int(cl.screen.WidthInPixels), int(cl.screen.HeightInPixels)
	if w > 0 && h > 0 {
		return image.Rect(0, 0, w, h), true
	}
	return image.Rectangle{}, false
}

func x11SetTransientFor(xid, parent uint32) {
	cl := getX11()
	if cl == nil || xid == 0 || parent == 0 || xid == parent {
		return
	}
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], parent)
	_ = xproto.ChangePropertyChecked(
		cl.conn,
		xproto.PropModeReplace,
		xproto.Window(xid),
		xproto.AtomWmTransientFor,
		xproto.AtomWindow,
		32,
		1,
		buf[:],
	).Check()
}

func x11SetAbove(xid uint32, above bool) {
	cl := getX11()
	if cl == nil || xid == 0 || cl.atomWmState == 0 || cl.atomWmStateAbove == 0 {
		return
	}
	action := uint32(0) // _NET_WM_STATE_REMOVE
	if above {
		action = 1 // _NET_WM_STATE_ADD
	}
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: xproto.Window(xid),
		Type:   cl.atomWmState,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			action,
			uint32(cl.atomWmStateAbove),
			0,
			1,
			0,
		}),
	}
	_ = xproto.SendEventChecked(
		cl.conn,
		false,
		cl.root,
		xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify,
		string(ev.Bytes()),
	).Check()
	if above {
		_ = xproto.ConfigureWindowChecked(
			cl.conn,
			xproto.Window(xid),
			xproto.ConfigWindowStackMode,
			[]uint32{xproto.StackModeAbove},
		).Check()
	}
}

func x11SkipTaskbarAndPager(xid uint32) {
	cl := getX11()
	if cl == nil || xid == 0 || cl.atomWmState == 0 || (cl.atomWmStateSkipTB == 0 && cl.atomWmStateSkipPgr == 0) {
		return
	}
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: xproto.Window(xid),
		Type:   cl.atomWmState,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			1, // _NET_WM_STATE_ADD
			uint32(cl.atomWmStateSkipTB),
			uint32(cl.atomWmStateSkipPgr),
			1,
			0,
		}),
	}
	_ = xproto.SendEventChecked(
		cl.conn,
		false,
		cl.root,
		xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify,
		string(ev.Bytes()),
	).Check()
}

func x11SetUtilityWindowType(xid uint32) {
	cl := getX11()
	if cl == nil || xid == 0 || cl.atomWmWindowType == 0 || cl.atomWmWindowTypeUtility == 0 {
		return
	}
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(cl.atomWmWindowTypeUtility))
	_ = xproto.ChangePropertyChecked(
		cl.conn,
		xproto.PropModeReplace,
		xproto.Window(xid),
		cl.atomWmWindowType,
		xproto.AtomAtom,
		32,
		1,
		buf[:],
	).Check()
}

func x11SetClickThrough(xid uint32, clickThrough bool) {
	cl := getX11()
	if cl == nil || xid == 0 || !cl.hasXFixes || !cl.hasShape {
		return
	}
	if clickThrough {
		reg, err := xfixes.NewRegionId(cl.conn)
		if err != nil {
			return
		}
		_ = xfixes.CreateRegionChecked(cl.conn, reg, nil).Check()
		_ = xfixes.SetWindowShapeRegionChecked(cl.conn, xproto.Window(xid), shape.SkInput, 0, 0, reg).Check()
		_ = xfixes.DestroyRegionChecked(cl.conn, reg).Check()
		return
	}
	// Region 0 (None) restores the default full-window input shape.
	_ = xfixes.SetWindowShapeRegionChecked(cl.conn, xproto.Window(xid), shape.SkInput, 0, 0, 0).Check()
}

func x11ApplyOverlayProps(xid uint32, clickThrough, alwaysOnTop bool) {
	cl := getX11()
	if cl == nil || xid == 0 {
		return
	}
	if clickThrough {
		x11SetUtilityWindowType(xid)
		x11SetClickThrough(xid, true)
	} else {
		x11SetClickThrough(xid, false)
	}
	if clickThrough || alwaysOnTop {
		x11SkipTaskbarAndPager(xid)
	}
	if alwaysOnTop {
		if g := gameWindow(); g != 0 && g != xid {
			x11SetTransientFor(xid, g)
		}
		x11SetAbove(xid, true)
	}
}

func x11MoveResize(xid uint32, r image.Rectangle) {
	cl := getX11()
	if cl == nil || xid == 0 || r.Empty() {
		return
	}
	mask := uint16(xproto.ConfigWindowX | xproto.ConfigWindowY | xproto.ConfigWindowWidth | xproto.ConfigWindowHeight)
	vals := []uint32{
		uint32(int32(r.Min.X)),
		uint32(int32(r.Min.Y)),
		uint32(r.Dx()),
		uint32(r.Dy()),
	}
	_ = xproto.ConfigureWindowChecked(cl.conn, xproto.Window(xid), mask, vals).Check()
}

func x11ShowWindow(xid uint32, above bool) {
	cl := getX11()
	if cl == nil || xid == 0 {
		return
	}
	if above {
		if g := gameWindow(); g != 0 && g != xid {
			x11SetTransientFor(xid, g)
		}
	}
	_ = xproto.MapWindowChecked(cl.conn, xproto.Window(xid)).Check()
	if above {
		x11SetAbove(xid, true)
	}
}

func x11ActivateWindow(xid uint32) {
	cl := getX11()
	if cl == nil || xid == 0 || cl.atomActiveWindow == 0 {
		return
	}
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: xproto.Window(xid),
		Type:   cl.atomActiveWindow,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{1, 0, 0, 0, 0}),
	}
	_ = xproto.SendEventChecked(
		cl.conn,
		false,
		cl.root,
		xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify,
		string(ev.Bytes()),
	).Check()
}

func x11QueryPointer() (x, y int, mask uint32, ok bool) {
	cl := getX11()
	if cl == nil {
		return 0, 0, 0, false
	}
	rep, err := xproto.QueryPointer(cl.conn, cl.root).Reply()
	if err != nil || rep == nil {
		return 0, 0, 0, false
	}
	return int(rep.RootX), int(rep.RootY), uint32(rep.Mask), true
}

func (cl *x11Client) keycodesFor(keysym uint32) []xproto.Keycode {
	cl.keysymMu.Lock()
	defer cl.keysymMu.Unlock()
	if cl.keysymMap == nil {
		cl.keysymMap = map[uint32][]xproto.Keycode{}
		setup := xproto.Setup(cl.conn)
		minKC := setup.MinKeycode
		count := byte(setup.MaxKeycode - minKC + 1)
		rep, err := xproto.GetKeyboardMapping(cl.conn, minKC, count).Reply()
		if err == nil && rep != nil && rep.KeysymsPerKeycode > 0 {
			per := int(rep.KeysymsPerKeycode)
			for i := 0; i < int(count); i++ {
				kc := xproto.Keycode(int(minKC) + i)
				base := i * per
				for j := 0; j < per && base+j < len(rep.Keysyms); j++ {
					ks := uint32(rep.Keysyms[base+j])
					if ks != 0 {
						cl.keysymMap[ks] = append(cl.keysymMap[ks], kc)
					}
				}
			}
		}
	}
	return cl.keysymMap[keysym]
}

func x11Keymap() ([32]byte, bool) {
	var out [32]byte
	cl := getX11()
	if cl == nil {
		return out, false
	}
	rep, err := xproto.QueryKeymap(cl.conn).Reply()
	if err != nil || rep == nil || len(rep.Keys) < len(out) {
		return out, false
	}
	copy(out[:], rep.Keys[:len(out)])
	return out, true
}

func x11ClearKeysyms(km [32]byte, keysyms ...uint32) [32]byte {
	cl := getX11()
	if cl == nil {
		return km
	}
	for _, ks := range keysyms {
		for _, kc := range cl.keycodesFor(ks) {
			byteIdx := int(kc) / 8
			bitIdx := uint(kc) % 8
			if byteIdx >= 0 && byteIdx < len(km) {
				km[byteIdx] &^= 1 << bitIdx
			}
		}
	}
	return km
}

func x11KeysymDown(keysym uint32) bool {
	cl := getX11()
	if cl == nil {
		return false
	}
	kcs := cl.keycodesFor(keysym)
	if len(kcs) == 0 {
		return false
	}
	keys, ok := x11Keymap()
	if !ok {
		return false
	}
	for _, kc := range kcs {
		byteIdx := int(kc) / 8
		bitIdx := uint(kc) % 8
		if byteIdx >= 0 && byteIdx < len(keys) && (keys[byteIdx]&(1<<bitIdx)) != 0 {
			return true
		}
	}
	return false
}

func x11TestKey(keysym uint32, press bool) bool {
	cl := getX11()
	if cl == nil || !cl.hasXTest {
		return false
	}
	kcs := cl.keycodesFor(keysym)
	if len(kcs) == 0 {
		return false
	}
	typ := byte(xproto.KeyRelease)
	if press {
		typ = xproto.KeyPress
	}
	return xtest.FakeInputChecked(cl.conn, typ, byte(kcs[0]), 0, cl.root, 0, 0, 0).Check() == nil
}

const (
	x11KeySymEscape   uint32 = 0xff1b
	x11KeySymAltL     uint32 = 0xffe9
	x11KeySymAltR     uint32 = 0xffea
	x11KeySymControlL uint32 = 0xffe3
	x11KeySymControlR uint32 = 0xffe4
	x11KeySymShiftL   uint32 = 0xffe1
	x11KeySymShiftR   uint32 = 0xffe2
	x11KeySymC        uint32 = 0x0063
	x11KeySymA        uint32 = 0x0061
	x11KeySymV        uint32 = 0x0076
	x11KeySymReturn   uint32 = 0xff0d
	x11Button1Mask    uint32 = xproto.KeyButMaskButton1
	x11Button2Mask    uint32 = xproto.KeyButMaskButton2
	x11Button3Mask    uint32 = xproto.KeyButMaskButton3
)
