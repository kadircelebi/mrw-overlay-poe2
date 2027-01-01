import test from 'node:test'
import assert from 'node:assert/strict'
import { exampleLoot, fateOf, findItems, fromScale, marks, placeLabels, readAsked, reason, scaleEnd, stackFate, toScale, waysWords, whenWords } from '../src/lib/filterSim.ts'
import { fold } from '../src/lib/wordMatch.ts'

const say = (key, ...args) => [key, ...args].join(' ')
const bound = (key, from, to, over = {}) => ({ key, from, to, least: false, most: false, ...over })
const row = (rarity, v, over = {}) => ({ rarity, v, plain: v === 'show', when: [], look: { font: 32 }, why: { code: 'cheap', group: '', section: '' }, ...over })
const entry = (name, over = {}) => ({ name, base: name, class: 'Stackable Currency', cat: 'currency', ex: 0, drop: 1, rows: [row('Normal', 'show')], ...over })

const gold = entry('Gold', { rows: [row('Normal', 'part', { plain: false, when: [{ bounds: [bound('StackSize', 2000, 9999, { most: true })], look: { font: 40 }, why: { code: 'neversink' } }] })] })
const headhunter = entry('Headhunter', { base: 'Heavy Belt', cat: 'uniques', ex: 90000, rows: [row('Unique', 'show')] })
const ring = entry('Gold Ring', { cat: 'gear', rows: ['Normal', 'Magic', 'Rare', 'Unique'].map((r) => row(r, r === 'Unique' ? 'show' : 'hide')) })

test('a stack and a rarity are read off the front of a name', () => {
  assert.deepEqual(readAsked('  5000x Gold '), { name: 'Gold', rarity: '', stack: 5000 })
  assert.deepEqual(readAsked('5.000 gold'), { name: 'gold', rarity: '', stack: 5000 })
  assert.deepEqual(readAsked('RARE gold ring'), { name: 'gold ring', rarity: 'Rare', stack: 0 })
  assert.deepEqual(readAsked('Divine Orb'), { name: 'Divine Orb', rarity: '', stack: 0 })
  // A name that is nothing but the word stays a name.
  assert.deepEqual(readAsked('rare'), { name: 'rare', rarity: '', stack: 0 })
  assert.equal(readAsked('1x Gold').stack, 0)
})

test('an item is found by its name or its base, the closest first', () => {
  const items = [headhunter, ring, gold, entry("Artificer's Orb")]
  assert.equal(findItems(items, 'gold', fold)[0].name, 'Gold')
  assert.equal(findItems(items, 'rare gold', fold)[0].name, 'Gold Ring')
  assert.equal(findItems(items, 'heavy belt', fold)[0].name, 'Headhunter')
  assert.equal(findItems(items, 'artificers', fold)[0].name, "Artificer's Orb")
  assert.deepEqual(findItems(items, 'nothing like it', fold), [])
  assert.deepEqual(findItems(items, '   ', fold), [])
})

test('the fate of an item, one rarity of it and one stack of it', () => {
  assert.equal(fateOf(gold), 'part')
  assert.equal(fateOf(gold, '', 500), 'hide')
  assert.equal(fateOf(gold, '', 2000), 'show')
  assert.equal(stackFate(gold.rows[0], 2500).look.font, 40)
  assert.equal(fateOf(ring), 'part')
  assert.equal(fateOf(ring, 'Rare'), 'hide')
  assert.equal(fateOf(ring, 'Unique'), 'show')
})

test('a condition says only the ends that matter', () => {
  const when = (...bounds) => whenWords({ bounds }, say)
  assert.equal(when(bound('Quality', 25, 30, { most: true })), 'sim.from.quality 25')
  assert.equal(when(bound('Quality', 0, 20, { least: true })), 'sim.to.quality 20')
  assert.equal(when(bound('ItemLevel', 79, 81)), 'sim.range.level 79 81')
  assert.equal(when(bound('Sockets', 3, 3, { most: true }), bound('Corrupted', 0, 0, { least: true })), 'sim.is.sockets 3 (sim.notCorrupted)')
  assert.equal(when(bound('Corrupted', 1, 1, { most: true })), 'sim.corrupted')
  assert.equal(when(bound('Sockets', 3, 3), bound('ItemLevel', 82, 86, { most: true })), 'sim.is.sockets 3sim.andsim.from.level 82')
  assert.equal(waysWords({ when: [{ bounds: [bound('Quality', 25, 30, { most: true })] }, { bounds: [bound('Sockets', 3, 3)] }] }, say), 'sim.from.quality 25 · sim.is.sockets 3')
})

