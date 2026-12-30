// The notes window's own part: how a note is named in the list, the order the
// notes stand in, and when what is typed reaches the disk.
import type { FarmView } from '../../bindings/poe2filter/internal/app/models'
import type { Link, Note, Session } from '../../bindings/poe2filter/internal/notes/models'

export const LIMITS = { title: 120, text: 20000, links: 20 }

/** A name of its own for a new note: the page gives it, so that a note still
 *  being saved for the first time can be saved again. */
export function newId(): string {
  return [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, '0')).join('')
}

export function newNote(now: Date): Note {
  const at = now.toISOString()
  return { id: newId(), title: '', text: '', pinned: false, links: [], createdAt: at, editedAt: at }
}

/** Nothing written and nothing linked: not worth keeping. */
export function isBlank(note: Note): boolean {
  return !note.title.trim() && !note.text.trim() && !note.links?.length
}

const lines = (note: Note) => note.text.split('\n').map((line) => line.trim()).filter(Boolean)

/** What the list calls a note: its title, else its first line, else what it
 *  links to; '' for a blank one. */
export function noteName(note: Note, linkName: (link: Link) => string): string {
  return note.title.trim() || lines(note)[0] || (note.links?.length ? linkName(note.links[0]) : '')
}

/** The line under the name: the text's beginning, past what the name took. */
export function noteLine(note: Note): string {
  const text = lines(note)
  return (note.title.trim() ? text : text.slice(1)).join(' ').slice(0, 120)
}

/** Pinned notes first, then the one edited last. */
export function inOrder(notes: Note[]): Note[] {
  return [...notes].sort((a, b) => Number(b.pinned) - Number(a.pinned) || Date.parse(b.editedAt) - Date.parse(a.editedAt))
}

/** The notes as they are kept, with what is not saved yet put over them, also
 *  when kept was read before the last save. open is the note being written:
 *  it stays although it is not kept yet. */
export function withUnsaved(kept: Note[], here: Note[], unsaved: (id: string) => boolean, open: string): Note[] {
  const next = kept.map((note) => {
    const own = here.find((one) => one.id === note.id)
    return own && (unsaved(note.id) || Date.parse(own.editedAt) > Date.parse(note.editedAt)) ? { ...note, title: own.title, text: own.text, editedAt: own.editedAt } : note
  })
  const missing = here.filter((note) => (note.id === open || unsaved(note.id)) && !kept.some((one) => one.id === note.id))
  return [...next, ...missing]
}

/** A linked session's times as the farm's figures take them (farm.ts). */
export function sessionFarm(s: Session): FarmView {
  return {
    at: s.end || s.start, timed: s.times.active > 0, live: '', since: 0, restLeft: 0,
    active: s.times.active, inMaps: s.times.inMaps, inRest: s.times.inRest, breaks: s.times.breaks, maps: s.times.maps,
    lastMap: '', lastSecs: 0, best: null, top: s.top,
  }
}

type Words = { title: string; text: string }

/** Saves what is typed a moment after the typing stops, one save at a time.
 *  Words that could not be saved are kept and go with the next try. */
export class NoteSaver {
  private waiting = new Map<string, Words>()
  private saving = new Map<string, Words>()
  private timer: ReturnType<typeof setTimeout> | undefined
  private chain: Promise<void> = Promise.resolve()
  private save: (id: string, title: string, text: string) => Promise<unknown>
  private failed: (error: unknown) => void
  private delay: number

  constructor(save: (id: string, title: string, text: string) => Promise<unknown>, failed: (error: unknown) => void, delay = 500) {
    this.save = save
    this.failed = failed
    this.delay = delay
  }

  edit(id: string, title: string, text: string) {
    this.waiting.set(id, { title, text })
    clearTimeout(this.timer)
    this.timer = setTimeout(() => this.flush(), this.delay)
  }

  /** Saves now; done when everything typed so far was tried. */
  flush(): Promise<void> {
    clearTimeout(this.timer)
    this.chain = this.chain.then(async () => {
      for (const [id, words] of [...this.waiting]) {
        if (this.waiting.get(id) === words) this.waiting.delete(id)
        this.saving.set(id, words)
        try {
          await this.save(id, words.title, words.text)
        } catch (error) {
          // Typed on meanwhile, the newer words stand.
          if (this.saving.has(id) && !this.waiting.has(id)) this.waiting.set(id, words)
          this.failed(error)
        }
        this.saving.delete(id)
      }
    })
    return this.chain
  }

  /** Lets go of a note that is being deleted; done when no save of it runs. */
  forget(id: string): Promise<void> {
    this.waiting.delete(id)
    this.saving.delete(id)
    return this.chain
  }

  has = (id: string) => this.waiting.has(id) || this.saving.has(id)

  get busy() {
    return this.waiting.size > 0 || this.saving.size > 0
  }
}
