//go:build linux && cgo

package overlay

import (
	"errors"
	"fmt"
	"log"
	"time"
)

const (
	altSettle  = 90 * time.Millisecond
	altGone    = 60 * time.Millisecond
	altRelease = 250 * time.Millisecond
	altJoin    = 25 * time.Millisecond
)

// EscapeDown reports whether Escape is held down now.
func EscapeDown() bool {
	return x11KeysymDown(x11KeySymEscape)
}

// AltDown reports whether Left or Right Alt is held down now.
func AltDown() bool {
	return x11KeysymDown(x11KeySymAltL) || x11KeysymDown(x11KeySymAltR)
}

func ctrlDown() bool {
	return x11KeysymDown(x11KeySymControlL) || x11KeysymDown(x11KeySymControlR)
}

func shiftDown() bool {
	return x11KeysymDown(x11KeySymShiftL) || x11KeysymDown(x11KeySymShiftR)
}

func sendLinuxKey(uinputCode uint16, keysym uint32, down bool) error {
	if kbd, err := getUinputKeyboard(); err == nil {
		if err := kbd.sendKey(uinputCode, down); err == nil {
			return nil
		}
	}
	if x11TestKey(keysym, down) {
		return nil
	}
	return fmt.Errorf("failed to synthesize key (XTest failed and /dev/uinput is unavailable; see docs/LINUX_PORT.md for optional /dev/uinput setup)")
}

func pressCopy() error {
	if err := sendLinuxKey(keyLeftCtrl, x11KeySymControlL, true); err != nil {
		return err
	}
	if err := sendLinuxKey(keyC, x11KeySymC, true); err != nil {
		_ = sendLinuxKey(keyLeftCtrl, x11KeySymControlL, false)
		return err
	}
	time.Sleep(20 * time.Millisecond)
	_ = sendLinuxKey(keyC, x11KeySymC, false)
	_ = sendLinuxKey(keyLeftCtrl, x11KeySymControlL, false)
	return nil
}

// CopyUnderAlt asks for the hovered item's advanced text under the Alt the
// player is holding for the shortcut.
func CopyUnderAlt() bool {
	if !AltDown() {
		return false
	}
	time.Sleep(altJoin)
	if !AltDown() {
		return false
	}
	return pressCopy() == nil
}

// CopyItem asks the game for the hovered item's plain text (Ctrl+C).
func CopyItem() error {
	if held := AltDown(); held || shiftDown() {
		deadline := time.Now().Add(altRelease)
		for (AltDown() || shiftDown()) && time.Now().Before(deadline) {
			time.Sleep(4 * time.Millisecond)
		}
		if AltDown() {
			_ = sendLinuxKey(keyLeftAlt, x11KeySymAltL, false)
		}
		if held {
			time.Sleep(altGone)
		}
	}
	return pressCopy()
}

// CopyAdvancedItem asks the game for the hovered item's text with its
// modifiers' tiers and ranges (Ctrl+Alt+C).
func CopyAdvancedItem() (release func(), err error) {
	if CopyUnderAlt() {
		return func() {}, nil
	}
	if err := sendLinuxKey(keyLeftAlt, x11KeySymAltL, true); err != nil {
		return func() {}, err
	}
	time.Sleep(altSettle)
	if err := pressCopy(); err != nil {
		_ = sendLinuxKey(keyLeftAlt, x11KeySymAltL, false)
		return func() {}, err
	}
	return func() { _ = sendLinuxKey(keyLeftAlt, x11KeySymAltL, false) }, nil
}

// ClipboardSequence changes whenever the X11 CLIPBOARD selection owner changes.
func ClipboardSequence() uint32 {
	startClipboardWatcher()
	return clipboardSeq.Load()
}

func keymapHasAnyDown(km [32]byte) bool {
	for _, b := range km {
		if b != 0 {
			return true
		}
	}
	return false
}

func keymapReleasedAny(initial, cur [32]byte) bool {
	for i := range initial {
		if initial[i]&^cur[i] != 0 {
			return true
		}
	}
	return false
}

