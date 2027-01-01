package filtersim

import (
	"strconv"
	"strings"

	"poe2filter/internal/filtereval"
)

// Rarities in the order the filter language compares them.
var Rarities = []string{"Normal", "Magic", "Rare", "Unique"}

func rarityRank(s string) int {
	for i, r := range Rarities {
		if strings.EqualFold(r, s) {
			return i
		}
	}
	return 0
}

// facts are one drop, every one of them known.
type facts struct {
	it                                    *Item
	rarity, ilvl, quality, sockets, stack int
	gem, way, area, tier                  int
	identified, corrupted                 bool
}

// cond is a condition about a drop's properties, read once.
type cond struct {
	key  string
	op   string
	vals []int
}

// rule is a block of the filter; its class and base conditions are decided
// once for each base (see Sim.rulesFor), the rest for each drop.
type rule struct {
	block *filtereval.Block
	conds []cond
	look  [][2]string
}

var flagKeys = map[string]bool{"Identified": true, "Corrupted": true, "TwiceCorrupted": true, "Mirrored": true,
	"Fractured": true, "FracturedItem": true, "AnyEnchantment": true, "AlwaysShow": true, "HasVaalUniqueMod": true}

var lookKeys = map[string]bool{"SetFontSize": true, "SetTextColor": true, "SetBorderColor": true, "SetBackgroundColor": true,
	"PlayEffect": true, "MinimapIcon": true, "PlayAlertSound": true, "CustomAlertSound": true, "CustomAlertSoundOptional": true}

func readRule(b *filtereval.Block) rule {
	r := rule{block: b}
	for _, c := range b.Conds {
		if c.Key == "Class" || c.Key == "BaseType" {
			continue
		}
		n := cond{key: c.Key, op: c.Op}
		if n.op == "" {
			n.op = "="
		}
		switch {
		case c.Key == "Rarity":
			for _, v := range c.Values {
				n.vals = append(n.vals, rarityRank(v))
			}
		case flagKeys[c.Key]:
			want := len(c.Values) > 0 && strings.EqualFold(c.Values[0], "true")
			if n.op == "!=" || n.op == "!" {
				want = !want
			}
			n.op, n.vals = "=", []int{number(want)}
		default:
			for _, v := range c.Values {
				if i, err := strconv.Atoi(v); err == nil {
					n.vals = append(n.vals, i)
				}
			}
		}
		r.conds = append(r.conds, n)
	}
	for _, line := range strings.Split(b.Text, "\n")[1:] {
		line, _, _ = strings.Cut(line, "#")
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if lookKeys[key] {
			r.look = append(r.look, [2]string{key, strings.TrimSpace(value)})
		}
	}
	return r
}

func number(b bool) int {
	if b {
		return 1
	}
	return 0
}

// value is the drop's side of a condition; ok is false for one that a drop
// lying on the ground never meets (the modifiers of an unidentified item).
func (f *facts) value(key string) (v int, ok bool) {
	switch key {
	case "Rarity":
		return f.rarity, true
	case "ItemLevel":
		return f.ilvl, true
	case "Quality":
		return f.quality, true
	case "Sockets":
		return f.sockets, true
	case "StackSize":
		return max(1, f.stack), true
	case "GemLevel":
		return f.gem, true
	case "WaystoneTier":
		return f.way, true
	case "AreaLevel":
		return f.area, true
	case "UnidentifiedItemTier":
		return f.tier, true
	case "Width":
		return f.it.W, true
	case "Height":
		return f.it.H, true
	case "DropLevel":
		return f.it.Drop, true
	case "Identified":
		return number(f.identified), true
	case "Corrupted":
		return number(f.corrupted), true
	case "AlwaysShow":
		return number(f.it.Always), true
	case "TwiceCorrupted", "Mirrored", "Fractured", "FracturedItem", "AnyEnchantment", "HasVaalUniqueMod":
		return 0, true
	}
	return 0, false
}

func (c *cond) holds(f *facts) bool {
	have, ok := f.value(c.key)
	if !ok {
		return false
	}
	if c.op == "!=" || c.op == "!" {
		for _, v := range c.vals {
			if have == v {
				return false
			}
		}
		return true
	}
	for _, v := range c.vals {
		switch c.op {
		case "<":
			ok = have < v
		case "<=":
			ok = have <= v
		case ">":
			ok = have > v
		case ">=":
			ok = have >= v
		default:
			ok = have == v
		}
		if ok {
			return true
		}
	}
	return false
}

// named applies a Class or BaseType condition: "==" is the whole name, else
// a value is enough when it is part of it.
func named(c filtereval.Cond, have string) bool {
	hit := false
	have = strings.ToLower(have)
	for _, v := range c.Values {
		v = strings.ToLower(v)
		if c.Op == "==" && have == v || c.Op != "==" && v != "" && strings.Contains(have, v) {
			hit = true
			break
		}
	}
	return hit != (c.Op == "!=" || c.Op == "!")
}

// decide walks the rules top to bottom: the first that takes the drop and
// does not say Continue is the one that counts, those before it lend it
// their looks. nil when no rule takes it: the game shows it plainly.
func decide(rules []*rule, f *facts) (final *rule, lent []*rule) {
next:
	for _, r := range rules {
		for i := range r.conds {
			if !r.conds[i].holds(f) {
				continue next
			}
		}
		if r.block.Continue {
			lent = append(lent, r)
			continue
		}
		return r, lent
	}
	// A rule that says Continue with nothing after it still decides.
	if n := len(lent); n > 0 {
		return lent[n-1], lent[:n-1]
	}
	return nil, nil
}

func shows(r *rule) bool { return r == nil || r.block.Action != filtereval.Hide }

// Look is how a drop's label is drawn: colours are "R G B A", Beam is the
// light over it ("Red", "Red Temp").
type Look struct {
	Font   int    `json:"font"`
	Text   string `json:"text"`
	Border string `json:"border"`
	Bg     string `json:"bg"`
	Beam   string `json:"beam"`
	Sound  bool   `json:"sound"`
}

// The game's own label where no rule says otherwise.
func plainLook(it *Item, rarity int) Look {
	l := Look{Font: 32, Bg: "0 0 0 190", Text: "200 200 200"}
	switch {
	case rarity == 1:
		l.Text = "136 136 255"
	case rarity == 2:
		l.Text = "255 255 119"
	case rarity == 3:
		l.Text = "175 96 37"
	case strings.HasSuffix(it.Class, "Gems"):
		l.Text = "27 162 155"
	case it.kind == kindStack:
		l.Text = "170 158 130"
	}
	return l
}

func lookOf(it *Item, rarity int, final *rule, lent []*rule) Look {
	l := plainLook(it, rarity)
	draw := func(r *rule) {
		for _, kv := range r.look {
			switch v := kv[1]; kv[0] {
			case "SetFontSize":
				if n, err := strconv.Atoi(v); err == nil {
					l.Font = n
				}
			case "SetTextColor":
				l.Text = v
			case "SetBorderColor":
				l.Border = v
			case "SetBackgroundColor":
				l.Bg = v
			case "PlayEffect":
				if l.Beam = v; v == "None" {
					l.Beam = ""
				}
			case "PlayAlertSound", "CustomAlertSound", "CustomAlertSoundOptional":
				l.Sound = v != "" && v != "None"
			}
		}
	}
	for _, r := range lent {
		draw(r)
	}
	if final != nil {
		draw(final)
	}
	return l
}
