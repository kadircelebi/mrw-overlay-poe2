package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/i18n"
	"poe2filter/internal/platform"
	"poe2filter/internal/webviewsetup"
)

// webViewMissing tells whether the WebView2 runtime, which draws the app's
// windows, is not there. Windows 11 comes with it; a fresh Windows 10, or one
// without Edge, may not have it. The framework ends the app without a word
// when it makes a window then, and none is made before the player opens one.
func webViewMissing(info application.EnvironmentInfo) bool {
	version, asked := info.PlatformInfo["WebView2"] // on Windows only
	return asked && version == ""
}

// webView gets the runtime onto the PC when the app starts without it.
type webView struct {
	missing func() bool
	state   func() string // what Windows has of it, for the log
	ask     func(title, text string) bool
	tell    func(title, text string)
	// install puts it there. Without one, in the Store version, the download
	// is opened in the browser and the player runs it.
	install func() error
	open    func(url string) error
	// settle is how long the runtime may take to show up once installed.
	settle time.Duration
}

func newWebView(app *application.App) webView {
	w := webView{
		missing: func() bool { return webViewMissing(app.Env.Info()) },
		state:   webviewsetup.State,
		ask:     platform.Ask,
		tell:    platform.Tell,
		open:    app.Browser.OpenURL,
		settle:  10 * time.Second,
	}
	if !platform.StoreBuild {
		w.install = func() error {
			return platform.Working(webViewTitle, i18n.T("webview.installing"), i18n.T("webview.installingHint"), webviewsetup.Run)
		}
	}
	return w
}

const webViewTitle = "MrW Overlay for POE 2"

// get asks the player and installs the runtime. It reports whether the app
// can show its windows now; if not, the player has been told what to do.
func (w webView) get() bool {
	log.Printf("the WebView2 runtime was not found (%s)", w.state())
	if w.install == nil {
		if w.ask(webViewTitle, i18n.T("webview.missing")+"\n\n"+i18n.T("webview.repair")) {
			if err := w.open(webviewsetup.URL); err != nil {
				log.Printf("webview2 download: %v", err)
			}
		}
		return false
	}
	if !w.ask(webViewTitle, i18n.T("webview.install")) {
		return false
	}
	err := w.install()
	if err != nil {
		log.Printf("webview2 setup: %v", err)
	}
	for wait := w.settle; err == nil && w.missing() && wait > 0; wait -= 500 * time.Millisecond {
		time.Sleep(500 * time.Millisecond)
	}
	switch {
	case !w.missing():
		log.Print("the WebView2 runtime is installed")
		return true
	case errors.Is(err, context.Canceled): // by the player
	case errors.Is(err, webviewsetup.ErrDownload):
		w.tell(webViewTitle, i18n.T("webview.downloadFailed"))
	default:
		log.Printf("the WebView2 runtime is still not found (%s)", w.state())
		w.tell(webViewTitle, i18n.T("webview.failed")+"\n\n"+i18n.T("webview.repair"))
	}
	return false
}
