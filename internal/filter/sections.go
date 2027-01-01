package filter

import (
	"strings"

	"poe2filter/internal/i18n"
)

// hideRestSection heads the rule that hides the gear no other rule took.
const hideRestSection = "11. HIDE ALL OTHER NORMAL, MAGIC AND RARE EQUIPMENT"

// sectionCodes names our sections for the code that explains a rule; the
// titles themselves are in the player's language.
var sectionCodes = []struct{ key, code string }{
	{"filter.sec.exotic", "exotic"},
	{"filter.sec.userHide", "groupHidden"},
	{"filter.sec.hiddenHard", "hidden"},
	{"filter.sec.hiddenCheap", "hiddenCheap"},
	{"filter.sec.divine", "divine"},
	{"filter.sec.valueTier", "value"},
	{"filter.sec.stacks", "stack"},
	{"filter.sec.currency", "worth"},
	{"filter.sec.unique", "unique"},
	{"filter.sec.chance", "chance"},
	{"filter.sec.except", "exceptional"},
	{"filter.sec.t5rare", "rare"},
	{"filter.sec.jewels", "jewel"},
	{"filter.sec.quality", "quality"},
	{"filter.sec.waystones", "waystone"},
	{"filter.sec.gems", "gem"},
	{"filter.sec.pinnacle", "keys"},
	{"filter.sec.whitelist", "always"},
	{"filter.sec.lowLevelEx", "lowLevel"},
	{"filter.sec.below", "cheap"},
	{"filter.sec.unpriced", "unpriced"},
	{"filter.sec.userShow", "group"},
	{"filter.sec.userStack", "group"},
}

// SectionCode tells which of our sections a title from a filter written in
// the active language heads ("value", "cheap"...), and for a group's section
// the group's name. The code is empty for a title that is none of them.
func (c Config) SectionCode(title string) (code, group string) {
	if title == hideRestSection {
		return "gear", ""
	}
	best := ""
	for _, s := range sectionCodes {
		head, _, _ := strings.Cut(i18n.T(s.key), "%")
		if len(head) > len(best) && strings.HasPrefix(title, head) {
			code, best = s.code, head
		}
	}
	switch code {
	case "group", "groupHidden", "value":
		// The title has the name in capitals; the longest that fits is it.
		rest := strings.TrimPrefix(title, best)
		for _, g := range c.ItemGroups {
			if strings.HasPrefix(rest, strings.ToUpper(g.Name)) && len(g.Name) > len(group) {
				group = g.Name
			}
		}
	}
	return code, group
}
