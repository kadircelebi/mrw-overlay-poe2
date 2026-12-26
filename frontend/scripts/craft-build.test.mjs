import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { wanted } from '../public/craft/build.mjs';
import { craftText } from '../public/craft/trade.mjs';
import { implicitLines, importItem } from '../public/craft/import.mjs';
import { setLang } from '../public/craft/i18n.mjs';
setLang('en');

const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const amulets = await json('Amulets.mods.json');

test('the effect is worked out only while it is open, for an item not asked for yet', () => {
  const now = { open: true, has: true, paused: false, text: 'a', asked: '' };
  assert.equal(wanted(now), true);
  assert.equal(wanted({ ...now, open: false }), false);
  assert.equal(wanted({ ...now, has: false }), false);
  assert.equal(wanted({ ...now, paused: true }), false);
  assert.equal(wanted({ ...now, asked: 'a' }), false);
  assert.equal(wanted({ ...now, asked: 'b' }), true);
  assert.equal(wanted({ ...now, text: undefined }), false);
});

const copied = `Item Class: Amulets
Rarity: Rare
Storm Idol
Solar Amulet
--------
Item Level: 81
--------
{ Implicit Modifier }
+14(10-15) to Spirit
--------
Grants Skill: Level 18 Impurity
--------
{ Prefix Modifier "Countess'" (Tier: 1) }
+49(47-50) to Spirit
{ Fractured Suffix Modifier "of Blood" (Tier: 1) }
Grants Skill: Impurity — Unscalable Value
`;

test('a copied item keeps its implicits at their rolls and its base skill, not a modifier that grants one', () => {
  assert.deepEqual(implicitLines(copied), ['+14 to Spirit', 'Grants Skill: Level 18 Impurity']);
  assert.deepEqual(implicitLines('Item Level: 81\n--------\n+30% to Cold Resistance (implicit)\n--------\n+38% to Fire Resistance'), ['+30% to Cold Resistance']);
  assert.deepEqual(implicitLines('Item Level: 81\n--------\n+38% to Fire Resistance'), []);
});

test('the text for the build has the runes and implicits, the price check\'s does not', () => {
  const { item } = importItem({ raw: copied, class: 'Amulets', rarity: 'rare', baseType: 'Solar Amulet', itemLevel: 81 }, 'Amulets', amulets);
  const made = { ...item, implicits: implicitLines(copied), runeStats: ['12% increased maximum Mana'] };
  const price = craftText(made, 'Amulets', { name: 'Solar Amulet' }), full = craftText(made, 'Amulets', { name: 'Solar Amulet' }, { full: true });
  assert.ok(!/implicit|rune|Impurity\n/.test(price), price);
  const sections = full.split('\n--------\n');
  assert.ok(sections.includes('12% increased maximum Mana (rune)'));
  assert.ok(sections.includes('+14 to Spirit (implicit)\nGrants Skill: Level 18 Impurity'));
  // Everything else reads the same.
  assert.equal(sections.filter(s => !/\(rune\)|\(implicit\)/.test(s)).join('\n--------\n'), price);
});
