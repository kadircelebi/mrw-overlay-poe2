// What the filter simulation says and where it puts things: reading what the
// player typed, putting a verdict in words, the threshold's scale and the
// places of the labels on the ground. The verdicts themselves come from Go.
import type { Bound, Entry, Look, Row, When, Why } from '../../bindings/poe2filter/internal/filtersim/models'

/** The app's t(), handed in so this can be tried without the interface. */
export type Say = (key: string, ...args: (string | number)[]) => string

export type Fate = 'show' | 'hide' | 'part'

/** An item the player asked about: k its name, r a rarity, n a stack. */
export type Asked = { k: string; r?: string; n?: number }

// ---- what was typed ----

/** "5000x gold" is a stack, "rare gold ring" a rarity. */
export function readAsked(text: string): { name: string; rarity: string; stack: number } {
  let name = text.trim()
  let stack = 0
  const count = name.match(/^(\d[\d.,]*)\s*x?\s+(?=\S)/i)
  if (count) {
    stack = Number(count[1].replace(/[.,]/g, ''))
    name = name.slice(count[0].length)
  }
  let rarity = ''
  const worn = name.match(/^(normal|magic|rare|unique)\s+(?=\S)/i)
  if (worn) {
    rarity = worn[1][0].toUpperCase() + worn[1].slice(1).toLowerCase()
    name = name.slice(worn[0].length)
  }
  return { name, rarity, stack: stack > 1 ? stack : 0 }
}

/**
 * The items a typed name may mean, the closest first, then the dearest. fold
 * is wordMatch's: it makes letter case and apostrophes not matter.
 */
export function findItems(items: Entry[], text: string, fold: (text: string) => string, max = 10): Entry[] {
  const { name, rarity } = readAsked(text)
  const want = fold(name).trim()
  if (!want) return []
  const words = want.split(/\s+/)
  const closeness = (e: Entry) => {
    const n = fold(e.name)
    return n === want ? 3 : n.startsWith(want) ? 2 : n.includes(want) ? 1 : 0
  }
  return items
    .filter((e) => {
      const hay = `${fold(e.name)} ${fold(e.base)}`
      return words.every((w) => hay.includes(w)) && (!rarity || rows(e).some((r) => r.rarity === rarity))
    })
    .sort((a, b) => closeness(b) - closeness(a) || b.ex - a.ex)
    .slice(0, max)
}

// ---- verdicts ----

export const rows = (e: Entry, rarity = ''): Row[] => (e.rows ?? []).filter((r) => !rarity || r.rarity === rarity)

/** The one answer for a stack the player named. */
export function stackFate(row: Row, n: number): { show: boolean; look: Look; why: Why } {
  const other = (row.when ?? []).find((w) => {
    const b = (w.bounds ?? []).find((x) => x.key === 'StackSize')
    return b && n >= b.from && n <= b.to
  })
  return other ? { show: !row.plain, look: other.look, why: other.why } : { show: row.plain, look: row.look, why: row.why }
}

export function fateOf(e: Entry, rarity = '', stack = 0): Fate {
  const list = rows(e, rarity)
  if (stack > 1 && list.length === 1) return stackFate(list[0], stack).show ? 'show' : 'hide'
  if (list.every((r) => r.v === 'show')) return 'show'
  return list.every((r) => r.v === 'hide') ? 'hide' : 'part'
}

function boundWords(b: Bound, say: Say): string {
  const key = { StackSize: 'stack', Quality: 'quality', Sockets: 'sockets', ItemLevel: 'level', UnidentifiedItemTier: 'tier' }[b.key]
  if (!key) return ''
  if (b.from === b.to) return say(`sim.is.${key}`, b.from)
  if (b.most) return say(`sim.from.${key}`, b.from)
  if (b.least) return say(`sim.to.${key}`, b.to)
  return say(`sim.range.${key}`, b.from, b.to)
}

