//go:build linux && cgo

package overlay

import (
	"errors"
	"slices"
	"testing"
)

// The player leaves the game after a number of looks at the front window.
func TestChatLineStopsWhenTheGameIsLeft(t *testing.T) {
	names := map[uint16]string{keyEnter: "Enter", keyLeftCtrl: "Ctrl", keyA: "A", keyV: "V"}
	for _, tc := range []struct {
		looks int
		want  []string
	}{
		{0, nil},
		{1, []string{"Enter", "Ctrl"}},
		{2, []string{"Enter", "Ctrl", "A"}},
		{3, []string{"Enter", "Ctrl", "A", "V"}},
		{4, []string{"Enter", "Ctrl", "A", "V", "Enter"}},
	} {
		looks := 0
		inGame := func() bool { looks++; return looks <= tc.looks }
		var pressed []string
		held := map[uint16]bool{}
		err := typeChatLine(inGame, func(code uint16, _ uint32, down bool) error {
			if down {
				pressed = append(pressed, names[code])
			}
			held[code] = down
			return nil
		})
		if !slices.Equal(pressed, tc.want) {
			t.Errorf("left after %d looks: pressed %v, want %v", tc.looks, pressed, tc.want)
		}
		if left := tc.looks < 4; left != errors.Is(err, errGameLeft) {
			t.Errorf("left after %d looks: error %v", tc.looks, err)
		}
		for code, down := range held {
			if down {
				t.Errorf("left after %d looks: %s is still held down", tc.looks, names[code])
			}
		}
	}
}

func TestKeymapHelpers(t *testing.T) {
	var empty [32]byte
	if keymapHasAnyDown(empty) {
		t.Fatal("empty keymap should report no keys down")
	}

	var f5 [32]byte
	f5[8] = 1 << 7 // keycode 71 (F5)
	if !keymapHasAnyDown(f5) {
		t.Fatal("f5 keymap should report key down")
	}
	if keymapReleasedAny(f5, f5) {
		t.Fatal("unchanged keymap should not report release")
	}
	if !keymapReleasedAny(f5, empty) {
		t.Fatal("releasing f5 should report release")
	}

	// Holding W while tapping and releasing F5 should still detect F5 release.
	var wAndF5, wOnly [32]byte
	wAndF5[3] = 1 << 1
	wAndF5[8] = 1 << 7
	wOnly[3] = 1 << 1
	if !keymapReleasedAny(wAndF5, wOnly) {
		t.Fatal("releasing F5 while W stays held should report release")
	}
}
