package overlay

import (
	"testing"

	"poe2filter/internal/prices"
)

func TestQuoteCurrency(t *testing.T) {
	snap := &prices.Snapshot{
		Rates:    prices.Rates{DivineEx: 400, ChaosEx: 8},
		Currency: []prices.CurrencyPrice{{Name: "Orb of Annulment", Category: "Currency", ValueEx: 30}},
	}
	if q := QuoteCurrency(snap, "orb of annulment"); !q.Found || q.ValueEx != 30 || q.Name != "Orb of Annulment" || q.DivineEx != 400 {
		t.Errorf("listed currency: %+v", q)
	}
	for name, want := range map[string]float64{"Exalted Orb": 1, "Divine Orb": 400, "Chaos Orb": 8} {
		if q := QuoteCurrency(snap, name); !q.Found || q.ValueEx != want {
			t.Errorf("%s from rates: %+v", name, q)
		}
	}
	if q := QuoteCurrency(snap, "Slipstrike Vest"); q.Found {
		t.Errorf("gear must not be quoted: %+v", q)
	}
	if q := QuoteCurrency(nil, "Chaos Orb"); q.Found {
		t.Errorf("no snapshot, no quote: %+v", q)
	}
}

func TestQuoteCurrencyTrend(t *testing.T) {
	week := func(v ...float64) []*float64 {
		out := make([]*float64, len(v))
		for i := range v {
			if v[i] > 0 {
				out[i] = &v[i]
			}
		}
		return out
	}
	snap := &prices.Snapshot{
		Rates: prices.Rates{DivineEx: 400, ChaosEx: 27},
		Currency: []prices.CurrencyPrice{{Name: "Omen of Light", ValueEx: 800}, {Name: "Orb of Alchemy", ValueEx: 2},
			{Name: "Orb of Annulment", ValueEx: 176.04},
			{Name: "Vision Rune", ValueEx: 2}},
		// The Exalted Orb halves against the Divine Orb; -1 is no trades.
		Trends: map[string][]*float64{
			"omen of light":  week(1, -1, 2),
			"orb of alchemy": week(0.005, -1, 0.005),
			// 0.44 of a Divine Orb: still told in Exalted Orbs, and ending at
			// the quote rather than at the rounded point.
			"orb of annulment": week(0.5, 0.5, 0.44),
			"exalted orb":      week(0.005, 0.005, 0.0025),
		},
	}
	for name, want := range map[string]struct {
		in    string
		price []float64
	}{
		"Omen of Light":    {"div", []float64{1, -1, 2}},
		"orb of alchemy":   {"ex", []float64{1, -1, 2}},
		"Orb of Annulment": {"ex", []float64{100, 100, 176.04}},
		"Exalted Orb":      {"div", []float64{0.005, 0.005, 0.0025}},
		"Divine Orb":       {"ex", []float64{200, 200, 400}},
	} {
		q := QuoteCurrency(snap, name)
		if q.Trend == nil || q.Trend.In != want.in || len(q.Trend.Price) != len(want.price) {
			t.Errorf("%s: %+v", name, q.Trend)
			continue
		}
		for i, w := range want.price {
			if got := q.Trend.Price[i]; (got == nil) != (w < 0) || got != nil && *got != w {
				t.Errorf("%s day %d: got %v, want %v", name, i, got, w)
			}
		}
	}
	if q := QuoteCurrency(snap, "Vision Rune"); !q.Found || q.Trend != nil {
		t.Errorf("an item without a week: %+v", q)
	}
	delete(snap.Trends, "exalted orb")
	for _, name := range []string{"Orb of Alchemy", "Divine Orb", "Exalted Orb"} {
		if q := QuoteCurrency(snap, name); !q.Found || q.Trend != nil {
			t.Errorf("%s has no week without the Exalted Orb's: %+v", name, q.Trend)
		}
	}
}

func TestMarkPriced(t *testing.T) {
	snap := &prices.Snapshot{Currency: []prices.CurrencyPrice{
		{Name: "Raven's Reflection", Category: "fragments", ValueEx: 1214},
		{Name: "Expedition Logbook", Category: "expedition", ValueEx: 3},
	}}
	raven := Item{Rarity: "normal", BaseType: "Raven's Reflection"}
	MarkPriced(&raven, snap)
	if raven.Exchange == "" {
		t.Error("a priced normal item gets the worth card")
	}
	for _, it := range []Item{
		{Rarity: "normal", BaseType: "Slipstrike Vest"},
		{Rarity: "normal", BaseType: "Expedition Logbook"},
		{Rarity: "rare", BaseType: "Raven's Reflection"},
		{Rarity: "normal", BaseType: "Simulacrum", Exchange: "simulacrum"},
	} {
		want := it.Exchange
		MarkPriced(&it, snap)
		if it.Exchange != want {
			t.Errorf("%s (%s): exchange %q, want %q", it.BaseType, it.Rarity, it.Exchange, want)
		}
	}
}