/** One way an item can be: "3 sockets and item level 82+ (if not corrupted)". */
export function whenWords(w: When, say: Say): string {
  const bounds = w.bounds ?? []
  const parts = bounds.map((b) => boundWords(b, say)).filter(Boolean)
  const corrupted = bounds.find((b) => b.key === 'Corrupted')
  const tail = corrupted ? say(corrupted.from === 1 ? 'sim.corrupted' : 'sim.notCorrupted') : ''
  const head = parts.join(say('sim.and'))
  return head && tail ? `${head} (${tail})` : head || tail
}

export const waysWords = (row: Row, say: Say) => (row.when ?? []).map((w) => whenWords(w, say)).join(' · ')

export type Facts = {
  /** The threshold in words, empty while it is off. */
  threshold: string
  price: (ex: number) => string
  /** The dearest unique on a base. */
  best: (base: string) => Entry | undefined
}

/** Why the filter does it, and the setting that changes it. */
export function reason(why: Why, e: Entry, rarity: string, show: boolean, facts: Facts, say: Say): { text: string; where: string } {
  const rules = say('nav.rules')
  const groups = say('groups.title')
  const at = (page: string, name: string) => `${page} → ${name}`
  const threshold = at(rules, say('threshold.title'))
  const yours = facts.threshold ? say('sim.why.threshold', facts.threshold) : ''
  const join = (...parts: string[]) => parts.filter(Boolean).join(' ')
  const worth = e.ex > 0 ? say('sim.why.worth', facts.price(e.ex)) : ''
  if (rarity === 'Unique' && ['cheap', 'unique', 'value'].includes(why.code)) {
    const top = facts.best(e.base)
    const best = top && top.ex > 0 ? say('sim.why.uniqueBest', top.name, facts.price(top.ex)) : say('sim.why.uniqueNoPrice')
    return {
      text: join(say('sim.why.uniqueBase', e.base), best, why.code === 'value' ? say('sim.why.value', why.group) : yours),
      where: why.code === 'value' ? at(groups, why.group) : threshold,
    }
  }
  if (e.name === 'Gold' && why.code === 'neversink') {
    return { text: say(show ? 'sim.why.goldShown' : 'sim.why.goldHidden'), where: at(rules, say('base.title')) }
  }
  switch (why.code) {
    case 'cheap':
      return { text: worth ? join(worth, yours) : say('sim.why.cheap', facts.threshold), where: threshold }
    case 'worth':
    case 'exceptional':
      return { text: join(why.code === 'worth' ? worth : say('sim.why.exceptional'), yours), where: threshold }
    case 'stack':
      return { text: say('sim.why.stack'), where: threshold }
    case 'value':
      return { text: join(worth || say('sim.why.exceptional'), say('sim.why.value', why.group)), where: at(groups, why.group) }
    case 'group':
    case 'groupHidden':
      return { text: say(`sim.why.${why.code}`, why.group), where: at(groups, why.group) }
    case 'hidden':
    case 'hiddenCheap':
      return { text: say(`sim.why.${why.code}`), where: at(groups, say('hidden.name')) }
    case 'exotic':
      return { text: say('sim.why.exotic'), where: at(groups, say('exotic.name')) }
    case 'divine':
      return { text: say('sim.why.divine'), where: say('nav.look') }
    case 'chance':
    case 'always':
      return { text: say(`sim.why.${why.code}`), where: groups }
    case 'rare':
    case 'quality':
    case 'unpriced':
    case 'lowLevel':
    case 'gear':
      return { text: say(why.code === 'rare' ? (show ? 'sim.why.rareShown' : 'sim.why.rareHidden') : `sim.why.${why.code}`), where: at(rules, say('gear.title')) }
    case 'jewel':
      return { text: say(show ? 'sim.why.jewelShown' : 'sim.why.jewelHidden'), where: at(rules, say('tier.jewels')) }
    case 'waystone':
      return { text: say(show ? 'sim.why.waystoneShown' : 'sim.why.waystoneHidden'), where: at(rules, say('tier.waystones')) }
    case 'gem':
      return { text: say(show ? 'sim.why.gemShown' : 'sim.why.gemHidden'), where: at(rules, say(e.name.includes('Support') ? 'tier.support' : 'tier.uncut')) }
    case 'keys':
      return { text: say('sim.why.keys'), where: at(rules, say('rules.title')) }
    case 'none':
      return { text: say('sim.why.none'), where: '' }
  }
  return { text: say('sim.why.neversink', why.section || say('fx.unnamed')), where: at(rules, say('base.title')) }
}

