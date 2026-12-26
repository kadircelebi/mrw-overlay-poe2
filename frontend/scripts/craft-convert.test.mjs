import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { candidates, count, isCrafted, isDesecrated, isRetired, rolledText, setCraftRules } from '../public/craft/engine.mjs';
import { withPools } from '../public/craft/pools.mjs';
import { conversionRunes, convertReason, equivalent, applyConversion } from '../public/craft/convert.mjs';
import { modChanges } from '../public/craft/changes.mjs';
import { buildDoc, readDoc, changesOver } from '../public/craft/sharedoc.mjs';
import { recordMod } from '../public/craft/steps.mjs';
import { importItem, runesFor, runeStatLines } from '../public/craft/import.mjs';
import { baseStats } from '../public/craft/stats.mjs';

const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const rules = await json('craft-rules.json'), special = await json('special-currencies.json'), classes = await json('classes.json'), { pages: bases } = await json('bases.json');
setCraftRules(rules);
const conversions = rules.conversions, runes = conversionRunes(conversions);
const { 'passion-of-aldur': passion, 'breath-of-aldur': breath, 'ire-of-aldur': ire, 'betrayal-of-aldur': betrayal } = runes;
const elements = ['fire', 'cold', 'lightning', 'chaos'];
const pages = Object.fromEntries(await Promise.all(passion.pages.map(async name => [name, withPools(await json(`${name}.mods.json`), rules.pools)])));
const crossbow = pages.Crossbows;
const row = (data, text, pool = 'normal') => {
  const found = data.mods.find(m => m.text === text && m.pool === pool);
  assert.ok(found, `${data.page} has no ${pool} "${text}"`);
  return found;
};
const T1 = { fire: 'Adds (123—143) to (187—216) Fire Damage', cold: 'Adds (102—114) to (154—173) Cold Damage', lightning: 'Adds (1—18) to (283—328) Lightning Damage', chaos: 'Adds (137—157) to (199—239) Chaos damage' };
const rare = (mods, extra = {}) => ({ base: 'Crossbows', rarity: 'Rare', ilvl: 82, mods, ...extra });
const convert = (item, rune, { data = crossbow, table = conversions, random = Math.random } = {}) => applyConversion(item, data, rune, table, random);

test('four runes, one per element, for every weapon class and nothing else', () => {
  assert.deepEqual(Object.values(runes).map(r => [r.name, r.from, r.to]), [
    ['Passion of Aldur', ['cold', 'lightning'], 'fire'], ['Breath of Aldur', ['fire', 'lightning'], 'cold'],
    ['Ire of Aldur', ['fire', 'cold'], 'lightning'], ['Betrayal of Aldur', ['fire', 'cold', 'lightning'], 'chaos'],
  ]);
  const all = classes.classes.flatMap(c => c.variants.map(v => v.page));
  for (const rune of Object.values(runes)) {
    assert.equal(rune.pages.length, 14);
    assert.ok(rune.bound);
    for (const page of rune.pages) assert.ok(all.includes(page), page);
    assert.ok(!rune.pages.some(p => /Armour|Gloves|Boots|Helmets|Shields|Bucklers|Foci|Quivers|Rings|Amulets|Belts/.test(p)));
  }
  // Their ids are their own among the craft's runes.
  assert.deepEqual(Object.keys(runes).filter(id => id in special.runes), []);
  assert.deepEqual(conversionRunes(undefined), {});
  assert.deepEqual(conversionRunes({ runes: { x: { kind: 'pool' }, y: { kind: 'convert', from: ['fire'], to: 'holy', pages: [] } } }), {});
});

test('every modifier the table names has its counterparts in the data of its page', () => {
  let seen = 0;
  for (const data of Object.values(pages)) for (const mod of data.mods.filter(m => m.pool !== 'corrupted')) {
    const line = conversions.rows.find(r => r.affix === mod.affix && r.level === mod.required_ilvl && elements.some(e => r[e] === mod.text));
    if (!line) continue;
    const own = elements.find(e => line[e] === mod.text);
    for (const rune of Object.values(runes)) {
      const to = equivalent(mod, data, rune, conversions);
      if (!rune.from.includes(own) || !line[rune.to]) { assert.equal(to, null); continue; }
      assert.ok(to, `${data.page}: ${mod.text} → ${rune.to}`);
      assert.deepEqual([to.affix, to.required_ilvl, to.text], [mod.affix, mod.required_ilvl, line[rune.to]]);
      seen++;
    }
  }
  assert.ok(seen > 900, String(seen));
});

