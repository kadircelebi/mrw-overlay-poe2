import test from 'node:test'
import assert from 'node:assert/strict'
import { aboveNormalQuality, applyPreset, defaultPreset, isCraftBase, presetsFor, priceKind, quickPicks, searchesBase, searchesRequirement, searchesSockets, startFor } from '../src/lib/pricePreset.ts'
import { pickVersion, withPlain } from '../src/lib/searchLines.ts'

const mod = (key, text, tier, extra = {}) => ({ key, statId: `explicit.${key}`, text, tier, type: 'explicit', values: [1], ...extra })
const item = (over) => ({ name: 'Soul Claw', baseType: 'War Wraps', class: 'Gloves', rarity: 'rare', itemLevel: 80, requiredLevel: 65, quality: 0, mods: [], ...over })
const choices = (it) => it.mods.map((m) => ({ mod: m, selected: !!m.statId }))
const ticked = (list) => list.filter((c) => c.selected).map((c) => c.mod.key)

const gloves = item({
  mods: [
    mod('rune', '+18% to Fire Resistance', 0, { type: 'rune' }),
    mod('phys', 'Adds 7(6-10) to 14(12-17) Physical Damage to Attacks', 4),
    mod('light', 'Adds 1 to 29(28-32) Lightning damage to Attacks', 5),
    mod('fire', 'Adds 28(25-29) to 45(37-45) Fire damage to Attacks', 1),
    mod('crit', '25(25-29)% increased Critical Hit Chance', 2),
    mod('int', '+26(25-27) to Intelligence', 3),
    mod('deflect', 'Gain Deflection Rating equal to 23(21-23)% of Evasion Rating', 1),
    mod('mana', '+52 total maximum Mana', 0, { type: 'pseudo', statId: 'pseudo.pseudo_total_mana' }),
    mod('fireTotal', '+18% total to Fire Resistance', 0, { type: 'pseudo', statId: 'pseudo.pseudo_total_fire_resistance' }),
  ],
})

test('a rare is searched by its four best modifiers, on any base, without level or totals', () => {
  assert.equal(defaultPreset(gloves), 'quick')
  const list = choices(gloves)
  applyPreset('quick', gloves, list, [])
  assert.deepEqual(ticked(list), ['phys', 'light', 'fire', 'crit'])
  assert.ok(list.filter((c) => c.mod.type === 'pseudo').every((c) => c.folded))
  assert.equal(isCraftBase(gloves), false)
  assert.equal(searchesBase('quick', gloves, 'armour.gloves'), false)
  assert.equal(searchesBase('quick', gloves, ''), true) // a class the trade site does not list
})

test('exact ticks every modifier of the item but runes and totals', () => {
  const list = choices(gloves)
  applyPreset('exact', gloves, list, [])
  assert.deepEqual(ticked(list), ['phys', 'light', 'fire', 'crit', 'int', 'deflect'])
})

test('a weapon is searched by its damage per second, not by the lines inside it', () => {
  const mace = item({
    class: 'Two Hand Maces',
    mods: [mod('inc', '172(170-179)% increased Physical Damage', 1), mod('flat', 'Adds 44 to 78 Physical Damage', 1),
      mod('speed', '15% increased Attack Speed', 3), mod('crit', '+32% to Critical Damage Bonus', 2), mod('str', '+18 to Strength', 5)],
  })
  const props = [{ id: 'pdps', base: 304, enabled: true }, { id: 'edps', base: 20, enabled: true }]
  assert.deepEqual(quickPicks(mace, props).map((p) => p.key), ['prop:pdps', 'crit'])
  const list = choices(mace)
  applyPreset('quick', mace, list, props)
  assert.deepEqual(props.map((p) => p.enabled), [true, false])
  assert.deepEqual(ticked(list), ['crit'])
})

test('an armour piece is searched by its largest defence in place of the lines behind it', () => {
  const robe = item({
    class: 'Body Armours',
    mods: [mod('es', '+82(74-89) to maximum Energy Shield', 2), mod('incEs', '105(101-110)% increased Energy Shield', 1),
      mod('life', '+82(70-84) to maximum Life', 6), mod('cold', '+38(36-40)% to Cold Resistance', 2)],
  })
  assert.deepEqual(quickPicks(robe, [{ id: 'es', base: 412 }, { id: 'ev', base: 0 }]).map((p) => p.key), ['prop:es', 'cold'])
})

