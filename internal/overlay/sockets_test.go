package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

// A Vaal Orb gave this unique focus a second socket; foci take one.
const twoSocketDeathrattle = `Item Class: Foci
Rarity: Unique
Deathrattle
Twig Focus
--------
Quality: +20% (augmented)
Energy Shield: 38 (augmented)
--------
Requires: Level 50
--------
Sockets: S S 
--------
Item Level: 81
--------
12% increased Cooldown Recovery Rate (rune)
30% increased Energy Shield from Equipped Body Armour (rune)
--------
{ Unique Modifier }
16(13-16)% more Spell Damage
{ Unique Modifier — Energy Shield }
+20(10-20) to maximum Energy Shield
--------
Corrupted`

func TestExtraSockets(t *testing.T) {
	copied := func(class, rarity, name, base, sockets, implicit string) string {
		text := "Item Class: " + class + "\nRarity: " + rarity + "\n"
		if name != "" {
			text += name + "\n"
		}
		text += base + "\n--------\n"
		if sockets != "" {
			text += "Sockets: " + sockets + " \n--------\n"
		}
		text += "Item Level: 80"
		if implicit != "" {
			text += "\n--------\n{ Implicit Modifier }\n" + implicit
		}
		return text
	}
	cases := []struct {
		what, raw string
		want      bool
	}{
		{"corrupted unique focus with two", twoSocketDeathrattle, true},
		{"unique focus with its one", copied("Foci", "Unique", "Deathrattle", "Twig Focus", "S", ""), false},
		{"no sockets", copied("Foci", "Unique", "Deathrattle", "Twig Focus", "", ""), false},
		{"rare gloves with two", copied("Gloves", "Rare", "Beast Hold", "Secured Wraps", "S S", ""), true},
		{"rare body armour with two", copied("Body Armours", "Rare", "Beast Hold", "Vile Robe", "S S", ""), false},
		{"rare body armour with three", copied("Body Armours", "Rare", "Beast Hold", "Vile Robe", "S S S", ""), true},
		{"base that has three", copied("One Hand Maces", "Rare", "Beast Hold", "Kalguuran Forgehammer", "S S S", "Has 3 Sockets"), false},
		{"that base with a fourth", copied("One Hand Maces", "Rare", "Beast Hold", "Kalguuran Forgehammer", "S S S S", "Has 3 Sockets"), true},
		{"base that takes one more", copied("One Hand Swords", "Rare", "Beast Hold", "Runic Shortsword", "S S", "+1 to maximum Sockets"), false},
		{"that base with one past it", copied("One Hand Swords", "Rare", "Beast Hold", "Runic Shortsword", "S S S", "+1 to maximum Sockets"), true},
		{"unique with four of its own", copied("Body Armours", "Unique", "Morior Invictus", "Grand Regalia", "S S S S", ""), false},
		{"that unique with a fifth", copied("Body Armours", "Unique", "Morior Invictus", "Grand Regalia", "S S S S S", ""), true},
		{"jewel sockets", copied("Body Armours", "Unique", "Tabula Rasa", "Garment", "J J J J J J", ""), false},
	}
	for _, c := range cases {
		item, err := ParseItem(c.raw, Catalog{})
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		if item.ExtraSockets != c.want {
			t.Errorf("%s: extra sockets %v, want %v (%d sockets)", c.what, item.ExtraSockets, c.want, item.RuneSockets)
		}
	}
}

// Corrupted copies from a German game: the class and the unique's name are
// read in English before the sockets are judged.
func TestExtraSocketsInAnotherLanguage(t *testing.T) {
	for _, name := range []string{"02-unique-wand.txt", "05-unique-body.txt"} {
		raw, err := os.ReadFile(filepath.Join("testdata", "locale", "de", name))
		if err != nil {
			t.Fatal(err)
		}
		item, err := ParseItem(string(raw), Catalog{})
		if err != nil {
			t.Fatal(err)
		}
		if !item.ExtraSockets {
			t.Errorf("%s: %s with %d sockets is not seen as having an extra one", name, item.Name, item.RuneSockets)
		}
	}
}
