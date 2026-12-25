//go:build !windows && !(linux && cgo)

package overlay

import "errors"

func CopyItem() error           { return errors.New("item copy is not supported on this platform") }
func EscapeDown() bool          { return false }
func AltDown() bool             { return false }
func CopyUnderAlt() bool        { return false }
func ClipboardSequence() uint32 { return 0 }
func CopyAdvancedItem() (release func(), err error) {
	return func() {}, errors.New("advanced item copy is not supported on this platform")
}
func CursorPosition() (int, int, bool) { return 0, 0, false }
func MouseButtonDown() bool            { return false }
func PasteChatLine()                   {}
func ClickOrEscape() bool              { return false }
func LeftButtonDown() bool             { return false }
