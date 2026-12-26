import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { baseStats } from '../public/craft/stats.mjs';
import { craftText } from '../public/craft/trade.mjs';

const bases = JSON.parse(readFileSync(new URL('../public/craft/data/bases.json', import.meta.url), 'utf8')).pages;
const sirenscale = bases.Gloves_int.find(b => b.name === 'Sirenscale Gloves');
const mod = (affix, text, values) => ({ affix, tier: 1, pool: 'normal', text, values });

// A Hate Palm copied in game: 54 base ES, +60 ES, 99% + 20% (rune) increased,
// 20% quality → "Energy Shield: 300". Quality is a separate multiplier.
test('defences match an item copied in game', () => {
  assert.equal(sirenscale.es, 54);
  const item = { quality: 20, mods: [
    mod('Prefix', '(92—100)% increased Energy Shield', [99]),
    mod('Prefix', '+(48—60) to maximum Energy Shield', [60]),
    mod('Prefix', '(20—20)% increased Armour, Evasion and Energy Shield', [20]),
  ] };
  assert.equal(baseStats(sirenscale, item).es, 300);
  assert.equal(baseStats(sirenscale, { quality: 20, mods: [] }).es, 65);
  assert.equal(baseStats(sirenscale, { quality: 0, mods: [] }).es, 54);
});

test('a hybrid line and global stats on jewellery', () => {
  const hybrid = { quality: 0, mods: [mod('Prefix', '(39—42)% increased Energy Shield\n+(42—49) to maximum Life', [40, 45])] };
  assert.equal(baseStats(sirenscale, hybrid).es, Math.round(54 * 1.4));
  const ring = bases.Rings.at(-1);
  const stats = baseStats(ring, { quality: 0, mods: [mod('Prefix', '+(48—60) to maximum Energy Shield', [60])] });
  assert.equal(stats.es, undefined);
});

test('weapon damage, speed and crit', () => {
  const bow = { name: 'Test Bow', phys: [10, 20], aps: 1.2, crit: 5, req: {} };
  const stats = baseStats(bow, { quality: 0, mods: [
    mod('Prefix', 'Adds (5—6) to (10—12) Physical Damage', [5, 10]),
    mod('Prefix', '(100—110)% increased Physical Damage', [100]),
    mod('Prefix', 'Adds (1—2) to (20—30) Fire Damage', [2, 20]),
    mod('Suffix', '(10—12)% increased Attack Speed', [10]),
    mod('Suffix', '+(1—2)% to Critical Hit Chance', [1.5]),
  ] });
  assert.deepEqual(stats.phys, [30, 60]);
  assert.equal(stats.aps, 1.32);
  assert.equal(stats.crit, 6.5);
  assert.equal(stats.pdps, 59.4);
  assert.equal(stats.edps, 14.5);
});

// Sorrow Core, as the game shows it: 67-187 Physical and 279-457 Fire. The
// base deals 35% of its 29-164 as Fire, which quality leaves alone.
test('a base that deals part of its damage as an element', () => {
  const crossbow = bases.Crossbows.find(b => b.name === 'Infernal Crossbow');
  const item = { rarity: 'Rare', ilvl: 81, quality: 20, mods: [
    mod('Prefix', 'Adds (34—51) to (58—86) Physical Damage', [38, 50]),
    mod('Prefix', 'Adds (123—143) to (187—216) Fire Damage', [128, 197]),
    mod('Prefix', 'Adds (123—143) to (187—216) Fire Damage', [141, 203]),
  ] };
  const stats = baseStats(crossbow, item);
  assert.deepEqual(stats.phys, [67, 187]);
  assert.deepEqual(stats.elemental, [{ kind: 'Fire', min: 279, max: 457 }]);
  assert.deepEqual([stats.pdps, stats.edps, stats.dps], [190.5, 552, 742.5]);
  assert.match(craftText(item, 'Crossbows', crossbow), /\nPhysical Damage: 67-187\nFire Damage: 279-457\n/);
  const bare = baseStats(crossbow, { quality: 0, mods: [] });
  assert.deepEqual([bare.phys, bare.elemental], [[18, 106], [{ kind: 'Fire', min: 10, max: 57 }]]);
});

test('a base with damage of an element on top of its physical', () => {
  const bow = baseStats(bases.Bows.find(b => b.name === 'Fanatic Bow'), { quality: 0, mods: [] });
  assert.deepEqual([bow.phys, bow.elemental, bow.edps], [[45, 75], [{ kind: 'Chaos', min: 28, max: 64 }], 0]);
  assert.ok(bow.cdps > 0 && Math.abs(bow.dps - bow.pdps - bow.cdps) < 0.11);
  const staff = baseStats(bases.Quarterstaves.find(b => b.name === 'Bolting Quarterstaff'), { quality: 20, mods: [mod('Prefix', 'Adds (1—2) to (20—30) Cold Damage', [2, 20])] });
  assert.deepEqual(staff.elemental, [{ kind: 'Lightning', min: 1, max: 100 }, { kind: 'Cold', min: 2, max: 20 }]);
});

test('a half is rounded up, whatever the percentages', () => {
  const stats = baseStats({ phys: [125, 250], aps: 1, crit: 5, ar: 125 }, { quality: 20, mods: [
    mod('Prefix', '(100—130)% increased Physical Damage', [117]), mod('Prefix', '(100—130)% increased Armour', [117]),
  ] });
  assert.deepEqual([stats.phys, stats.ar], [[326, 651], 326]); // 325.5 and 651
});

test('the base data keeps the whole damage beside its parts', () => {
  const weapons = Object.values(bases).flat().filter(b => b.phys), parted = weapons.filter(b => b.damage);
  assert.equal(parted.length, 27);
  for (const b of parted) {
    const sum = i => Object.values(b.damage).reduce((s, d) => s + d[i], 0);
    // Rounding down can lose one of a split base; the others deal more than "phys".
    if (b.damage.Physical[1] === b.phys[1]) assert.ok(sum(1) > b.phys[1], b.name);
    else assert.ok([0, 1].includes(b.phys[1] - sum(1)) && [0, 1].includes(b.phys[0] - sum(0)), b.name);
  }
  const plain = weapons.find(b => !b.damage);
  assert.deepEqual(baseStats(plain, { quality: 0, mods: [] }).phys, plain.phys);
});

test('market text names the base and prints its numbers', () => {
  const text = craftText({ rarity: 'Rare', ilvl: 82, quality: 20, mods: [mod('Prefix', '+(48—60) to maximum Energy Shield', [60])] }, 'Gloves', sirenscale);
  assert.match(text, /Theoretical Craft\nSirenscale Gloves\n/);
  assert.match(text, /Quality: \+20% \(augmented\)\nEnergy Shield: 137\n/);
  assert.match(craftText({ rarity: 'Rare', ilvl: 82, mods: [] }, 'Gloves'), /Theoretical Craft\nGloves\n--------\nItem Level: 82/);
});

test('market text lists the sockets', () => {
  const text = craftText({ rarity: 'Rare', ilvl: 82, quality: 0, sockets: 2, mods: [] }, 'Gloves', sirenscale);
  assert.match(text, /\nSockets: S S\n--------\nItem Level: 82/);
});
