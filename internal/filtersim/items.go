// Package filtersim answers "would I see it?" for every item the game can
// drop: it reads a whole filter into rules, tries items against them as the
// game does, and finds what an item has to be like for its fate to change.
//
// filtereval does the same for one item the player copied, where some facts
// are unknown; here every fact is chosen, so every answer is certain.
package filtersim

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/items.json
var itemsJSON []byte

// Item is a base as the game's own tables have it.
type Item struct {
	Name   string
	Class  string
	W, H   int
	Drop   int  // the area level it starts to drop at
	Always bool // the game shows its class whatever a filter says
	kind   kind
}

// kind is what can differ between two drops of an item.
type kind int

const (
	kindFixed kind = iota // gems, keys: nothing
	kindStack             // currency and the like: the size of the stack
	kindGear              // rarity, item level, quality, sockets
	kindSmall             // jewels, charms, flasks, waystones: rarity
)

var kinds = map[string]kind{
	"Stackable Currency": kindStack, "Augment": kindStack, "Omen": kindStack, "Breachstones": kindStack,
	"Map Fragments": kindStack, "Incubators": kindStack,
	"Jewels": kindSmall, "Charms": kindSmall, "Life Flasks": kindSmall, "Mana Flasks": kindSmall,
	"Waystones": kindSmall, "Tablet": kindSmall, "Relics": kindSmall,
	"Rings": kindGear, "Amulets": kindGear, "Belts": kindGear, "Quivers": kindGear,
	"Body Armours": kindGear, "Helmets": kindGear, "Gloves": kindGear, "Boots": kindGear,
	"Tower Shields": kindGear, "Targes": kindGear, "Crest Shields": kindGear, "Bucklers": kindGear, "Foci": kindGear,
	"Two Hand Maces": kindGear, "One Hand Maces": kindGear, "Crossbows": kindGear, "Spears": kindGear,
	"Quarterstaves": kindGear, "Bows": kindGear, "Two Hand Swords": kindGear, "One Hand Swords": kindGear,
	"Talismans": kindGear, "Daggers": kindGear, "Traps": kindGear, "One Hand Axes": kindGear, "Two Hand Axes": kindGear,
	"Flails": kindGear, "Staves": kindGear, "Wands": kindGear, "Claws": kindGear, "Sceptres": kindGear,
}

// hasQuality: jewellery and quivers drop without quality.
func (it *Item) hasQuality() bool {
	switch it.Class {
	case "Rings", "Amulets", "Belts", "Quivers":
		return false
	}
	return it.kind == kindGear
}

// gameItems are the bases by their name in lower case.
var gameItems = sync.OnceValue(func() map[string]*Item {
	var data struct {
		Classes map[string]struct {
			Always bool    `json:"always"`
			Items  [][]any `json:"items"`
		} `json:"classes"`
	}
	out := map[string]*Item{}
	if err := json.Unmarshal(itemsJSON, &data); err != nil {
		return out
	}
	num := func(v any) int { n, _ := v.(float64); return int(n) }
	for class, c := range data.Classes {
		for _, row := range c.Items {
			if len(row) < 4 {
				continue
			}
			name, _ := row[0].(string)
			out[strings.ToLower(name)] = &Item{Name: name, Class: class, W: num(row[1]), H: num(row[2]),
				Drop: num(row[3]), Always: c.Always, kind: kinds[class]}
		}
	}
	return out
})

// nameNumber is N of a name such as "Uncut Skill Gem (Level 19)".
func nameNumber(name, word string) int {
	_, rest, ok := strings.Cut(name, "("+word+" ")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSuffix(rest, ")"))
	return n
}
