//go:build linux && cgo

package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsGameWindowMatch(t *testing.T) {
	tests := []struct {
		name        string
		resName     string
		resClass    string
		steamGameID uint32
		cmdlineArgs []string
		want        bool
	}{
		{
			name:     "steam proton class",
			resName:  "steam_app_2694490",
			resClass: "steam_app_2694490",
			want:     true,
		},
		{
			name:        "steam game atom",
			steamGameID: 2694490,
			want:        true,
		},
		{
			name:        "other steam game atom",
			steamGameID: 238960,
			want:        false,
		},
		{
			name:     "wine exe class",
			resName:  "pathofexilesteam.exe",
			resClass: "pathofexilesteam.exe",
			want:     true,
		},
		{
			name:        "direct exe cmdline",
			cmdlineArgs: []string{`Z:\home\gamer\.local\share\Steam\steamapps\common\Path of Exile 2\PathOfExileSteam.exe`},
			want:        true,
		},
		{
			name:        "wine runner with exe arg",
			cmdlineArgs: []string{`/usr/bin/wine64`, `C:\Program Files\Grinding Gear Games\Path of Exile 2\PathOfExile_x64.exe`, `--nologo`},
			want:        true,
		},
		{
			name:        "steam.exe wrapper with exe arg",
			cmdlineArgs: []string{`C:\windows\system32\steam.exe`, `Z:\games\Path of Exile 2\PathOfExileSteam.exe`},
			want:        true,
		},
		{
			name:        "browser on steam store page does not match",
			resName:     "Navigator",
			resClass:    "firefox",
			cmdlineArgs: []string{"/usr/lib/firefox/firefox", "https://store.steampowered.com/app/2694490/Path_of_Exile_2/"},
			want:        false,
		},
		{
			name:        "browser with pathofexile url does not match",
			resName:     "google-chrome",
			resClass:    "Google-chrome",
			cmdlineArgs: []string{"/opt/google/chrome/chrome", "https://www.pathofexile.com/trade2"},
			want:        false,
		},
		{
			name:        "editor with pathofexile in path does not match",
			resName:     "code",
			resClass:    "Code",
			cmdlineArgs: []string{"/usr/bin/code", "/home/gamer/pathofexile/PathOfExileSteam.exe"},
			want:        false,
		},
		{
			name:        "non-exe wm class with pathofexile prefix does not match",
			resName:     "pathofexile-wiki",
			resClass:    "pathofexile-wiki",
			cmdlineArgs: []string{"/usr/bin/webapp"},
			want:        false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isGameWindowMatch(tc.resName, tc.resClass, tc.steamGameID, tc.cmdlineArgs); got != tc.want {
				t.Fatalf("isGameWindowMatch(%q, %q, %d, %v) = %v, want %v", tc.resName, tc.resClass, tc.steamGameID, tc.cmdlineArgs, got, tc.want)
			}
		})
	}
}

func TestClientLogFromProc(t *testing.T) {
	args := []string{
		`C:\windows\system32\steam.exe`,
		`Z:\mnt\games\SteamLibrary\steamapps\common\Path of Exile 2\PathOfExileSteam.exe`,
		`--nologo`,
	}
	got := clientLogFromProc(args, "")
	want := "/mnt/games/SteamLibrary/steamapps/common/Path of Exile 2/logs/Client.txt"
	if got != want {
		t.Fatalf("clientLogFromProc Z: = %q, want %q", got, want)
	}

	argsC := []string{`C:\Program Files\Grinding Gear Games\Path of Exile 2\PathOfExile.exe`}
	gotC := clientLogFromProc(argsC, "/home/user/Games/poe2-prefix")
	wantC := "/home/user/Games/poe2-prefix/drive_c/Program Files/Grinding Gear Games/Path of Exile 2/logs/Client.txt"
	if gotC != wantC {
		t.Fatalf("clientLogFromProc C: = %q, want %q", gotC, wantC)
	}
}

func TestFindSteamClientLog(t *testing.T) {
	home := t.TempDir()
	steamApps := filepath.Join(home, ".local", "share", "Steam", "steamapps")
	if err := os.MkdirAll(steamApps, 0o755); err != nil {
		t.Fatal(err)
	}
	customLib := filepath.Join(home, "FastNVMe", "SteamLib")
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"` + customLib + `"
	}
}`
	if err := os.WriteFile(filepath.Join(steamApps, "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(customLib, "steamapps", "common", "Path of Exile 2", "logs", "Client.txt")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findSteamClientLog(home); got != logPath {
		t.Fatalf("findSteamClientLog = %q, want %q", got, logPath)
	}
}

func TestNewWindowAtAnOldAddressStartsAfresh(t *testing.T) {
	const ptr = uintptr(0x7f0000001000)
	t.Cleanup(func() { forgetWindow(ptr) })
	if !trackWindow(ptr, 11, true, true) {
		t.Fatal("a box made click-through does not let clicks through")
	}
	// The window keeps what it was set to when it is mapped again.
	winMapMu.Lock()
	gtkClickThrough[ptr] = false
	winMapMu.Unlock()
	if trackWindow(ptr, 12, true, true) {
		t.Fatal("the setting is lost when the window is mapped again")
	}
	if _, ok := xidToGtk[11]; ok {
		t.Fatal("the window's old X11 id is still tracked")
	}
	SetClickThrough(ptr, true)
	forgetWindow(ptr)
	if trackWindow(ptr, 13, false, false) {
		t.Fatal("a new window lets clicks through like the one before it")
	}
}