test('elemental resistances are searched by their total, whichever element they are', () => {
  const total = (key, text, statId) => mod(key, text, 0, { type: 'pseudo', statId })
  const ring = item({
    class: 'Rings',
    mods: [
      mod('implicit', '+25% to Cold Resistance', 0, { type: 'implicit' }),
      mod('fire', '+40(36-40)% to Fire Resistance', 2),
      mod('cold', '+31(31-35)% to Cold Resistance', 3),
      mod('chaos', '+19(18-21)% to Chaos Resistance', 2),
      mod('life', '+120(110-124) to maximum Life', 2),
      mod('rarity', '18(15-18)% increased Rarity of Items found', 2),
      mod('mana', '+90(85-99) to maximum Mana', 3),
      total('fireTotal', '+40% total to Fire Resistance', 'pseudo.pseudo_total_fire_resistance'),
      total('elemental', '+96% total Elemental Resistance', 'pseudo.pseudo_total_elemental_resistance'),
      total('all', '+115% total Resistance', 'pseudo.pseudo_total_resistance'),
    ],
  })
  // Two resistance modifiers are one pick; the place they leave goes to the next.
  assert.deepEqual(quickPicks(ring, []).map((p) => p.key), ['rarity', 'life', 'elemental', 'chaos'])
  const list = choices(ring)
  applyPreset('quick', ring, list, [])
  assert.deepEqual(ticked(list), ['chaos', 'life', 'rarity', 'elemental'])
  const folded = Object.fromEntries(list.map((c) => [c.mod.key, c.folded]))
  assert.equal(folded.elemental, false)
  assert.equal(folded.fireTotal, true)
  assert.equal(folded.fire, false)
  applyPreset('exact', ring, list, [])
  assert.deepEqual(ticked(list), ['implicit', 'fire', 'cold', 'chaos', 'life', 'rarity', 'mana'])

  // One element, and a modifier of all three.
  const boots = item({
    class: 'Boots',
    mods: [mod('light', '+38(36-40)% to Lightning Resistance', 2), total('elemental', '+38% total Elemental Resistance', 'pseudo.pseudo_total_elemental_resistance')],
  })
  assert.deepEqual(quickPicks(boots, []).map((p) => p.key), ['elemental'])
  const amulet = item({
    class: 'Amulets',
    mods: [mod('all', '+16(13-16)% to all Elemental Resistances', 2), total('elemental', '+48% total Elemental Resistance', 'pseudo.pseudo_total_elemental_resistance')],
  })
  assert.deepEqual(quickPicks(amulet, []).map((p) => p.key), ['elemental'])
  // A modifier with a line of another kind stays its own.
  const hybrid = item({
    mods: [mod('mix', '+30% to Fire Resistance\n+40 to maximum Life', 2), total('elemental', '+30% total Elemental Resistance', 'pseudo.pseudo_total_elemental_resistance')],
  })
  assert.deepEqual(quickPicks(hybrid, []).map((p) => p.key), ['mix'])
})

test('a poor item is still searched by its best modifier', () => {
  const ring = item({ class: 'Rings', mods: [mod('fire', 'Adds 5 to 9 Fire damage to Attacks', 7), mod('int', '+8 to Intelligence', 7)] })
  assert.deepEqual(quickPicks(ring, []).map((p) => p.key), ['fire'])
})

test('a crafting base keeps its type, level, implicits and fractured modifier', () => {
  const amulet = item({
    class: 'Amulets', fractured: true,
    mods: [mod('spirit', '+13 to Spirit', 0, { type: 'implicit' }), mod('skill', '+3 to Level of all Spell Skills', 1, { type: 'fractured' }), mod('life', '+101 to maximum Life', 4)],
  })
  assert.equal(defaultPreset(amulet), 'base')
  assert.deepEqual(presetsFor(amulet), ['base', 'quick', 'exact'])
  const list = choices(amulet)
  applyPreset('base', amulet, list, [])
  assert.deepEqual(ticked(list), ['spirit', 'skill'])
  assert.equal(searchesBase('base', amulet, 'accessory.amulet'), true)
  assert.deepEqual(presetsFor(item({ rarity: 'normal' })), ['base'])
  assert.equal(isCraftBase(item({ exceptional: true })), true)
})

test('uniques and waystones keep the selection they were read with', () => {
  for (const it of [item({ rarity: 'unique' }), item({ class: 'Waystones' })]) {
    it.mods = [mod('a', '+10 to Strength', 0), mod('total', '+10 total to Attributes', 0, { type: 'pseudo' })]
    const list = choices(it)
    list[0].selected = false
    applyPreset(defaultPreset(it), it, list, [])
    assert.deepEqual(ticked(list), ['total'])
    assert.equal(searchesBase('exact', it, 'x'), true)
  }
})