// ---- the threshold's scale ----

/** The marks under the handle in Exalted Orbs, evenly spaced; 0 is "off". */
export const marks = (divineEx: number): number[] => {
  const d = divineEx > 0 ? divineEx : 300
  return [0, 1, 5, 10, 25, 50, 100].filter((v) => v < d * 0.7).concat([d, d * 3])
}
const PER = 100
export const scaleEnd = (divineEx: number) => (marks(divineEx).length - 1) * PER

export function toScale(ex: number, divineEx: number): number {
  const m = marks(divineEx)
  if (ex <= 0) return 0
  for (let i = 1; i < m.length; i++) if (ex <= m[i]) return Math.round((i - 1 + (ex - m[i - 1]) / (m[i] - m[i - 1])) * PER)
  return scaleEnd(divineEx)
}

export function fromScale(at: number, divineEx: number): number {
  const m = marks(divineEx)
  const near = Math.round(at / PER)
  if (Math.abs(at - near * PER) < 5) return m[near]
  const i = Math.min(m.length - 2, Math.floor(at / PER))
  const ex = m[i] + (m[i + 1] - m[i]) * (at / PER - i)
  if (ex < 1) return at < PER / 2 ? 0 : 1
  const step = ex < 50 ? 1 : ex < 100 ? 5 : 10
  return Math.round(ex / step) * step
}

// ---- the ground ----

/** What a map leaves behind, by area level: an example picked by hand. */
export type Example = { k: string; r?: string; n?: number; set?: Record<string, number>; tag?: 'sockets' | 'tier' }
export const exampleLoot: Record<number, Example[]> = {
  79: [
    { k: 'Divine Orb' }, { k: 'Exalted Orb', n: 2 }, { k: 'Chaos Orb' }, { k: 'Greater Chaos Orb' }, { k: 'Orb of Annulment' },
    { k: "Perfect Jeweller's Orb" }, { k: 'Vaal Orb' }, { k: 'Orb of Augmentation', n: 3 }, { k: 'Orb of Transmutation', n: 5 },
    { k: "Artificer's Orb" }, { k: 'Gold', n: 1240 }, { k: 'Gold', n: 2630 }, { k: 'Omen of Abyssal Echoes' },
    { k: 'Uncut Spirit Gem (Level 19)' }, { k: 'Uncut Skill Gem (Level 17)' }, { k: 'Waystone (Tier 15)', r: 'Rare' },
    { k: 'Breach Tablet', r: 'Magic' }, { k: 'Headhunter' }, { k: 'Vile Robe', r: 'Normal', set: { Sockets: 3 }, tag: 'sockets' },
    { k: 'Ruby Ring', r: 'Rare' }, { k: 'Gold Amulet', r: 'Rare', set: { UnidentifiedItemTier: 5 }, tag: 'tier' },
    { k: 'Emerald', r: 'Magic' }, { k: 'Essence of the Body' }, { k: 'Ultimate Life Flask', r: 'Magic' },
  ],
  66: [
    { k: 'Exalted Orb' }, { k: 'Chaos Orb' }, { k: 'Regal Orb', n: 2 }, { k: 'Orb of Alchemy' }, { k: 'Vaal Orb' },
    { k: 'Orb of Augmentation', n: 2 }, { k: 'Orb of Transmutation', n: 4 }, { k: "Greater Jeweller's Orb" }, { k: "Artificer's Orb" },
    { k: 'Gold', n: 620 }, { k: 'Gold', n: 1180 }, { k: 'Uncut Skill Gem (Level 15)' }, { k: 'Uncut Spirit Gem (Level 14)' },
    { k: 'Waystone (Tier 2)', r: 'Magic' }, { k: 'Waystone (Tier 1)', r: 'Normal' }, { k: 'Breach Tablet', r: 'Normal' },
    { k: 'Sapphire Ring', r: 'Rare' }, { k: 'Vile Robe', r: 'Rare' }, { k: 'Heavy Belt', r: 'Normal' }, { k: 'Emerald', r: 'Magic' },
    { k: 'Essence of the Body' }, { k: 'Ultimate Life Flask', r: 'Magic' },
  ],
  30: [
    { k: 'Exalted Orb' }, { k: 'Regal Orb' }, { k: 'Orb of Alchemy' }, { k: 'Orb of Augmentation', n: 2 }, { k: 'Orb of Transmutation', n: 3 },
    { k: "Artificer's Orb" }, { k: "Lesser Jeweller's Orb" }, { k: 'Scroll of Wisdom', n: 4 }, { k: "Armourer's Scrap", n: 2 },
    { k: 'Gold', n: 84 }, { k: 'Gold', n: 310 }, { k: 'Uncut Skill Gem (Level 8)' }, { k: 'Uncut Support Gem (Level 1)' },
    { k: 'Ruby Ring', r: 'Rare' }, { k: 'Sapphire Ring', r: 'Magic' }, { k: 'Iron Ring', r: 'Normal' }, { k: 'Amber Amulet', r: 'Rare' },
    { k: 'Glass Shank', r: 'Magic' }, { k: 'Lesser Essence of the Body' }, { k: 'Emerald', r: 'Magic' },
  ],
}

