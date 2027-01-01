package filtersim

import (
	"sort"

	"poe2filter/internal/trade"
)

// What a row says about a drop of that rarity.
const (
	Shown   = "show" // whatever it is like
	Hidden  = "hide" // whatever it is like
	Depends = "part" // on what its When lists
)

// Row is the fate of an item's drops of one rarity.
type Row struct {
	Rarity string `json:"rarity"`
	V      string `json:"v"`
	// Plain: a drop with nothing special about it is shown. For Depends,
	// every When is then a way to be hidden, and otherwise one to be shown.
	Plain bool   `json:"plain"`
	When  []When `json:"when"`
	Look  Look   `json:"look"`
	Why   Why    `json:"why"`
}

// When is a set of drops whose fate is the other one: every property named
// lies within its bounds, the rest can be anything.
type When struct {
	Bounds []Bound `json:"bounds"`
	Look   Look    `json:"look"`
	Why    Why     `json:"why"`
}

// Bound is the range of one property ("StackSize", "ItemLevel", "Sockets",
// "Quality", "UnidentifiedItemTier", "Corrupted"). Least and Most tell that
// From or To is as far as the property goes, so that end says nothing.
type Bound struct {
	Key   string `json:"key"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Least bool   `json:"least"`
	Most  bool   `json:"most"`
}

// properties a drop can differ in, in the order they are said.
var properties = []string{"StackSize", "Quality", "Sockets", "ItemLevel", "UnidentifiedItemTier", "Corrupted"}

func (f *facts) set(key string, v int) {
	switch key {
	case "StackSize":
		f.stack = v
	case "ItemLevel":
		f.ilvl = v
	case "Sockets":
		f.sockets = v
	case "Quality":
		f.quality = v
	case "UnidentifiedItemTier":
		f.tier = v
	case "Corrupted":
		f.corrupted = v != 0
	}
}

// maxStack is beyond any pile the game drops.
const maxStack = 9999

// plainDrop is an item with nothing special about it: one of it, at the
// area's level, without quality or sockets. What is not Normal drops
// unidentified.
func plainDrop(it *Item, rarity, area int) facts {
	f := facts{it: it, rarity: rarity, area: area, ilvl: area, stack: 1, identified: rarity == 0}
	f.gem = nameNumber(it.Name, "Level")
	if it.Class == "Waystones" {
		f.way = nameNumber(it.Name, "Tier")
	}
	if rarity == 2 && (it.kind == kindGear || it.Class == "Jewels") {
		f.tier = 1
	}
	return f
}

// limits are the properties that can differ between drops of the item, each
// from a plain drop's value to the most it can be.
func limits(f facts) map[string][2]int {
	// A monster's drop is at most a few levels over its area; maps add more.
	top := f.area + 3
	if f.area >= 75 {
		top = 86
	}
	out := map[string][2]int{}
	switch f.it.kind {
	case kindStack:
		out["StackSize"] = [2]int{1, maxStack}
	case kindGear:
		out["ItemLevel"] = [2]int{f.area, top}
		out["Corrupted"] = [2]int{0, 1}
		if f.rarity < 3 {
			if n := trade.ExceptionalSocketMin(f.it.Class); n > 0 {
				out["Sockets"] = [2]int{0, n}
			}
			if f.it.hasQuality() {
				out["Quality"] = [2]int{0, 30}
			}
		}
	case kindSmall:
		out["ItemLevel"] = [2]int{f.area, top}
		if f.it.Class == "Waystones" || f.it.Class == "Jewels" {
			out["Corrupted"] = [2]int{0, 1}
		}
	}
	if f.tier > 0 {
		out["UnidentifiedItemTier"] = [2]int{1, 5}
	}
	return out
}

// axis is a property and the values at which a rule can change its mind.
// Between two of them nothing changes.
type axis struct {
	key  string
	vals []int
	top  int
}

func axes(rules []*rule, f facts) []axis {
	lim := limits(f)
	points := map[string]map[int]bool{}
	for k, l := range lim {
		points[k] = map[int]bool{l[0]: true}
	}
	for _, r := range rules {
		for _, c := range r.conds {
			l, ok := lim[c.key]
			if !ok {
				continue
			}
			for _, v := range c.vals {
				// ">= v" changes at v, "<= v" and "= v" after it.
				for _, p := range []int{v, v + 1} {
					if p > l[0] && p <= l[1] {
						points[c.key][p] = true
					}
				}
			}
			if c.key == "Corrupted" {
				points[c.key][1] = true
			}
		}
	}
	var out []axis
	for _, k := range properties {
		if len(points[k]) < 2 {
			continue
		}
		a := axis{key: k, top: lim[k][1]}
		for v := range points[k] {
			a.vals = append(a.vals, v)
		}
		sort.Ints(a.vals)
		out = append(out, a)
	}
	return out
}

// judge finds the fate of an item's drops of one rarity: a plain drop's, and
// exactly which others have the opposite one. It tries every combination of
// the values its rules look at, so nothing in the answer is a guess.
func (s *Sim) judge(it *Item, rarity, area int) Row {
	rules := s.rulesFor(it)
	plain := plainDrop(it, rarity, area)
	final, lent := decide(rules, &plain)
	row := Row{Rarity: Rarities[rarity], V: Hidden, Plain: shows(final), When: []When{},
		Look: lookOf(it, rarity, final, lent), Why: s.why(final)}
	if row.Plain {
		row.V = Shown
	}
	ax := axes(rules, plain)
	// Every combination has a number, its digits the values' places.
	n, step := 1, make([]int, len(ax))
	for i, a := range ax {
		step[i] = n
		n *= len(a.vals)
	}
	digit := func(c, i int) int { return c / step[i] % len(ax[i].vals) }
	at := func(c int) facts {
		f := plain
		for i, a := range ax {
			f.set(a.key, a.vals[digit(c, i)])
		}
		return f
	}
	flips, found := make([]bool, n), false
	for c := range n {
		f := at(c)
		r, _ := decide(rules, &f)
		flips[c] = shows(r) != row.Plain
		found = found || flips[c]
	}
	if !found {
		return row
	}
	row.V = Depends

	within := func(c int, lo, hi []int) bool {
		for i := range ax {
			if d := digit(c, i); d < lo[i] || d > hi[i] {
				return false
			}
		}
		return true
	}
	allFlip := func(lo, hi []int) bool {
		for c := range n {
			if !flips[c] && within(c, lo, hi) {
				return false
			}
		}
		return true
	}
	// Say them in as few sentences as there are: from each drop not covered
	// yet, widen every property as far as all drops in between agree.
	covered := make([]bool, n)
	for c := range n {
		if !flips[c] || covered[c] {
			continue
		}
		lo, hi := make([]int, len(ax)), make([]int, len(ax))
		for i := range ax {
			lo[i] = digit(c, i)
			hi[i] = lo[i]
		}
		for i := len(ax) - 1; i >= 0; i-- {
			for hi[i]+1 < len(ax[i].vals) {
				if hi[i]++; !allFlip(lo, hi) {
					hi[i]--
					break
				}
			}
			for lo[i] > 0 {
				if lo[i]--; !allFlip(lo, hi) {
					lo[i]++
					break
				}
			}
		}
		w := When{}
		for i, a := range ax {
			b := Bound{Key: a.key, From: a.vals[lo[i]], To: a.top, Least: lo[i] == 0, Most: hi[i] == len(a.vals)-1}
			if !b.Most {
				b.To = a.vals[hi[i]+1] - 1
			}
			if !b.Least || !b.Most {
				w.Bounds = append(w.Bounds, b)
			}
		}
		for d := range n {
			covered[d] = covered[d] || within(d, lo, hi)
		}
		f := at(c)
		r, lent := decide(rules, &f)
		w.Look, w.Why = lookOf(it, rarity, r, lent), s.why(r)
		row.When = append(row.When, w)
	}
	sort.SliceStable(row.When, func(i, j int) bool { return len(row.When[i].Bounds) < len(row.When[j].Bounds) })
	return row
}