test('a corrupted item is searched by everything it has', () => {
  const helm = item({ class: 'Helmets', corrupted: true, fractured: true, mods: [mod('life', '+20 to maximum Life', 9), mod('ench', '+1 to Level of all Skills', 0, { type: 'enchant' })] })
  assert.equal(defaultPreset(helm), 'exact')
  const list = choices(helm)
  applyPreset('exact', helm, list, [])
  assert.deepEqual(ticked(list), ['life', 'ench'])
})

test('the requirement counts for levelling gear and for uniques', () => {
  assert.equal(searchesRequirement(item({ requiredLevel: 49 })), true)
  assert.equal(searchesRequirement(item({ requiredLevel: 50 })), false)
  assert.equal(searchesRequirement(item({ requiredLevel: 80, rarity: 'unique' })), true)
  assert.equal(searchesRequirement(item({ requiredLevel: 0, rarity: 'unique' })), false)
  assert.equal(searchesRequirement(item({ requiredLevel: 20, rarity: 'normal' })), false)
})

test('quality counts above what the base can be given', () => {
  assert.equal(aboveNormalQuality(item({ quality: 20 })), false)
  assert.equal(aboveNormalQuality(item({ quality: 25 })), true)
  assert.equal(aboveNormalQuality(item({ quality: 40, mods: [mod('q', 'Maximum Quality is 50%', 0, { type: 'implicit' })] })), false)
})

test('the player chooses what each kind of item starts with', () => {
  const rare = gloves
  assert.deepEqual(startFor(rare, null), { preset: 'quick', broad: false })
  assert.deepEqual(startFor(rare, { affixed: 'quick-broad' }), { preset: 'quick', broad: true })
  assert.deepEqual(startFor(rare, { affixed: 'exact', unique: 'exact-broad' }), { preset: 'exact', broad: false })
  assert.deepEqual(startFor(rare, { affixed: 'nonsense' }), { preset: 'quick', broad: false })
  const unique = item({ rarity: 'unique', mods: gloves.mods })
  assert.deepEqual(startFor(unique, { unique: 'exact-broad' }), { preset: 'exact', broad: true })
  // A white base has no modifiers to price quickly.
  const white = item({ rarity: 'normal' })
  assert.deepEqual(startFor(white, { base: 'quick-broad' }), { preset: 'base', broad: true })
  const fractured = item({ fractured: true, mods: gloves.mods })
  assert.deepEqual(startFor(fractured, { base: 'quick' }), { preset: 'quick', broad: false })
  assert.equal(priceKind(item({ corrupted: true })), 'finished')
  assert.equal(priceKind(item({ class: 'Waystones', corrupted: true })), 'other')
  assert.equal(priceKind(item({ rarity: 'gem' })), null)
})

test('presets keep to the version of a fractured modifier the player ticked', () => {
  const amulet = item({
    class: 'Amulets', fractured: true,
    mods: [mod('skill', '+3 to Level of all Spell Skills', 1, { type: 'fractured', statId: 'fractured.skill' }), mod('life', '+101 to maximum Life', 4)],
  })
  const list = withPlain(choices(amulet))
  for (const [preset, want] of [['base', ['skill']], ['quick', ['skill', 'life']], ['exact', ['skill', 'life']]]) {
    applyPreset(preset, amulet, list, [])
    assert.deepEqual(ticked(list), want)
  }
  list[1].selected = true
  pickVersion(list, list[1])
  for (const [preset, want] of [['base', ['skill-plain']], ['quick', ['skill-plain', 'life']], ['exact', ['skill-plain', 'life']]]) {
    applyPreset(preset, amulet, list, [])
    assert.deepEqual(ticked(list), want)
  }
})

test('rune sockets are searched when they are more than the item normally takes', () => {
  const sockets = (over) => searchesSockets(item({ class: 'Foci', rarity: 'unique', runeSockets: 0, extraSockets: false, exceptional: false, ...over }))
  assert.equal(sockets({}), false)
  assert.equal(sockets({ runeSockets: 1 }), false)
  assert.equal(sockets({ runeSockets: 2, extraSockets: true }), true)
  assert.equal(sockets({ rarity: 'normal', runeSockets: 2, exceptional: true }), true)
})