function dice(seed: string): () => number {
  let h = 2166136261
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619)
  return () => {
    h = Math.imul(h ^ (h >>> 15), 2246822507) ^ Math.imul(h ^ (h >>> 13), 3266489909)
    return (h >>> 0) / 4294967296
  }
}

export type Box = { id: string; w: number; h: number }
export type Spot = { x: number; y: number; z: number; row: number }

/**
 * Places for labels on a ground of width by height: rows with uneven gaps, so
 * they look scattered and never lie on each other. packed keeps their order
 * and fills the rows, for a long list; the ground then grows as needed. The
 * places depend on the labels alone, so an item keeps its own while the
 * threshold moves.
 */
export function placeLabels(labels: Box[], width: number, height: number, packed: boolean): { spots: Map<string, Spot>; height: number } {
  const edge = 14
  const gap = packed ? 16 : 26
  const inner = Math.max(1, width - edge * 2)
  const room = inner * (packed ? 1 : 0.94)
  const order = packed ? labels : [...labels].sort((a, b) => dice(a.id)() - dice(b.id)() || (a.id < b.id ? -1 : 1))
  const lines: Box[][] = []
  let line: Box[] = []
  let used = 0
  for (const b of order) {
    const w = Math.min(b.w, inner)
    if (line.length && used + gap + w > room) {
      lines.push(line)
      line = []
      used = 0
    }
    used += (line.length ? gap : 0) + w
    line.push(b)
  }
  if (line.length) lines.push(line)
  const tallest = labels.reduce((m, b) => Math.max(m, b.h), 0)
  const least = tallest + 8
  const step = Math.max(least, Math.min(packed ? least + 8 : 74, (height - 24) / Math.max(1, lines.length)))
  const sway = (step - tallest - 4) / 2
  const spots = new Map<string, Spot>()
  lines.forEach((l, row) => {
    const roll = dice(l.map((b) => b.id).join())
    const free = Math.max(0, inner - l.reduce((s, b) => s + Math.min(b.w, inner), 0) - gap * (l.length - 1))
    const cuts = Array.from({ length: l.length + 1 }, () => 0.15 + roll())
    const whole = cuts.reduce((a, b) => a + b, 0)
    let x = edge
    l.forEach((b, i) => {
      x += (free * cuts[i]) / whole
      const y = 16 + step * (row + 0.5) - b.h / 2 + (roll() - 0.5) * sway
      spots.set(b.id, { x: Math.round(x), y: Math.round(y), z: lines.length - row, row })
      x += Math.min(b.w, inner) + gap
    })
  })
  return { spots, height: Math.max(height, Math.ceil(24 + step * lines.length)) }
}
