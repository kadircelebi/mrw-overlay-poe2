//go:build windows

package pob

import (
	"os"
	"strings"
	"testing"
)

// What the craft window sends: no implicit, headers without a modifier's name.
const craftedRing = `Item Class: Rings
Rarity: Rare
Theoretical Craft
Sapphire Ring
--------
Item Level: 81
--------
{ Prefix Modifier (Tier: 1) }
+110 to maximum Life
{ Desecrated Suffix Modifier (Tier: 2) }
+38% to Fire Resistance`

func TestCompareCraft(t *testing.T) {
	m := New(engineOptions(t))
	defer m.Close()
	code, _ := os.ReadFile("testdata/stormweaver.txt")
	if _, err := m.Load(string(code)); err != nil {
		t.Fatal(err)
	}
	implicits := func(c *Comparison) (out []string) {
		for _, l := range c.Item.Lines {
			if l.Kind == "implicit" {
				out = append(out, l.Text)
			}
		}
		return out
	}
	explicits := func(c *Comparison) (n int) {
		for _, l := range c.Item.Lines {
			if l.Kind == "explicit" && !l.Unsupported {
				n++
			}
		}
		return n
	}
	compare := func(text string, craft bool) *Comparison {
		t.Helper()
		f := m.Compare
		if craft {
			f = m.CompareCraft
		}
		c, err := f(text)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	// An ordinary copy is taken as it is; the craft's gets the base's implicit.
	if c := compare(craftedRing, false); len(implicits(c)) != 0 || len(c.Assumed) != 0 {
		t.Fatalf("copied item: implicits %q assumed %q", implicits(c), c.Assumed)
	}
	c := compare(craftedRing, true)
	if got := implicits(c); len(got) != 1 || got[0] != "+25% to Cold Resistance" {
		t.Fatalf("implicits %q", got)
	}
	if len(c.Assumed) != 1 || c.Assumed[0] != "+25% to Cold Resistance" || explicits(c) != 2 || len(c.Slots) == 0 {
		t.Fatalf("assumed %q explicits %d slots %d", c.Assumed, explicits(c), len(c.Slots))
	}

	// One the item brought along stays, at its own roll.
	own := strings.Replace(craftedRing, "{ Prefix", "+30% to Cold Resistance (implicit)\n--------\n{ Prefix", 1)
	if c := compare(own, true); len(c.Assumed) != 0 || strings.Join(implicits(c), "|") != "+30% to Cold Resistance" || explicits(c) != 2 {
		t.Fatalf("own implicit: %q assumed %q explicits %d", implicits(c), c.Assumed, explicits(c))
	}

	// A base's skill has the level its item level gives.
	for ilvl, want := range map[string]string{"81": "Level 18", "71": "Level 16", "1": "Level 1"} {
		c := compare("Item Class: Wands\nRarity: Normal\nWithered Wand\n--------\nItem Level: "+ilvl+"\n--------", true)
		if len(c.Assumed) != 1 || c.Assumed[0] != "Grants Skill: "+want+" Chaos Bolt" {
			t.Fatalf("ilvl %s: %q", ilvl, c.Assumed)
		}
	}

	// A weapon's base damage is Path of Building's own, elements and all, at the
	// quality the craft has: 18-106 Physical and 10-57 Fire, 1.5 attacks.
	for quality, want := range map[string]float64{"": 93, "Quality: +10% (augmented)\n": 102.75, "Quality: +20% (augmented)\n": 111.75} {
		c := compare("Item Class: Crossbows\nRarity: Normal\nInfernal Crossbow\n--------\n"+quality+"Physical Damage: 29-164\n--------\nItem Level: 81\n--------", true)
		props := map[string]float64{}
		for _, p := range c.Item.Props {
			props[p.Label] = p.Value
		}
		if props["Physical DPS"] != want || props["Elemental DPS"] != 50.25 {
			t.Fatalf("crossbow %q: %+v", quality, c.Item.Props)
		}
	}
}
