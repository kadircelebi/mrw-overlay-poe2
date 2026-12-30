package app

import (
	"errors"
	"log"
	"slices"
	"strconv"
	"time"

	"poe2filter/internal/i18n"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/notes"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

// The notes window: the player's own notes (internal/notes), which can carry
// saved market searches and sessions of the loot log. A linked one is shown
// as it is today; once it is deleted, as it was last seen.

// The notes window's size in page pixels at scale 1.
const (
	notesWidth  = 780
	notesHeight = 580
)

// NotesView is what the notes window shows. League is the one played now:
// the tracker opens only that league's sessions.
type NotesView struct {
	League string       `json:"league"`
	Notes  []notes.Note `json:"notes"`
}

// GetNotes returns the notes with their links brought up to date.
func (s *AppService) GetNotes() (NotesView, error) {
	v := NotesView{League: s.overlayClient.League()}
	if err := s.notes.Refresh(s.noteLinks()); err != nil {
		return v, err
	}
	var err error
	v.Notes, err = s.notes.List()
	return v, err
}

// SaveNote keeps a note's title and text; id is the page's own name for it.
func (s *AppService) SaveNote(id, title, text string) error {
	return noteErr(s.notes.Save(id, title, text))
}

// PinNote keeps a note at the top of the list, or lets it go.
func (s *AppService) PinNote(id string, on bool) error { return noteErr(s.notes.Pin(id, on)) }

// DeleteNote forgets a note.
func (s *AppService) DeleteNote(id string) error { return noteErr(s.notes.Delete(id)) }

// LinkNote adds a saved search (kind "search") or a session of the current
// league ("session"), named ref, to a note.
func (s *AppService) LinkNote(id, kind, ref string) (NotesView, error) {
	l := notes.Link{Kind: kind, Ref: ref}
	if kind == notes.KindSession {
		l.Session = &notes.Session{League: s.overlayClient.League()}
	}
	l = s.noteLinks()(l)
	if l.Gone || l.Search == nil && l.Session == nil {
		return NotesView{}, errors.New("nothing to link to: " + kind + " " + ref)
	}
	if err := s.notes.Link(id, l); err != nil {
		return NotesView{}, noteErr(err)
	}
	return s.GetNotes()
}

// UnlinkNote takes a link off a note; what it points at stays.
func (s *AppService) UnlinkNote(id, kind, ref string) error {
	return noteErr(s.notes.Unlink(id, kind, ref))
}

// OpenNoteLink opens a note's saved search in the market (its copy when the
// saved one was deleted), or its session in the tracker.
func (s *AppService) OpenNoteLink(id, kind, ref string) error {
	l, err := s.notes.LinkOf(id, kind, ref)
	if err != nil {
		return noteErr(err)
	}
	l = s.noteLinks()(l)
	switch {
	case l.Search != nil && s.marketWindow != nil:
		s.pages.with(s.marketWindow, func() {
			if l.Gone {
				s.marketWindow.tell("market-search", MarketSearch{Name: l.Name, Query: *l.Search})
			} else {
				s.marketWindow.tell("market-saved", l.Ref)
			}
			s.placeMarketWindow()
		})
	case l.Session != nil && s.trackerWindow != nil:
		if l.Gone || l.Session.League != s.overlayClient.League() {
			return errors.New(i18n.T("err.noteSession"))
		}
		s.pages.with(s.trackerWindow, func() {
			s.ShowTracker()
			s.trackerWindow.tell("tracker-session", l.Session.Start)
		})
	}
	return nil
}

// SavedSearchTexts are the trade site's words for what the saved searches, and
// the ones kept in notes, look for: a stat by its id, a filter by
// "group.id", a choice of it by "group.id=option". The whole list is a
// megabyte, which a page that only names a few searches does without.
func (s *AppService) SavedSearchTexts() (map[string]string, error) {
	catalog, err := s.GetTradeCatalog()
	if err != nil {
		return nil, err
	}
	lib, err := s.overlaySearches.List()
	if err != nil {
		return nil, err
	}
	var queries []trade.EvaluateRequest
	for _, one := range lib.Searches {
		queries = append(queries, one.Query)
	}
	list, err := s.notes.List()
	if err != nil {
		return nil, err
	}
	for _, n := range list {
		for _, l := range n.Links {
			if l.Search != nil {
				queries = append(queries, *l.Search)
			}
		}
	}
	return searchTexts(catalog, queries), nil
}

func searchTexts(catalog overlay.Catalog, queries []trade.EvaluateRequest) map[string]string {
	wanted := map[string]bool{}
	for _, q := range queries {
		for _, stat := range q.Stats {
			wanted[stat.ID] = true
		}
		for _, group := range q.Groups {
			for _, stat := range group.Stats {
				wanted[stat.ID] = true
			}
		}
		for _, f := range q.Filters {
			wanted[f.Group+"."+f.ID], wanted[f.Group+"."+f.ID+"="+f.Option] = true, true
		}
	}
	texts := map[string]string{}
	keep := func(key, text string) {
		if wanted[key] && text != "" {
			texts[key] = text
		}
	}
	for _, group := range catalog.Stats {
		for _, e := range group.Entries {
			keep(e.ID, e.Text)
		}
	}
	for _, group := range catalog.Filters {
		for _, f := range group.Filters {
			keep(group.ID+"."+f.ID, f.Text)
			for _, o := range f.Option.Options {
				keep(group.ID+"."+f.ID+"="+o.ID, o.Text)
			}
		}
	}
	return texts
}

func noteErr(err error) error {
	switch {
	case errors.Is(err, notes.ErrFull):
		return errors.New(i18n.T("err.notesFull"))
	case errors.Is(err, notes.ErrTooLong):
		return errors.New(i18n.T("err.noteLong"))
	case errors.Is(err, notes.ErrLinks):
		return errors.New(i18n.T("err.noteLinks"))
	}
	return err
}

// noteLinks gives a link as what it points at stands now. What it needs is
// read once, and only when a link asks for it.
func (s *AppService) noteLinks() func(notes.Link) notes.Link {
	var (
		saved     []overlay.SavedSearch
		savedErr  error
		savedRead bool
		sessions  = map[string]*noteSessions{}
	)
	return func(l notes.Link) notes.Link {
		switch l.Kind {
		case notes.KindSearch:
			if !savedRead {
				var lib overlay.SearchLibrary
				lib, savedErr = s.overlaySearches.List()
				saved, savedRead = lib.Searches, true
			}
			if savedErr != nil {
				log.Printf("notes: saved searches: %v", savedErr)
				return l // not known: neither there nor gone
			}
			i := slices.IndexFunc(saved, func(one overlay.SavedSearch) bool { return one.ID == l.Ref })
			if l.Gone = i < 0; !l.Gone {
				query := saved[i].Query
				l.Name, l.Search = saved[i].Name, &query
			}
		case notes.KindSession:
			if l.Session == nil {
				return l
			}
			league := l.Session.League
			if sessions[league] == nil {
				sessions[league] = s.noteSessionsOf(league)
			}
			now, ok := sessions[league].find(l.Ref)
			if l.Gone = !ok; ok {
				if now.fig.DivineEx <= 0 {
					now.fig.DivineEx = l.Session.DivineEx
				}
				l.Name, l.Session = now.name, &now.fig
			}
		}
		return l
	}
}

// noteSessions are one league's sessions with their maps, oldest first.
type noteSessions struct {
	s        *AppService
	league   string
	sessions []lootlog.Session
	maps     [][]lootlog.Map
	now      time.Time
	running  bool
	divineEx float64 // 0 for a league whose prices are not known now
}

type noteSession struct {
	name string
	fig  notes.Session
}

func (s *AppService) noteSessionsOf(league string) *noteSessions {
	v := &noteSessions{s: s, league: league}
	v.now, v.running = s.farmNow()
	if league == s.overlayClient.League() {
		v.sessions, v.maps, _, _ = s.lootSessions(league)
		if s.eng != nil {
			if snap := s.eng.Prices(); snap != nil {
				v.divineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
			}
		}
		return v
	}
	v.sessions = s.lootLog.Sessions(league)
	v.maps, _ = lootlog.Group(v.sessions, s.lootLog.Maps(league))
	return v
}

func (v *noteSessions) find(ref string) (noteSession, bool) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil {
		return noteSession{}, false
	}
	i := slices.IndexFunc(v.sessions, func(one lootlog.Session) bool { return one.ID() == id })
	if i < 0 {
		return noteSession{}, false
	}
	view := v.s.sessionView(v.league, i+1, v.sessions[i], v.maps[i], v.now, v.running)
	return noteSession{name: view.Name, fig: notes.Session{
		League: v.league, N: view.N, Start: view.Start, End: view.End,
		CostEx: view.CostEx, DivineEx: v.divineEx, Total: view.Total,
		Times: lootlog.Summary{
			Active: int(view.Farm.Active), InMaps: int(view.Farm.InMaps), InRest: int(view.Farm.InRest),
			Breaks: int(view.Farm.Breaks), Maps: view.Farm.Maps,
		},
		Top: view.Farm.Top,
	}}, true
}

