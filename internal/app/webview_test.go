package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/i18n"
	"poe2filter/internal/webviewsetup"
)

func TestWebViewMissing(t *testing.T) {
	for name, c := range map[string]struct {
		info map[string]any
		want bool
	}{
		"installed":     {map[string]any{"WebView2": "159.0.4402.78"}, false},
		"not installed": {map[string]any{"WebView2": ""}, true},
		"not Windows":   {map[string]any{}, false},
	} {
		if got := webViewMissing(application.EnvironmentInfo{PlatformInfo: c.info}); got != c.want {
			t.Errorf("%s: missing = %v, want %v", name, got, c.want)
		}
	}
}

func TestGetWebView(t *testing.T) {
	for name, c := range map[string]struct {
		yes    bool
		err    error // of the installer
		works  bool  // the runtime is found afterwards
		runs   bool
		can    bool
		advice string // key of the text the player is left with
	}{
		"installed":              {yes: true, works: true, runs: true, can: true},
		"refused":                {},
		"cancelled":              {yes: true, err: context.Canceled, runs: true},
		"no connection":          {yes: true, err: fmt.Errorf("%w: no route", webviewsetup.ErrDownload), runs: true, advice: "webview.downloadFailed"},
		"installer failed":       {yes: true, err: errors.New("exit status 1"), runs: true, advice: "webview.repair"},
		"installed but not seen": {yes: true, runs: true, advice: "webview.repair"},
		// The installer says it is there already, and now it is.
		"failed but found": {yes: true, err: errors.New("exit status 1"), works: true, runs: true, can: true},
	} {
		t.Run(name, func(t *testing.T) {
			ran, told := false, ""
			w := webView{
				missing: func() bool { return !ran || !c.works },
				state:   func() string { return "nothing" },
				ask:     func(_, _ string) bool { return c.yes },
				tell:    func(_, text string) { told = text },
				install: func() error { ran = true; return c.err },
				open:    func(string) error { t.Error("the browser was opened"); return nil },
			}
			if got := w.get(); got != c.can {
				t.Errorf("can show windows = %v, want %v", got, c.can)
			}
			if ran != c.runs {
				t.Errorf("installer ran = %v, want %v", ran, c.runs)
			}
			if c.advice == "" && told != "" {
				t.Errorf("told %q, want nothing", told)
			}
			if c.advice != "" && !strings.Contains(told, i18n.T(c.advice)) {
				t.Errorf("told %q, want %s", told, c.advice)
			}
		})
	}
}

// The Store version opens Microsoft's download and leaves the rest to the
// player.
func TestGetWebViewInTheStoreVersion(t *testing.T) {
	for _, yes := range []bool{true, false} {
		asked, opened := "", ""
		w := webView{
			missing: func() bool { return true },
			state:   func() string { return "nothing" },
			ask:     func(_, text string) bool { asked = text; return yes },
			tell:    func(_, text string) { t.Errorf("told %q", text) },
			open:    func(url string) error { opened = url; return nil },
		}
		if w.get() {
			t.Error("windows can be shown without the runtime")
		}
		if !strings.Contains(asked, i18n.T("webview.repair")) {
			t.Errorf("the question does not say what to do when it is there already: %q", asked)
		}
		if (opened == webviewsetup.URL) != yes || (!yes && opened != "") {
			t.Errorf("answered %v: opened %q", yes, opened)
		}
	}
	if _, err := application.ValidateAndSanitizeURL(webviewsetup.URL); err != nil {
		t.Errorf("the framework would not open the link: %v", err)
	}
}
