import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createItem, manualAdd, manualReason, candidates, setCraftRules } from '../public/craft/engine.mjs';
import { withPools, poolRows, dataPoolIds, poolText } from '../public/craft/pools.mjs';
import { tierTag } from '../public/craft/forgemark.mjs';
import { importItem } from '../public/craft/import.mjs';

const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const craftRules = await json('craft-rules.json');
setCraftRules(craftRules);
const page = async name => withPools(await json(`${name}.mods.json`), craftRules.pools);
const rings = await page('Rings'), belts = await page('Belts'), amulets = await page('Amulets');
const of = data => data.mods.filter(m => m.pool === 'genesis');
const copied = (base, ilvl, affixes) => ({ class: 'Rings', rarity: 'rare', baseType: base, itemLevel: ilvl,
  raw: `Item Class: Rings\nRarity: Rare\nTorment Turn\n${base}\n--------\nItem Level: ${ilvl}\n--------\n${affixes}` });

test('the shipped rules hold the genesis tree: rings and belts, caster and minion', () => {
  assert.deepEqual(dataPoolIds(craftRules.pools), ['genesis', 'aldur']);
  assert.equal(craftRules.pools.genesis.rows.length, 151);
  const count = (data, kind) => of(data).filter(m => m.tags.includes(kind)).length;
  assert.deepEqual([count(rings, 'caster'), count(rings, 'minion'), count(belts, 'caster'), count(belts, 'minion')], [43, 36, 40, 38]);
  assert.equal(of(amulets).length, 0);
  // Loading twice adds nothing.
  assert.equal(of(withPools(rings, craftRules.pools)).length, 79);
  // Tier 1 is the highest level of a line.
  const family = of(rings).find(r => r.name === "Occultist's").families[0];
  assert.deepEqual(of(rings).filter(m => m.families[0] === family && m.affix === 'Prefix').sort((a, b) => a.tier - b.tier).map(m => m.name),
    ['Runic', 'Glyphic', "Incanter's", "Occultist's", "Professor's", "Scholar's", "Adept's", "Apprentice's"]);
  assert.equal(of(rings).find(m => m.name === 'Runic').required_ilvl, 82);
  // A ring cannot roll these by itself: none repeats a line of its own pool.
  const own = new Set(rings.mods.filter(m => m.pool === 'normal').map(m => m.affix + ':' + m.families[0]));
  assert.deepEqual(of(rings).filter(m => own.has(m.affix + ':' + m.families[0])), []);
  // The pool's name and note come with it, in every language of the craft.
  for (const lang of ['en', 'tr', 'zh', 'ru']) {
    assert.ok(poolText(craftRules.pools.genesis, 'label', lang).includes('Genesis'));
    assert.ok(poolText(craftRules.pools.genesis, 'hint', lang).length > 40);
  }
});

test('a pool is all data: rows, pages, name, note and tier label', () => {
  const pools = {
    normal: { rows: [{ id: 'x', pages: ['Rings'], affix: 'Prefix', families: ['X'], text: 'x', ranges: [] }] },
    shrine: { label: { en: 'Shrine', tr: 'Tapınak' }, hint: 'From a shrine.', tierLabel: 'S', rows: [
      { id: 'ShrineLife1', pages: ['Rings'], affix: 'Prefix', name: 'Blessed', level: 30, tier: 1, families: ['ShrineLife'],
        text: '+(10—20) to maximum Life', ranges: [{ min: 10, max: 20 }] },
      { id: 'ShrineBelt1', pages: ['Belts'], affix: 'Suffix', name: 'of the Shrine', families: ['ShrineBelt'], text: 'x', ranges: [] },
      { id: 'broken', pages: ['Rings'], affix: 'Implicit', families: ['Y'], text: 'x', ranges: [] },
      { id: 'no pages', affix: 'Prefix', families: ['Z'], text: 'x', ranges: [] },
    ] },
    notes: { label: 'no rows' },
  };
  // A name the craft keeps for itself and a pool without rows are passed over.
  assert.deepEqual(dataPoolIds(pools), ['shrine']);
  const rows = poolRows('Rings', 'shrine', pools.shrine);
  assert.deepEqual(rows.map(m => [m.source_id, m.pool, m.required_ilvl, m.tier, m.weight, m.extra]), [['shrine:ShrineLife1', 'shrine', 30, 1, 0, true]]);
  assert.equal(tierTag(rows[0]), 'S');
  assert.deepEqual([poolText(pools.shrine, 'label', 'tr'), poolText(pools.shrine, 'label', 'ru'), poolText(pools.shrine, 'hint', 'tr'), poolText(pools.notes, 'hint', 'en')],
    ['Tapınak', 'Shrine', 'From a shrine.', '']);
  const data = withPools({ page: 'Rings', mods: [{ pool: 'normal', affix: 'Prefix', families: ['Life'], text: 'y', ranges: [] }] }, pools);
  assert.deepEqual(data.mods.map(m => m.pool), ['normal', 'shrine']);
  // Read from a copied item without the craft knowing the pool by name.
  const read = importItem(copied('Gold Ring', 60, `{ Prefix Modifier "Blessed" (Tier: 1) — Life }\n+14(10-20) to maximum Life`), 'Rings', data);
  assert.deepEqual(read.unmatched, []);
  assert.deepEqual([read.item.mods[0].pool, read.item.mods[0].values[0]], ['shrine', 14]);
  assert.deepEqual(withPools({ page: 'Rings', mods: [] }, undefined).mods, []);
});