func waitShortcutRelease(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	clearMods := func(km [32]byte) [32]byte {
		return x11ClearKeysyms(km,
			x11KeySymAltL, x11KeySymAltR,
			x11KeySymControlL, x11KeySymControlR,
			x11KeySymShiftL, x11KeySymShiftR,
		)
	}
	initial, ok := x11Keymap()
	if !ok {
		for (AltDown() || ctrlDown() || shiftDown()) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return
	}
	initialNonMod := clearMods(initial)
	for time.Now().Before(deadline) {
		if AltDown() || ctrlDown() || shiftDown() {
			time.Sleep(8 * time.Millisecond)
			continue
		}
		cur, curOK := x11Keymap()
		if !curOK || !keymapHasAnyDown(cur) {
			return
		}
		curNonMod := clearMods(cur)
		if keymapHasAnyDown(initialNonMod) && keymapReleasedAny(initialNonMod, curNonMod) {
			return
		}
		time.Sleep(8 * time.Millisecond)
	}
}

// PasteChatLine sends the clipboard as one chat line: Enter opens chat,
// Ctrl+A and Ctrl+V replace whatever was typed, and Enter sends it.
// On X11/XWayland, XGrabKey holds an active keyboard grab until the triggered
// shortcut key (e.g. F5-F8) is released, so wait for it before synthesizing.
// The player can be in another window by then, or go there halfway: nothing
// more is typed once the game is not in front.
func PasteChatLine() {
	waitShortcutRelease(450 * time.Millisecond)
	// Allow XWayland to drop the active grab and GTK4 to flush clipboard ownership.
	time.Sleep(30 * time.Millisecond)
	if err := typeChatLine(gameInFront, sendLinuxKey); err != nil {
		log.Printf("overlay: PasteChatLine: %v", err)
	}
}

func gameInFront() bool { return IsGameWindow(ForegroundWindow()) }

var errGameLeft = errors.New("the game is not in front any more")

func typeChatLine(inGame func() bool, send func(code uint16, keysym uint32, down bool) error) error {
	tap := func(code uint16, ks uint32) error {
		if !inGame() {
			return errGameLeft
		}
		if err := send(code, ks, true); err != nil {
			return err
		}
		time.Sleep(15 * time.Millisecond)
		return send(code, ks, false)
	}
	if err := tap(keyEnter, x11KeySymReturn); err != nil {
		return err
	}
	time.Sleep(40 * time.Millisecond)
	if err := replaceTyped(tap, send); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	return tap(keyEnter, x11KeySymReturn)
}

// replaceTyped presses Ctrl+A and Ctrl+V, and always lets Ctrl go.
func replaceTyped(tap func(uint16, uint32) error, send func(uint16, uint32, bool) error) error {
	defer func() { _ = send(keyLeftCtrl, x11KeySymControlL, false) }()
	if err := send(keyLeftCtrl, x11KeySymControlL, true); err != nil {
		return err
	}
	time.Sleep(15 * time.Millisecond)
	if err := tap(keyA, x11KeySymA); err != nil {
		return err
	}
	time.Sleep(15 * time.Millisecond)
	if err := tap(keyV, x11KeySymV); err != nil {
		return err
	}
	time.Sleep(15 * time.Millisecond)
	return nil
}

// CursorPosition returns the pointer coordinates on the screen.
func CursorPosition() (int, int, bool) {
	x, y, _, ok := x11QueryPointer()
	return x, y, ok
}

// MouseButtonDown reports whether left, middle, or right mouse button is down.
func MouseButtonDown() bool {
	_, _, mask, ok := x11QueryPointer()
	if !ok {
		return false
	}
	return mask&(x11Button1Mask|x11Button2Mask|x11Button3Mask) != 0
}

// LeftButtonDown reports whether the left mouse button is down.
func LeftButtonDown() bool {
	_, _, mask, ok := x11QueryPointer()
	if !ok {
		return false
	}
	return mask&x11Button1Mask != 0
}

// ClickOrEscape reports whether a mouse button or Escape is held down now.
func ClickOrEscape() bool {
	return MouseButtonDown() || EscapeDown()
}
