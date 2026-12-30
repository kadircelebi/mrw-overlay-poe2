package collector

import (
	"strconv"
	"strings"
)

// weekDays is how many days a week covers, today included.
const weekDays = 7

// ninjaWeek is an item's price over the last week in the currency it trades
// against most: at the start of the week, then on each of its days, today
// last. nil is a day without trades.
type ninjaWeek struct {
	In    string // divine, exalted or chaos
	Price [weekDays + 1]*float64
}

// newNinjaWeek turns a sparkline, percent changes since the start of the week,
// back into prices, given how many of the item one of the currency buys now.
// It is empty when there is no line to draw: fewer than two days with trades.
//
// poe.ninja counts the changes from the day before the first one; an item that
// was not traded then has a nil there and its first day at 0.
func newNinjaWeek(in string, perUnit float64, change []*float64) ninjaWeek {
	if len(change) != weekDays || perUnit <= 0 {
		return ninjaWeek{}
	}
	days, now := 0, 0.0
	for _, c := range change {
		if c != nil {
			days++
			now = 1 + *c/100
		}
	}
	if days < 2 || now <= 0 {
		return ninjaWeek{}
	}
	start := 1 / perUnit / now
	w := ninjaWeek{In: in}
	if change[0] != nil {
		w.Price[0] = &start
	}
	for i, c := range change {
		if c != nil {
			v := start * (1 + *c/100)
			w.Price[i+1] = &v
		}
	}
	return w
}

// exchangeTrends returns every item's week in Divine Orbs, by lower-case name.
//
// The weeks come in three currencies that move against each other: in one week
// a gem fell 38% in Chaos Orbs and rose 6% in Divine Orbs. Each day is
// converted at that day's rate, taken from the weeks of the three orbs
// themselves. A week in a currency they do not cover is left out.
func exchangeTrends(items []NinjaExchangePrice) map[string][]*float64 {
	orbs := map[string]string{"exalted orb": ninjaExalted, "chaos orb": ninjaChaos, "divine orb": ninjaDivine}
	weeks := map[string]ninjaWeek{}
	for _, p := range items {
		if unit := orbs[strings.ToLower(p.Name)]; unit != "" && p.Week.In != "" && p.Week.In != unit {
			weeks[unit] = p.Week
		}
	}
	// What each currency is worth in Divine Orbs, day by day. An orb's own
	// week says it when it is in Divine Orbs or in a currency known already;
	// the Divine Orb's, turned around, says it for the currency it is in.
	var one [weekDays + 1]*float64
	for i := range one {
		v := 1.0
		one[i] = &v
	}
	worth := map[string][weekDays + 1]*float64{ninjaDivine: one}
	for range 2 {
		for _, unit := range []string{ninjaExalted, ninjaChaos, ninjaDivine} {
			w, ok := weeks[unit]
			if !ok {
				continue
			}
			_, have := worth[unit]
			in, known := worth[w.In]
			switch {
			case !have && known:
				worth[unit] = combine(w.Price, in, func(price, rate float64) float64 { return price * rate })
			case have && !known:
				worth[w.In] = combine(worth[unit], w.Price, func(value, price float64) float64 { return value / price })
			}
		}
	}
	out := map[string][]*float64{}
	for _, p := range items {
		rate, ok := worth[p.Week.In]
		if !ok {
			continue
		}
		week := combine(p.Week.Price, rate, func(price, rate float64) float64 { return round4(price * rate) })
		days := 0
		for _, v := range week[1:] {
			if v != nil {
				days++
			}
		}
		if days >= 2 {
			out[strings.ToLower(p.Name)] = week[:]
		}
	}
	return out
}

// combine joins two weeks day by day; a day missing from either is missing.
func combine(a, b [weekDays + 1]*float64, f func(a, b float64) float64) [weekDays + 1]*float64 {
	var out [weekDays + 1]*float64
	for i := range out {
		if a[i] != nil && b[i] != nil && *b[i] > 0 {
			v := f(*a[i], *b[i])
			out[i] = &v
		}
	}
	return out
}

// round4 keeps four significant digits: the price file carries eight numbers
// for each of some 700 items.
func round4(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 4, 64), 64)
	return r
}
