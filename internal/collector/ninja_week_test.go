package collector

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"poe2filter/internal/prices"
)

func weekLine(id, in string, perUnit float64, data string) string {
	return fmt.Sprintf(`{"id":%q,"primaryValue":1,"maxVolumeCurrency":%q,"maxVolumeRate":%v,"sparkline":{"data":[%s]}}`, id, in, perUnit, data)
}

// weeks fetches a made-up overview of the given lines; an item is named after
// its id, the three orbs by their full names.
func weeks(t *testing.T, lines ...string) ([]NinjaExchangePrice, map[string][]*float64) {
	t.Helper()
	body := `{"core":{"rates":{"exalted":350,"chaos":15},"primary":"divine"},"lines":[` + strings.Join(lines, ",") + `],
		"items":[{"id":"exalted","name":"Exalted Orb"},{"id":"chaos","name":"Chaos Orb"},{"id":"divine","name":"Divine Orb"},
		{"id":"gem","name":"Gem"},{"id":"omen","name":"Omen"},{"id":"once","name":"Once"},{"id":"rune","name":"Rune"},{"id":"odd","name":"Odd"}]}`
	c := &http.Client{Transport: canned(func(*http.Request) string { return body })}
	got, _, failed := FetchNinjaExchange(context.Background(), c, "Any League", []string{ninjaUncutGems})
	if len(failed) != 0 {
		t.Fatalf("failed: %v", failed)
	}
	return got, exchangeTrends(got)
}

func wantWeek(t *testing.T, name string, got []*float64, want ...float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d days, want %d", name, len(got), len(want))
	}
	for i, w := range want {
		switch {
		case math.IsNaN(w) && got[i] != nil:
			t.Errorf("%s day %d = %v, want no trades", name, i, *got[i])
		case !math.IsNaN(w) && (got[i] == nil || math.Abs(*got[i]/w-1) > 1e-3):
			t.Errorf("%s day %d = %v, want %v", name, i, got[i], w)
		}
	}
}

// The gem halves in Chaos Orbs while the Chaos Orb doubles in Divine Orbs: its
// price in Divine Orbs has not moved.
func TestWeeksAreInDivineOrbsAtEachDaysRate(t *testing.T) {
	got, trends := weeks(t,
		weekLine("chaos", "divine", 10, "0,0,0,0,0,0,100"),            // 0.05 → 0.1 div
		weekLine("exalted", "divine", 200, "0,0,0,0,0,0,-50"),         // 0.01 → 0.005 div
		weekLine("gem", "chaos", 0.1, "0,0,0,0,0,0,-50"),              // 20 → 10 chaos
		weekLine("rune", "exalted", 0.5, "-20,-20,-20,-20,-20,0,100"), // 1, 0.8 … 1, 2 ex
	)
	wantWeek(t, "gem", trends["gem"], 1, 1, 1, 1, 1, 1, 1, 1)
	wantWeek(t, "rune", trends["rune"], 0.01, 0.008, 0.008, 0.008, 0.008, 0.008, 0.01, 0.01)
	wantWeek(t, "chaos", trends["chaos orb"], 0.05, 0.05, 0.05, 0.05, 0.05, 0.05, 0.05, 0.1)
	if out := MergeExchangePrices(nil, got, prices.Rates{DivineEx: 350}); len(out) != 0 {
		t.Errorf("uncut gems must not be priced from poe.ninja: %+v", out)
	}
}

// Days nobody traded an item stay empty, and an item with a single day has no
// week. An orb priced in another orb, or only by the Divine Orb's own week,
// still gives a rate.
func TestWeeksWithGapsAndOtherRates(t *testing.T) {
	none := math.NaN()
	_, trends := weeks(t,
		weekLine("divine", "exalted", 0.005, "0,0,0,0,0,0,0"), // 1 div = 200 ex
		weekLine("chaos", "exalted", 0.05, "0,0,0,0,0,0,0"),   // 1 chaos = 20 ex = 0.1 div
		weekLine("omen", "divine", 0.5, "null,0,-50,null,-50,-50,0"),
		weekLine("gem", "chaos", 0.1, "0,0,0,0,0,0,0"),
		weekLine("once", "divine", 1, "null,null,null,null,null,null,0"),
		weekLine("odd", "mirror", 1, "0,0,0,0,0,0,0"),
	)
	wantWeek(t, "omen", trends["omen"], none, none, 2, 1, none, 1, 1, 2)
	wantWeek(t, "gem", trends["gem"], 1, 1, 1, 1, 1, 1, 1, 1)
	for _, name := range []string{"once", "odd"} {
		if w, ok := trends[name]; ok {
			t.Errorf("%s has no week to draw: %v", name, w)
		}
	}
}

// Without the orbs' weeks (their category failed) only what is in Divine Orbs
// already can be told.
func TestWeeksWithoutRates(t *testing.T) {
	_, trends := weeks(t, weekLine("gem", "chaos", 0.1, "0,0,0,0,0,0,0"), weekLine("omen", "divine", 0.5, "0,0,0,0,0,0,0"))
	if len(trends) != 1 || trends["omen"] == nil {
		t.Errorf("trends = %v, want the omen alone", trends)
	}
}