// ShowNotes opens the notes window, on the game's screen the first time and
// then where the player left it.
func (s *AppService) ShowNotes() {
	if s.notesWindow == nil {
		return
	}
	s.pages.with(s.notesWindow, s.placeNotesWindow)
}

func (s *AppService) placeNotesWindow() {
	w := s.notesWindow
	if screen := s.anchorScreen(); screen != nil {
		area := s.windowArea()
		scale := notesScaleFor(s.GetOverlaySettings(), area)
		s.setWindowZoom(w, scale)
		if !s.notesPlaced.Load() || !w.IsMaximised() && s.pages.onScreen != nil && !s.pages.onScreen(w.Bounds()) {
			w.SetScreen(screen)
			bounds := screen.WorkArea
			bounds.Width = min(int(notesWidth*scale), bounds.Width)
			bounds.Height = min(int(notesHeight*scale), bounds.Height)
			w.SetBounds(bounds)
			overlay.PlaceInGame(uintptr(w.NativeWindow()), true)
			s.notesPlaced.Store(true)
		}
	}
	w.Show()
	w.Focus()
	w.tell("notes-shown", nil)
}

// notesScaleFor is the notes page's zoom: it follows the game's size and the
// UI size like the other windows over the game.
func notesScaleFor(settings overlay.Settings, a windowArea) float64 {
	auto := autoScale(settings, a)
	if settings.AutoScale {
		auto = min(auto, fitScale(a, notesWidth, notesHeight, 0.9))
	}
	return clampScale(min(float64(settings.UIScale)/100*auto, widthRoom(a, notesWidth, 0.95)), 0.5, 2)
}

// HideNotes closes the notes window.
func (s *AppService) HideNotes() {
	if s.notesWindow != nil {
		s.notesWindow.Hide()
	}
}

// toggleNotes is the notes shortcut: it opens the window, takes it to the
// front when it is open beside the game, or closes it.
func (s *AppService) toggleNotes() {
	if s.notesWindow == nil {
		return
	}
	if s.notesWindow.IsVisible() && s.notesWindow.IsFocused() {
		s.HideNotes()
		return
	}
	s.ShowNotes()
}
