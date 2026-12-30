<script lang="ts">
  // The player's notes (Alt+N): a list on the left, the open note on the
  // right. A note is plain text, saved as it is typed; saved market searches
  // and map loot sessions can be put beside it.
  import { onMount, tick } from 'svelte'
  import { Events, Window } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { LootLogView, LootSessionView } from '../bindings/poe2filter/internal/app/models'
  import type { Link, Note } from '../bindings/poe2filter/internal/notes/models'
  import type { SavedSearch } from '../bindings/poe2filter/internal/overlay/models'
  import type { EvaluateRequest } from '../bindings/poe2filter/internal/trade/models'
  import { t, locale } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { clock, relative } from './lib/format'
  import { keepPage } from './lib/pageKeep'
  import { wordMatcher } from './lib/wordMatch'
  import { searchParts, type QueryNames } from './lib/searchName'
  import { withKind } from './lib/statKind'
  import { LIMITS, NoteSaver, inOrder, isBlank, newNote, noteLine, noteName, withUnsaved } from './lib/notes'
  import SearchSelect from './lib/SearchSelect.svelte'
  import ConfirmDialog from './lib/ConfirmDialog.svelte'
  import NoteSession from './lib/NoteSession.svelte'

  let notes = $state<Note[]>([])
  let league = $state('')
  let open = $state('') // the open note's id
  let query = $state('')
  let error = $state('')
  let now = $state(Date.now())
  let askDelete = $state(false)
  let loaded = $state(false)
  // What a note can link to; null until it is read.
  let saved = $state<SavedSearch[] | null>(null)
  let loot = $state<LootLogView | null>(null)
  // The trade site's words for what the searches look for (SavedSearchTexts).
  let texts = $state<Record<string, string | undefined>>({})
  let area = $state<HTMLTextAreaElement>()

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^RuntimeError:\s*/i, '')
  const saver = new NoteSaver(
    (id, title, text) => AppService.SaveNote(id, title, text).then(() => (error = '')),
    (e) => (error = message(e)),
  )

  const note = $derived(notes.find((one) => one.id === open) ?? null)
  const linkName = (link: Link) => link.name || (link.session ? t('loot.sessionN', link.session.n) : '')
  const shown = $derived.by(() => {
    const matches = wordMatcher(query)
    return inOrder(notes).filter((one) => !query.trim() || matches([one.title, one.text, ...(one.links ?? []).map(linkName)].join('\n')))
  })

  // ---- the notes ----
  function take(view: { league: string; notes: Note[] | null }) {
    league = view.league
    notes = withUnsaved(view.notes ?? [], $state.snapshot(notes) as Note[], saver.has, open)
  }
  async function reload() {
    try {
      take(await AppService.GetNotes())
      if (!notes.some((one) => one.id === open)) open = inOrder(notes)[0]?.id ?? ''
    } catch (e) {
      error = message(e)
    }
    loaded = true
    AppService.GetSavedOverlaySearches().then((lib) => (saved = lib?.searches ?? [])).catch(() => (saved = []))
    AppService.SavedSearchTexts().then((found) => (texts = found ?? {})).catch(() => {})
    AppService.GetLootLog().then((view) => (loot = view)).catch(() => {})
  }

  // A note left with nothing in it is not kept.
  function leave() {
    const left = note
    if (!left || !isBlank(left)) return
    notes = notes.filter((one) => one.id !== left.id)
    void saver.forget(left.id).then(() => AppService.DeleteNote(left.id)).catch(() => {})
  }
  function show(id: string) {
    if (id === open) return
    leave()
    open = id
  }
  async function add() {
    query = ''
    if (!note || !isBlank(note)) {
      const fresh = newNote(new Date())
      notes = [...notes, fresh]
      open = fresh.id
    }
    await write()
  }
  // The caret goes to the end of the open note.
  async function write() {
    await tick()
    area?.focus()
    area?.setSelectionRange(area.value.length, area.value.length)
  }
  function edited() {
    if (!note) return
    note.editedAt = new Date().toISOString()
    saver.edit(note.id, note.title, note.text)
  }

  async function pin() {
    if (!note) return
    const { id, pinned } = note
    note.pinned = !pinned
    await saver.flush()
    // A note with nothing in it is not kept yet, so there is nothing to pin.
    AppService.PinNote(id, !pinned).catch((e) => (error = message(e)))
  }
  function remove() {
    if (!note) return
    if (isBlank(note)) forget()
    else askDelete = true
  }
  async function forget() {
    askDelete = false
    if (!note) return
    const id = note.id
    const at = shown.findIndex((one) => one.id === id)
    const next = shown[at + 1] ?? shown[at - 1]
    notes = notes.filter((one) => one.id !== id)
    open = next?.id ?? ''
    try {
      await saver.forget(id)
      await AppService.DeleteNote(id)
    } catch (e) {
      error = message(e)
      reload()
    }
  }

  // ---- what goes with a note ----
  const has = (kind: string, ref: string) => !!note?.links?.some((link) => link.kind === kind && link.ref === ref)
  const room = $derived((note?.links?.length ?? 0) < LIMITS.links)
  const searchOptions = $derived((saved ?? []).filter((one) => !has('search', one.id)).map((one) => ({ id: one.id, text: one.name, note: looksFor(one.name, one.query) })))
  const sessionOptions = $derived((loot?.sessions ?? []).filter((ss) => !has('session', String(ss.id))).map((ss) => ({
    id: String(ss.id), text: `${ss.name || t('loot.sessionN', ss.n)} · ${sessionDay(ss)} · ${t('loot.maps', ss.total.maps)}`,
  })))
  function sessionDay(ss: LootSessionView) {
    const day = new Date(ss.start).toLocaleDateString(locale(), { day: 'numeric', month: 'short' })
    return `${day} ${clock(ss.start)}–${ss.open ? t('loot.sessionNow') : clock(ss.end)}`
  }
  async function link(kind: string, ref: string) {
    if (!note || !ref) return
    error = ''
    try {
      await saver.flush()
      take(await AppService.LinkNote(note.id, kind, ref))
    } catch (e) {
      error = message(e)
    }
  }
  async function unlink(one: Link) {
    if (!note) return
    error = ''
    const { id } = note
    note.links = (note.links ?? []).filter((l) => l !== one)
    note.editedAt = new Date().toISOString()
    try {
      await AppService.UnlinkNote(id, one.kind, one.ref)
    } catch (e) {
      error = message(e)
      reload()
    }
  }
  function openLink(one: Link) {
    if (!note) return
    error = ''
    AppService.OpenNoteLink(note.id, one.kind, one.ref).catch((e) => (error = message(e)))
  }
  const names: QueryNames = {
    filter: (group, id) => texts[`${group}.${id}`] ?? '',
    option: (group, id, option) => texts[`${group}.${id}=${option}`] ?? '',
    stat: (id) => texts[id] ?? '',
    withKind,
  }
  // What a search looks for, past what its name says already: searches of one
  // item are all saved under that item's name.
  function looksFor(name: string, search: EvaluateRequest | null | undefined) {
    if (!search) return ''
    const said = name.toLowerCase()
    return [search.name || search.baseType, ...searchParts(search, names)].filter((part) => part && !said.includes(part.toLowerCase())).join(' · ')
  }

  function close() {
    void saver.flush()
    void Window.Close()
  }
  function key(e: KeyboardEvent) {
    // A list or a question that is open takes Escape first.
    if (e.key === 'Escape' && !e.defaultPrevented && !askDelete) close()
  }

  onMount(() => {
    const offLang = followAppLanguage()
    const before = keepPage({
      busy: () => saver.busy,
      save: () => ({ open, query }),
    }).then((kept) => {
      if (kept) ({ open, query } = kept)
    })
    const offShown = Events.On('notes-shown', async () => {
      await before
      now = Date.now()
      await reload()
      if (!open) await add()
      else await write()
    })
    const timer = setInterval(() => (now = Date.now()), 30_000)
    return () => {
      offLang()
      offShown()
      clearInterval(timer)
    }
  })
