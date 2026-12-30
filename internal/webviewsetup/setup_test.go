package webviewsetup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRunVerifiesBeforeItInstalls(t *testing.T) {
	bad := errors.New("not Microsoft's")
	failed := errors.New("exit status 1")
	for name, c := range map[string]struct {
		status    int
		signature error
		installer error
		ran       bool
		download  bool // reported as a failed download
	}{
		"installs":             {status: 200, ran: true},
		"no such file":         {status: 404, download: true},
		"signature is wrong":   {status: 200, signature: bad, download: true},
		"the installer failed": {status: 200, installer: failed, ran: true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte("installer"))
			}))
			defer server.Close()
			var ran, file string
			err := setup{
				url:    server.URL,
				verify: func(string) error { return c.signature },
				run: func(_ context.Context, path string) error {
					b, _ := os.ReadFile(path)
					ran, file = string(b), path
					return c.installer
				},
			}.do(context.Background())
			if (ran == "installer") != c.ran {
				t.Errorf("ran %q, want it to run: %v", ran, c.ran)
			}
			if errors.Is(err, ErrDownload) != c.download {
				t.Errorf("error %v, a failed download: want %v", err, c.download)
			}
			if c.installer != nil && !errors.Is(err, c.installer) {
				t.Errorf("error %v does not say why the installer failed", err)
			}
			if (err == nil) != (c.ran && c.installer == nil) {
				t.Errorf("error = %v", err)
			}
			if file != "" {
				if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
					t.Errorf("the downloaded file was left behind: %v", err)
				}
			}
		})
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	err := setup{url: server.URL}.do(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want it to say it was cancelled", err)
	}
}

func TestDescribe(t *testing.T) {
	got := describe([]found{{where: "all users", version: "159.0.1.2"}, {where: "this user"}})
	want := "all users: version 159.0.1.2, folder none, file missing; this user: nothing"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
