//go:build !windows && !(linux && cgo)

package overlay

import (
	"errors"
	"image"
)

func CaptureGameClient() (*image.RGBA, image.Rectangle, error) {
	return nil, image.Rectangle{}, errors.New("screen reading is only supported on Windows")
}

func CaptureScreenRect(image.Rectangle) (*image.RGBA, error) {
	return nil, errors.New("screen reading is only supported on Windows")
}

func MoveCursor(int, int) bool              { return false }
func ExcludeFromCapture(uintptr, bool) bool { return false }

func ReadGameText() ([]OcrLine, int, int, error) {
	return nil, 0, 0, errors.New("screen text reading is only supported on Windows")
}

func recognizeRGBA(*image.RGBA) ([]OcrLine, error) {
	return nil, errors.New("screen text reading is only supported on Windows")
}

func ReadGamePanels([]string, func(), func(*image.RGBA, int) bool) (GamePanels, image.Rectangle, error) {
	return GamePanels{}, image.Rectangle{}, errors.New("screen text reading is only supported on Windows")
}

// SetOCRLanguage has no recognizer to set off Windows.
func SetOCRLanguage(string) {}

// OCRLanguageInstalled is false: there is no recognizer off Windows.
func OCRLanguageInstalled(string) bool { return false }
