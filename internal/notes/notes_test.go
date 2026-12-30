package notes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/trade"
)

// open is a store whose clock moves a minute with every look at it.
func open(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s := New(dir)
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { at = at.Add(time.Minute); return at }
	return s, dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, s *Store) []Note {
	t.Helper()
	l, err := s.List()
	must(t, err)
	return l
}

func ids(l []Note) string {
	var out []string
	for _, n := range l {
		out = append(out, n.ID)
	}
	return strings.Join(out, " ")
}

func TestSaveMakesAndEdits(t *testing.T) {
	s, dir := open(t)
	must(t, s.Save("a", "", "  \n"))
	if _, err := os.Stat(filepath.Join(dir, "notes.json")); !os.IsNotExist(err) {
		t.Fatal("a note with nothing in it was written")
	}
	must(t, s.Save("a", " Farm \n plan ", "first line\nsecond"))
	must(t, s.Save("b", "", "other"))
	got := list(t, New(dir))
	if ids(got) != "b a" || got[1].Title != "Farm plan" || got[1].Text != "first line\nsecond" {
		t.Fatalf("read back: %+v", got)
	}
	// Edited, it comes first; the same words again change nothing.
	must(t, s.Save("a", "Farm plan", "changed"))
	edited := list(t, s)[0]
	if edited.ID != "a" || edited.Text != "changed" || !edited.EditedAt.After(edited.CreatedAt) {
		t.Fatalf("edited: %+v", edited)
	}
	must(t, s.Save("b", "", "other"))
	if ids(list(t, s)) != "a b" {
		t.Fatal("a note saved unchanged counts as edited")
	}
	// Words can be taken out of a note that is there.
	must(t, s.Save("a", "", ""))
	if got := list(t, s); len(got) != 2 || got[0].Text != "" {
		t.Fatalf("emptied: %+v", got)
	}
}

func TestLimits(t *testing.T) {
	s, _ := open(t)
	if err := s.Save("a", strings.Repeat("ş", MaxTitle+1), ""); !errors.Is(err, ErrTooLong) {
		t.Fatalf("long title: %v", err)
	}
	if err := s.Save("a", "", strings.Repeat("ş", MaxText+1)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("long text: %v", err)
	}
	must(t, s.Save("a", strings.Repeat("ş", MaxTitle), strings.Repeat("ş", MaxText)))
	if s.Save("", "x", "") == nil || s.Save(strings.Repeat("i", maxID+1), "x", "") == nil {
		t.Fatal("a note was made without a usable id")
	}
	for i := range MaxLinks {
		must(t, s.Link("a", Link{Kind: KindSearch, Ref: strings.Repeat("r", i+1)}))
	}
	if err := s.Link("a", Link{Kind: KindSearch, Ref: "one more"}); !errors.Is(err, ErrLinks) {
		t.Fatalf("too many links: %v", err)
	}
}

func TestPinAndDelete(t *testing.T) {
	s, _ := open(t)
	for _, id := range []string{"a", "b", "c"} {
		must(t, s.Save(id, id, ""))
	}
	must(t, s.Pin("a", true))
	if got := list(t, s); ids(got) != "a c b" || !got[0].EditedAt.Equal(got[0].CreatedAt.Add(time.Minute)) {
		t.Fatalf("pinned: %+v", got)
	}
	must(t, s.Delete("c"))
	must(t, s.Delete("c"))
	must(t, s.Pin("a", false))
	if got := ids(list(t, s)); got != "b a" {
		t.Fatalf("after: %s", got)
	}
	if err := s.Pin("c", true); !errors.Is(err, ErrNoNote) {
		t.Fatalf("pin of a deleted note: %v", err)
	}
}

func TestLinks(t *testing.T) {
	s, dir := open(t)
	search := Link{Kind: KindSearch, Ref: "1", Name: "Headhunter", Search: &trade.EvaluateRequest{Name: "Headhunter"}}
	must(t, s.Link("a", search)) // makes the note
	must(t, s.Link("a", search))
	must(t, s.Link("a", Link{Kind: KindSession, Ref: "1", Session: &Session{League: "L", N: 2}}))
	n := list(t, New(dir))[0]
	if len(n.Links) != 2 || n.Links[0].Search.Name != "Headhunter" || n.Links[1].Session.N != 2 {
		t.Fatalf("links: %+v", n.Links)
	}

	// A refresh changes the copies, not when the note was edited.
	must(t, s.Refresh(func(l Link) Link {
		if l.Kind == KindSearch {
			l.Name = "HH"
		} else {
			l.Gone = true
		}
		return l
	}))
	after := list(t, s)[0]
	if after.Links[0].Name != "HH" || !after.Links[1].Gone || !after.EditedAt.Equal(n.EditedAt) {
		t.Fatalf("refreshed: %+v", after)
	}

	must(t, s.Unlink("a", KindSearch, "1"))
	if got := list(t, s)[0].Links; len(got) != 1 || got[0].Kind != KindSession {
		t.Fatalf("unlinked: %+v", got)
	}
	if _, err := s.LinkOf("a", KindSearch, "1"); !errors.Is(err, ErrNoLink) {
		t.Fatalf("link taken off: %v", err)
	}
	if l, err := s.LinkOf("a", KindSession, "1"); err != nil || l.Session.League != "L" {
		t.Fatalf("link: %+v %v", l, err)
	}
}

// A file that cannot be read is kept aside, never written over.
func TestDamagedFileIsKept(t *testing.T) {
	s, dir := open(t)
	path := filepath.Join(dir, "notes.json")
	must(t, os.WriteFile(path, []byte(`{"notes":[{"id":"a","te`), 0o644))
	if got := list(t, s); len(got) != 0 {
		t.Fatalf("damaged: %+v", got)
	}
	must(t, s.Save("b", "new", ""))
	kept, _ := filepath.Glob(path + ".*.damaged")
	if len(kept) != 1 {
		t.Fatalf("damaged file not kept: %v", kept)
	}
	if raw, _ := os.ReadFile(kept[0]); !strings.Contains(string(raw), `"id":"a"`) {
		t.Fatalf("kept file: %s", raw)
	}
}
