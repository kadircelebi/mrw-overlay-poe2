import test from 'node:test'
import assert from 'node:assert/strict'
import { NoteSaver, inOrder, isBlank, newNote, noteLine, noteName, withUnsaved } from '../src/lib/notes.ts'

const note = (id, over = {}) => ({ id, title: '', text: '', pinned: false, links: [], createdAt: '2026-12-28T10:00:00Z', editedAt: '2026-12-28T10:00:00Z', ...over })
const linkName = (link) => link.name

test('a note is named by its title, its first line or what it links to', () => {
  assert.equal(noteName(note('a', { title: ' Plan ', text: 'x' }), linkName), 'Plan')
  assert.equal(noteName(note('a', { text: '\n  buy belt \nthen sell' }), linkName), 'buy belt')
  assert.equal(noteName(note('a', { links: [{ kind: 'search', ref: '1', name: 'Headhunter' }] }), linkName), 'Headhunter')
  assert.equal(noteName(note('a'), linkName), '')
  assert.equal(noteLine(note('a', { title: 'Plan', text: 'one\n\ntwo' })), 'one two')
  assert.equal(noteLine(note('a', { text: 'one\ntwo\nthree' })), 'two three')
})

test('a new note is blank and has a name of its own', () => {
  const a = newNote(new Date()), b = newNote(new Date())
  assert.ok(isBlank(a))
  assert.notEqual(a.id, b.id)
  assert.ok(a.id.length >= 16 && a.id.length <= 64)
  assert.ok(!isBlank(note('a', { links: [{ kind: 'search', ref: '1', name: '' }] })))
})

test('pinned notes come first, then the one edited last', () => {
  const notes = [note('old'), note('new', { editedAt: '2026-12-28T11:00:00.5Z' }), note('pinned', { pinned: true, editedAt: '2026-12-01T00:00:00Z' })]
  assert.deepEqual(inOrder(notes).map((n) => n.id), ['pinned', 'new', 'old'])
})

test('what is not saved yet stands over what is kept', () => {
  const kept = [note('a', { text: 'kept', links: [{ kind: 'search', ref: '1', name: 'now' }] }), note('b', { text: 'kept' })]
  const here = [note('a', { text: 'typed' }), note('b', { text: 'older copy' }), note('draft'), note('left behind')]
  const got = withUnsaved(kept, here, (id) => id === 'a', 'draft')
  assert.deepEqual(got.map((n) => [n.id, n.text]), [['a', 'typed'], ['b', 'kept'], ['draft', '']])
  assert.equal(got[0].links[0].name, 'now')
  // A list read before the last save came through does not bring old words back.
  const stale = withUnsaved([note('a', { text: 'old' })], [note('a', { text: 'new', editedAt: '2026-12-28T10:00:01Z' })], () => false, 'a')
  assert.equal(stale[0].text, 'new')
})

const later = (ms = 0) => new Promise((resolve) => setTimeout(resolve, ms))

test('typing is saved once it stops, with the last words', async () => {
  const saved = []
  const saver = new NoteSaver(async (...args) => { saved.push(args) }, assert.fail, 10)
  saver.edit('a', '', 'h')
  saver.edit('a', '', 'hi')
  assert.ok(saver.busy && saver.has('a'))
  await later(40)
  assert.deepEqual(saved, [['a', '', 'hi']])
  assert.ok(!saver.busy)
})

test('saves run one after another and the newest words win', async () => {
  const log = []
  let release
  const saver = new NoteSaver(async (id, _title, text) => {
    log.push('start ' + text)
    if (text === '1') await new Promise((resolve) => (release = resolve))
    log.push('end ' + text)
  }, assert.fail, 1000)
  saver.edit('a', '', '1')
  const first = saver.flush()
  await later()
  saver.edit('a', '', '2')
  const second = saver.flush()
  assert.ok(saver.busy)
  release()
  await Promise.all([first, second])
  assert.deepEqual(log, ['start 1', 'end 1', 'start 2', 'end 2'])
})

test('words that could not be saved go with the next try', async () => {
  const saved = [], errors = []
  let full = true
  const saver = new NoteSaver(async (_id, _title, text) => { if (full) throw new Error('disk full'); saved.push(text) }, (e) => errors.push(e.message), 1000)
  saver.edit('a', '', 'words')
  await saver.flush()
  assert.deepEqual(errors, ['disk full'])
  assert.ok(saver.has('a'))
  full = false
  await saver.flush()
  assert.deepEqual(saved, ['words'])
  assert.ok(!saver.busy)
})

test('a deleted note is not saved again', async () => {
  const saved = []
  let fail
  const saver = new NoteSaver((_id, _title, text) => new Promise((_resolve, reject) => { saved.push(text); fail = reject }), () => {}, 1000)
  saver.edit('a', '', 'words')
  void saver.flush()
  await later()
  const gone = saver.forget('a')
  fail(new Error('late'))
  await gone
  await saver.flush()
  assert.deepEqual(saved, ['words'])
  assert.ok(!saver.busy)
})
