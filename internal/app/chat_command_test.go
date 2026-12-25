package app

import (
	"testing"

	"poe2filter/internal/overlay"
)

type fakeShortcutRegistrar struct {
	callbacks     map[string]func()
	registerCount int
}

func newFakeShortcutRegistrar() *fakeShortcutRegistrar {
	return &fakeShortcutRegistrar{callbacks: map[string]func(){}}
}

func (f *fakeShortcutRegistrar) IsRegistered(acc string) bool {
	_, ok := f.callbacks[acc]
	return ok
}

func (f *fakeShortcutRegistrar) Register(acc string, cb func()) error {
	f.callbacks[acc] = cb
	f.registerCount++
	return nil
}

func (f *fakeShortcutRegistrar) Unregister(acc string) error {
	delete(f.callbacks, acc)
	return nil
}

func TestSyncChatShortcutsUpdatesCommandTextWithoutChangingHotkey(t *testing.T) {
	reg := newFakeShortcutRegistrar()
	svc := &AppService{
		overlaySettings: overlay.Settings{
			ChatEnabled: true,
			Commands: []overlay.ChatCommand{
				{Hotkey: "F5", Text: "/hideout"},
			},
		},
	}
	svc.gameActive.Store(true)

	var sent []string
	onChat := func(text string) { sent = append(sent, text) }
	onPanel := func() {}

	svc.syncChatShortcutsWith(reg, onChat, onPanel)
	if reg.registerCount != 1 {
		t.Fatalf("registerCount = %d, want 1", reg.registerCount)
	}
	reg.callbacks["F5"]()
	if len(sent) != 1 || sent[0] != "/hideout" {
		t.Fatalf("first trigger sent %v, want [/hideout]", sent)
	}

	// Edit command text while keeping the same hotkey.
	svc.overlaySettings.Commands = []overlay.ChatCommand{
		{Hotkey: "F5", Text: "/exit"},
	}
	svc.syncChatShortcutsWith(reg, onChat, onPanel)
	if reg.registerCount != 1 {
		t.Fatalf("editing command text with same hotkey unexpectedly re-registered (%d)", reg.registerCount)
	}
	reg.callbacks["F5"]()
	if len(sent) != 2 || sent[1] != "/exit" {
		t.Fatalf("second trigger sent %v, want [/hideout /exit]", sent)
	}
}

func TestSyncChatShortcutsUnregistersRemovedHotkeys(t *testing.T) {
	reg := newFakeShortcutRegistrar()
	svc := &AppService{
		overlaySettings: overlay.Settings{
			ChatEnabled: true,
			Commands: []overlay.ChatCommand{
				{Hotkey: "F5", Text: "/hideout"},
				{Hotkey: "F6", Text: "/kingsmarch"},
			},
		},
	}
	svc.gameActive.Store(true)

	svc.syncChatShortcutsWith(reg, func(string) {}, func() {})
	if !reg.IsRegistered("F5") || !reg.IsRegistered("F6") {
		t.Fatalf("expected F5 and F6 to be registered")
	}

	svc.overlaySettings.Commands = []overlay.ChatCommand{
		{Hotkey: "F5", Text: "/hideout"},
	}
	svc.syncChatShortcutsWith(reg, func(string) {}, func() {})
	if !reg.IsRegistered("F5") || reg.IsRegistered("F6") {
		t.Fatalf("expected only F5 to remain registered")
	}
}
