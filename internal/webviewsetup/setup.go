// Package webviewsetup puts Microsoft's WebView2 runtime, which draws the
// app's windows, on a PC that lacks it: it downloads Microsoft's small
// installer, makes sure Microsoft signed it and runs it. The installer fetches
// the runtime itself and needs no administrator; without one it installs for
// the current user only.
package webviewsetup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// URL is Microsoft's own link to the installer.
const URL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

// ErrDownload marks a run that failed before there was anything to install.
var ErrDownload = errors.New("download failed")

const (
	// maxSize is far above the installer's 2 MB.
	maxSize      = 64 << 20
	downloadTime = 2 * time.Minute
	// installTime leaves room for a slow connection: the runtime itself is
	// some hundred megabytes.
	installTime = 30 * time.Minute
)

// Run downloads the installer and runs it to its end.
func Run(ctx context.Context) error {
	return setup{url: URL, verify: signedByMicrosoft, run: install}.do(ctx)
}

type setup struct {
	url    string
	verify func(path string) error
	run    func(ctx context.Context, path string) error
}

func (s setup) do(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "mrw-webview2-")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDownload, err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "MicrosoftEdgeWebview2Setup.exe")
	if err := download(ctx, s.url, path); err != nil {
		return fmt.Errorf("%w: %w", ErrDownload, err)
	}
	if err := s.verify(path); err != nil {
		return fmt.Errorf("%w: %w", ErrDownload, err)
	}
	return s.run(ctx, path)
}

func download(ctx context.Context, url, path string) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, maxSize+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > maxSize {
		err = errors.New("the file is too large for the installer")
	}
	return err
}

// install runs the installer without its own windows and waits for it.
func install(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, installTime)
	defer cancel()
	if err := exec.CommandContext(ctx, path, "/silent", "/install").Run(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return fmt.Errorf("installer: %w", err)
	}
	return nil
}
