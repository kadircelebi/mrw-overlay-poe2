// The last week of an item's price, drawn beside its worth: the price at the
// start of the week, then on each of its days, today last; null for a day
// nobody traded it.
export type Week = (number | null)[] | null | undefined

export interface TrendPoint {
  day: number // place in the week, 0 is its start
  price: number
  change: number // against the first traded day, in percent
  x: number
  y: number
}

// A move smaller than this many percent keeps the line near flat, so a quiet
// week does not look like a crash.
const LEAST_SPAN = 10

// Places the traded days on a w × h picture, pad inside its edges. The line
// goes straight over a day without trades.
export function trendPoints(week: Week, w: number, h: number, pad: number): TrendPoint[] {
  const days = week ?? []
  const known = days.flatMap((price, day) => (typeof price === 'number' && price > 0 ? [{ day, price }] : []))
  if (known.length < 2) return []
  const moved = known.map((p) => ({ ...p, change: (p.price / known[0].price - 1) * 100 }))
  const low = Math.min(...moved.map((p) => p.change))
  const high = Math.max(...moved.map((p) => p.change))
  const span = Math.max(high - low, LEAST_SPAN)
  const middle = (high + low) / 2
  return moved.map((p) => ({
    ...p,
    x: pad + (p.day / (days.length - 1)) * (w - 2 * pad),
    y: h / 2 - ((p.change - middle) / span) * (h - 2 * pad),
  }))
}

// The traded day nearest to x.
export function nearest(points: TrendPoint[], x: number): TrendPoint | undefined {
  return points.reduce<TrendPoint | undefined>((best, p) => (!best || Math.abs(p.x - x) < Math.abs(best.x - x) ? p : best), undefined)
}

// "+4.5%", "−59%", "+25,503%"; a move that rounds to nothing is "0%".
export function changeText(change: number): string {
  const size = Math.abs(change)
  const text = size >= 10 ? Math.round(size).toLocaleString('en-US') : size.toFixed(1).replace(/\.0$/, '')
  if (text === '0') return '0%'
  return `${change < 0 ? '−' : '+'}${text}%`
}

const DAY = 86400000

// The date of a day of the week that ends on the day the list was made (the
// days are UTC ones, as poe.ninja counts them).
export function trendDate(generatedAt: string, daysBack: number): Date | null {
  const made = Date.parse(generatedAt)
  return Number.isFinite(made) ? new Date(made - daysBack * DAY) : null
}
