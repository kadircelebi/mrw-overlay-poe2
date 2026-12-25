//go:build !windows

package filter

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var reVDFPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)

// knownDocumentsDir locates the Windows-style Documents folder inside a
// Steam/Proton prefix for Path of Exile 2 (AppID 2694490), or honours
// POE2_DOCUMENTS_DIR when explicitly set.
func knownDocumentsDir() string {
	if custom := strings.TrimSpace(os.Getenv("POE2_DOCUMENTS_DIR")); custom != "" {
		return custom
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return detectProtonDocumentsDir(home)
}

func detectProtonDocumentsDir(home string) string {
	steamRoots := []string{
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
	}

	var libRoots []string
	seen := map[string]bool{}
	addLib := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || seen[p] {
			return
		}
		seen[p] = true
		libRoots = append(libRoots, p)
	}

	for _, root := range steamRoots {
		addLib(root)
		vdfPath := filepath.Join(root, "steamapps", "libraryfolders.vdf")
		raw, err := os.ReadFile(vdfPath)
		if err != nil {
			continue
		}
		for _, m := range reVDFPath.FindAllStringSubmatch(string(raw), -1) {
			if len(m) > 1 {
				addLib(strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
	}

	candidates := make([]string, 0, len(libRoots))
	for _, root := range libRoots {
		docs := filepath.Join(root, "steamapps", "compatdata", "2694490", "pfx", "drive_c", "users", "steamuser", "Documents")
		candidates = append(candidates, docs)
	}

	// Prefer a prefix where Path of Exile 2 has already created its folder.
	for _, docs := range candidates {
		poe2 := filepath.Join(docs, "My Games", "Path of Exile 2")
		if info, err := os.Stat(poe2); err == nil && info.IsDir() {
			return docs
		}
	}
	for _, docs := range candidates {
		if info, err := os.Stat(docs); err == nil && info.IsDir() {
			return docs
		}
	}
	return ""
}
