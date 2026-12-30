// Package notes keeps the player's own notes: a title, free text and, when
// they want them, links to a saved market search or to a session of the loot
// log. A link holds a copy of what it points at, so a note still tells it
// after the search or the session was deleted.
package notes

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"poe2filter/internal/lootlog"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

const (
	fileVersion = 1

	MaxNotes = 500
	MaxTitle = 120
	MaxText  = 20000
	MaxLinks = 20

	maxID = 64
)

// What a note can link to.
const (
	KindSearch  = "search"
	KindSession = "session"
)

var (
	ErrFull    = errors.New("too many notes")
	ErrTooLong = errors.New("the note is too long")
	ErrLinks   = errors.New("the note has too many links")
	ErrNoNote  = errors.New("no such note")
	ErrNoLink  = errors.New("no such link")
	errID      = errors.New("a note needs an id")
)

// Note is one note. Its page names it (ID), so that a note still being saved
// can be saved again. EditedAt is when its words or links last changed.
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Pinned    bool      `json:"pinned"`
	Links     []Link    `json:"links"`
	CreatedAt time.Time `json:"createdAt"`
	EditedAt  time.Time `json:"editedAt"`
}

// Link is what a note points at: a saved search (Search) or a session
// (Session), named Ref where it is kept. Gone tells it is not there any more;
// the copy is then as it was last seen.
type Link struct {
	Kind    string                 `json:"kind"`
	Ref     string                 `json:"ref"`
	Name    string                 `json:"name"`
	Gone    bool                   `json:"gone,omitempty"`
	Search  *trade.EvaluateRequest `json:"search,omitempty"`
	Session *Session               `json:"session,omitempty"`
}

// Session is a loot session's figures: N is its number in League, Start and
// End are Unix ms (End 0 while it goes on), CostEx is what went into it (0:
// not told) and DivineEx what a Divine was worth, Top what came in most.
type Session struct {
	League   string          `json:"league"`
	N        int             `json:"n"`
	Start    int64           `json:"start"`
	End      int64           `json:"end"`
	CostEx   float64         `json:"costEx"`
	DivineEx float64         `json:"divineEx"`
	Total    lootlog.Total   `json:"total"`
	Times    lootlog.Summary `json:"times"`
	Top      []lootlog.Item  `json:"top"`
}

type file struct {
	Version int    `json:"version"`
	Notes   []Note `json:"notes"`
}

// Store is the local file of notes.
type Store struct {
	mu   sync.Mutex
	path string
	now  func() time.Time
}

// New opens the store at dataDir/notes.json; the file is read when needed.
func New(dataDir string) *Store {
	return &Store{path: filepath.Join(dataDir, "notes.json"), now: time.Now}
}

