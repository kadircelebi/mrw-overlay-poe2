//go:build linux

package pob

import (
	"os"
	"path/filepath"
	"testing"
)

func init() { homeDir = func() (string, error) { return "", os.ErrNotExist } }

func TestInstalledPathOfBuildingIsFound(t *testing.T) {
	t.Setenv("POE2_POB_DIR", "")
	home := t.TempDir()
	was := homeDir
	homeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { homeDir = was })
	if dir := externalPoBDir(); dir != "" {
		t.Fatalf("externalPoBDir() = %q in an empty home folder", dir)
	}
	want := filepath.Join(home, ".local", "share", "RustyPathOfBuilding2")
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(want, "HeadlessWrapper.lua"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if dir := externalPoBDir(); dir != want {
		t.Fatalf("externalPoBDir() = %q, want %q", dir, want)
	}
}