test('added elemental damage of a weapon is always in the table', () => {
  for (const data of Object.values(pages)) for (const mod of data.mods) {
    if (!/^Adds .* (Fire|Cold|Lightning) Damage$/.test(mod.text) || mod.pool === 'corrupted') continue;
    assert.ok(equivalent(mod, data, betrayal, conversions), `${data.page}: ${mod.pool} ${mod.text}`);
  }
});

test('no rune touches a Physical modifier or the physical damage of the weapon', () => {
  const lowest = mod => [...mod.text.matchAll(/\((-?\d+(?:\.\d+)?)[—–]/g)].map(m => Number(m[1]));
  let seen = 0;
  for (const [page, data] of Object.entries(pages)) {
    // Sceptres, staves and wands have no damage of their own.
    const base = bases[page].find(b => b.damage) || bases[page].find(b => b.phys);
    assert.ok(base || ['Sceptres', 'Staves', 'Wands'].includes(page), page);
    for (const mod of data.mods.filter(m => /Physical/.test(m.text))) for (const rune of Object.values(runes)) {
      const before = rare([{ ...mod, values: lowest(mod) }]), { item, count: changed } = convert(before, rune, { data });
      assert.equal(changed, 0, `${data.page}: ${rune.name} ${mod.text}`);
      assert.equal(item.mods[0], before.mods[0]);
      if (base) assert.deepEqual(baseStats(base, item).phys, baseStats(base, before).phys);
      seen++;
    }
  }
  assert.ok(seen > 500, String(seen));
});

test('a crossbow with Cold and Lightning ends up with two Fire modifiers, as in the game', () => {
  const phys = { ...crossbow.mods.find(m => m.pool === 'normal' && /^Adds .* Physical Damage$/.test(m.text)), values: [3, 5] };
  const before = rare([phys, { ...row(crossbow, T1.cold), values: [102, 154] }, { ...row(crossbow, T1.lightning), values: [18, 328] }]);
  const { item, count: changed } = convert(before, passion);
  assert.equal(changed, 2);
  assert.deepEqual(item.mods.map(m => m.text), [phys.text, T1.fire, T1.fire]);
  assert.deepEqual(item.mods[0], phys);
  assert.deepEqual(before.mods.map(m => m.text), [phys.text, T1.cold, T1.lightning]);
  // The game's card sums them: "Adds 269 to 400 Fire Damage" is within reach
  // of two tier 1 modifiers (246–286 to 374–432) and of no single one.
  assert.deepEqual(baseStats({ phys: [10, 20], aps: 1, crit: 5 }, item).elemental, [{ kind: 'Fire', min: 123 + 143, max: 187 + 216 }]);
  assert.ok(!item.mods.some(m => isRetired(m, crossbow)));
});

test('what is added later is not transformed, and the freed elements can roll again', () => {
  const { item } = convert(rare([{ ...row(crossbow, T1.cold), values: [110, 160] }]), passion);
  const rows = candidates(item, crossbow).map(m => m.families[0]);
  assert.ok(rows.includes('ColdDamage') && rows.includes('LightningDamage'));
  assert.ok(!rows.includes('FireDamage'));
  assert.equal(count(item, 'Prefix'), 1);
});

test('a roll keeps its place in the new range', () => {
  const lightning = values => rare([{ ...row(crossbow, T1.lightning), values }]);
  assert.deepEqual(convert(lightning([1, 283]), passion).item.mods[0].values, [123, 187]);
  assert.deepEqual(convert(lightning([18, 328]), passion).item.mods[0].values, [143, 216]);
  // 283 + 2/3 of the way to 328 → 187 + 2/3 of the way to 216.
  assert.deepEqual(convert(lightning([1, 313]), passion).item.mods[0].values, [123, 206]);
  // "Adds 1 to (6—10)" has a fixed number: only that one rolls anew.
  const low = crossbow.mods.find(m => m.pool === 'normal' && /^Adds 1 to .* Lightning Damage$/.test(m.text));
  const fire = convert(rare([{ ...low, values: [low.ranges[0].max] }]), passion, { random: () => 0 }).item.mods[0];
  assert.equal(fire.values.length, fire.ranges.length);
  assert.deepEqual([fire.values[0], fire.values[1]], [fire.ranges[0].min, fire.ranges[1].max]);
  // The data can say that the game rolls them anew instead.
  assert.deepEqual(convert(lightning([18, 328]), passion, { table: { ...conversions, roll: 'reroll' }, random: () => 0 }).item.mods[0].values, [123, 187]);
});

test('no roll leaves its range, whatever is transformed into whatever', () => {
  for (const data of Object.values(pages)) for (const mod of data.mods.filter(m => m.pool !== 'corrupted')) for (const rune of Object.values(runes)) {
    if (!equivalent(mod, data, rune, conversions)) continue;
    for (const at of ['min', 'max']) {
      const out = convert({ base: data.page, rarity: 'Rare', ilvl: 82, mods: [{ ...mod, values: mod.ranges.map(r => r[at]) }] }, rune, { data }).item.mods[0];
      assert.equal(out.values.length, out.ranges.length, out.text);
      out.values.forEach((v, i) => assert.ok(v >= out.ranges[i].min && v <= out.ranges[i].max, `${out.text}: ${v}`));
      assert.ok(!/\(/.test(rolledText(out)), rolledText(out));
    }
  }
});

test('Betrayal takes all three elements to Chaos and leaves what has no Chaos counterpart', () => {
  const { item, count: changed } = convert(rare(['fire', 'cold', 'lightning'].map(e => ({ ...row(crossbow, T1[e]), values: row(crossbow, T1[e]).ranges.map(r => r.max) }))), betrayal);
  assert.equal(changed, 3);
  assert.deepEqual(item.mods.map(m => [m.text, m.pool, ...m.values]), Array(3).fill([T1.chaos, 'aldur', 157, 239]));
  const stats = baseStats({ phys: [10, 20], aps: 2, crit: 5 }, item);
  assert.deepEqual([stats.elemental, stats.edps, stats.cdps], [[{ kind: 'Chaos', min: 471, max: 717 }], 0, 1188]);
  const wand = pages.Wands, ignite = wand.mods.find(m => m.pool === 'normal' && m.families[0] === 'IgniteChanceIncrease');
  const magic = { base: 'Wands', rarity: 'Rare', ilvl: 82, mods: [{ ...ignite, values: [ignite.ranges[0].min] }] };
  assert.equal(convert(magic, betrayal, { data: wand }).count, 0);
  assert.equal(convert(magic, breath, { data: wand }).item.mods[0].families[0], 'FreezeDamageIncrease');
});

test('one rune after another works on what is there', () => {
  const first = convert(rare([{ ...row(crossbow, T1.cold), values: [114, 173] }]), passion).item;
  assert.deepEqual(convert(first, ire).item.mods.map(m => [m.text, ...m.values]), [[T1.lightning, 18, 328]]);
  assert.equal(convert(first, passion).count, 0);
});

test('an essence, a Desecrated and a fractured modifier stay what they are', () => {
  const essence = row(crossbow, 'Gain (25—33)% of Damage as Extra Cold Damage', 'perfect_essence');
  const lord = row(crossbow, 'Hits with this Weapon Penetrate (15—25)% Lightning Resistance', 'desecrated');
  const { item } = convert(rare([{ ...essence, values: [33] }, { ...lord, values: [20], desecrated: true }, { ...row(crossbow, T1.cold), values: [114, 173], fractured: true, forged: true }]), passion);
  const [a, b, c] = item.mods;
  assert.deepEqual([a.source_id, a.pool, a.values, isCrafted(a)], ['EssenceDamageasExtraFire2H', 'perfect_essence', [33], true]);
  assert.deepEqual([b.name, b.pool, b.values, isDesecrated(b)], ["Amanamu's", 'desecrated', [20], true]);
  assert.deepEqual([c.text, c.fractured, c.forged], [T1.fire, true, true]);
  // The essence's Chaos counterpart is no essence row, but it stays crafted.
  assert.ok(isCrafted(convert(rare([{ ...essence, values: [25] }]), betrayal).item.mods[0]));
  // One that is not revealed yet has nothing to transform.
  const hidden = { source_id: 'local-unrevealed', pool: 'desecrated', affix: 'Prefix', families: ['Unrevealed'], required_ilvl: 1, text: 'Unrevealed Desecrated modifier', ranges: [], values: [], unrevealed: true };
  assert.equal(convert(rare([hidden]), passion).count, 0);
});

test('only a Rare item that is not locked takes one', () => {
  assert.equal(convertReason(rare([])), '');
  for (const extra of [{ rarity: 'Normal' }, { rarity: 'Magic' }, { corrupted: true }, { sanctified: true }, { reveal: {} }]) {
    assert.ok(convertReason(rare([], extra)), JSON.stringify(extra));
    assert.throws(() => convert(rare([], extra), passion));
  }
});

test('the step marks the transformed modifiers as changed, in a shared craft too', () => {
  const before = rare([{ ...row(crossbow, T1.cold), values: [102, 154] }, { ...row(crossbow, T1.fire), values: [130, 200] }]);
  const { item } = convert(before, passion);
  const changes = modChanges(before, item, { inPlace: true });
  assert.deepEqual([changes.added, changes.changed.map(c => [c.index, c.old.text]), changes.removed], [[], [[0, T1.cold]], []]);
  const snap = (state, runeList = '') => ({ base: 'Crossbows', ilvl: 82, quality: 20, rarity: state.rarity, sockets: 2, runes: runeList, mods: state.mods.map(recordMod) });
  const step = { op: 'rune', usages: [{ id: 'betrayal-of-aldur', quantity: 1 }], before: snap(before), after: snap(convert(before, betrayal).item, 'betrayal-of-aldur,') };
  const view = readDoc(JSON.parse(JSON.stringify(buildDoc({ item, history: [step] }, { baseName: 'Infernal Crossbow' }))), crossbow);
  assert.deepEqual(view.states[1].mods.map(m => [m.text, Boolean(m.missing)]), [[T1.chaos, false], [T1.chaos, false]]);
  assert.deepEqual(view.states[1].runes, ['betrayal-of-aldur', '']);
  assert.equal(changesOver({ states: [before, convert(before, betrayal).item], steps: view.steps }, 1, 1).changed.length, 2);
});

test('an alloy\'s modifier, called Verisium like some of the runes\' own, is read by its wording', () => {
  const raw = `Item Class: Wands
Rarity: Rare
Bramble Goad
Dueling Wand
--------
Item Level: 81
--------
{ Crafted Prefix Modifier "Verisium" (Tier: 1) — Mana }
+182(142-188) to maximum Mana
+1 to Level of all Spell Skills
{ Crafted Suffix Modifier "of the Stars" (Tier: 1) }
Gain 7(7-11)% of Elemental Damage as Extra Cold Damage
27(26-31)% increased Cast Speed
`;
  assert.ok(pages.Wands.mods.some(m => m.pool === 'aldur' && m.name === 'Verisium' && m.tier === 1));
  const { item, unmatched } = importItem({ raw, class: 'Wands', rarity: 'rare', baseType: 'Dueling Wand', itemLevel: 81 }, 'Wands', pages.Wands);
  assert.deepEqual([unmatched, item.mods.map(m => [m.pool, ...m.values])], [[], [['perfect_essence', 182], ['perfect_essence', 7, 27]]]);
});

test('a copied item brings its rune and both Fire modifiers', () => {
  const raw = `Item Class: Crossbows
Rarity: Rare
Sorrow Core
Infernal Crossbow
--------
Sockets: S S
--------
Item Level: 82
--------
Forged by the Passion of Aldur (rune)
40% increased Ignite Magnitude (rune)
--------
{ Prefix Modifier "Carbonising" (Tier: 1) — Damage, Elemental, Fire, Attack }
Adds 130(123-143) to 200(187-216) Fire Damage
{ Prefix Modifier "Carbonising" (Tier: 1) — Damage, Elemental, Fire, Attack }
Adds 139(123-143) to 200(187-216) Fire Damage
`;
  assert.deepEqual(runesFor(raw, 'Crossbows', runes), ['passion-of-aldur']);
  assert.deepEqual(runeStatLines(raw, runes), ['40% increased Ignite Magnitude']);
  const { item, unmatched } = importItem({ raw, class: 'Crossbows', rarity: 'rare', baseType: 'Infernal Crossbow', itemLevel: 82 }, 'Crossbows', crossbow);
  assert.deepEqual([unmatched, item.mods.map(m => [m.text, ...m.values])], [[], [[T1.fire, 130, 200], [T1.fire, 139, 200]]]);
});
