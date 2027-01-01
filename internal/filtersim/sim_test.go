package filtersim

import (
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"poe2filter/internal/filter"
	"poe2filter/internal/filtereval"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

const sample = `
Show
	Rarity Rare
	SetBorderColor 1 2 3 255
	SetFontSize 20
	Continue
Show # $type->gold $tier->big
	BaseType == "Gold"
	StackSize >= 2000
	PlayEffect Orange Temp
Hide
	BaseType == "Gold"
Show
	Class == "Body Armours"
	Rarity Normal Magic
	Quality >= 25
Show
	Class == "Body Armours"
	Sockets >= 3
	ItemLevel >= 82
	Corrupted False
	SetFontSize 45
	PlayAlertSound 6 300
Show
	Class == "Jewels"
	Rarity Rare
	UnidentifiedItemTier >= 5
Show
	Class == "Rings"
	AreaLevel <= 40
Show
	Height 1
	Class == "Belts"
Hide
	Class == "Body Armours" "Jewels" "Rings" "Belts"
`

func row(t *testing.T, s *Sim, base, rarity string, area int) Row {
	t.Helper()
	it := gameItems()[strings.ToLower(base)]
	if it == nil {
		t.Fatalf("no item %q", base)
	}
	return s.judge(it, rarityRank(rarity), area)
}

func TestJudgeSaysExactlyWhen(t *testing.T) {
	s := New(sample, filter.Config{})
	for _, c := range []struct {
		base, rarity string
		area         int
		v            string
		when         [][]Bound
	}{
		{"Gold", "Normal", 79, Depends, [][]Bound{{{"StackSize", 2000, maxStack, false, true}}}},
		{"Vile Robe", "Normal", 79, Depends, [][]Bound{
			{{"Quality", 25, 30, false, true}},
			{{"Sockets", 3, 3, false, true}, {"ItemLevel", 82, 86, false, true}, {"Corrupted", 0, 0, true, false}}}},
		// Low areas do not reach item level 82, and rares have no quality rule.
		{"Vile Robe", "Rare", 66, Hidden, nil},
		{"Sapphire", "Rare", 79, Depends, [][]Bound{{{"UnidentifiedItemTier", 5, 5, false, true}}}},
		{"Sapphire", "Magic", 79, Hidden, nil},
		{"Gold Ring", "Unique", 30, Shown, nil},
		{"Gold Ring", "Unique", 79, Hidden, nil},
		{"Heavy Belt", "Normal", 79, Shown, nil}, // two wide, one high
		{"Divine Orb", "Normal", 79, Shown, nil}, // no rule at all
	} {
		r := row(t, s, c.base, c.rarity, c.area)
		var got [][]Bound
		for _, w := range r.When {
			got = append(got, w.Bounds)
		}
		if r.V != c.v || !reflect.DeepEqual(got, c.when) {
			t.Errorf("%s %s in %d = %s %+v, want %s %+v", c.rarity, c.base, c.area, r.V, got, c.v, c.when)
		}
	}
}

func TestLooksAddUp(t *testing.T) {
	s := New(sample, filter.Config{})
	f := s.Try(Drop{Base: "Vile Robe", Rarity: "Rare", Set: map[string]int{"Sockets": 3, "ItemLevel": 82}}, 79)
	if !f.Show || f.Look.Border != "1 2 3 255" || f.Look.Font != 45 || !f.Look.Sound || f.Look.Text != "255 255 119" {
		t.Errorf("look = %+v", f)
	}
	if g := row(t, s, "Gold", "Normal", 79); g.When[0].Look.Beam != "Orange Temp" || g.Look.Beam != "" {
		t.Errorf("gold looks = %+v", g)
	}
	if f := s.Try(Drop{Base: "No Such Thing"}, 79); f.Known {
		t.Error("an unknown base has a fate")
	}
}

// A row must agree with the rules for any drop, not only the ones it tried.
func checkRows(t *testing.T, s *Sim, names []string) {
	t.Helper()
	rng := rand.New(rand.NewSource(7))
	items := gameItems()
	for range 4000 {
		it := items[names[rng.Intn(len(names))]]
		rarity := rng.Intn(4)
		if it.kind == kindStack || it.kind == kindFixed {
			rarity = 0
		}
		area := []int{30, 66, 79}[rng.Intn(3)]
		r := s.judge(it, rarity, area)
		f := plainDrop(it, rarity, area)
		drawn := map[string]int{}
		for k, l := range limits(f) {
			drawn[k] = l[0] + rng.Intn(l[1]-l[0]+1)
			f.set(k, drawn[k])
		}
		want, _ := decide(s.rulesFor(it), &f)
		flip := false
		for _, w := range r.When {
			in := true
			for _, b := range w.Bounds {
				in = in && drawn[b.Key] >= b.From && drawn[b.Key] <= b.To
			}
			flip = flip || in
		}
		if (r.Plain != flip) != shows(want) {
			t.Fatalf("%s %s %v in %d: row %+v says %v, the rules %v", Rarities[rarity], it.Name, drawn, area, r, r.Plain != flip, shows(want))
		}
	}
}

func TestRowsHoldForEveryDrop(t *testing.T) {
	checkRows(t, New(sample, filter.Config{}), []string{"gold", "vile robe", "sapphire", "gold ring", "heavy belt", "divine orb", "waystone (tier 15)"})
}

// The same drops through the evaluator that answers for copied items.
func checkAgainstEval(t *testing.T, text string, names []string) {
	t.Helper()
	s, blocks := New(text, filter.Config{}), filtereval.Parse(text)
	rng := rand.New(rand.NewSource(3))
	items, sure := gameItems(), 0
	for range 3000 {
		it := items[names[rng.Intn(len(names))]]
		rarity := 0
		if it.kind == kindGear || it.kind == kindSmall {
			rarity = rng.Intn(4)
		}
		f := plainDrop(it, rarity, []int{30, 66, 79}[rng.Intn(3)])
		for k, l := range limits(f) {
			f.set(k, l[0]+rng.Intn(min(40, l[1]-l[0]+1)))
		}
		r, _ := decide(s.rulesFor(it), &f)
		res := filtereval.Evaluate(blocks, filtereval.Facts{Class: it.Class, BaseType: it.Name, Rarity: Rarities[rarity],
			ItemLevel: f.ilvl, Quality: f.quality, Sockets: f.sockets, StackSize: f.stack, GemLevel: f.gem, WaystoneTier: f.way,
			Identified: f.identified, Corrupted: f.corrupted, AreaLevel: f.area})
		line, want := 0, 0
		if r != nil {
			line = r.block.Line
		}
		if res.Final != nil {
			want = res.Final.Block.Line
		}
		if line == want {
			sure++
			continue
		}
		// It may only differ where the evaluator said it could not know.
		maybe := false
		for _, m := range res.Maybe {
			maybe = maybe || m.Block.Line == line
		}
		if !maybe && len(res.Maybe) < 3 {
			t.Fatalf("%+v %s: line %d, the evaluator says %d", f, it.Name, line, want)
		}
	}
	if sure < 2000 {
		t.Errorf("only %d of 3000 drops were certain in both", sure)
	}
}

func TestAgreesWithTheEvaluator(t *testing.T) {
	checkAgainstEval(t, sample, []string{"gold", "vile robe", "gold ring", "divine orb", "waystone (tier 15)"})
}

// A whole filter as the app writes it: POE2_FILTER_FILE=<path>.
func TestRealFilter(t *testing.T) {
	path := os.Getenv("POE2_FILTER_FILE")
	if path == "" {
		t.Skip("POE2_FILTER_FILE is not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range Catalogue(nil, nil) {
		names = append(names, strings.ToLower(e.Base))
	}
	names = append(names, "divine orb", "orb of transmutation", "omen of light", "uncut skill gem (level 19)", "breach splinter")
	checkAgainstEval(t, string(raw), names)
	checkRows(t, New(string(raw), filter.Config{}), names)
	for _, r := range New(string(raw), filter.Config{}).rules {
		for _, c := range r.conds {
			if _, ok := (&facts{it: &Item{}}).value(c.key); !ok && c.key != "HasExplicitMod" {
				t.Errorf("line %d asks for %s, which the simulation does not know", r.block.Line, c.key)
			}
		}
	}
}

func TestCatalogue(t *testing.T) {
	snap := &prices.Snapshot{
		Currency: []prices.CurrencyPrice{{Name: "Divine Orb", Category: "currency", ValueEx: 300}, {Name: "Not In The Game", ValueEx: 9}},
		UniqueBases: map[string]prices.UniqueBase{
			"Heavy Belt": {Uniques: []prices.Unique{{Name: "Headhunter", ValueEx: 90000}}},
			"Ruby":       {Uniques: []prices.Unique{{Name: "Grand Spectrum", ValueEx: 800}}},
		},
	}
	list := Catalogue(snap, []trade.UniqueItem{{Name: "Headhunter", Base: "Heavy Belt"}, {Name: "Grand Spectrum", Base: "Emerald"}})
	got := map[string]Entry{}
	for _, e := range list {
		if strings.HasPrefix(e.Base, "Runeforged") || strings.HasPrefix(e.Base, "Runemastered") {
			t.Errorf("%s never drops", e.Base)
		}
		if _, twice := got[e.Cat+"|"+e.Name]; twice {
			t.Errorf("%s is listed twice", e.Name)
		}
		got[e.Cat+"|"+e.Name] = e
	}
	if e := got["uniques|Headhunter"]; e.Base != "Heavy Belt" || e.Ex != 90000 {
		t.Errorf("Headhunter = %+v", e)
	}
	for _, name := range []string{"uniques|Grand Spectrum (Ruby)", "uniques|Grand Spectrum (Emerald)", "currency|Divine Orb", "currency|Gold", "gear|Vile Robe", "maps|Waystone (Tier 15)", "small|Sapphire"} {
		if _, ok := got[name]; !ok {
			t.Errorf("%s is missing", name)
		}
	}
	if list[0].Name != "Headhunter" {
		t.Errorf("the most valuable is %s", list[0].Name)
	}
	if n := len(got["gear|Heavy Belt"].rarities); n != 4 {
		t.Errorf("Heavy Belt has %d rarities, want its unique too", n)
	}
	judged := New(sample, filter.Config{}).Judge(list, 79, func(e *Entry) bool { return e.Name == "Gold" })
	if len(judged) != 1 || len(judged[0].Rows) != 1 || judged[0].Rows[0].V != Depends {
		t.Errorf("judged = %+v", judged)
	}
}
