package app

import (
	"encoding/json"
	"maps"
	"strconv"
	"testing"
	"time"

	"poe2filter/internal/lootlog"
	"poe2filter/internal/notes"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func notesService(t *testing.T) *AppService {
	t.Helper()
	s := newAppService(Meta{DataDir: t.TempDir()})
	s.overlayClient.SetLeague("This league")
	return s
}

// A linked search follows the saved one while it is there, and is told as it
// was last seen once it is deleted.
func TestNoteFollowsSavedSearch(t *testing.T) {
	s := notesService(t)
	lib, err := s.SaveOverlaySearch("Belt", "", trade.EvaluateRequest{Name: "Headhunter"})
	if err != nil {
		t.Fatal(err)
	}
	id := lib.Searches[0].ID
	v, err := s.LinkNote("n1", notes.KindSearch, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Notes) != 1 || len(v.Notes[0].Links) != 1 || v.Notes[0].Links[0].Name != "Belt" || v.Notes[0].Links[0].Search.Name != "Headhunter" {
		t.Fatalf("linked: %+v", v.Notes)
	}
	if _, err := s.UpdateOverlaySearch(id, "Good belt", trade.EvaluateRequest{Name: "Mageblood"}); err != nil {
		t.Fatal(err)
	}
	link := func() notes.Link {
		t.Helper()
		v, err := s.GetNotes()
		if err != nil {
			t.Fatal(err)
		}
		return v.Notes[0].Links[0]
	}
	if l := link(); l.Gone || l.Name != "Good belt" || l.Search.Name != "Mageblood" {
		t.Fatalf("after an edit: %+v", l)
	}
	if _, err := s.DeleteOverlaySearch(id); err != nil {
		t.Fatal(err)
	}
	if l := link(); !l.Gone || l.Name != "Good belt" || l.Search.Name != "Mageblood" {
		t.Fatalf("after its deletion: %+v", l)
	}
	if _, err := s.LinkNote("n1", notes.KindSearch, "none"); err == nil {
		t.Fatal("linked to a search that is not there")
	}
}

func TestNoteFollowsSession(t *testing.T) {
	s := notesService(t)
	league := s.overlayClient.League()
	start := time.Now().Add(-time.Hour)
	if err := s.lootLog.NewSession(league, start); err != nil {
		t.Fatal(err)
	}
	id := s.lootLog.Sessions(league)[0].ID()
	ref := strconv.FormatInt(id, 10)
	if _, err := s.LinkNote("n1", notes.KindSession, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := s.lootLog.RenameSession(league, id, "Breach"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.lootLog.SetSessionCost(league, id, &lootlog.Cost{ValueEx: 40}); err != nil {
		t.Fatal(err)
	}
	v, err := s.GetNotes()
	if err != nil {
		t.Fatal(err)
	}
	l := v.Notes[0].Links[0]
	if v.League != league || l.Gone || l.Name != "Breach" || l.Session.League != league || l.Session.N != 1 || l.Session.CostEx != 40 || l.Session.Start != id || l.Session.End != 0 {
		t.Fatalf("session: %+v %+v", l, l.Session)
	}
	// The league over, its sessions are still found by its name.
	s.overlayClient.SetLeague("Another league")
	if v, err = s.GetNotes(); err != nil || v.Notes[0].Links[0].Gone || v.Notes[0].Links[0].Session.CostEx != 40 {
		t.Fatalf("in another league: %+v %v", v.Notes, err)
	}
	if err := s.OpenNoteLink("n1", notes.KindSession, ref); err != nil {
		t.Fatalf("without windows: %v", err)
	}
	if _, err := s.lootLog.DeleteSession(league, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	if v, err = s.GetNotes(); err != nil {
		t.Fatal(err)
	}
	if l := v.Notes[0].Links[0]; !l.Gone || l.Name != "Breach" || l.Session.CostEx != 40 {
		t.Fatalf("after its deletion: %+v %+v", l, l.Session)
	}
}

// Only what the searches use is named, choices of a filter apart from it.
func TestSearchTexts(t *testing.T) {
	var catalog overlay.Catalog
	err := json.Unmarshal([]byte(`{
		"stats":[{"entries":[{"id":"explicit.life","text":"# to maximum Life"},{"id":"explicit.mana","text":"# to maximum Mana"}]}],
		"filters":[{"id":"type_filters","filters":[{"id":"category","text":"Item Category","option":{"options":[{"id":"accessory.ring","text":"Ring"},{"id":"accessory.belt","text":"Belt"}]}},{"id":"ilvl","text":"Item Level"}]}]
	}`), &catalog)
	if err != nil {
		t.Fatal(err)
	}
	got := searchTexts(catalog, []trade.EvaluateRequest{{
		Groups:  []trade.SelectedStatGroup{{Stats: []trade.SelectedStat{{ID: "explicit.life"}, {ID: "explicit.unknown"}}}},
		Filters: []trade.SelectedFilter{{Group: "type_filters", ID: "category", Option: "accessory.ring"}},
	}})
	want := map[string]string{"explicit.life": "# to maximum Life", "type_filters.category": "Item Category", "type_filters.category=accessory.ring": "Ring"}
	if !maps.Equal(got, want) {
		t.Fatalf("texts: %v", got)
	}
}
