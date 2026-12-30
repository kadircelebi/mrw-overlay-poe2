// How the scan card lays out a list longer than the screen: the card lets
// clicks through to the game, so it cannot be scrolled, and goes on in
// another column instead.

// Room is what there is to lay the list out in: the height left for it under
// the card's other lines, the width the card may take, and the size of one
// line and of one column. All in the same unit.
export type Room = { height: number; width: number; line: number; column: number; gap: number }

// Columns is the list laid out: its first `shown` lines, `each` to a column.
// Lines past those are left to a line that adds them up.
export type Columns = { columns: number; each: number; shown: number }

// layOut puts `count` lines into the fewest columns that hold them, all about
// as long. What does not fit even with the whole width used is not shown; the
// line telling so takes a line's height from each column.
export function layOut(count: number, room: Room): Columns {
  const fit = Math.max(1, Math.floor(room.height / room.line))
  if (!(count > fit)) return { columns: 1, each: count, shown: count }
  const most = Math.max(1, Math.floor((room.width + room.gap) / (room.column + room.gap)))
  const columns = Math.min(most, Math.ceil(count / fit))
  if (columns * fit >= count) return { columns, each: Math.ceil(count / columns), shown: count }
  const each = Math.max(1, fit - 1)
  return { columns, each, shown: Math.min(count, columns * each) }
}

// split cuts the shown lines into the columns, read down and then across.
export function split<T>(rows: T[], laid: Columns): T[][] {
  const shown = rows.slice(0, laid.shown)
  const out: T[][] = []
  for (let i = 0; i < shown.length; i += laid.each) out.push(shown.slice(i, i + laid.each))
  return out
}
