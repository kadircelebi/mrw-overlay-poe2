package platform

import "golang.org/x/sys/windows"

// Ask puts a yes-or-no question in a plain Windows message box, in front of
// the other windows, and waits for the answer. It needs none of the app's own
// windows. A box that could not be shown counts as no.
func Ask(title, text string) bool {
	const yes = 6 // IDYES
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	answer, _ := windows.MessageBox(0, body, t,
		windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return answer == yes
}

// Tell puts a message in a plain Windows message box and waits until it is
// closed.
func Tell(title, text string) {
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, body, t,
		windows.MB_OK|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
}