test('every reason Go can give has words and a place to change it', () => {
  const facts = { threshold: '40 ex', price: (ex) => `${ex} ex`, best: () => headhunter }
  const codes = ['cheap', 'worth', 'exceptional', 'stack', 'value', 'group', 'groupHidden', 'hidden', 'hiddenCheap', 'exotic', 'divine', 'chance', 'always', 'rare', 'quality', 'unpriced', 'lowLevel', 'gear', 'jewel', 'waystone', 'gem', 'keys', 'neversink', 'other']
  for (const code of codes) {
    const got = reason({ code, group: 'Mine', section: 'Rings' }, ring, 'Rare', false, facts, say)
    assert.ok(got.text && got.where, code)
  }
  assert.equal(reason({ code: 'none' }, ring, 'Rare', true, facts, say).where, '')
  // A unique is known by its base, which is worth its dearest unique.
  const unique = reason({ code: 'value', group: 'Mine' }, headhunter, 'Unique', true, facts, say)
  assert.match(unique.text, /uniqueBase Heavy Belt .*uniqueBest Headhunter 90000 ex .*value Mine/)
  assert.match(unique.where, /Mine$/)
  // Without a threshold there is none to name.
  assert.doesNotMatch(reason({ code: 'worth' }, headhunter, 'Normal', true, { ...facts, threshold: '' }, say).text, /threshold/)
})

test('the threshold scale reads back what it was set to', () => {
  for (const divineEx of [332.9, 30, 0]) {
    const m = marks(divineEx)
    assert.ok(m.every((v, i) => !i || v > m[i - 1]), `${m}`)
    for (const v of m) assert.ok(Math.abs(fromScale(toScale(v, divineEx), divineEx) - v) < 0.01, `${v} at ${divineEx}`)
    assert.equal(toScale(1e9, divineEx), scaleEnd(divineEx))
    let last = -1
    for (let at = 0; at <= scaleEnd(divineEx); at++) {
      const v = fromScale(at, divineEx)
      assert.ok(v >= last, `${at} at ${divineEx}: ${v} after ${last}`)
      last = v
    }
  }
  assert.equal(fromScale(0, 300), 0)
  assert.equal(toScale(40, 332.9), 460)
  assert.equal(fromScale(460, 332.9), 40)
})

test('labels never lie on each other, and keep their places', () => {
  const labels = Array.from({ length: 240 }, (_, i) => ({ id: `item ${i}`, w: 90 + ((i * 37) % 260), h: 24 + (i % 6) }))
  for (const [count, packed] of [[24, false], [33, false], [240, true], [1, false]]) {
    for (const width of [380, 620, 800, 1500]) {
      const list = labels.slice(0, count)
      const { spots, height } = placeLabels(list, width, 500, packed)
      const boxes = list.map((b) => ({ ...b, ...spots.get(b.id) }))
      for (const a of boxes) {
        assert.ok(a.x >= 0 && a.x + a.w <= width + 1 && a.y >= 0 && a.y + a.h <= height, `${a.id} is off the ground at ${width}`)
        for (const b of boxes) if (a.id < b.id) assert.ok(a.x + a.w <= b.x || b.x + b.w <= a.x || a.y + a.h <= b.y || b.y + b.h <= a.y, `${a.id} on ${b.id} at ${width}`)
      }
      assert.deepEqual(placeLabels(list, width, 500, packed).spots, spots)
    }
  }
  assert.equal(placeLabels([], 800, 500, false).height, 500)
})

test('the example loot names drops once per stack', () => {
  for (const [area, list] of Object.entries(exampleLoot)) {
    const ids = list.map((d) => `${d.k}|${d.r ?? ''}|${d.n ?? 0}`)
    assert.equal(new Set(ids).size, ids.length, area)
  }
})
