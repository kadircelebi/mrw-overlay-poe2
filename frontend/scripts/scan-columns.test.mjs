import test from 'node:test'
import assert from 'node:assert/strict'
import { layOut, split } from '../src/lib/scanColumns.ts'

// A 4K screen: 40 lines to a column, three columns wide.
const room = { height: 1400, width: 2000, line: 35, column: 620, gap: 40 }
const list = (n) => Array.from({ length: n }, (_, i) => i)

test('a list that fits stays in one column', () => {
  assert.deepEqual(layOut(40, room), { columns: 1, each: 40, shown: 40 })
  assert.deepEqual(layOut(0, room), { columns: 1, each: 0, shown: 0 })
  assert.deepEqual(split([], layOut(0, room)), [])
})

test('a longer one goes on in as few columns as hold it, about as long', () => {
  assert.deepEqual(layOut(41, room), { columns: 2, each: 21, shown: 41 })
  assert.deepEqual(layOut(80, room), { columns: 2, each: 40, shown: 80 })
  assert.deepEqual(layOut(100, room), { columns: 3, each: 34, shown: 100 })
})

test('lines keep their order, down and then across, none lost', () => {
  for (const n of [1, 40, 41, 63, 80, 119, 120]) {
    const laid = layOut(n, room)
    const columns = split(list(n), laid)
    assert.deepEqual(columns.flat(), list(n))
    assert.ok(columns.length <= laid.columns)
    for (const c of columns) assert.ok(c.length * room.line <= room.height)
  }
})

test('what no column is left for makes room for the line that adds it up', () => {
  const laid = layOut(130, room)
  assert.deepEqual(laid, { columns: 3, each: 39, shown: 117 })
  assert.ok((laid.each + 1) * room.line <= room.height)
})

test('a screen too narrow for a second column keeps the dearest lines', () => {
  const laid = layOut(60, { ...room, width: 500 })
  assert.deepEqual(laid, { columns: 1, each: 39, shown: 39 })
  assert.deepEqual(split(list(60), laid), [list(39)])
})

test('no room left still shows something', () => {
  const laid = layOut(10, { ...room, height: -20, width: 0 })
  assert.equal(laid.columns, 1)
  assert.ok(laid.shown >= 1)
})
