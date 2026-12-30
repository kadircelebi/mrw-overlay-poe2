package webviewsetup

import (
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows/registry"
)

const (
	updateKey = `Software\Microsoft\EdgeUpdate\`
	runtimeID = `\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
)

// State tells in one line what Windows has of the runtime. The version alone
// makes the installer say it is already there; programs also need the folder
// and the file in it, and an incomplete removal can leave only the first.
func State() string {
	return describe([]found{
		look("all users", registry.LOCAL_MACHINE),
		look("this user", registry.CURRENT_USER),
	})
}

func look(where string, root registry.Key) found {
	folder := value(root, updateKey+"ClientState"+runtimeID, "EBWebView")
	f := found{where: where, version: value(root, updateKey+"Clients"+runtimeID, "pv")}
	if folder != "" {
		// Only its last part: a user's own copy lies under the user's name.
		f.folder = filepath.Base(folder)
		arch := map[string]string{"amd64": "x64", "386": "x86"}[runtime.GOARCH]
		if arch == "" {
			arch = runtime.GOARCH
		}
		_, err := os.Stat(filepath.Join(folder, "EBWebView", arch, "EmbeddedBrowserWebView.dll"))
		f.file = err == nil
	}
	return f
}

func value(root registry.Key, path, name string) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return ""
	}
	defer key.Close()
	s, _, err := key.GetStringValue(name)
	if err != nil {
		return ""
	}
	return s
}
