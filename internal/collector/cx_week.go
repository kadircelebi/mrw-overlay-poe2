package collector

import (
	"context"
	"strconv"
	"strings"
	"time"

	"poe2filter/internal/prices"
)

const (
	// cxWeekDays is how many days back an item's price is followed.
	cxWeekDays = 7
	// cxWeekHours reaches the oldest hour that takes.
	cxWeekHours = cxWeekDays*24 + 12
	// cxWeekTime bounds the first run, which fetches the whole week; what it
	// got is kept, and the next run goes on from there.
	cxWeekTime = 3 * time.Minute
)

// week follows every item over the last seven days, by lower-case name: its
// price in Divine Orbs seven days ago, six days ago, … and now.
//
// Now is the price the exchange gave this run (items), so the line ends where
// the item's price stands. A past day is priced by the same rule from all the
// trades within twelve hours of it, each at that day's Divine and Chaos rates:
// a day's trades jump less than a few hours' do. A day whose markets all saw
// fewer than cxMinUnits is nil, and an item that is weak now has no week, its
// price being another source's.
func (s *CXSource) week(ctx context.Context, league string, now time.Time, names map[string]baseItem, items map[string]prices.CurrencyPrice, weak map[string]bool, rates prices.Rates) map[string][]*float64 {
	ctx, cancel := context.WithTimeout(ctx, cxWeekTime)
	defer cancel()
	out := map[string][]*float64{}
	put := func(day int, items map[string]prices.CurrencyPrice, weak map[string]bool, divineEx float64) {
		for id, p := range items {
			name := strings.ToLower(names[id].Name)
			if name == "" || weak[id] || p.ValueEx <= 0 {
				continue
			}
			if out[name] == nil {
				out[name] = make([]*float64, cxWeekDays+1)
			}
			v := round4(p.ValueEx / divineEx)
			out[name][day] = &v
		}
	}
	put(cxWeekDays, items, weak, rates.DivineEx)
	for back := 1; back <= cxWeekDays; back++ {
		var day []cxTrade
		for h := 24*back - 11; h <= 24*back+12; h++ {
			trades, err := s.trades(ctx, league, now.Add(-time.Duration(h)*time.Hour))
			if err != nil {
				continue // the day's other hours price it
			}
			day = append(day, trades...)
		}
		vol := cxVolumes([][]cxTrade{day})
		r := cxRates(vol)
		if r.DivineEx <= 0 {
			continue
		}
		past, thin := cxItemPricesWeak(vol, r)
		put(cxWeekDays-back, past, thin, r.DivineEx)
	}
	for name, week := range out {
		known := 0
		for _, v := range week {
			if v != nil {
				known++
			}
		}
		if week[cxWeekDays] == nil || known < 3 {
			delete(out, name)
		}
	}
	return out
}

// trades returns league's markets of the hour starting at at.
func (s *CXSource) trades(ctx context.Context, league string, at time.Time) ([]cxTrade, error) {
	markets, err := s.hour(ctx, at.Unix())
	if err != nil {
		return nil, err
	}
	var out []cxTrade
	for _, m := range markets {
		if m.League != league || len(m.Pair) != 2 {
			continue
		}
		a, b := m.Pair[0], m.Pair[1]
		out = append(out, cxTrade{A: a, B: b, QA: m.Volume[a], QB: m.Volume[b]})
	}
	return out, nil
}

// round4 keeps four significant digits: the price file carries eight numbers
// for each of some 700 items.
func round4(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 4, 64), 64)
	return r
}