func TestStackSize(t *testing.T) {
	for in, want := range map[string]int{" 808/5000": 808, " 1,234/5,000": 1234, " 3/10": 3, "": 0} {
		if got := stackSize(in); got != want {
			t.Errorf("stackSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestQuoteCurrencyConvertsWithTheListsOwnDivine(t *testing.T) {
	snap := &prices.Snapshot{
		Rates:    prices.Rates{DivineEx: 490, ChaosEx: 63},
		Currency: []prices.CurrencyPrice{{Name: "Divine Orb", ValueEx: 570}, {Name: "Chaos Orb", ValueEx: 74}, {Name: "Orb of Annulment", ValueEx: 400}},
	}
	if q := QuoteCurrency(snap, "Orb of Annulment"); q.DivineEx != 570 || q.ChaosEx != 74 {
		t.Errorf("mixed sources: %+v", q)
	}
}

func TestExceptionalPrefixIsNotPartOfTheBase(t *testing.T) {
	catalog := Catalog{Items: []ItemGroup{{Entries: []ItemEntry{{Type: "Hawker's Jacket"}, {Type: "Exceptional Verisium"}, {Type: "Verisium"}}}}}
	raw := "Item Class: Body Armours\nRarity: Normal\nExceptional Hawker's Jacket\n--------\nEvasion Rating: 237\nEnergy Shield: 73\n--------\nRequires: Level 62, 52 (augmented) Dex, 52 (augmented) Int\n--------\nSockets: S S S \n--------\nItem Level: 82\n"
	item, err := ParseItem(raw, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if item.BaseType != "Hawker's Jacket" || item.RuneSockets != 3 || !item.Exceptional {
		t.Errorf("base %q sockets %d", item.BaseType, item.RuneSockets)
	}
	currency, err := ParseItem("Item Class: Stackable Currency\nRarity: Currency\nExceptional Verisium\n--------\nStack Size: 4/20\n", catalog)
	if err != nil {
		t.Fatal(err)
	}
	if currency.BaseType != "Exceptional Verisium" || currency.StackSize != 4 {
		t.Errorf("real currency name changed: %q stack %d", currency.BaseType, currency.StackSize)
	}
}

// Items that trade only on the currency exchange are marked; waystones, which
// the item search prices by tier, and anything with a rarity of its own are not.
func TestExchangeItemsAreMarked(t *testing.T) {
	catalog := Catalog{Currencies: []CurrencyEntry{
		{ID: "an-audience-with-the-king", Text: "An Audience with the King", Group: "Ritual"},
		{ID: "waystone-15", Text: "Waystone (Tier 15)", Group: "Waystones"},
	}}
	for raw, want := range map[string]string{
		"Item Class: Map Fragments\nRarity: Normal\nAn Audience with the King\n--------\nCan be used in a personal Map Device.\n": "an-audience-with-the-king",
		"Item Class: Waystones\nRarity: Normal\nWaystone (Tier 15)\n--------\nWaystone Tier: 15\n":                                "",
		"Item Class: Waystones\nRarity: Rare\nDark Road\nWaystone (Tier 15)\n--------\nWaystone Tier: 15\n":                       "",
	} {
		item, err := ParseItem(raw, catalog)
		if err != nil {
			t.Fatal(err)
		}
		if item.Exchange != want {
			t.Errorf("%q: exchange %q, want %q", item.BaseType, item.Exchange, want)
		}
	}
}

// Uncut skill and spirit gems trade on the currency exchange and are priced
// by level: they get the worth card and their level (the filter's GemLevel).
// Support gems, which the price list leaves out, keep the item search.
func TestUncutGemsAreExchangeItemsWithTheirLevel(t *testing.T) {
	catalog := Catalog{Currencies: []CurrencyEntry{
		{ID: "uncut-spirit-gem-20", Text: "Uncut Spirit Gem (Level 20)", Group: "UncutGems"},
		{ID: "uncut-support-gem-4", Text: "Uncut Support Gem (Level 4)", Group: "UncutGems"},
	}}
	for raw, want := range map[string]struct {
		exchange string
		level    int
	}{
		"Item Class: Uncut Spirit Gems\nRarity: Currency\nUncut Spirit Gem (Level 20)\n--------\nStack Size: 1/1\n":  {"uncut-spirit-gem-20", 20},
		"Item Class: Uncut Support Gems\nRarity: Currency\nUncut Support Gem (Level 4)\n--------\nStack Size: 1/1\n": {"", 4},
	} {
		item, err := ParseItem(raw, catalog)
		if err != nil {
			t.Fatal(err)
		}
		if item.Exchange != want.exchange || item.GemLevel != want.level {
			t.Errorf("%q: exchange %q level %d, want %+v", item.BaseType, item.Exchange, item.GemLevel, want)
		}
	}
}
