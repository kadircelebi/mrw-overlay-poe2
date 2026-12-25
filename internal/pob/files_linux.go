//go:build linux

package pob

import (
	"os"
	"path/filepath"
	"strings"
)

// homeDir is replaced in tests, which use no installed Path of Building.
var homeDir = os.UserHomeDir

func hasAnyPoBFiles(dir string) bool {
	if dir == "" {
		return false
	}
	if hasFiles(dir) {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "HeadlessWrapper.lua"))
	return err == nil
}

// externalPoBDir finds an existing local Path of Building (PoE2) installation
// when pob.zip was not embedded at build time.
func externalPoBDir() string {
	if env := strings.TrimSpace(os.Getenv("POE2_POB_DIR")); hasAnyPoBFiles(env) {
		return env
	}
	home, err := homeDir()
	if err != nil || home == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".var", "app", "community.pathofbuilding.PathOfBuilding", "data", "RustyPathOfBuilding2"),
		filepath.Join(home, ".local", "share", "RustyPathOfBuilding2"),
	}
	for _, dir := range candidates {
		if hasAnyPoBFiles(dir) {
			return dir
		}
	}
	return ""
}
