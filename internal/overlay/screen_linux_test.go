//go:build linux && cgo

package overlay

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreatePrivateShotDirUsesPrivateLocationAndPermissions(t *testing.T) {
	rt := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", rt)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	dir, err := createPrivateShotDir()
	if err != nil {
		t.Fatalf("createPrivateShotDir() error = %v", err)
	}
	defer os.RemoveAll(dir)

	if !strings.HasPrefix(dir, rt+string(os.PathSeparator)) {
		t.Fatalf("shot dir %q not under XDG_RUNTIME_DIR %q", dir, rt)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat %q: %v", dir, err)
	}
	if perm := fi.Mode().Perm(); perm != 0o700 {
		t.Fatalf("shot dir permissions = %o, want 0700", perm)
	}
	parentFi, err := os.Stat(filepath.Dir(dir))
	if err != nil {
		t.Fatalf("stat parent: %v", err)
	}
	if perm := parentFi.Mode().Perm(); perm != 0o700 {
		t.Fatalf("parent dir permissions = %o, want 0700", perm)
	}
}

func TestCreatePrivateShotDirFallsBackToCacheNotTmp(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("XDG_CACHE_HOME", cache)

	dir, err := createPrivateShotDir()
	if err != nil {
		t.Fatalf("createPrivateShotDir() error = %v", err)
	}
	defer os.RemoveAll(dir)

	if !strings.HasPrefix(dir, cache+string(os.PathSeparator)) {
		t.Fatalf("shot dir %q not under XDG_CACHE_HOME %q", dir, cache)
	}
}

func TestReadAndRemovePortalScreenshotAlwaysDeletesFile(t *testing.T) {
	t.Run("valid png is cropped and removed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "portal shot.png")
		src := image.NewRGBA(image.Rect(0, 0, 10, 10))
		src.Set(5, 5, color.RGBA{R: 12, G: 34, B: 56, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, src); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}

		uri := (&url.URL{Scheme: "file", Path: p}).String()
		got, err := readAndRemovePortalScreenshot(uri, image.Rect(4, 4, 8, 8))
		if err != nil {
			t.Fatalf("readAndRemovePortalScreenshot() error = %v", err)
		}
		if got.Bounds().Dx() != 4 || got.Bounds().Dy() != 4 {
			t.Fatalf("cropped size = %v, want 4x4", got.Bounds())
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("portal screenshot %q was not removed (err=%v)", p, err)
		}
	})

	t.Run("invalid png is still removed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "corrupt.png")
		if err := os.WriteFile(p, []byte("not a png"), 0o600); err != nil {
			t.Fatal(err)
		}

		uri := (&url.URL{Scheme: "file", Path: p}).String()
		if _, err := readAndRemovePortalScreenshot(uri, image.Rect(0, 0, 4, 4)); err == nil {
			t.Fatal("expected decode error for corrupt png")
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("corrupt portal screenshot %q was not removed (err=%v)", p, err)
		}
	})
}

func TestPortalScreenshotThatComesLateIsRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Screenshot.png")
	answer := make(chan portalShot, 1)
	if _, err := takePortalShot(answer, time.Millisecond, image.Rect(0, 0, 4, 4)); !errors.Is(err, errPortalSilent) {
		t.Fatalf("takePortalShot() error = %v, want a timeout", err)
	}
	if err := os.WriteFile(path, []byte("the whole desktop"), 0o600); err != nil {
		t.Fatal(err)
	}
	answer <- portalShot{uri: (&url.URL{Scheme: "file", Path: path}).String()}
	for range 200 {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the late screenshot is still on disk")
}
