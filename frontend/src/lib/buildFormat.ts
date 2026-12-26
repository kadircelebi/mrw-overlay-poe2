// Path of Building's numbers as the build windows show them (Alt+B, and the
// "Effect on the build" button on item cards).
import type { Comparison, ItemInfo, StatChange } from '../../bindings/poe2filter/internal/pob/models'
import { locale, t } from './i18n.svelte'

/** A value in Path of Building's own format ("d", ".1f", "d%%"…); pc: a fraction shown as a percentage. */
export function fmtNum(v: number | null | undefined, fmt = 'd', pc = false, signed = false): string {
  if (v == null || !Number.isFinite(v) || Math.abs(v) >= 1e299) return '–'
  const m = /^(?:\.(\d+))?([df])(.*)$/.exec(fmt) ?? [null, null, 'd', '']
  let x = v * (pc ? 100 : 1)
  const dec = m[2] === 'd' ? 0 : Number(m[1] ?? 0)
  if (m[2] === 'd') x = Math.trunc(x)
  const s = Math.abs(x).toLocaleString(locale(), { minimumFractionDigits: dec, maximumFractionDigits: dec })
  return (x < 0 ? '−' : signed ? '+' : '') + s + (m[3] ?? '').replace('%%', '%')
}

export const pctText = (p: number) => `${p > 0 ? '+' : '−'}${Math.abs(p).toFixed(1)}%`

/** Damage, best first: Path of Building shows traps, mines and some other skills per use, not per second. */
export const DAMAGE = ['FullDPS', 'CombinedDPS', 'TotalDPS', 'TotalDotDPS', 'CombinedAvg', 'AverageDamage']
export const PER_USE = new Set(['CombinedAvg', 'AverageDamage'])
const RES: [string, string][] = [['FireResist', 'Fire'], ['ColdResist', 'Cold'], ['LightningResist', 'Light.'], ['ChaosResist', 'Chaos']]

/** The short line of a slot: damage, EHP, Life, ES and the resistances that change. */
export function chipsFor(rows: StatChange[], damageWord: string): { text: string; good: boolean }[] {
  const out: { text: string; good: boolean }[] = []
  const add = (r: StatChange | undefined, title: string) => {
    if (r) out.push({ text: `${title} ${r.pct != null ? pctText(r.pct) : fmtNum(r.diff, r.fmt, r.pc, true)}`, good: r.good })
  }
  const dmg = DAMAGE.map((k) => rows.find((r) => r.stat === k)).find(Boolean)
  add(dmg, dmg && PER_USE.has(dmg.stat) ? damageWord : 'DPS')
  add(rows.find((r) => r.stat === 'TotalEHP'), 'EHP')
  add(rows.find((r) => r.stat === 'Life'), 'Life')
  add(rows.find((r) => r.stat === 'EnergyShield'), 'ES')
  for (const [k, title] of RES) add(rows.find((r) => r.stat === k), title)
  return out
}

/** The item's requirements the character does not meet ("Dex 86"). */
export function unmetOf(item: ItemInfo | undefined): string[] {
  if (!item) return []
  const q = item.req
  const have = q.have ?? {}
  const pairs: [number | undefined, number | undefined, string][] = [
    [q.level, have.level, 'Level'], [q.str, have.str, 'Str'], [q.dex, have.dex, 'Dex'], [q.int, have.int, 'Int'],
  ]
  return pairs.filter(([need, got]) => need && got != null && got < need).map(([need, , label]) => `${label} ${need}`)
}

/** A comparison of the item text in finished texts, for the craft page: it draws them and knows nothing of builds. */
export function impactTexts(c: Comparison, text: string) {
  const rows = (list: StatChange[] | null | undefined) => (list ?? []).map((r) => ({
    name: r.label,
    values: `${fmtNum(r.before, r.fmt, r.pc)} → ${fmtNum(r.after, r.fmt, r.pc)}`,
    diff: fmtNum(r.diff, r.fmt, r.pc, true) + (r.pct != null ? ` · ${pctText(r.pct)}` : ''),
    good: r.good,
  }))
  const unmet = unmetOf(c.item)
  const unsupported = (c.item.lines ?? []).filter((l) => l.unsupported).map((l) => l.text)
  // Path of Building puts the runes and the anoint of the item worn now on one that has none.
  const moved = (c.item.lines ?? []).filter((l) => (l.kind === 'rune' || l.kind === 'enchant') && !text.includes(`(${l.kind})`) && !l.text.startsWith('Bonded:')).map((l) => l.text)
  const notes: { text: string; warn?: boolean }[] = []
  if (!c.slots?.length) notes.push({ text: t('build.noSlot') })
  if (unmet.length) notes.push({ text: t('build.unmet', unmet.join(', ')), warn: true })
  if (unsupported.length) notes.push({ text: t('build.unsupported', unsupported.join(' · ')), warn: true })
  if (c.assumed?.length) notes.push({ text: t('build.assumed', c.assumed.join(' · ')) })
  if (moved.length) notes.push({ text: t('build.moved', moved.join(' · ')) })
  notes.push({ text: `Path of Building · ${t('build.ms', c.ms)}` })
  return {
    slots: (c.slots ?? []).map((s) => ({
      label: s.otherSet ? t('build.otherSet', s.label) : s.label,
      replacing: s.replacing ? t('build.replacing', s.replacing.name ?? '') : t('build.emptySlot'),
      chips: chipsFor(s.diff.player ?? [], t('build.damage')),
      none: s.diff.player?.length ? t('build.small') : t('build.none'),
      rows: rows(s.diff.player),
      minion: rows(s.diff.minion),
    })),
    notes,
  }
}

/** Item classes Path of Building cannot put into a build (no button for them). */
const NOT_GEAR = /gem|waystone|tablet|relic|logbook|splinter|fragment|currency|socketable|omen|essence|rune|key|coffer|map|trial|uncut|expedition|breachstone|catalyst|pinnacle|incubator|vault/i
export const isGear = (itemClass: string | undefined) => !!itemClass && !NOT_GEAR.test(itemClass)
