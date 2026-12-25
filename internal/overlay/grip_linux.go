//go:build linux && cgo

package overlay

import (
	"image"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// Grip is the small drag handle placed beside a click-through overlay box.
// On Linux/XWayland it is a lightweight OverrideRedirect X11 window that never
// steals focus, never appears in Alt-Tab or the taskbar, and invokes down when
// pressed with the left mouse button.
type Grip struct {
	down func()

	order sync.Mutex
	made  bool

	mu    sync.Mutex
	conn  *xgb.Conn
	win   xproto.Window
	gc    xproto.Gcontext
	depth byte
	at    image.Rectangle
	shown bool
	hover bool
}

// NewGrip creates a grip that calls down when the left mouse button is pressed
// on it. Its X11 window is created lazily on the first Show.
func NewGrip(down func()) *Grip { return &Grip{down: down} }

// Handle returns the grip's X11 window ID, or 0 before it is first shown.
func (g *Grip) Handle() uintptr {
	g.mu.Lock()
	defer g.mu.Unlock()
	return uintptr(g.win)
}

// Shown reports whether the grip is currently visible on screen.
func (g *Grip) Shown() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.shown
}

// Show places the grip at screen rectangle r (physical pixels).
func (g *Grip) Show(r image.Rectangle) {
	if r.Empty() {
		return
	}
	g.order.Lock()
	defer g.order.Unlock()

	if !g.made {
		g.made = true
		g.createWindow(r)
	}

	g.mu.Lock()
	conn, win, resized, wasShown := g.conn, g.win, g.at.Size() != r.Size(), g.shown
	g.at = r
	if win != 0 {
		g.shown = true
	}
	g.mu.Unlock()

	if conn == nil || win == 0 {
		return
	}
	mask := uint16(xproto.ConfigWindowX | xproto.ConfigWindowY | xproto.ConfigWindowWidth | xproto.ConfigWindowHeight)
	vals := []uint32{
		uint32(int32(r.Min.X)),
		uint32(int32(r.Min.Y)),
		uint32(r.Dx()),
		uint32(r.Dy()),
	}
	_ = xproto.ConfigureWindowChecked(conn, win, mask, vals).Check()
	if !wasShown {
		_ = xproto.MapWindowChecked(conn, win).Check()
		_ = xproto.ConfigureWindowChecked(conn, win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove}).Check()
		g.paint()
	} else if resized {
		g.paint()
	}
}

// Hide hides the grip window.
func (g *Grip) Hide() {
	g.order.Lock()
	defer g.order.Unlock()

	g.mu.Lock()
	conn, win, wasShown := g.conn, g.win, g.shown
	g.shown = false
	g.hover = false
	g.mu.Unlock()

	if conn != nil && win != 0 && wasShown {
		_ = xproto.UnmapWindowChecked(conn, win).Check()
	}
}

func (g *Grip) createWindow(r image.Rectangle) {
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
	win, err := xproto.NewWindowId(conn)
	if err != nil {
		conn.Close()
		return
	}
	gc, err := xproto.NewGcontextId(conn)
	if err != nil {
		conn.Close()
		return
	}

	evMask := uint32(
		xproto.EventMaskExposure |
			xproto.EventMaskButtonPress |
			xproto.EventMaskEnterWindow |
			xproto.EventMaskLeaveWindow,
	)
	bgPixel := uint32(gripGround.R)<<16 | uint32(gripGround.G)<<8 | uint32(gripGround.B)
	err = xproto.CreateWindowChecked(
		conn,
		scr.RootDepth,
		win,
		scr.Root,
		int16(r.Min.X),
		int16(r.Min.Y),
		uint16(max(1, r.Dx())),
		uint16(max(1, r.Dy())),
		0,
		xproto.WindowClassInputOutput,
		scr.RootVisual,
		xproto.CwBackPixel|xproto.CwOverrideRedirect|xproto.CwEventMask,
		[]uint32{bgPixel, 1, evMask},
	).Check()
	if err != nil {
		conn.Close()
		return
	}
	if err := xproto.CreateGCChecked(conn, gc, xproto.Drawable(win), 0, nil).Check(); err != nil {
		_ = xproto.DestroyWindowChecked(conn, win).Check()
		conn.Close()
		return
	}

	g.mu.Lock()
	g.conn = conn
	g.win = win
	g.gc = gc
	g.depth = scr.RootDepth
	g.mu.Unlock()

	go g.eventLoop(conn)
}

func (g *Grip) eventLoop(conn *xgb.Conn) {
	for {
		ev, err := conn.WaitForEvent()
		if ev == nil && err == nil {
			return // the connection is closed
		}
		switch e := ev.(type) {
		case xproto.ExposeEvent:
			if e.Count == 0 {
				g.paint()
			}
		case xproto.EnterNotifyEvent:
			g.mu.Lock()
			changed := !g.hover
			g.hover = true
			g.mu.Unlock()
			if changed {
				g.paint()
			}
		case xproto.LeaveNotifyEvent:
			g.mu.Lock()
			changed := g.hover
			g.hover = false
			g.mu.Unlock()
			if changed {
				g.paint()
			}
		case xproto.ButtonPressEvent:
			if e.Detail == 1 && g.down != nil {
				go g.down()
			}
		}
	}
}

func (g *Grip) paint() {
	g.mu.Lock()
	conn, win, gc, depth, r, hover := g.conn, g.win, g.gc, g.depth, g.at, g.hover
	g.mu.Unlock()
	if conn == nil || win == 0 || gc == 0 || r.Empty() {
		return
	}
	w, h := r.Dx(), r.Dy()
	pic := gripPicture(w, h, hover)
	data := make([]byte, w*h*4)
	for y := range h {
		for x := range w {
			c := pic.RGBAAt(x, y)
			// Composite premultiplied RGBA over gripGround for 24-bit X11 visuals.
			invA := uint32(255 - c.A)
			rr := uint8(min(255, uint32(c.R)+(uint32(gripGround.R)*invA)/255))
			gg := uint8(min(255, uint32(c.G)+(uint32(gripGround.G)*invA)/255))
			bb := uint8(min(255, uint32(c.B)+(uint32(gripGround.B)*invA)/255))
			off := (y*w + x) * 4
			data[off] = bb
			data[off+1] = gg
			data[off+2] = rr
			data[off+3] = 0xff
		}
	}
	_ = xproto.PutImageChecked(
		conn,
		xproto.ImageFormatZPixmap,
		xproto.Drawable(win),
		gc,
		uint16(w),
		uint16(h),
		0,
		0,
		0,
		depth,
		data,
	).Check()
}
