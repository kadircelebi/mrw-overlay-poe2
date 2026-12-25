//go:build !windows

package app

import (
	"errors"
	"os/exec"
	"strings"
)

// ChromiumBrowser is an installed Chromium-based browser the extension can
// be loaded into (unpacked, from its extensions page in developer mode).
type ChromiumBrowser struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Page    string `json:"page"`
	Default bool   `json:"default"`
	exe     string
}

var linuxChromiumCandidates = []struct {
	id, name, page string
	bins           []string
	desktopMatch   []string
}{
	{"chrome", "Google Chrome", "chrome://extensions", []string{"google-chrome-stable", "google-chrome"}, []string{"google-chrome"}},
	{"chromium", "Chromium", "chrome://extensions", []string{"chromium", "chromium-browser"}, []string{"chromium"}},
	{"brave", "Brave", "brave://extensions", []string{"brave", "brave-browser"}, []string{"brave"}},
	{"vivaldi", "Vivaldi", "vivaldi://extensions", []string{"vivaldi", "vivaldi-stable"}, []string{"vivaldi"}},
	{"edge", "Microsoft Edge", "edge://extensions", []string{"microsoft-edge-stable", "microsoft-edge"}, []string{"microsoft-edge"}},
	{"opera", "Opera", "opera://extensions", []string{"opera"}, []string{"opera"}},
}

// ChromiumBrowsers lists installed Chromium-based browsers found in PATH,
// marking the default browser when xdg-settings reports one.
func (s *AppService) ChromiumBrowsers() []ChromiumBrowser {
	defaultDesktop := ""
	if raw, err := exec.Command("xdg-settings", "get", "default-web-browser").Output(); err == nil {
		defaultDesktop = strings.ToLower(strings.TrimSpace(string(raw)))
	}

	out := []ChromiumBrowser{}
	for _, c := range linuxChromiumCandidates {
		exe := ""
		for _, bin := range c.bins {
			if path, err := exec.LookPath(bin); err == nil {
				exe = path
				break
			}
		}
		if exe == "" {
			continue
		}
		isDefault := false
		for _, m := range c.desktopMatch {
			if strings.Contains(defaultDesktop, m) {
				isDefault = true
				break
			}
		}
		out = append(out, ChromiumBrowser{
			ID:      c.id,
			Name:    c.name,
			Page:    c.page,
			Default: isDefault,
			exe:     exe,
		})
	}
	return out
}

// OpenExtensionsPage opens a browser on its extensions page.
func (s *AppService) OpenExtensionsPage(id string) error {
	for _, b := range s.ChromiumBrowsers() {
		if b.ID == id {
			return exec.Command(b.exe, b.Page).Start()
		}
	}
	return errors.New("browser not found")
}

// OpenLinkIn opens the pending connection link in a chosen browser.
func (s *AppService) OpenLinkIn(id string) error {
	link := s.BrowserLinkState().URL
	if link == "" {
		return errors.New("no connection is waiting; press Connect again")
	}
	for _, b := range s.ChromiumBrowsers() {
		if b.ID == id {
			if err := exec.Command(b.exe, link).Start(); err != nil {
				return err
			}
			s.armExtensionWait()
			return nil
		}
	}
	return errors.New("browser not found")
}

// OpenBrowserExtensionFolder writes the extension out and opens its folder.
func (s *AppService) OpenBrowserExtensionFolder() (string, error) {
	dir, err := s.PrepareBrowserExtension()
	if err != nil {
		return "", err
	}
	return dir, openFolder(dir)
}
