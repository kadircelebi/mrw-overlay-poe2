//go:build !windows

package webviewsetup

import "errors"

// State: the runtime exists on Windows only.
func State() string { return describe(nil) }

func signedByMicrosoft(string) error { return errors.New("WebView2 is Windows only") }
