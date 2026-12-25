package app

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/overlay"
)

type globalShortcutRegistrar interface {
	IsRegistered(accelerator string) bool
	Register(accelerator string, callback func()) error
	Unregister(accelerator string) error
}

// syncChatShortcuts holds the in-game shortcuts only while the game is the
// active window, so the keys stay free for every other program: the chat
// commands (when switched on) and the one that opens the main panel.
func (s *AppService) syncChatShortcuts() {
	if s.app == nil {
		return
	}
	s.syncChatShortcutsWith(
		s.app.GlobalShortcut,
		func(text string) { go s.sendChatCommand(text) },
		func() { application.InvokeAsync(s.showPanel) },
	)
}

func (s *AppService) chatTextFor(hotkey string) (string, bool) {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	text, ok := s.chatTexts[hotkey]
	return text, ok
}

func (s *AppService) syncChatShortcutsWith(reg globalShortcutRegistrar, onChat func(string), onPanel func()) {
	s.overlayMu.RLock()
	settings, capture := s.overlaySettings, s.hotkeyCapture
	s.overlayMu.RUnlock()
	var want []overlay.ChatCommand
	wantPanel := ""
	if !capture && (s.gameActive.Load() || overlay.PersistentGlobalShortcuts()) {
		if settings.ChatEnabled {
			want = settings.ChatCommands()
		}
		if settings.PanelHotkey != "" && s.tray != nil {
			wantPanel = settings.PanelHotkey
		}
	}

	wantChatKeys := make([]string, 0, len(want))
	wantTexts := make(map[string]string, len(want))
	for _, c := range want {
		wantChatKeys = append(wantChatKeys, c.Hotkey)
		wantTexts[c.Hotkey] = c.Text
	}

	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	// Always refresh command texts so editing a command without changing its
	// hotkey takes effect immediately without re-registering portal shortcuts.
	s.chatTexts = wantTexts
	if slices.Equal(s.chatKeys, wantChatKeys) && s.chatPanelKey == wantPanel {
		return
	}
	for _, key := range s.chatKeys {
		if reg.IsRegistered(key) {
			_ = reg.Unregister(key)
		}
	}
	if s.chatPanelKey != "" && reg.IsRegistered(s.chatPanelKey) {
		_ = reg.Unregister(s.chatPanelKey)
	}
	s.chatKeys = nil
	s.chatPanelKey = ""
	for _, c := range want {
		hotkey := c.Hotkey
		if err := reg.Register(hotkey, func() {
			if text, ok := s.chatTextFor(hotkey); ok {
				onChat(text)
			}
		}); err != nil {
			log.Printf("chat shortcut %s: %v", hotkey, err)
			continue
		}
		s.chatKeys = append(s.chatKeys, hotkey)
	}
	if wantPanel != "" {
		if err := reg.Register(wantPanel, onPanel); err != nil {
			log.Printf("panel shortcut %s: %v", wantPanel, err)
		} else {
			s.chatPanelKey = wantPanel
		}
	}
}

// setGameActive follows the foreground window. The shortcuts change only
// when the game gains or loses it; while the game is in front, its chat log
// is followed for the player who whispered last ({last}).
func (s *AppService) setGameActive(active bool, hwnd uintptr) {
	if active {
		path := overlay.GameLogPath(hwnd)
		if path != "" {
			// Kept for the filter explanation's area level (LastArea).
			s.gameLog.Store(path)
		}
		s.overlayMu.RLock()
		// The trade history also reads it (when the game started, whether
		// the merchant spoke), and so does the Expedition history behind the
		// price check (which map the player is in), and a filter waiting to
		// be reloaded (when a loading screen ends).
		on := s.overlaySettings.ChatEnabled || s.overlaySettings.TradeHistory || s.overlaySettings.Enabled || s.reloadDue.Load() != 0
		s.overlayMu.RUnlock()
		if on && path != "" {
			s.whispers.Follow(path)
		}
	}
	if s.gameActive.Swap(active) != active {
		s.syncChatShortcuts()
		if active {
			s.placeCampaign()
		}
	}
	// The boxes stay while one of the app's own windows over the game is in
	// front: hidden for the price check and shown again as the game came
	// back, a box shown at the moment the next price check opened took the
	// focus from it, which closed it.
	s.boxesShown.Store(active || s.overGame(hwnd))
	s.syncBoxes()
}

// overGame tells whether hwnd is one of the app's small windows over the
// game: the price check, the Expedition labels, the inventory card, a box
// or a grip. The market and the craft window are not: the boxes, laid
// above every other window, would cover them.
func (s *AppService) overGame(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	for _, w := range append([]*page{s.overlayWindow, s.expeditionWindow, s.invScanWindow}, s.boxWindows()...) {
		if w != nil && uintptr(w.NativeWindow()) == hwnd {
			return true
		}
	}
	for _, g := range s.grips {
		if g.Handle() == hwnd {
			return true
		}
	}
	return false
}

// sendChatCommand types a line into the game's chat through the clipboard,
// as the trade tools do, and puts the player's clipboard back afterwards.
// A line naming the last whisperer is not sent while nobody has whispered.
func (s *AppService) sendChatCommand(text string) {
	if !overlay.IsGameWindow(overlay.ForegroundWindow()) {
		return
	}
	if strings.Contains(text, overlay.LastWhisperer) {
		last := s.whispers.Last()
		if last == "" {
			log.Printf("chat command %q: nobody has whispered yet", text)
			return
		}
		text = strings.ReplaceAll(text, overlay.LastWhisperer, last)
	}
	previous, hadText := s.app.Clipboard.Text()
	if !s.app.Clipboard.SetText(text) {
		return
	}
	overlay.PasteChatLine()
	time.Sleep(400 * time.Millisecond)
	if now, ok := s.app.Clipboard.Text(); ok && now == text && hadText {
		s.app.Clipboard.SetText(previous)
	}
}