</script>

<svelte:window onkeydown={key} onblur={() => void saver.flush()} />

<main class="notes-win">
  <header class="titlebar">
    <img src="/emblem.png" alt="" class="emblem" />
    <h1 lang="en">{t('app.title')}</h1>
    <span class="crumb">{t('notes.title')}</span>
    <span class="grow"></span>
    <button class="wbtn close" title={t('window.close')} aria-label={t('window.close')} onclick={close}>
      <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  <div class="body">
    <aside>
      <button class="new" onclick={add}>+ {t('notes.new')}</button>
      <input class="find" type="search" bind:value={query} placeholder={t('notes.find')} aria-label={t('notes.find')} spellcheck="false" />
      <div class="list">
        {#each shown as one (one.id)}
          <button class="item" class:on={one.id === open} aria-current={one.id === open ? 'true' : undefined} onclick={() => { show(one.id); void write() }}>
            <span class="name">
              {#if one.pinned}<svg class="pin" viewBox="0 0 24 24" aria-label={t('notes.pinned')}><path d="M9 3h6l-1 6 4 4v2h-5v6h-2v-6H6v-2l4-4z" /></svg>{/if}
              <b>{noteName(one, linkName) || t('notes.blank')}</b>
            </span>
            <span class="line">
              <time>{relative(Date.parse(one.editedAt), now)}</time>
              {#if one.links?.length}<span class="count" title={t('notes.links', one.links.length)}>⧉ {one.links.length}</span>{/if}
              <span class="text">{noteLine(one)}</span>
            </span>
          </button>
        {:else}
          {#if loaded && query.trim()}<p class="none">{t('notes.noMatch')}</p>{/if}
        {/each}
      </div>
    </aside>

    <section>
      {#if note}
        <div class="head">
          <input class="title" bind:value={note.title} oninput={edited} maxlength={LIMITS.title} placeholder={t('notes.titleHint')} aria-label={t('notes.titleHint')} spellcheck="false" />
          <button class="tool" class:on={note.pinned} disabled={isBlank(note)} aria-pressed={note.pinned} title={note.pinned ? t('notes.unpin') : t('notes.pin')} aria-label={note.pinned ? t('notes.unpin') : t('notes.pin')} onclick={pin}>
            <svg viewBox="0 0 24 24"><path d="M9 3h6l-1 6 4 4v2h-5v6h-2v-6H6v-2l4-4z" /></svg>
          </button>
          <button class="tool" title={t('notes.delete')} aria-label={t('notes.delete')} onclick={remove}>
            <svg viewBox="0 0 24 24"><path d="M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13M10.5 11v5M13.5 11v5" /></svg>
          </button>
        </div>
        <textarea bind:this={area} bind:value={note.text} oninput={edited} maxlength={LIMITS.text} placeholder={t('notes.textHint')} aria-label={t('notes.textHint')} spellcheck="false"></textarea>
        {#if error}<p class="error" role="alert">{error}</p>{/if}
        {#if note.links?.length}
          <div class="links">
            {#each note.links as one (one.kind + one.ref)}
              {#if one.session}
                <NoteSession session={one.session} name={linkName(one)} other={one.session.league !== league} gone={!!one.gone} onopen={() => openLink(one)} onremove={() => unlink(one)} />
              {:else}
                <div class="link">
                  <button class="link-open" title={one.gone ? t('notes.searchGone') : t('notes.openSearch')} onclick={() => openLink(one)}>
                    <span class="heart" aria-hidden="true">♥</span>
                    <b>{linkName(one)}</b>
                    <i lang="en" title={looksFor(one.name, one.search)}>{looksFor(one.name, one.search)}</i>
                    {#if one.gone}<small>{t('notes.copy')}</small>{/if}
                  </button>
                  <button class="x" title={t('notes.unlink')} aria-label={t('notes.unlink')} onclick={() => unlink(one)}>×</button>
                </div>
              {/if}
            {/each}
          </div>
        {/if}
        <!-- The lists open upwards: this row is at the window's bottom. -->
        <div class="add">
          {#if saved && !saved.length}
            <p class="none">{t('notes.noSearches')}</p>
          {:else}
            <SearchSelect roomy up options={room ? searchOptions : []} value="" placeholder={t('notes.addSearch')} label={t('notes.addSearch')} onchange={(ref) => link('search', ref)} />
          {/if}
          {#if loot && !loot.sessions?.length}
            <p class="none" title={loot.mode === 'off' ? t('loot.needScan') : undefined}>{t('notes.noSessions')}</p>
          {:else}
            <SearchSelect roomy up options={room ? sessionOptions : []} value="" placeholder={t('notes.addSession')} label={t('notes.addSession')} onchange={(ref) => link('session', ref)} />
          {/if}
        </div>
      {:else if loaded}
        <div class="empty">
          <p>{t('notes.empty')}</p>
          {#if error}<p class="error" role="alert">{error}</p>{/if}
        </div>
      {/if}
    </section>
  </div>

  {#if askDelete && note}
    <ConfirmDialog message={t('notes.deleteAsk', noteName(note, linkName))} confirmLabel={t('notes.delete')} cancelLabel={t('loot.cancel')} warn onconfirm={forget} oncancel={() => (askDelete = false)} />
  {/if}
</main>

<style>
  .notes-win {
    height: 100%;
    display: flex;
    flex-direction: column;
    background:
      linear-gradient(180deg, var(--ui-tint, rgba(255, 255, 255, 0.03)), transparent 260px),
      var(--grain),
      var(--bg);
    border: 1px solid var(--line-strong);
    overflow: hidden;
  }
  .titlebar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 4px 0 12px;
    border-bottom: 1px solid var(--line-strong);
    background: linear-gradient(var(--ui-surface-2, #1b1f25), var(--ui-surface, #121518));
    --wails-draggable: drag;
  }
  .titlebar button {
    --wails-draggable: no-drag;
  }
  .emblem {
    width: 22px;
    height: 22px;
  }
  h1 {
    margin: 0;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    white-space: nowrap;
    color: var(--gold-bright);
  }
  .crumb {
    color: var(--muted);
    font-size: 12px;
  }
  .grow {
    flex: 1;
  }
  .wbtn {
    width: 38px;
    height: 30px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-2);
  }
  .wbtn.close:hover {
    background: var(--ui-hover, #8a2c27);
    color: var(--ui-text, #fff);
  }
  svg {
    width: 14px;
    height: 14px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.6;
    stroke-linejoin: round;
  }
  .body {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(170px, 30%) minmax(0, 1fr);
  }
  aside {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-height: 0;
    padding: 10px;
    border-right: 1px solid var(--line-strong);
    background: color-mix(in srgb, var(--surface) 60%, transparent);
  }
  input,
  textarea {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
    color: var(--text);
    font: inherit;
  }
  input:focus,
  textarea:focus {
    border-color: var(--gold-dim);
    outline: none;
  }
  .new {
    padding: 8px 10px;
    border: 1px solid var(--gold-dim);
    border-radius: var(--radius-sm);
    background: var(--surface-3);
    color: var(--gold-bright);
  }
  .new:hover {
    filter: brightness(1.2);
  }
  .find {
    padding: 7px 9px;
    font-size: 12.5px;
  }
  .list {
    flex: 1;
    min-height: 0;
    margin: 0 -10px -10px;
    padding: 0 10px 10px;
    overflow-y: auto;
  }
  .item {
    display: block;
    width: 100%;
    padding: 8px 9px;
    border: 1px solid transparent;
    border-bottom-color: var(--line);
    border-radius: var(--radius-sm);
    background: transparent;
    text-align: left;
  }
  .item:hover {
    background: var(--surface-2);
  }
  .item.on {
    border-color: var(--gold-dim);
    background: var(--surface-3);
  }
  .name {
    display: flex;
    align-items: center;
    gap: 5px;
  }
  .name b,
  .text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name b {
    font-weight: 600;
    color: var(--text);
  }
  .item.on .name b {
    color: var(--gold-bright);
  }
  .pin {
    flex: none;
    width: 12px;
    height: 12px;
    color: var(--gold);
  }
  .line {
    display: flex;
    gap: 7px;
    margin-top: 2px;
    font-size: 11.5px;
    color: var(--muted);
  }
  time,
  .count {
    flex: none;
  }
  section {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
    min-height: 0;
    padding: 10px 12px 12px;
  }
  .head {
    flex: none;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .title {
    flex: 1;
    min-width: 0;
    padding: 7px 10px;
    font-size: 15px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .tool {
    flex: none;
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
  }
  .tool svg {
    width: 16px;
    height: 16px;
  }
  .tool:hover:not(:disabled) {
    background: var(--surface-2);
    color: var(--text);
  }
  .tool.on {
    color: var(--gold);
  }
  .tool:disabled {
    opacity: 0.4;
    cursor: default;
  }
  textarea {
    flex: 1 1 0;
    min-height: 90px;
    resize: none;
    padding: 10px 12px;
    font-size: 13.5px;
    line-height: 1.6;
    user-select: text;
  }
  .links {
    flex: 0 1 auto;
    max-height: 48%;
    display: flex;
    flex-direction: column;
    gap: 6px;
    overflow-y: auto;
  }
  .link {
    flex: none;
    display: flex;
    align-items: center;
    border: 1px solid var(--line);
    border-left: 2px solid var(--gold-dim);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .link:hover {
    border-color: var(--gold-dim);
  }
  .link-open {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 7px 10px;
    border: 0;
    background: transparent;
    text-align: left;
  }
  .link-open b {
    flex: 0 1 auto;
    max-width: 60%;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .link-open i {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
    font-style: normal;
    font-size: 12px;
    color: var(--text-2);
  }
  .link-open small {
    flex: none;
    font-size: 11px;
    color: var(--muted);
  }
  .heart {
    flex: none;
    color: var(--gold);
  }
  .x {
    flex: none;
    width: 28px;
    align-self: stretch;
    border: 0;
    background: transparent;
    color: var(--muted);
    font-size: 15px;
  }
  .x:hover {
    color: var(--text);
  }
  .add {
    flex: none;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: center;
    gap: 8px;
  }
  .none {
    margin: 0;
    padding: 8px 2px;
    font-size: 12px;
    color: var(--muted);
  }
  .error {
    margin: 0;
    font-size: 12px;
    color: var(--bad);
  }
  .empty {
    margin: auto;
    text-align: center;
    color: var(--muted);
  }
</style>
