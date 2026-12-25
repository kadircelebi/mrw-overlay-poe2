package pob

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed bridge.lua
var bridgeLua string

// assets holds pob.zip, Path of Building's files, when the app was built with
// them (`go run ./build/pob`, see assets/README.md).
//
//go:embed assets
var assets embed.FS

// answerMark starts the engine's answer lines on stdout.
const answerMark = "@@POB "

// packedFiles gives the built-in pob.zip (a copy, read when the engine
// starts), empty when the app has none; hasPacked only looks.
var (
	packedFiles = func() []byte {
		b, _ := assets.ReadFile("assets/pob.zip")
		return b
	}
	hasPacked = func() bool {
		_, err := fs.Stat(assets, "assets/pob.zip")
		return err == nil
	}
)

func hasFiles(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "src", "HeadlessWrapper.lua"))
	return err == nil
}

// Available reports whether this build of the app can run Path of Building.
func Available(exeDir string) bool {
	return hasFiles(filepath.Join(exeDir, "pob")) || hasPacked() || externalPoBDir() != ""
}

// unpackedName is a folder name only Files makes: the zip's hash.
var unpackedName = regexp.MustCompile(`^[0-9a-f]{12}(\.tmp-\d+)?$`)

// Files finds Path of Building's files: a pob folder beside the exe (the
// Store package, development), else the ones built into the app, unpacked
// once into cacheDir. Folders of older unpacked versions are removed.
func Files(exeDir, cacheDir string) (string, error) {
	if dir := filepath.Join(exeDir, "pob"); hasFiles(dir) {
		return dir, nil
	}
	data := packedFiles()
	if len(data) == 0 {
		if ext := externalPoBDir(); ext != "" {
			return ext, nil
		}
		return "", ErrUnavailable
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:6])
	dir := filepath.Join(cacheDir, name)
	if _, err := os.Stat(filepath.Join(dir, ".complete")); err == nil && hasFiles(dir) {
		return dir, nil
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(cacheDir, fmt.Sprintf("%s.tmp-%d", name, os.Getpid()))
	os.RemoveAll(tmp)
	if err := unzip(data, tmp); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("unpacking Path of Building: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".complete"), []byte(name), 0o644); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	os.RemoveAll(dir) // a half-written folder from an interrupted start
	if err := os.Rename(tmp, dir); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if entries, err := os.ReadDir(cacheDir); err == nil {
		for _, e := range entries {
			if e.IsDir() && e.Name() != name && unpackedName.MatchString(e.Name()) {
				os.RemoveAll(filepath.Join(cacheDir, e.Name()))
			}
		}
	}
	return dir, nil
}

func unzip(data []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if strings.HasPrefix(name, "../") || name == ".." || path.IsAbs(name) || strings.Contains(name, ":") {
			return fmt.Errorf("bad name in the archive: %q", f.Name)
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := writeEntry(f, dst); err != nil {
			return err
		}
	}
	return nil
}

func writeEntry(f *zip.File, dst string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