// List returns the notes, the pinned ones first and then the one edited last.
func (s *Store) List() ([]Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Save keeps note id's title and text; a note not there yet is made, unless
// it has neither.
func (s *Store) Save(id, title, text string) error {
	title = strings.Join(strings.Fields(title), " ")
	if utf8.RuneCountInString(title) > MaxTitle || utf8.RuneCountInString(text) > MaxText {
		return ErrTooLong
	}
	return s.change(func(list []Note) ([]Note, error) {
		i := find(list, id)
		if i < 0 {
			if title == "" && strings.TrimSpace(text) == "" {
				return list, nil
			}
			var err error
			if list, i, err = s.add(list, id); err != nil {
				return nil, err
			}
		}
		if n := &list[i]; n.Title != title || n.Text != text {
			n.Title, n.Text, n.EditedAt = title, text, s.now().UTC()
		}
		return list, nil
	})
}

// Pin keeps note id at the top of the list, or lets it go.
func (s *Store) Pin(id string, on bool) error {
	return s.edit(id, func(n *Note) error {
		n.Pinned = on
		return nil
	})
}

// Delete forgets note id.
func (s *Store) Delete(id string) error {
	return s.change(func(list []Note) ([]Note, error) {
		return slices.DeleteFunc(list, func(n Note) bool { return n.ID == id }), nil
	})
}

// Link adds l to note id, making the note when it is not there yet. What the
// note already links to is not added twice.
func (s *Store) Link(id string, l Link) error {
	return s.change(func(list []Note) ([]Note, error) {
		i := find(list, id)
		if i < 0 {
			var err error
			if list, i, err = s.add(list, id); err != nil {
				return nil, err
			}
		}
		n := &list[i]
		if n.link(l.Kind, l.Ref) >= 0 {
			return list, nil
		}
		if len(n.Links) >= MaxLinks {
			return nil, ErrLinks
		}
		n.Links = append(n.Links, l)
		n.EditedAt = s.now().UTC()
		return list, nil
	})
}

// Unlink takes a link off note id.
func (s *Store) Unlink(id, kind, ref string) error {
	return s.edit(id, func(n *Note) error {
		i := n.link(kind, ref)
		if i < 0 {
			return ErrNoLink
		}
		n.Links = slices.Delete(n.Links, i, i+1)
		n.EditedAt = s.now().UTC()
		return nil
	})
}

// LinkOf is one link of note id.
func (s *Store) LinkOf(id, kind, ref string) (Link, error) {
	list, err := s.List()
	if err != nil {
		return Link{}, err
	}
	i := find(list, id)
	if i < 0 {
		return Link{}, ErrNoNote
	}
	j := list[i].link(kind, ref)
	if j < 0 {
		return Link{}, ErrNoLink
	}
	return list[i].Links[j], nil
}

// Refresh brings the links' copies up to date: now gives a link as it is
// today. The notes do not count as edited by it.
func (s *Store) Refresh(now func(Link) Link) error {
	return s.change(func(list []Note) ([]Note, error) {
		for i := range list {
			for j, l := range list[i].Links {
				list[i].Links[j] = now(l)
			}
		}
		return list, nil
	})
}

func (n *Note) link(kind, ref string) int {
	return slices.IndexFunc(n.Links, func(l Link) bool { return l.Kind == kind && l.Ref == ref })
}

func find(list []Note, id string) int {
	return slices.IndexFunc(list, func(n Note) bool { return n.ID == id })
}

func (s *Store) add(list []Note, id string) ([]Note, int, error) {
	if id == "" || len(id) > maxID {
		return nil, 0, errID
	}
	if len(list) >= MaxNotes {
		return nil, 0, ErrFull
	}
	at := s.now().UTC()
	list = append(list, Note{ID: id, Links: []Link{}, CreatedAt: at, EditedAt: at})
	return list, len(list) - 1, nil
}

func (s *Store) edit(id string, fn func(*Note) error) error {
	return s.change(func(list []Note) ([]Note, error) {
		i := find(list, id)
		if i < 0 {
			return nil, ErrNoNote
		}
		return list, fn(&list[i])
	})
}

// change applies fn to the notes and writes them when it changed any.
func (s *Store) change(fn func([]Note) ([]Note, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return err
	}
	before := make([]Note, len(list))
	for i, n := range list {
		before[i] = n
		before[i].Links = slices.Clone(n.Links)
	}
	next, err := fn(list)
	if err != nil {
		return err
	}
	if reflect.DeepEqual(before, next) {
		return nil
	}
	raw, err := json.MarshalIndent(file{Version: fileVersion, Notes: next}, "", "  ")
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(s.path, raw)
}

func (s *Store) load() ([]Note, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Note{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if json.Unmarshal(raw, &f) != nil {
		// Kept aside rather than overwritten by the next note.
		if err := os.Rename(s.path, s.path+"."+s.now().UTC().Format("20060102-150405")+".damaged"); err != nil {
			return nil, err
		}
		return []Note{}, nil
	}
	list := slices.DeleteFunc(f.Notes, func(n Note) bool { return n.ID == "" })
	for i := range list {
		if list[i].Links == nil {
			list[i].Links = []Link{}
		}
	}
	slices.SortStableFunc(list, func(a, b Note) int {
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		return b.EditedAt.Compare(a.EditedAt)
	})
	if list == nil {
		list = []Note{}
	}
	return list, nil
}
