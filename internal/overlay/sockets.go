package overlay

import (
	"regexp"
	"strconv"
	"strings"

	"poe2filter/internal/trade"
)

// uniqueSockets are the uniques that drop with more augment sockets than
// their class takes.
var uniqueSockets = map[string]int{
	"Atziri's Splendour": 6,
	"Morior Invictus":    4,
	"Runeseeker's Call":  5,
}

var (
	hasSocketsRE = regexp.MustCompile(`(?m)^Has (\d+) (?:Augment )?Sockets?$`)
	maxSocketsRE = regexp.MustCompile(`(?m)^\+(\d+) to maximum Sockets$`)
)

// countSockets counts the augment sockets of a Sockets line ("S S"). A jewel
// socket ("J", on Tabula Rasa) is not one, for the trade site either.
func countSockets(line string) int {
	n := 0
	for _, socket := range strings.Fields(line) {
		if socket != "J" {
			n++
		}
	}
	return n
}

// normalSockets is how many augment sockets a copy of the item can have
// without an exceptional drop or a corruption adding one: its class's number,
// unless the unique or a line of the item sets another ("Has 3 Sockets" on a
// Kalguuran Forgehammer, "+1 to maximum Sockets" on a Runic Shortsword).
// Zero means the class has no such number.
func normalSockets(item *Item) int {
	normal := max(0, trade.ExceptionalSocketMin(item.Class)-1)
	if n, ok := uniqueSockets[item.Name]; ok && item.Rarity == "unique" {
		normal = n
	}
	for _, mod := range item.Mods {
		if m := hasSocketsRE.FindStringSubmatch(mod.Text); m != nil {
			normal, _ = strconv.Atoi(m[1])
		}
	}
	if normal == 0 {
		return 0
	}
	for _, mod := range item.Mods {
		if m := maxSocketsRE.FindStringSubmatch(mod.Text); m != nil {
			more, _ := strconv.Atoi(m[1])
			normal += more
		}
	}
	return normal
}

// hasExtraSockets tells whether the item has more augment sockets than its
// kind normally takes, which is part of what it is worth.
func hasExtraSockets(item *Item) bool {
	normal := normalSockets(item)
	return normal > 0 && item.RuneSockets > normal
}
