//go:build !windows

package filter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKnownDocumentsDirOverride(t *testing.T) {
	custom := t.TempDir()
	t.Setenv("POE2_DOCUMENTS_DIR", custom)
	if got := knownDocumentsDir(); got != custom {
		t.Fatalf("knownDocumentsDir() = %q, want %q", got, custom)
	}
}

func TestDetectProtonDocumentsDirViaLibraryFolders(t *testing.T) {
	home := t.TempDir()
	steamRoot := filepath.Join(home, ".local", "share", "Steam")
	if err := os.MkdirAll(filepath.Join(steamRoot, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}

	extraLib := filepath.Join(t.TempDir(), "SteamLibrary")
	docs := filepath.Join(extraLib, "steamapps", "compatdata", "2694490", "pfx", "drive_c", "users", "steamuser", "Documents")
	poe2Dir := filepath.Join(docs, "My Games", "Path of Exile 2")
	if err := os.MkdirAll(poe2Dir, 0o755); err != nil {
		t.Fatal(err)
	}

	vdf := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"" + steamRoot + "\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"" + extraLib + "\"\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := detectProtonDocumentsDir(home); got != docs {
		t.Fatalf("detectProtonDocumentsDir() = %q, want %q", got, docs)
	}
}
