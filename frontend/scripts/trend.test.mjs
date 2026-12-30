import test from 'node:test'
import assert from 'node:assert/strict'
import { changeText, nearest, trendDate, trendPoints } from '../src/lib/trend.ts'

test('the week runs from the left edge to the right, high prices up', () => {
  const p = trendPoints([10, 9, 8, 7, 6, 5, 4.5, 4], 100, 30, 3)
  assert.equal(p.length, 8)
  assert.equal(p[0].x, 3)
  assert.equal(p[7].x, 97)
  assert.equal(p[0].y, 3)
  assert.ok(Math.abs(p[7].y - 27) < 1e-9)
})

test('every day has its price and its change since the start of the week', () => {
  const p = trendPoints([3.26, 3.41, 3.14, 3.14, 3.31, 3.55, 3.56, 3.46], 100, 30, 3)
  assert.deepEqual([p[0].price, p[0].change], [3.26, 0])
  assert.equal(p[7].price, 3.46)
  assert.equal(changeText(p[7].change), '+6.1%')
  assert.equal(changeText(p[2].change), '−3.7%')
})

test('a day without trades keeps its place and is left out', () => {
  const p = trendPoints([null, null, 2, 1, null, 1, 1.5, 1.5], 100, 30, 3)
  assert.deepEqual(p.map((q) => q.day), [2, 3, 5, 6, 7])
  assert.equal(p.at(-1).x, 97)
  assert.equal(p.at(-1).change, -25)
})

test('a quiet week stays near the middle', () => {
  const p = trendPoints([100, 100.4, 99.7, 100.2, 100, 100, 100.1, 100.5], 100, 30, 3)
  for (const q of p) assert.ok(Math.abs(q.y - 15) < 2, `y = ${q.y}`)
  const flat = trendPoints([1, 1, 1], 100, 30, 3)
  assert.deepEqual(flat.map((q) => q.y), [15, 15, 15])
})

test('no line without two traded days', () => {
  assert.deepEqual(trendPoints(null, 100, 30, 3), [])
  assert.deepEqual(trendPoints(undefined, 100, 30, 3), [])
  assert.deepEqual(trendPoints([null, null, 3], 100, 30, 3), [])
})

test('the day under the pointer is the nearest traded one', () => {
  const p = trendPoints([1, null, null, 5, 6], 104, 30, 2)
  assert.equal(nearest(p, 20).day, 0)
  assert.equal(nearest(p, 60).day, 3)
  assert.equal(nearest(p, 500).day, 4)
  assert.equal(nearest([], 10), undefined)
})

test('a change is written with its sign', () => {
  assert.equal(changeText(4.5), '+4.5%')
  assert.equal(changeText(-58.93), '−59%')
  assert.equal(changeText(-9.67), '−9.7%')
  assert.equal(changeText(9.97), '+10%')
  assert.equal(changeText(25503), '+25,503%')
  assert.equal(changeText(0), '0%')
  assert.equal(changeText(-0.02), '0%')
})

test('days are counted back from the day of the list', () => {
  assert.equal(trendDate('2026-12-30T11:40:33Z', 0).toISOString().slice(0, 10), '2026-12-30')
  assert.equal(trendDate('2026-12-30T11:40:33Z', 7).toISOString().slice(0, 10), '2026-12-23')
  assert.equal(trendDate('', 1), null)
})
