package overlay

import (
	"slices"
	"strings"
	"time"

	"poe2filter/internal/prices"
)

// CurrencyQuote is what the overlay shows for a stackable item: its value in
// the price snapshot the filter already uses, so no trade search is needed.
type CurrencyQuote struct {
	Found       bool      `json:"found"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	ValueEx     float64   `json:"valueEx"`
	DivineEx    float64   `json:"divineEx"`
	ChaosEx     float64   `json:"chaosEx"`
	League      string    `json:"league"`
	GeneratedAt time.Time `json:"generatedAt"`
	// Trend is the item's last week; nil when the list does not carry it.
	Trend *CurrencyTrend `json:"trend,omitempty"`
}

// CurrencyTrend is the price of one item over the last seven days.
type CurrencyTrend struct {
	// In is what Price is in: "div", or "ex" for an item worth less than one
	// Divine Orb.
	In string `json:"in"`
	// Price is the price seven days ago, then on each day since, and now: the
	// quote's own value. nil is a day without enough trades.
	Price []*float64 `json:"price"`
}

// trendLeastDivine is the price from which a week is told in Divine Orbs.
const trendLeastDivine = 1

// currencyTrend returns the week of the item worth valueEx. The snapshot has
// it in Divine Orbs; a cheap item's is turned into Exalted Orbs at each day's
// rate, and so is the Divine Orb's own. It ends at the quoted value itself,
// which the snapshot's last point repeats in fewer digits.
func currencyTrend(snap *prices.Snapshot, name string, valueEx, divineEx float64) *CurrencyTrend {
	name = strings.ToLower(name)
	week := snap.Trends[name]
	if divineEx <= 0 {
		return nil
	}
	if name == "exalted orb" || name != "divine orb" && valueEx/divineEx >= trendLeastDivine {
		if len(week) == 0 {
			return nil
		}
		out := &CurrencyTrend{In: "div", Price: slices.Clone(week)}
		now := valueEx / divineEx
		out.Price[len(week)-1] = &now
		return out
	}
	exalted := snap.Trends["exalted orb"]
	if len(exalted) == 0 || name != "divine orb" && len(week) != len(exalted) {
		return nil
	}
	out := &CurrencyTrend{In: "ex", Price: make([]*float64, len(exalted))}
	days := 0
	for i, rate := range exalted {
		if rate == nil || *rate <= 0 {
			continue
		}
		div := 1.0
		if name != "divine orb" {
			if week[i] == nil {
				continue
			}
			div = *week[i]
		}
		v := div / *rate
		out.Price[i] = &v
		days++
	}
	if days < 2 {
		return nil
	}
	out.Price[len(out.Price)-1] = &valueEx
	return out
}

// MarkPriced treats a normal item the price list knows like the exchange's
// items: some priced fragments (Raven's Reflection) neither stack nor appear
// in the trade site's exchange data, and the item search finds none of them.
// It gets the worth card alone. Logbooks keep their search: their modifiers
// set the price.
func MarkPriced(item *Item, snap *prices.Snapshot) {
	if item == nil || item.Exchange != "" || item.Rarity != "normal" {
		return
	}
	name := item.BaseType
	if name == "" {
		name = item.Name
	}
	if strings.EqualFold(name, "Expedition Logbook") {
		return
	}
	if q := QuoteCurrency(snap, name); q.Found {
		item.Exchange = "price:" + q.Name
	}
}

// QuoteCurrency looks the name up in the snapshot. The three rate currencies
// are answered from the rates even when the list does not carry them.
func QuoteCurrency(snap *prices.Snapshot, name string) CurrencyQuote {
	name = strings.TrimSpace(name)
	q := CurrencyQuote{Name: name}
	if snap == nil || name == "" {
		return q
	}
	q.DivineEx, q.ChaosEx = listRates(snap)
	q.League, q.GeneratedAt = snap.League, snap.GeneratedAt
	for _, c := range snap.Currency {
		if strings.EqualFold(c.Name, name) && c.ValueEx > 0 {
			q.Found, q.Name, q.Category, q.ValueEx = true, c.Name, c.Category, c.ValueEx
			q.Trend = currencyTrend(snap, c.Name, q.ValueEx, q.DivineEx)
			return q
		}
	}
	switch strings.ToLower(name) {
	case "exalted orb":
		q.Found, q.ValueEx = true, 1
	case "divine orb":
		q.Found, q.ValueEx = q.DivineEx > 0, q.DivineEx
	case "chaos orb":
		q.Found, q.ValueEx = q.ChaosEx > 0, q.ChaosEx
	}
	if q.Found {
		q.Category = "Currency"
		q.Trend = currencyTrend(snap, name, q.ValueEx, q.DivineEx)
	}
	return q
}
