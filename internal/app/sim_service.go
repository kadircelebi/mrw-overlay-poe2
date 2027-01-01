package app

import (
	"context"
	"os"
	"reflect"
	"sync"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/filtersim"
	"poe2filter/internal/i18n"
	"poe2filter/internal/neversink"
)

// The filter simulation: a window where the player asks what their filter
// does with an item, and tries a threshold or a profile without writing it.

// The window's size in window pixels; it can be resized.
const (
	filterSimWidth  = 1200
	filterSimHeight = 740
)

// SimRequest asks about drops in an area of level Area under a profile's
// settings (empty: the active one).
type SimRequest struct {
	Profile string `json:"profile"`
	// Threshold replaces the profile's value threshold, in Exalted Orbs: 0
	// switches it off, and a negative number keeps the profile's own.
	Threshold float64 `json:"threshold"`
	Area      int     `json:"area"`
	// Which catalogue entries to answer for: all, those of a category (and a
	// class in it), and those named.
	All   bool     `json:"all"`
	Cat   string   `json:"cat"`
	Class string   `json:"class"`
	Names []string `json:"names"`
	// Drops are exact drops to answer for.
	Drops []filtersim.Drop `json:"drops"`
}

// SimResult is the answer, with the settings it was given for.
type SimResult struct {
	Items []filtersim.Entry `json:"items"`
	Drops []filtersim.Fate  `json:"drops"`

	Profile     string    `json:"profile"`
	Active      string    `json:"active"`
	Profiles    []string  `json:"profiles"`
	Strictness  string    `json:"strictness"`
	ThresholdEx float64   `json:"thresholdEx"`
	Off         bool      `json:"off"` // no value threshold
	DivineEx    float64   `json:"divineEx"`
	PricesAt    time.Time `json:"pricesAt"`
}

// SimWritten compares the filter the game reads with the one the current
// settings make.
type SimWritten struct {
	// Exists tells whether there is a filter file at all.
	Exists bool `json:"exists"`
	// Differ is how many items it treats differently, Names some of them.
	Differ int      `json:"differ"`
	Names  []string `json:"names"`
}

// simCache keeps the last few filters made, so dragging the threshold back
// and forth does not make them again.
type simCache struct {
	mu        sync.Mutex
	stamp     string // the prices and the language they were made with
	made      map[string]*simFilter
	order     []string
	catalogue []filtersim.Entry
}

type simFilter struct {
	sim         *filtersim.Sim
	cfg         filter.Config
	thresholdEx float64
	divineEx    float64
	pricesAt    time.Time
}

// simKeep is how many filters are kept; one is a few megabytes.
const simKeep = 12

// forgetSims lets go of the filters made once the window is closed.
func (s *AppService) forgetSims() {
	s.sims.mu.Lock()
	defer s.sims.mu.Unlock()
	s.sims.stamp, s.sims.made, s.sims.order, s.sims.catalogue = "", nil, nil, nil
}

