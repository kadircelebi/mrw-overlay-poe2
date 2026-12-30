package webviewsetup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// signedFile finds a file on this PC that carries its own signature.
func signedFile(t *testing.T, patterns ...string) string {
	t.Helper()
	for _, p := range patterns {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if found, _ := filepath.Glob(filepath.Join(os.Getenv(env), p)); len(found) > 0 {
				return found[0]
			}
		}
	}
	t.Skip("no such file on this PC")
	return ""
}

func TestSignedByMicrosoft(t *testing.T) {
	path := signedFile(t, `Microsoft\EdgeUpdate\MicrosoftEdgeUpdate.exe`, `Microsoft\Edge\Application\msedge.exe`)
	if err := signedByMicrosoft(path); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/3] ^= 0xff
	changed := filepath.Join(t.TempDir(), "changed.exe")
	if err := os.WriteFile(changed, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := signedByMicrosoft(changed); err == nil {
		t.Error("a file changed after it was signed passes")
	}
}

func TestUnsignedFileFails(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := signedByMicrosoft(exe); err == nil {
		t.Error("a file without a signature passes")
	}
}

func TestSignedBySomeoneElseFails(t *testing.T) {
	path := signedFile(t, `Google\Chrome\Application\chrome.exe`, `Mozilla Firefox\firefox.exe`, `Git\git-bash.exe`)
	name, err := signer(path)
	if err != nil {
		t.Skipf("%s: %v", path, err)
	}
	if err := signedByMicrosoft(path); err == nil {
		t.Errorf("a file signed by %q passes", name)
	}
}

// TestRealInstaller downloads the real installer and checks its signature,
// without running it: WEBVIEW2_DOWNLOAD=1.
func TestRealInstaller(t *testing.T) {
	if os.Getenv("WEBVIEW2_DOWNLOAD") == "" {
		t.Skip("set WEBVIEW2_DOWNLOAD=1 to download it")
	}
	var size int64
	err := setup{url: URL, verify: signedByMicrosoft, run: func(_ context.Context, path string) error {
		info, err := os.Stat(path)
		if err == nil {
			size = info.Size()
		}
		return err
	}}.do(context.Background())
	if err != nil || size == 0 {
		t.Fatalf("size %d: %v", size, err)
	}
	t.Logf("%d bytes, signed by Microsoft", size)
}

func TestState(t *testing.T) { t.Log(State()) }
