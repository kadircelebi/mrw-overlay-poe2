package filtersim

import (
	"runtime"
	"sort"
	"strings"
	"sync"

	"poe2filter/internal/filter"
	"poe2filter/internal/filtereval"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

// Sim is a whole filter, ready to be asked about drops.
type Sim struct {
	cfg   filter.Config
	rules []rule

	mu     sync.Mutex
	byItem map[string][]*rule
}

// New reads a filter's text. cfg are the settings it was made with, which
// name its groups.
func New(text string, cfg filter.Config) *Sim {
	s := &Sim{cfg: cfg, byItem: map[string][]*rule{}}
	blocks := filtereval.Parse(text)
	s.rules = make([]rule, len(blocks))
	for i := range blocks {
		s.rules[i] = readRule(&blocks[i])
	}
	return s
}

// rulesFor are the rules whose class and base conditions take the item.
func (s *Sim) rulesFor(it *Item) []*rule {
	s.mu.Lock()
	got, ok := s.byItem[it.Name]
	s.mu.Unlock()
	if ok {
		return got
	}
	list := []*rule{}
next:
	for i := range s.rules {
		for _, c := range s.rules[i].block.Conds {
			if c.Key == "Class" && !named(c, it.Class) || c.Key == "BaseType" && !named(c, it.Name) {
				continue next
			}
		}
		list = append(list, &s.rules[i])
	}
	s.mu.Lock()
	s.byItem[it.Name] = list
	s.mu.Unlock()
	return list
}

// Why is the rule that decided. Code is one of our sections' (see
// filter.Config.SectionCode), "neversink" for the base filter's own rules or
// "none" when no rule takes the drop.
type Why struct {
	Code    string `json:"code"`
	Group   string `json:"group"`   // the player's name for the group
	Section string `json:"section"` // the heading the rule stands under
	Line    int    `json:"line"`
}

func (s *Sim) why(r *rule) Why {
	if r == nil {
		return Why{Code: "none"}
	}
	w := Why{Code: "neversink", Section: r.block.Section, Line: r.block.Line}
	if r.block.Source == filtereval.SourceOurs {
		if w.Code, w.Group = s.cfg.SectionCode(r.block.Section); w.Code == "" {
			w.Code = "other"
		}
	}
	return w
}

// Drop is one exact drop: an item, its rarity and what is special about it.
type Drop struct {
	Base   string         `json:"base"`
	Rarity string         `json:"rarity"`
	Set    map[string]int `json:"set"`
}

// Fate is what becomes of it.
type Fate struct {
	Known bool   `json:"known"` // the base is one the game has
	Show  bool   `json:"show"`
	Look  Look   `json:"look"`
	Why   Why    `json:"why"`
	Rule  string `json:"rule"` // as written in the filter
}

// Try tells the fate of one exact drop in an area of that level.
func (s *Sim) Try(d Drop, area int) Fate {
	it := gameItems()[strings.ToLower(d.Base)]
	if it == nil {
		return Fate{}
	}
	rarity := rarityRank(d.Rarity)
	f := plainDrop(it, rarity, area)
	for k, v := range d.Set {
		f.set(k, v)
	}
	r, lent := decide(s.rulesFor(it), &f)
	out := Fate{Known: true, Show: shows(r), Look: lookOf(it, rarity, r, lent), Why: s.why(r)}
	if r != nil {
		out.Rule = r.block.Text
	}
	return out
}

// Entry is an item of the catalogue with the fate of its drops.
type Entry struct {
	// Name is how the player knows it: a unique by its own name, though the
	// ground shows only its Base.
	Name  string `json:"name"`
	Base  string `json:"base"`
	Class string `json:"class"`
	// Cat is the kind of loot: currency, runes, essences, omens, gems, maps,
	// uniques, small (jewels, charms, flasks) or gear.
	Cat string `json:"cat"`
	// Ex is the price in Exalted Orbs; 0 when it has none.
	Ex   float64 `json:"ex"`
	Drop int     `json:"drop"`
	// Sockets is how many an exceptional drop can have, 0 for none; Quality
	// whether it can drop with quality.
	Sockets int   `json:"sockets"`
	Quality bool  `json:"quality"`
	Rows    []Row `json:"rows"`

	it       *Item
	rarities []int
}

// category of a price list entry.
func category(priced string, it *Item) string {
	switch {
	case strings.HasPrefix(it.Class, "Uncut"), priced == "lineagesupportgems":
		return "gems"
	case priced == "runes", priced == "soulcores", priced == "idol", priced == "idols":
		return "runes"
	case priced == "essences":
		return "essences"
	case priced == "ritual":
		return "omens"
	case priced == "fragments", priced == "vaultkeys":
		return "maps"
	}
	return "currency"
}

// Catalogue lists what can drop and is worth asking about: everything with a
// price, every unique and every base, the most valuable first.
func Catalogue(snap *prices.Snapshot, uniques []trade.UniqueItem) []Entry {
	items := gameItems()
	var out []Entry
	seen := map[string]bool{}
	add := func(e Entry, base string, rarities ...int) {
		it := items[strings.ToLower(base)]
		key := e.Cat + "|" + strings.ToLower(e.Name)
		if it == nil || seen[key] {
			return
		}
		seen[key] = true
		e.Base, e.Class, e.Drop, e.it, e.rarities = it.Name, it.Class, it.Drop, it, rarities
		if it.kind == kindGear {
			e.Sockets, e.Quality = trade.ExceptionalSocketMin(it.Class), it.hasQuality()
		}
		out = append(out, e)
	}

	priced := map[string]bool{}
	if snap != nil {
		for _, c := range snap.Currency {
			if it := items[strings.ToLower(c.Name)]; it != nil && it.kind != kindGear {
				priced[strings.ToLower(it.Name)] = true
				add(Entry{Name: it.Name, Cat: category(c.Category, it), Ex: c.ValueEx}, it.Name, 0)
			}
		}
	}

	// Uniques: the priced ones, then those without a price. One found on
	// several bases is a line for each, since the ground shows the base.
	type unique struct {
		trade.UniqueItem
		ex float64
	}
	var all []unique
	if snap != nil {
		for base, u := range snap.UniqueBases {
			for _, q := range u.Uniques {
				all = append(all, unique{trade.UniqueItem{Name: q.Name, Base: base}, q.ValueEx})
			}
		}
		sort.Slice(all, func(i, j int) bool {
			return all[i].Name+"|"+all[i].Base < all[j].Name+"|"+all[j].Base
		})
	}
	for _, u := range uniques {
		all = append(all, unique{u, 0})
	}
	bases, hasUnique := map[string]map[string]bool{}, map[string]bool{}
	for _, u := range all {
		b := strings.ToLower(u.Base)
		if items[b] == nil {
			continue
		}
		if bases[u.Name] == nil {
			bases[u.Name] = map[string]bool{}
		}
		bases[u.Name][b], hasUnique[b] = true, true
	}
	for _, u := range all {
		name := u.Name
		if len(bases[name]) > 1 {
			name += " (" + u.Base + ")"
		}
		add(Entry{Name: name, Cat: "uniques", Ex: u.ex}, u.Base, 3)
	}

	known := map[string]bool{}
	for _, n := range trade.BaseNames() {
		known[strings.ToLower(n)] = true
	}
	for key, it := range items {
		switch {
		case priced[key]:
		case it.kind == kindGear && known[key]:
			rarities := []int{0, 1, 2}
			if hasUnique[key] {
				rarities = append(rarities, 3)
			}
			add(Entry{Name: it.Name, Cat: "gear"}, it.Name, rarities...)
		case it.Class == "Waystones" || it.Class == "Tablet":
			add(Entry{Name: it.Name, Cat: "maps"}, it.Name, 0, 1, 2)
		case it.Class == "Jewels":
			add(Entry{Name: it.Name, Cat: "small"}, it.Name, 0, 1, 2)
		case it.Class == "Relics":
			add(Entry{Name: it.Name, Cat: "small"}, it.Name, 1)
		case it.kind == kindSmall:
			add(Entry{Name: it.Name, Cat: "small"}, it.Name, 0, 1)
		case key == "gold":
			add(Entry{Name: it.Name, Cat: "currency"}, it.Name, 0)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ex != out[j].Ex {
			return out[i].Ex > out[j].Ex
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Judge fills in the rows of the catalogue entries that pick takes (all of
// them when it is nil) for drops in an area of that level.
func (s *Sim) Judge(list []Entry, area int, pick func(*Entry) bool) []Entry {
	out := make([]Entry, 0, len(list))
	for i := range list {
		if pick == nil || pick(&list[i]) {
			out = append(out, list[i])
		}
	}
	var wg sync.WaitGroup
	next := make(chan *Entry)
	for range max(1, runtime.NumCPU()-1) {
		wg.Go(func() {
			for e := range next {
				e.Rows = make([]Row, 0, len(e.rarities))
				for _, r := range e.rarities {
					e.Rows = append(e.Rows, s.judge(e.it, r, area))
				}
			}
		})
	}
	for i := range out {
		next <- &out[i]
	}
	close(next)
	wg.Wait()
	return out
}
