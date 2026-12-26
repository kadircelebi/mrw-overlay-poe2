// The runes of Aldur (Passion, Breath, Ire, Betrayal): socketed in a Rare
// weapon, one turns the item's modifiers of the other elements into the
// equivalent modifiers of its own, once. What comes on the item later stays
// as it is, so a weapon can end up with two Fire modifiers of one family and
// room for another Cold one.
//
// Which modifier is equivalent to which is the game's own table, shipped with
// the craft data (craft-rules.json, "conversions"):
//
//   "conversions": {
//     "roll": "keep",
//     "runes": { "<id>": { "name", "kind": "convert", "from": ["cold", …],
//                          "to": "fire", "text", "effect", "bound", "icon", "pages" } },
//     "rows": [ { "affix", "level", "fire": "<text>", "cold": …, "lightning": …, "chaos": … } ] }
//
// A row is one tier in each element, by the modifier's text. A modifier no
// row names is left alone, and so is one without a counterpart ("increased
// Ignite chance" has none in Chaos). Counterparts the item's class cannot
// roll are the data pool "aldur" (pools.mjs).
import { t } from './i18n.mjs';
import { isCrafted, isDesecrated } from './engine.mjs';

const elements = ['fire', 'cold', 'lightning', 'chaos'];
const usable = rune => rune?.kind === 'convert' && Array.isArray(rune.pages) && Array.isArray(rune.from) && elements.includes(rune.to);

/** The runes the data defines, to go with the ones of special-currencies.json. */
export const conversionRunes = conversions =>
  Object.fromEntries(Object.entries(conversions?.runes || {}).filter(([, rune]) => usable(rune)));

/** Why such a rune does not go into the item, or ''. */
export function convertReason(item) {
  if (item.reveal) return t('err.pendingReveal');
  if (item.sanctified) return t('err.sanctified');
  if (item.corrupted) return t('err.corrupted');
  return item.rarity === 'Rare' ? '' : t('err.needRarity', 'Rare');
}

/** The modifier a rune makes of mod, as a row of the item's data; null when it leaves mod alone. */
export function equivalent(mod, data, rune, conversions) {
  if (mod.unrevealed) return null;
  const row = (conversions?.rows || []).find(r => r.affix === mod.affix && r.level === mod.required_ilvl && r[rune.to] &&
    rune.from.some(element => r[element] === mod.text));
  if (!row) return null;
  // An essence's modifier becomes the essence's of the other element, a
  // Desecrated one the other lord's; the base pool's stands in for the rest.
  const order = [mod.pool, 'normal'];
  const place = m => order.includes(m.pool) ? order.indexOf(m.pool) : order.length;
  return data.mods.filter(m => m.affix === row.affix && m.required_ilvl === row.level && m.text === row[rune.to] && m.pool !== 'corrupted')
    .sort((a, b) => place(a) - place(b))[0] || null;
}

// Every number of a modifier's text, the fixed ones too: Lightning's "Adds 1
// to (4—6)" and Fire's "Adds (1—2) to (3—5)" both have two.
const numbers = text => [...text.matchAll(/\((-?\d+(?:\.\d+)?)[—–](-?\d+(?:\.\d+)?)\)|-?\d+(?:\.\d+)?/g)]
  .map(m => m[1] === undefined ? { min: Number(m[0]), max: Number(m[0]) } : { min: Number(m[1]), max: Number(m[2]) });
const ranged = n => n.min !== n.max;

// The rolls on the new modifier. "keep": each number stands as high in its
// new range as it did in the old one; one that had no range rolls anew, and
// so does every number with "reroll".
function rolls(mod, row, keep, random) {
  const before = numbers(mod.text), values = [...(mod.values || [])];
  const places = before.map(n => { const v = ranged(n) ? values.shift() : undefined; return Number.isFinite(v) ? (v - n.min) / (n.max - n.min) : null; });
  const after = numbers(row.text), same = keep && after.length === before.length;
  return after.map((n, i) => ({ ...n, place: same ? places[i] : null })).filter(ranged).map(({ min, max, place }) => {
    const whole = Number.isInteger(min) && Number.isInteger(max);
    if (place === null) return whole ? min + Math.floor(random() * (max - min + 1)) : Number((min + random() * (max - min)).toFixed(2));
    const value = Math.min(max, Math.max(min, min + place * (max - min)));
    return whole ? Math.round(value) : Number(value.toFixed(2));
  });
}

/** The item with the rune's work done, and how many modifiers it changed. */
export function applyConversion(item, data, rune, conversions, random = Math.random) {
  const reason = convertReason(item);
  if (reason) throw new Error(reason);
  let count = 0;
  const mods = item.mods.map(mod => {
    const row = equivalent(mod, data, rune, conversions);
    if (!row) return mod;
    count++;
    return {
      ...row, values: rolls(mod, row, conversions.roll !== 'reroll', random),
      ...(isCrafted(mod) ? { crafted: true } : {}), ...(isDesecrated(mod) ? { desecrated: true } : {}),
      ...(mod.fractured ? { fractured: true } : {}), ...(mod.forged ? { forged: true } : {}),
    };
  });
  return { item: { ...item, mods }, count };
}
