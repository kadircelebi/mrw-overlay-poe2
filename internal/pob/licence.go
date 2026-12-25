package pob

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Page is Path of Building Community's home page, named in the app's credit.
const Page = "https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2"

// Licence is Path of Building's licence file, LICENSE.md: its own MIT licence
// and those of the parts it ships, LuaJIT among them. It is read from a pob
// folder beside the exe, or else from the built-in files; empty when the app
// has neither.
func Licence(exeDir string) string {
	if b, err := os.ReadFile(filepath.Join(exeDir, "pob", "LICENSE.md")); err == nil {
		return cleanLicence(b)
	}
	data := packedFiles()
	if len(data) == 0 {
		if ext := externalPoBDir(); ext != "" {
			if b, err := os.ReadFile(filepath.Join(ext, "LICENSE.md")); err == nil {
				return cleanLicence(b)
			}
		}
		return ""
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	f, err := r.Open("LICENSE.md")
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	return cleanLicence(b)
}

func cleanLicence(b []byte) string {
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
}

// Licence is the licence of the Path of Building files this manager runs.
func (m *Manager) Licence() string {
	return Licence(m.opt.ExeDir)
}