test('no currency rolls a genesis modifier; one is added by hand', () => {
  const item = { ...createItem('Rings'), rarity: 'Rare', ilvl: 82 };
  assert.ok(candidates(item, rings).length > 0);
  assert.deepEqual(candidates(item, rings).filter(m => m.pool === 'genesis'), []);
  assert.deepEqual(candidates(item, rings, { pool: 'genesis' }), []);
  const row = of(rings).find(m => m.name === 'Sagacious');
  assert.equal(manualReason(item, row), '');
  const next = manualAdd(item, row, () => 0.5);
  assert.equal(next.mods.at(-1).pool, 'genesis');
  // The line is on the item: its other tiers are refused.
  assert.ok(manualReason(next, of(rings).find(m => m.name === 'Calculating')));
  // Its level counts like any modifier's.
  assert.ok(manualReason({ ...item, ilvl: 60 }, row));
});

test('copied rings from the tree come in whole', () => {
  const read = (base, ilvl, affixes) => importItem(copied(base, ilvl, affixes), 'Rings', rings);
  const gold = read('Gold Ring', 65, `{ Prefix Modifier "Maledicting" (Tier: 1) — Caster, Curse }
8(7-9)% increased Curse Magnitudes
{ Suffix Modifier "of Experimentation" (Tier: 1) — Caster }
Spell Skills have 11(9-11)% increased Area of Effect
{ Suffix Modifier "of Vanquishing" (Tier: 2) — Life }
Gain 36(29-40) Life per enemy killed
{ Suffix Modifier "of Rage" (Tier: 1) — Caster, Critical }
17(14-17)% increased Critical Spell Damage Bonus`);
  assert.deepEqual(gold.unmatched, []);
  assert.deepEqual(gold.item.mods.map(m => [m.name, m.pool, m.values[0]]),
    [['Maledicting', 'genesis', 8], ['of Experimentation', 'genesis', 11], ['of Vanquishing', 'normal', 36], ['of Rage', 'genesis', 17]]);
  const lazuli = read('Lazuli Ring', 65, `{ Prefix Modifier "Enthusiastic" (Tier: 1) — Mana, Caster }
22(19-25)% increased effect of Arcane Surge on you
{ Prefix Modifier "Maledicting" (Tier: 1) — Caster, Curse }
8(7-9)% increased Curse Magnitudes
{ Suffix Modifier "of the Meteor" (Tier: 2) — Attribute }
+10(8-10) to all Attributes
{ Suffix Modifier "of the Philosopher" (Tier: 4) — Attribute }
+21(21-24) to Intelligence`);
  assert.deepEqual(lazuli.unmatched, []);
  assert.equal(lazuli.item.mods.length, 4);
  const pearl = read('Pearl Ring', 66, `{ Prefix Modifier "Condemning" (Tier: 1) — Caster, Curse }
6(4-6)% increased Curse Magnitudes
{ Suffix Modifier "of Calamity" (Tier: 1) — Caster, Critical }
17(16-18)% increased Critical Hit Chance for Spells
{ Suffix Modifier "of the Remora" (Tier: 1) — Life, Physical, Attack }
Leech 7.75(7-7.9)% of Physical Attack Damage as Life
{ Suffix Modifier "of Amassing" (Tier: 1) }
Remnants can be collected from 31(28-35)% further away`);
  assert.deepEqual(pearl.unmatched, []);
  assert.deepEqual(pearl.item.mods.filter(m => m.pool === 'genesis').map(m => m.name), ['Condemning', 'of Calamity', 'of Amassing']);
  const sapphire = read('Sapphire Ring', 66, `{ Prefix Modifier "Occultist's" (Tier: 1) — Damage, Caster }
25(22-25)% increased Spell Damage
{ Prefix Modifier "Sagacious" (Tier: 1) — Mana, Caster }
22(19-22)% increased Mana Cost Efficiency of Spells
{ Suffix Modifier "of Euphoria" (Tier: 2) — Mana }
58(50-59)% increased Mana Regeneration Rate
{ Suffix Modifier "of the Savant" (Tier: 2) — Attribute }
+30(28-30) to Intelligence`);
  assert.deepEqual(sapphire.unmatched, []);
  assert.deepEqual(sapphire.item.mods.map(m => [m.name, m.pool, tierTag(m)]),
    [["Occultist's", 'genesis', 'T4'], ['Sagacious', 'genesis', 'T2'], ['of Euphoria', 'normal', 'T2'], ['of the Savant', 'normal', 'T2']]);
});
