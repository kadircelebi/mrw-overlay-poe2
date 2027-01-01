<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { Events, Window } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { SimResult, SimWritten } from '../bindings/poe2filter/internal/app/models'
  import type { State } from '../bindings/poe2filter/internal/engine/models'
  import type { Entry, Fate, Look } from '../bindings/poe2filter/internal/filtersim/models'
  import ground from './assets/sim-ground.webp'
  import { currentLang, t } from './lib/i18n.svelte'
  import { money } from './lib/format'
  import { css, effectCss } from './lib/look'
  import { followAppLanguage } from './lib/windowLang'
  import { fold } from './lib/wordMatch'
  import {
    exampleLoot, fateOf, findItems, fromScale, marks, placeLabels, readAsked, reason, rows, scaleEnd, stackFate, toScale, waysWords, whenWords,
    type Asked, type Facts, type Spot,
  } from './lib/filterSim'

  const areas = [30, 66, 79]
  const scenes = ['loot', 'currency', 'runes', 'essences', 'omens', 'gems', 'maps', 'uniques', 'small', 'gear']
  const knobKeys = ['ItemLevel', 'Quality', 'Sockets', 'UnidentifiedItemTier', 'Corrupted']
  /** The most labels a long list puts down; the page stays quick to scroll. */
  const mostLabels = 450

  const remember = <T,>(key: string, fallback: T): T => {
    try {
      return (JSON.parse(localStorage.getItem(`filtersim.${key}`) ?? 'null') as T) ?? fallback
    } catch {
      return fallback
    }
  }
  const keep = (key: string, value: unknown) => {
    try {
      localStorage.setItem(`filtersim.${key}`, JSON.stringify(value))
    } catch {
      /* not remembered, nothing else */
    }
  }

  // ---- what Go answered ----
  let meta = $state.raw<SimResult | null>(null)
  let items = $state.raw<Entry[]>([])
  let fates = $state.raw<Fate[]>([])
  let own = $state.raw({ off: false, thresholdEx: 0 })
  let written = $state.raw<SimWritten | null>(null)
  let problem = $state('')
  let updating = $state(false)

  // ---- what the player set ----
  let profile = $state('') // empty: the active one
  let area = $state(areas.includes(remember('area', 79)) ? remember('area', 79) : 79)
  let trial = $state<number | null>(null) // a threshold tried out, in Exalted Orbs
  let scene = $state('loot')
  let gearClass = $state('Rings')
  let ghosts = $state(false)
  let mine = $state.raw<Asked[]>(remember<Asked[]>('mine', [{ k: 'Headhunter' }, { k: 'Gold Ring', r: 'Rare' }, { k: 'Gold' }]))
  let sel = $state.raw<Asked>({ k: '' })

  const byName = $derived(new Map(items.map((e) => [e.name, e])))
  const loot = $derived(exampleLoot[area].filter((d) => byName.has(d.k)))
  const divineEx = $derived(meta?.divineEx ?? 0)
  // A Divine Orb's own price rounds to just under one; whole amounts go without ".0".
  const price = (ex: number) => (ex < 0.05 ? '<0.1 ex' : money(ex, divineEx * 0.995 <= ex && ex < divineEx ? ex : divineEx).replace('.0 ', ' '))
  const threshold = $derived(trial ?? (own.off ? 0 : own.thresholdEx))
  const trying = $derived(trial !== null && Math.abs(trial - (own.off ? 0 : own.thresholdEx)) > 0.05)
  const gearClasses = $derived([...new Set(items.filter((e) => e.cat === 'gear').map((e) => e.class))].sort())

  const facts: Facts = {
    get threshold() {
      return meta?.off ? '' : price(meta?.thresholdEx ?? 0)
    },
    price,
    best: (base) => items.find((e) => e.cat === 'uniques' && e.base === base), // the dearest come first
  }

  const request = () => ({
    profile, area, threshold: trial ?? -1, all: false, cat: '', class: '', names: [] as string[], drops: [] as { base: string; rarity: string; set: Record<string, number> }[],
  })

  // ---- loading ----
  let asked = 0
  let loadedAt = 0

  /** Everything: the whole catalogue and, for the player's own settings, how the game's file compares. */
  async function loadAll() {
    const mineNow = ++asked
    try {
      const got = await AppService.SimulateFilter({ ...request(), all: true })
      if (mineNow !== asked) return
      problem = ''
      take(got)
      items = got.items ?? []
      loadedAt = Date.now()
      if (!byName.has(sel.k)) sel = mine.find((m) => byName.has(m.k)) ?? { k: 'Divine Orb' }
      await refresh()
      compare()
    } catch (err) {
      if (mineNow === asked) problem = String((err as Error)?.message ?? err)
    }
  }

  function take(got: SimResult) {
    meta = got
    if (trial === null) own = { off: got.off, thresholdEx: got.thresholdEx }
  }

  let comparing = 0
  async function compare() {
    if (trial !== null || profile) {
      written = null
      return
    }
    const now = ++comparing
    const got = await AppService.SimulateWritten(area).catch(() => null)
    if (now === comparing && trial === null && !profile) written = got
  }

  // While the handle moves only what is on screen is asked about, one
  // question at a time, and the last position always gets its answer.
  let busy = false
  let again = false
  async function refresh() {
    if (busy) {
      again = true
      return
    }
    busy = true
    try {
      do {
        again = false
        const req = request()
        req.names = [...new Set([sel.k, ...mine.map((m) => m.k)])]
        req.drops = loot.map((d) => ({ base: byName.get(d.k)!.base, rarity: d.r ?? rows(byName.get(d.k)!)[0].rarity, set: { ...d.set, StackSize: d.n ?? 1 } }))
        if (scene !== 'loot') req.cat = scene
        if (scene === 'gear') req.class = gearClass
        const got = await AppService.SimulateFilter(req)
        if (again) continue
        const fresh = new Map((got.items ?? []).map((e) => [e.name + e.cat, e]))
        take(got)
        items = items.map((e) => fresh.get(e.name + e.cat) ?? e)
        fates = got.drops ?? []
      } while (again)
    } catch (err) {
      problem = String((err as Error)?.message ?? err)
    } finally {
      busy = false
    }
  }

  let settle: ReturnType<typeof setTimeout>
  function tryThreshold(at: number) {
    trial = fromScale(at, divineEx)
    written = null
    refresh()
    clearTimeout(settle)
    settle = setTimeout(loadAll, 500)
  }
  function ownThreshold() {
    clearTimeout(settle)
    trial = null
    loadAll()
  }

  async function update() {
    updating = true
    try {
      await AppService.UpdateNow()
    } catch (err) {
      problem = String((err as Error)?.message ?? err)
      updating = false
    }
  }

  // ---- asking about an item ----
  let text = $state('')
  let hits = $state.raw<Entry[]>([])
  let at = $state(0)
  let missing = $state('')
  const typed = $derived(readAsked(text))

  function suggest() {
    hits = /[,\n]/.test(text) ? [] : findItems(items, text, fold)
    at = 0
  }

  function ask(entry?: Entry) {
    const lost: string[] = []
    let last: Asked | null = null
    for (const one of (entry ? [text] : text.split(/[,\n]/)).map((x) => x.trim()).filter(Boolean)) {
      const e = entry ?? findItems(items, one, fold, 1)[0]
      if (!e) {
        lost.push(one)
        continue
      }
      const { rarity, stack } = readAsked(one)
      const stacks = rows(e).length === 1 && rows(e)[0].rarity === 'Normal'
      const next: Asked = { k: e.name, ...(rarity && rows(e).length > 1 ? { r: rarity } : {}), ...(stack && stacks ? { n: stack } : {}) }
      mine = [next, ...mine.filter((m) => !same(m, next))].slice(0, 14)
      last = next
    }
    text = ''
    hits = []
    missing = lost.join(', ')
    if (!last) return
    keep('mine', mine)
    sel = last
    scene = 'loot'
    refresh()
  }

  const same = (a: Asked, b: Asked) => a.k === b.k && (a.r ?? '') === (b.r ?? '') && (a.n ?? 0) === (b.n ?? 0)
  const askedName = (a: Asked) => `${a.n ? `${a.n}x ` : ''}${a.r ? `${a.r} ` : ''}${a.k}`

  function typing(ev: KeyboardEvent) {
    if (ev.key === 'Enter') {
      ev.preventDefault()
      ask(hits[at])
    } else if (ev.key === 'Escape') hits = []
    else if ((ev.key === 'ArrowDown' || ev.key === 'ArrowUp') && hits.length) {
      ev.preventDefault()
      at = (at + (ev.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length
    }
  }

  function remove(m: Asked) {
    mine = mine.filter((x) => x !== m)
    keep('mine', mine)
  }

  function choose(a: Asked) {
    if (a.k !== sel.k || (a.r ?? '') !== (sel.r ?? '')) knobs = {}
    sel = a
  }

  // ---- the ground ----
  type Label = Asked & { id: string; mine: boolean; text: string; tag: string; show: boolean; part: boolean; look: Look }
  const shownAs = (e: Entry) => (e.cat === 'uniques' ? e.base : e.name)
  const stacked = (n: number, name: string) => (n > 1 ? `${n}x ${name}` : name)

  const labels = $derived.by((): Label[] => {
    const out: Label[] = []
    if (scene === 'loot') {
      for (const m of mine) {
        const e = byName.get(m.k)
        if (!e) continue
        const list = rows(e, m.r)
        for (const row of list) {
          let n = m.n ?? 1
          let say = ''
          let fate: { show: boolean; look: Look } = { show: row.plain, look: row.look }
          const first = row.when?.[0]
          if (n > 1) fate = stackFate(row, n)
          else if (row.v === 'part' && !row.plain && first) {
            // What it takes to see it, as one such drop.
            fate = { show: true, look: first.look }
            const pile = (first.bounds ?? []).find((b) => b.key === 'StackSize')
            if (pile) n = pile.from
            else say = whenWords(first, t)
          }
          if (!say && e.ex > 0) say = e.cat === 'uniques' ? `${e.name} · ${price(e.ex)}` : price(e.ex * n)
          else if (!say && e.cat === 'uniques') say = e.name
          out.push({
            ...m, r: m.r ?? (list.length > 1 ? row.rarity : undefined), id: `${m.k}|${m.r ?? ''}|${m.n ?? 0}|${row.rarity}`, mine: true, part: false,
            text: stacked(n, shownAs(e)), tag: [list.length > 1 ? row.rarity : '', say].filter(Boolean).join(' · '), ...fate,
          })
        }
      }
      loot.forEach((d, i) => {
        const e = byName.get(d.k)!
        const fate = fates[i]
        if (!fate?.known || mine.some((m) => m.k === d.k)) return
        const tag = d.tag === 'sockets' ? t('sim.is.sockets', d.set!.Sockets) : d.tag === 'tier' ? t('sim.is.tier', d.set!.UnidentifiedItemTier) : e.ex > 0 ? price(e.ex * (d.n ?? 1)) : (d.r ?? '')
        out.push({ id: `loot-${area}-${i}`, mine: false, part: false, k: d.k, r: d.r, n: d.n, text: stacked(d.n ?? 1, shownAs(e)), tag, show: fate.show, look: fate.look })
      })
      return out
    }
    let list = items.filter((e) => e.cat === scene)
    if (scene === 'gear') list = list.filter((e) => e.class === gearClass && e.drop <= area + 3).sort((a, b) => b.drop - a.drop || a.name.localeCompare(b.name))
    const seen = new Set<string>()
    for (const e of list) {
      if (scene === 'uniques') {
        // The ground shows the base, once, whatever unique it is.
        if (seen.has(e.base)) continue
        seen.add(e.base)
      }
      const all = rows(e)
      const on = all.filter((r) => r.v === 'show')
      const some = all.filter((r) => r.v === 'part')
      const best = on[0] ?? some[0]
      let tag = e.ex > 0 ? price(e.ex) : ''
      if (scene === 'uniques') tag = [e.name, tag].filter(Boolean).join(' · ')
      else if (all.length > 1) tag = on.length === all.length ? '' : on.length ? on.map((r) => r.rarity).join(', ') : some.length ? waysWords(some[0], t) : ''
      else if (some.length) tag = waysWords(some[0], t)
      const look = best ? (best.plain ? best.look : (best.when?.[0].look ?? best.look)) : all[0].look
      out.push({ id: `${scene}-${e.name}`, mine: false, k: e.name, text: shownAs(e), tag, show: !!best, part: best?.v === 'part', look })
      if (out.length >= mostLabels) break
    }
    return out
  })
  const shown = $derived(labels.filter((l) => l.show && !l.part).length)
  const parts = $derived(labels.filter((l) => l.part).length)
  const packed = $derived(scene !== 'loot')
  const chosen = (l: Label) => l.k === sel.k && (!sel.r || !l.r || l.r === sel.r) && (l.n ?? 0) === (sel.n ?? 0)

  let view = $state<HTMLElement>()
  let width = $state(0)
  let height = $state(0)
  let spots = $state.raw(new Map<string, Spot>())
  let tall = $state(0)
  let placedFor = ''
  let given = new Map<string, number>()

  // Labels are measured once drawn and then placed. They keep their places
  // until other items come, the window changes, or one outgrows its place.
  $effect(() => {
    const key = `${labels.map((l) => l.id).join()}|${width}|${height}`
    void fonts
    if (!view || !width || !labels.length) return
    tick().then(() => {
      const boxes = [...(view?.querySelectorAll<HTMLElement>('.drop') ?? [])].map((el) => ({ id: el.dataset.id!, w: el.offsetWidth, h: el.offsetHeight }))
      if (key === placedFor && !boxes.some((b) => b.w > (given.get(b.id) ?? 0) + 4)) return
      if (key !== placedFor && view) view.scrollTop = 0
      placedFor = key
      given = new Map(boxes.map((b) => [b.id, b.w]))
      const got = placeLabels(boxes, width, height, packed)
      spots = got.spots
      tall = got.height
    })
  })
  let fonts = $state(0)

  const labelFont = (font: number) => `${(9 + font * 0.23).toFixed(1)}px`

  // ---- the answer ----
  const entry = $derived(byName.get(sel.k))
  const answer = $derived.by(() => {
    if (!entry) return null
    const list = rows(entry, sel.r)
    const row = list[0]
    if (!row) return null
    const one = list.length === 1
    const n = sel.n ?? 0
    const fate = fateOf(entry, sel.r, n)
    const exact = one && n > 1 ? stackFate(row, n) : { show: row.plain, why: row.why }
    const because = reason(exact.why, entry, row.rarity, exact.show, facts, t)
    const head = t(fate === 'show' ? 'sim.see' : fate === 'hide' ? 'sim.dontSee' : 'sim.sometimes')
    if (fate === 'part' && one) {
      const turned = reason(row.when![0].why, entry, row.rarity, !row.plain, facts, t)
      return { head, lead: t(row.plain ? 'sim.hiddenWhen' : 'sim.onlyWhen', waysWords(row, t)), where: turned.where }
    }
    if (fate === 'part') return { head, lead: t('sim.byRarity'), where: '' }
    return { head, lead: because.text, where: because.where }
  })

  let knobs = $state.raw<Record<string, number>>({})
  let exactOpen = $state(false)
  let ruleOpen = $state(false)
  let exactFate = $state.raw<Fate | null>(null)
  const exactRarity = $derived(entry ? (sel.r ?? rows(entry)[0].rarity) : '')
  const knobLimits = $derived.by(() => {
    if (!entry || entry.cat !== 'gear') return []
    const most: Record<string, [number, number]> = { ItemLevel: [1, 86], Corrupted: [0, 1] }
    if (exactRarity !== 'Unique' && entry.quality) most.Quality = [0, 30]
    if (exactRarity !== 'Unique' && entry.sockets) most.Sockets = [0, entry.sockets]
    if (exactRarity === 'Rare') most.UnidentifiedItemTier = [1, 5]
    return knobKeys.filter((k) => most[k]).map((k) => ({ key: k, min: most[k][0], max: most[k][1] }))
  })
  const knob = (key: string) => knobs[key] ?? (key === 'ItemLevel' ? Math.max(area, entry?.drop ?? 0) : key === 'UnidentifiedItemTier' ? 1 : 0)
  const knobText = (key: string, v: number) => (key === 'Corrupted' ? t(v ? 'sim.yes' : 'sim.no') : key === 'Quality' ? (currentLang() === 'tr' ? `%${v}` : `${v}%`) : String(v))

  let exactSeq = 0
  $effect(() => {
    if (!entry || !(exactOpen || ruleOpen)) return
    const set: Record<string, number> = { StackSize: sel.n ?? 1 }
    if (exactOpen) for (const k of knobLimits) set[k.key] = knob(k.key)
    const req = { ...request(), drops: [{ base: entry.base, rarity: exactRarity, set }] }
    void meta // again when the settings behind it change
    const now = ++exactSeq
    AppService.SimulateFilter(req).then((got) => {
      if (now === exactSeq) exactFate = got.drops?.[0] ?? null
    }, () => {})
  })

  // ---- the window ----
  onMount(() => {
    const offLanguage = followAppLanguage()
    loadAll()
    document.fonts?.load('600 16px Cinzel').then(() => fonts++)
    let soon: ReturnType<typeof setTimeout>
    const reload = () => {
      clearTimeout(soon)
      soon = setTimeout(loadAll, 250)
    }
    const offShown = Events.On('filtersim-shown', () => {
      if (Date.now() - loadedAt > 1500) reload()
    })
    const offConfig = Events.On('config', reload)
    let lastOk = 0
    const offState = Events.On('state', (event) => {
      const st = event.data as State
      updating = st.running
      if (lastOk && st.lastOkAtMs !== lastOk) reload()
      lastOk = st.lastOkAtMs
    })
    AppService.GetState().then((st) => (lastOk = st.lastOkAtMs), () => {})
    return () => {
      offLanguage()
      offShown()
      offConfig()
      offState()
      clearTimeout(soon)
      clearTimeout(settle)
    }
  })
</script>

<main class="sim">
  <div class="ground" style="--picture: url({ground})" aria-hidden="true"></div>
  <header class="titlebar">
    <img src="/emblem.png" alt="" class="emblem" />
    <h1 lang="en">{t('app.title')}</h1>
    <span class="crumb">{t('sim.title')}</span>
    <span class="grow"></span>
    {#if meta}
      <label class="pick"><span class="what">{t('sim.profile')}</span>
        <select aria-label={t('sim.profile')} value={meta.profile} onchange={(ev) => { profile = ev.currentTarget.value === meta?.active ? '' : ev.currentTarget.value; trial = null; loadAll() }}>
          {#each meta.profiles ?? [] as p}<option value={p}>{p}</option>{/each}
        </select>
      </label>
      <div class="pick" role="group" aria-label={t('sim.where')}><span class="what">{t('sim.where')}</span>
        <span class="seg">
          {#each areas as a}<button class:on={area === a} aria-pressed={area === a} onclick={() => { area = a; keep('area', a); knobs = {}; loadAll() }}>{t(`sim.area.${a}`)}</button>{/each}
        </span>
      </div>
    {/if}
    <button class="wbtn" title={t('window.minimise')} aria-label={t('window.minimise')} onclick={() => Window.Minimise()}>
      <svg viewBox="0 0 24 24"><path d="M6 12h12" /></svg>
    </button>
    <button class="wbtn" title={t('window.maximise')} aria-label={t('window.maximise')} onclick={() => Window.ToggleMaximise()}>
      <svg viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" /></svg>
    </button>
    <button class="wbtn close" title={t('window.close')} aria-label={t('window.close')} onclick={() => Window.Close()}>
      <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}

  {#if meta && items.length}
    <div class="stage">
      <section class="pitch">
        <div class="ask">
          <input
            type="text" bind:value={text} oninput={suggest} onkeydown={typing} onblur={() => setTimeout(() => (hits = []), 150)}
            placeholder={t('sim.ask')} aria-label={t('sim.askLabel')} autocomplete="off" spellcheck="false"
          />
          <button class="plate" onclick={() => ask(hits[at])}>{t('sim.drop')}</button>
          {#if hits.length}
            <div class="hits" lang="en">
              {#each hits as e, i (e.cat + e.name)}
                <button class:cur={i === at} onmousedown={(ev) => { ev.preventDefault(); ask(e) }}>
                  <span class="dot {fateOf(e, typed.rarity, typed.stack)}"></span>
                  <span class="name">{askedName({ k: e.name, r: typed.rarity, n: typed.stack })} <em>{e.base === e.name ? e.class : e.base}</em></span>
                  <em>{e.ex > 0 ? price(e.ex) : ''}</em>
                </button>
              {/each}
            </div>
          {/if}
        </div>
        <p class="tip" class:bad={missing}>{missing ? t('sim.missing', missing) : t('sim.tip')}</p>
        {#if mine.length}
          <ul class="mine">
            {#each mine as m (askedName(m))}
              {@const e = byName.get(m.k)}
              {#if e}
                <li class:on={same(m, sel)}>
                  <button onclick={() => { choose(m); if (scene !== 'loot') { scene = 'loot'; refresh() } }}>
                    <span class="dot {fateOf(e, m.r, m.n)}"></span><span class="name" lang="en">{askedName(m)}</span>
                  </button>
                  <button class="x" aria-label={t('sim.remove', m.k)} onclick={() => remove(m)}>×</button>
                </li>
              {/if}
            {/each}
          </ul>
        {/if}

        {#if entry && answer}
          <div class="answer" aria-live="polite">
            <p class="item" lang="en">{askedName(sel)}<small>{[entry.base === entry.name ? entry.class : entry.base, entry.ex > 0 ? price(entry.ex) : ''].filter(Boolean).join(' · ')}</small></p>
            <h2 lang={currentLang()}>{answer.head}</h2>
            <p class="lead">{answer.lead}</p>
            {#if answer.where}<p class="where">{t('sim.change')} <b>{answer.where}</b></p>{/if}
            {#if entry.drop > area + 3}<p class="where">{t('sim.dropsFrom', entry.drop)}</p>{/if}
          </div>
          {#if rows(entry).length > 1}
            <div class="rows">
              {#each rows(entry) as r (r.rarity)}
                <button class:on={sel.r === r.rarity} aria-pressed={sel.r === r.rarity} onclick={() => choose({ k: sel.k, r: sel.r === r.rarity ? undefined : r.rarity })}>
                  <span lang="en">{r.rarity}</span><span class="dot {r.v}"></span>
                  <span>{t(r.v === 'part' ? (r.plain ? 'sim.row.except' : 'sim.row.only') : `sim.row.${r.v}`)}{#if r.v === 'part'}<small>{waysWords(r, t)}</small>{/if}</span>
                </button>
              {/each}
            </div>
          {/if}
          {#if knobLimits.length}
            <details bind:open={exactOpen}>
              <summary>{t('sim.exact')}</summary>
              <div class="knobs">
                {#each knobLimits as k (k.key)}
                  <span>{t(`sim.k.${k.key}`)}</span>
                  <input
                    type="range" min={k.min} max={k.max} value={knob(k.key)} aria-label={t(`sim.k.${k.key}`)} aria-valuetext={knobText(k.key, knob(k.key))}
                    style="--at: {((knob(k.key) - k.min) / (k.max - k.min)) * 100}%" oninput={(ev) => (knobs = { ...knobs, [k.key]: Number(ev.currentTarget.value) })}
                  />
                  <output>{knobText(k.key, knob(k.key))}</output>
                {/each}
                {#if exactFate}<p class="result" class:show={exactFate.show}>{t(exactFate.show ? 'sim.exactShow' : 'sim.exactHide', exactRarity)}</p>{/if}
              </div>
            </details>
          {/if}
          <details bind:open={ruleOpen}>
            <summary>{t('sim.rule')}</summary>
            <pre>{exactFate?.rule || t('sim.noRule')}</pre>
          </details>
        {/if}
      </section>

      <section class="try">
        <div class="view" bind:this={view} bind:clientWidth={width} bind:clientHeight={height}>
          <div class="drops" class:packed lang="en" style="height: {tall}px">
            {#each labels as l (l.id)}
              {@const spot = spots.get(l.id)}
              {@const ghost = !l.show && (l.mine || ghosts)}
              {@const beam = (l.look.beam || '').split(' ')}
              <button
                class="drop" class:ghost class:off={!l.show && !ghost} class:on={chosen(l)} class:waits={!spot} data-id={l.id}
                tabindex={l.show || ghost ? 0 : -1} style="left: {spot?.x ?? 0}px; top: {spot?.y ?? 0}px; z-index: {spot?.z ?? 0}; --wait: {Math.min(500, (spot?.row ?? 0) * 40)}ms"
                onclick={() => choose({ k: l.k, ...(l.r ? { r: l.r } : {}), ...(l.n && l.n > 1 ? { n: l.n } : {}) })}
              >
                <b style="color: {css(l.look.text)}; background: {css(l.look.bg)}; border-color: {css(l.look.border)}; font-size: {labelFont(l.look.font)}">
                  {#if beam[0]}<span class="beam" class:temp={beam[1]} style="--beam: {effectCss(beam[0])}"></span>{/if}{l.text}
                </b>
                {#if ghost}<i class="no" lang={currentLang()}>{t('sim.hidden')}{l.mine && l.r ? ` · ${l.r}` : ''}</i>{:else if l.tag}<i>{l.tag}</i>{/if}
              </button>
            {/each}
          </div>
        </div>

        <div class="panel">
          <div class="scenes" role="group" aria-label={t('sim.cats')}>
            {#each scenes as s}
              <button class:on={scene === s} aria-pressed={scene === s} title={s === 'loot' ? t('sim.cat.lootHint') : undefined} onclick={() => { scene = s; refresh() }}>{t(`sim.cat.${s}`)}</button>
            {/each}
            {#if scene === 'gear'}
              <select bind:value={gearClass} onchange={() => refresh()} aria-label={t('sim.class')} lang="en">
                {#each gearClasses as c}<option value={c}>{c}</option>{/each}
              </select>
            {/if}
          </div>
          <div class="threshold">
            <label for="sim-threshold">{t('sim.threshold')}</label>
            <output for="sim-threshold">{threshold > 0 ? price(threshold) : t('sim.off')}</output>
            <input
              id="sim-threshold" type="range" min="0" max={scaleEnd(divineEx)} step="1" value={toScale(threshold, divineEx)}
              style="--at: {(toScale(threshold, divineEx) / scaleEnd(divineEx)) * 100}%" aria-valuetext={threshold > 0 ? price(threshold) : t('sim.off')}
              oninput={(ev) => tryThreshold(Number(ev.currentTarget.value))}
            />
            <div class="marks" aria-hidden="true">
              {#each marks(divineEx) as m, i}
                <span>{i === 0 ? t('sim.off') : m >= divineEx ? `${Math.round(m / divineEx)} div` : i === 1 ? '1 ex' : m}</span>
              {/each}
            </div>
            <div class="count">
              <span><b>{t('sim.count', shown, labels.length)}</b>{parts ? `, ${t('sim.countPart', parts)}` : ''}</span>
              <label><input type="checkbox" bind:checked={ghosts} /> {t('sim.ghosts')}</label>
            </div>
            <div class="note">
              {#if trying}
                {t(threshold > 0 ? 'sim.trial' : 'sim.trialOff')}
                <button class="link" onclick={ownThreshold}>{t('sim.back', own.off ? t('sim.off') : price(own.thresholdEx))}</button>
              {:else if written && (!written.exists || written.differ > 0)}
                <span class="differs">{written.exists ? t('sim.written.differ', written.differ, (written.names ?? []).slice(0, 2).join(', ')) : t('sim.written.none')}</span>
                <button class="link" disabled={updating} onclick={update}>{t(updating ? 'sim.updating' : 'sim.update')}</button>
              {:else if written}
                {t('sim.written.same')}
              {/if}
            </div>
          </div>
        </div>
      </section>
    </div>
  {/if}
</main>

<style>
  .sim { position: relative; display: flex; flex-direction: column; height: 100%; overflow: hidden; background: #0c0d0e; font-size: 14px; }
  button, select { font: inherit; color: inherit; }

  /* the game's ground: words on the dark left, drops on the lit right */
  .ground { position: absolute; inset: 0; background: var(--picture) 60% 40% / cover no-repeat; }
  .ground::after {
    content: ''; position: absolute; inset: 0;
    background: linear-gradient(90deg, #0d0f11 6%, #0d0f11e6 32%, #0d0f1140 52%, #0d0f1100 72%), linear-gradient(0deg, #0d0f11cc, #0d0f1100 34%);
  }

  .titlebar {
    position: relative; z-index: 4; flex: none; display: flex; align-items: center; gap: 10px; min-height: 46px; padding: 0 4px 0 12px;
    border-bottom: 1px solid var(--line-strong); background: linear-gradient(var(--ui-surface-2, #1b1f25), var(--ui-surface, #121518)); --wails-draggable: drag;
  }
  .titlebar button, .titlebar select { --wails-draggable: no-drag; }
  .emblem { width: 22px; height: 22px; }
  h1 { margin: 0; font-family: var(--serif); font-weight: 600; font-size: 15px; letter-spacing: 0.04em; color: var(--gold-bright); white-space: nowrap; }
  .crumb { color: var(--text-2); white-space: nowrap; }
  .grow { flex: 1; }
  .pick { display: flex; align-items: center; gap: 8px; color: var(--text-2); font-size: 13px; white-space: nowrap; }
  .pick + .pick { margin: 0 10px 0 6px; }
  select { max-width: 190px; padding: 4px 8px; border: 1px solid var(--line-strong); border-radius: 2px; background: var(--sunk); color: var(--text); }
  .seg { display: inline-flex; border: 1px solid var(--line-strong); border-radius: 2px; }
  .seg button { border: 0; padding: 4px 10px; background: var(--sunk); color: var(--text-2); }
  .seg button + button { border-left: 1px solid var(--line); }
  .seg button.on { background: var(--surface-3); color: var(--gold-bright); }
  .wbtn { width: 34px; height: 34px; padding: 0; border: 0; background: none; color: var(--text-2); }
  .wbtn:hover { background: var(--surface-3); color: var(--text); }
  .wbtn.close:hover { background: var(--bad); color: #fff; }
  .wbtn svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.6; }
  .problem { position: relative; z-index: 3; margin: 0; padding: 10px 20px; background: #2a1715; color: #f0b9b3; }

  .stage { position: relative; flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(0, 380px) minmax(0, 1fr); gap: 24px; padding: 0 20px; }
  .pitch { min-width: 0; overflow: hidden auto; padding: 18px 8px 22px 2px; }

  .ask { position: relative; display: flex; }
  .ask input { flex: 1; min-width: 0; padding: 10px 12px; border: 1px solid var(--line-strong); border-radius: 3px 0 0 3px; background: #0a0c0ee6; color: var(--text); font-size: 16px; user-select: text; }
  .ask input::placeholder { color: #9aa1a9; }
  .plate { padding: 0 16px; border: 1px solid var(--gold-dim); border-left: 0; border-radius: 0 3px 3px 0; background: linear-gradient(#2a2a24, #1a1a16); color: var(--gold-bright); font-weight: 600; }
  .plate:hover { background: linear-gradient(#35342c, #22221c); }
  .tip { margin: 7px 0 0; color: var(--text-2); font-size: 12.5px; }
  .tip.bad { color: #e0867e; }
  .hits { position: absolute; z-index: 9; top: 100%; left: 0; right: 0; max-height: 330px; margin-top: 3px; overflow: auto; border: 1px solid var(--line-strong); border-radius: 3px; background: #14181df7; }
  .hits button { display: grid; grid-template-columns: 12px minmax(0, 1fr) auto; gap: 10px; align-items: center; width: 100%; padding: 7px 12px; border: 0; background: none; text-align: left; }
  .hits button:hover, .hits button.cur { background: var(--surface-3); }
  em { font-style: normal; color: var(--text-2); font-size: 12.5px; }
  .dot { flex: none; width: 9px; height: 9px; border-radius: 50%; background: #8fc06b; }
  .dot.hide { border: 2px solid #e0776e; background: none; }
  .dot.part { border: 1px solid #dcb45c; background: linear-gradient(90deg, #dcb45c 50%, transparent 50%); }

  .mine { display: flex; flex-wrap: wrap; gap: 6px; margin: 12px 0 0; padding: 0; list-style: none; }
  .mine li { display: flex; align-items: center; max-width: 100%; border: 1px solid var(--line-strong); border-radius: 2px; background: #14181dcc; }
  .mine li.on { border-color: var(--gold); }
  .mine button { display: flex; align-items: center; gap: 8px; min-width: 0; padding: 4px 3px 4px 9px; border: 0; background: none; font-size: 13px; }
  .mine .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mine .x { padding: 4px 9px 4px 6px; color: var(--text-2); }
  .mine .x:hover { color: #e0776e; }

  .item { margin: 24px 0 7px; font: 600 16px/1.3 var(--serif); letter-spacing: 0.04em; color: var(--gold); }
  .item small { display: block; margin-top: 3px; font: 13px var(--sans); letter-spacing: 0; color: var(--text-2); }
  h2 { margin: 0 0 12px; font: 700 clamp(30px, 3.3vw, 44px) / 1.1 var(--serif); color: #f1e6c6; text-wrap: balance; }
  .lead { margin: 0 0 8px; font-size: 15.5px; line-height: 1.5; }
  .where { margin: 0 0 8px; color: var(--text-2); }
  .where b { color: var(--gold-bright); font-weight: 600; }
  .rows { margin: 14px 0; border-top: 1px solid var(--line-strong); }
  .rows button { display: grid; grid-template-columns: 62px 12px minmax(0, 1fr); gap: 10px; width: 100%; padding: 8px 8px 8px 10px; border: 0; border-bottom: 1px solid var(--line); border-left: 2px solid transparent; background: none; text-align: left; }
  .rows button:hover { background: #1b202799; }
  .rows button.on { border-left-color: var(--gold); background: var(--surface-2); }
  .rows .dot { margin-top: 5px; }
  .rows small { display: block; color: var(--text-2); font-size: 13px; }
  details { margin: 10px 0 0; border: 1px solid var(--line-strong); border-radius: 3px; background: #14181dcc; }
  summary { padding: 8px 12px; color: var(--gold-bright); cursor: pointer; }
  .knobs { display: grid; grid-template-columns: auto minmax(0, 1fr) 46px; gap: 4px 12px; align-items: center; padding: 2px 12px 12px; }
  .knobs output { color: var(--gold-bright); text-align: right; font-variant-numeric: tabular-nums; }
  .result { grid-column: 1 / -1; margin: 6px 0 0; font-weight: 600; color: #e0776e; }
  .result.show { color: #8fc06b; }
  pre { max-height: 190px; margin: 0; padding: 8px 12px; overflow: auto; color: #b9c0c7; font: 12px/1.5 Consolas, monospace; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }

  .try { display: flex; flex-direction: column; min-width: 0; min-height: 0; padding-bottom: 16px; }
  .view { flex: 1; min-height: 0; overflow: hidden auto; mask-image: linear-gradient(0deg, transparent, #000 12px); }
  .drops { position: relative; font-family: var(--serif); --tall: 420px; }
  .drops.packed { --tall: 70px; }
  .drop { position: absolute; display: flex; max-width: calc(100% - 28px); align-items: center; gap: 7px; padding: 0; border: 0; background: none; white-space: nowrap; transition: opacity 0.28s, transform 0.28s; }
  .drop b { position: relative; padding: 2px 9px 3px; border: 1px solid; font-weight: 600; line-height: 1.35; }
  .drop i { min-width: 0; max-width: 300px; padding: 4px 6px; overflow: hidden; border-radius: 2px; background: #0a0c0ecc; color: #fff; font: 600 12.5px/1 var(--sans); text-overflow: ellipsis; }
  .beam { position: absolute; bottom: 100%; left: 50%; width: 5px; height: var(--tall); margin-left: -2px; background: linear-gradient(0deg, var(--beam), transparent); pointer-events: none; }
  .beam.temp { width: 3px; height: calc(var(--tall) * 0.6); margin-left: -1px; opacity: 0.8; }
  .drop.waits { visibility: hidden; }
  .drop.off { opacity: 0; transform: scale(0.94); pointer-events: none; }
  .drop.ghost b { border: 1px dashed #7c858e !important; background: #0b0d1099 !important; color: #a4abb3 !important; }
  .drop.ghost .beam { display: none; }
  .drop i.no { color: #e0867e; }
  .drop:hover b, .drop.on b { outline: 2px solid var(--gold-bright); outline-offset: 2px; }
  .drops:not(.packed) .drop:not(.waits, .off) { animation: fall 0.45s cubic-bezier(0.3, 1.35, 0.5, 1) var(--wait) backwards; }
  @keyframes fall { from { opacity: 0; transform: translateY(-90px); } }

  .panel { flex: none; margin-top: 8px; border: 1px solid var(--line-strong); border-radius: 3px; background: #14181df2; }
  .scenes { display: flex; flex-wrap: wrap; align-items: center; padding: 0 10px; border-bottom: 1px solid var(--line); }
  .scenes button { margin-bottom: -1px; padding: 8px 9px; border: 0; border-bottom: 2px solid transparent; background: none; color: var(--text-2); font-size: 13px; }
  .scenes button:hover { color: var(--text); }
  .scenes button.on { border-color: var(--gold); color: var(--gold-bright); }
  .scenes select { margin: 4px 6px; padding: 3px 8px; }
  .threshold { display: grid; grid-template-columns: 1fr auto; align-items: baseline; gap: 0 16px; padding: 9px 18px 11px; }
  .threshold > output { color: var(--gold-bright); font-size: 23px; font-weight: 700; line-height: 1.2; font-variant-numeric: tabular-nums; }
  input[type='range'] { appearance: none; width: 100%; height: 26px; margin: 0; background: none; cursor: grab; }
  input[type='range']:active { cursor: grabbing; }
  input[type='range']::-webkit-slider-runnable-track { height: 6px; border-radius: 3px; background: linear-gradient(90deg, var(--gold) var(--at), #343b44 var(--at)); }
  input[type='range']::-webkit-slider-thumb { appearance: none; width: 24px; height: 24px; margin-top: -9px; border: 1px solid #0a0c0e; border-radius: 3px; background: var(--gold-bright); transform: rotate(45deg) scale(0.82); }
  .knobs input[type='range']::-webkit-slider-runnable-track { height: 4px; }
  .knobs input[type='range']::-webkit-slider-thumb { margin-top: -10px; transform: rotate(45deg) scale(0.58); }
  #sim-threshold, .marks, .count, .note { grid-column: 1 / -1; }
  .marks { display: flex; justify-content: space-between; color: var(--text-2); font-size: 12px; }
  .marks span { display: flex; justify-content: center; width: 24px; white-space: nowrap; }
  .count { display: flex; flex-wrap: wrap; gap: 4px 20px; align-items: center; margin-top: 7px; color: var(--text-2); }
  .count b { color: var(--text); font-weight: 600; }
  .count label { display: flex; gap: 7px; align-items: center; margin-left: auto; cursor: pointer; }
  .count input { width: 15px; height: 15px; accent-color: var(--gold); }
  .note { min-height: 20px; margin-top: 3px; color: var(--text-2); font-size: 13px; }
  .differs { color: #dcb45c; }
  .link { padding: 0; border: 0; background: none; color: var(--gold-bright); text-decoration: underline; text-underline-offset: 3px; }
  .link:disabled { opacity: 0.6; }

  @media (max-width: 980px) {
    .crumb, .what { display: none; }
    .titlebar select { max-width: 150px; }
    .pick + .pick { margin: 0 4px 0 0; }
    .stage { grid-template-columns: minmax(0, 300px) minmax(0, 1fr); gap: 16px; padding: 0 14px; }
  }
  @media (max-width: 840px) {
    h1 { display: none; }
  }
  @media (prefers-reduced-motion: reduce) {
    .drop { transition: none; animation: none !important; }
  }
</style>