// simulated makes the filter of cfg, or returns it from before, with the
// catalogue that goes with the same prices.
func (s *AppService) simulated(cfg filter.Config) (*simFilter, []filtersim.Entry, error) {
	c := &s.sims
	c.mu.Lock()
	defer c.mu.Unlock()
	stamp := s.eng.PricesStamp() + "|" + string(i18n.Current())
	if stamp != c.stamp {
		c.stamp, c.made, c.order, c.catalogue = stamp, map[string]*simFilter{}, nil, nil
	}
	key := cfg.FilterKey()
	if got := c.made[key]; got != nil && c.catalogue != nil {
		return got, c.catalogue, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	made, err := s.eng.Compose(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	if c.catalogue == nil {
		uniques, err := s.eng.Uniques(ctx)
		if err != nil {
			s.eng.Logf("filter simulation: %v", err) // the priced ones are still there
		}
		c.catalogue = filtersim.Catalogue(made.Prices, uniques)
	}
	got := &simFilter{sim: filtersim.New(made.Text, made.Config), cfg: made.Config, thresholdEx: made.ThresholdEx,
		divineEx: made.Prices.Rates.DivineEx, pricesAt: made.Prices.GeneratedAt}
	c.made[key] = got
	if c.order = append(c.order, key); len(c.order) > simKeep {
		delete(c.made, c.order[0])
		c.order = c.order[1:]
	}
	return got, c.catalogue, nil
}

// SimulateFilter answers what the filter of those settings does with the
// items asked about. Nothing is written.
func (s *AppService) SimulateFilter(req SimRequest) (SimResult, error) {
	out := SimResult{Items: []filtersim.Entry{}, Drops: []filtersim.Fate{}, Profiles: []string{}}
	for _, p := range s.eng.Profiles() {
		out.Profiles = append(out.Profiles, p.Name)
		if p.Active {
			out.Active = p.Name
		}
		if p.Active && req.Profile == "" || p.Name == req.Profile {
			out.Profile = p.Name
		}
	}
	cfg, err := s.eng.ProfileConfig(req.Profile)
	if err != nil {
		return out, err
	}
	if req.Threshold >= 0 {
		cfg.MinValue, cfg.MinValueUnit, cfg.ThresholdOff = req.Threshold, "exalted", req.Threshold == 0
		if req.Threshold == 0 {
			cfg.MinValue = 1 // kept valid; it is not used
		}
	}
	made, catalogue, err := s.simulated(cfg)
	if err != nil {
		return out, err
	}
	out.Strictness = neversink.Presets[min(max(made.cfg.Strictness, 0), len(neversink.Presets)-1)]
	out.ThresholdEx, out.Off, out.DivineEx, out.PricesAt = made.thresholdEx, made.cfg.ThresholdOff, made.divineEx, made.pricesAt
	names := make(map[string]bool, len(req.Names))
	for _, n := range req.Names {
		names[n] = true
	}
	area := simArea(req.Area)
	out.Items = made.sim.Judge(catalogue, area, func(e *filtersim.Entry) bool {
		return req.All || names[e.Name] || req.Cat != "" && e.Cat == req.Cat && (req.Class == "" || e.Class == req.Class)
	})
	for _, d := range req.Drops {
		out.Drops = append(out.Drops, made.sim.Try(d, area))
	}
	return out, nil
}

// simArea keeps an area level within the game's.
func simArea(level int) int {
	if level <= 0 {
		return 79
	}
	return min(level, 86)
}

// SimulateWritten tells whether the filter file the game reads gives the
// same answers as the current settings. They differ while an update is due,
// and when something else has written the file.
func (s *AppService) SimulateWritten(area int) (SimWritten, error) {
	out := SimWritten{Names: []string{}}
	path, err := s.eng.FilterPath()
	if err != nil {
		return out, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, nil // no file yet: Exists says so
	}
	out.Exists = true
	made, catalogue, err := s.simulated(s.eng.Config())
	if err != nil {
		return out, err
	}
	area = simArea(area)
	now := made.sim.Judge(catalogue, area, nil)
	game := filtersim.New(string(raw), made.cfg).Judge(catalogue, area, nil)
	for i := range now {
		if sameFate(now[i].Rows, game[i].Rows) {
			continue
		}
		if out.Differ++; len(out.Names) < 5 {
			out.Names = append(out.Names, now[i].Name)
		}
	}
	return out, nil
}

// sameFate compares what the player would see, not how it is drawn or why.
func sameFate(a, b []filtersim.Row) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].V != b[i].V || a[i].Plain != b[i].Plain || len(a[i].When) != len(b[i].When) {
			return false
		}
		for j := range a[i].When {
			if !reflect.DeepEqual(a[i].When[j].Bounds, b[i].When[j].Bounds) {
				return false
			}
		}
	}
	return true
}

// ShowFilterSim opens the filter simulation.
func (s *AppService) ShowFilterSim() {
	if s.simWindow == nil {
		return
	}
	s.pages.with(s.simWindow, func() {
		s.HidePanel()
		s.simWindow.Show()
		s.simWindow.UnMinimise()
		s.simWindow.Focus()
		s.simWindow.tell("filtersim-shown", nil)
	})
}
