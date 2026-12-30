<script lang="ts">
  // The inventory's currency worth, laid over the game left of the
  // inventory panel. The window covers the game's client area and lets
  // clicks through; places come in the game's physical pixels.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { InvScanView } from '../bindings/poe2filter/internal/app/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { money, relative } from './lib/format'
  import { doubtText, signedShort } from './lib/farm'
  import { layOut, split, type Columns } from './lib/scanColumns'

  let view = $state<InvScanView | null>(null)
  let dpr = $state(window.devicePixelRatio || 1)
  let winW = $state(window.innerWidth)

  function accept(next: InvScanView) {
    if (view && next.seq < view.seq) return
    view = next
    resized()
  }

  // The window may be sized while hidden, when no resize is told of: looked
  // at on each read too.
  function resized() {
    dpr = window.devicePixelRatio || 1
    winW = window.innerWidth
  }

  onMount(() => {
    // Only this window is see-through and lets clicks through; the styles
    // are set here, not in global CSS, which every window's page shares.
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.pointerEvents = 'none'
    }
    AppService.GetInvScanView().then(accept).catch(() => {})
    const off = Events.On('invscan-view', (event) => accept(event.data as InvScanView))
    const offLang = followAppLanguage()
    return () => {
      off()
      offLang()
    }
  })

  // Text grows with the game's height (2160 = 1).
  const size = $derived(Math.max(12, (view?.scale || 1) * 22 / dpr))
  const messages: Record<string, string> = {
    loading: 'invscan.loading',
    closed: 'invscan.closed',
    button: 'invscan.button',
    error: 'invscan.error',
    stashNone: 'stashscan.none',
  }

  // A list longer than the screen goes on in another column: the game gets
  // the clicks and the wheel, so the card cannot be scrolled. It is first laid
  // out in one column, which tells the size of a line and of a column, and
  // then in as many as it takes, before anything is drawn.
  const doubtsShown = 6
  let card = $state<HTMLElement>()
  let list = $state<HTMLElement>()
  // What the columns were made for: another read or size makes it a new one,
  // and the list is back in one column until measured again.
  const shape = $derived({ view, size, winW })
  let made = $state.raw<{ shape: object; laid: Columns } | null>(null)
  const laid = $derived(made?.shape === shape ? made.laid : null)
  const rows = $derived(view?.rows ?? [])
  const columns = $derived(laid ? split(rows, laid) : [rows])
  const rest = $derived(laid ? rows.slice(laid.shown) : [])
  const restEx = $derived(rest.reduce((sum, row) => sum + (row.eachEx ? row.totalEx : 0), 0))
  const gameH = $derived((view?.scale ?? 1) * 2160 / dpr)
  const limit = $derived(Math.min(gameH * 0.8, gameH * 0.98 - (view?.top ?? 0) / dpr))

  $effect(() => {
    if (laid || !view || !card || !list || !rows.length) return
    const table = list.getBoundingClientRect()
    const around = card.scrollHeight - table.height
    made = {
      shape,
      laid: layOut(rows.length, {
        height: limit - around - 2,
        width: (view.left ? winW - view.left / dpr : view.right / dpr) - winW * 0.01 - 2 * size,
        line: table.height / rows.length,
        column: table.width,
        gap: 1.6 * size,
      }),
    }
  })

  // What a stash tab's change is worth, signed.
  function signed(ex: number) {
    return (ex < 0 ? '−' : '+') + money(Math.abs(ex), view?.divineEx ?? 0)
  }
</script>

<svelte:window onresize={resized} />

{#if view}
  <div
    class="card"
    bind:this={card}
    style:right={view.left ? undefined : `calc(100vw - ${view.right / dpr}px)`}
    style:left={view.left ? `${view.left / dpr}px` : undefined}
    style:top="{view.top / dpr}px"
    style:max-height="{limit}px"
    style:font-size="{size}px"
  >
    {#if view.message}
      <p class="message">{t(messages[view.message] ?? 'invscan.error')}</p>
    {:else}
      {#if view.map}
        <div class="map">
          <p>{t('invscan.mapRun', view.map.name)} <b>+{money(view.map.runEx, view.divineEx)}</b></p>
          {#if view.map.exp != null || view.map.gold != null}<p class="note">{#if view.map.exp != null}{t('loot.exp', signedShort(view.map.exp))}{/if}{#if view.map.exp != null && view.map.gold != null}&nbsp;·&nbsp;{/if}{#if view.map.gold != null}{t('loot.gold', signedShort(view.map.gold))}{/if}</p>{/if}
          {#if view.map.runs > 1}<p class="note">{t('invscan.mapTotal', view.map.runs, money(view.map.mapEx, view.divineEx))}</p>{/if}
          {#if view.map.noBase}<p class="note warn">{t('loot.noBase')}</p>{:else if !view.map.fresh}<p class="note warn">{t('loot.stale')}</p>{/if}
        </div>
      {:else if view.base}
        <p class="note">{t('invscan.based')}</p>
      {:else if view.inMap}
        <p class="note">{t('invscan.inMap')}</p>
      {/if}
      {#if view.stash}
        <div class="map">
          {#if view.stash.first}
            <p class="note">{t('stashscan.first')}</p>
          {:else}
            <p>{t('stashscan.since', relative(view.stash.sinceMs, Date.now()))} <b class:loss={view.stash.changeEx < 0}>{signed(view.stash.changeEx)}</b></p>
            {#if view.stash.changes?.length}
              <table>
                <tbody>
                  {#each view.stash.changes.slice(0, 12) as c (c.name)}
                    <tr class:unpriced={!c.eachEx || c.unsure}>
                      <td class="count" class:loss={c.delta < 0}>{c.delta > 0 ? '+' : '−'}{Math.abs(c.delta)}{c.unsure ? '?' : ''}</td>
                      <td class="name"><span class="chip" style:background={c.bg || undefined} style:color={c.color || undefined} style:border-color={c.border || undefined}>{c.name}</span></td>
                      <td class="total">{c.eachEx && !c.unsure ? signed(c.totalEx) : ''}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
              {#if view.stash.changes.length > 12}<p class="note">{t('stashscan.more', view.stash.changes.length - 12)}</p>{/if}
            {:else}
              <p class="note">{t('stashscan.same')}</p>
            {/if}
            {#if view.stash.guessed}<p class="note warn">{t('stashscan.guessed', view.stash.guessed)}</p>{/if}
          {/if}
        </div>
      {/if}
      <div class="head">
        <h2>{view.stash ? t('stashscan.title', view.stash.tab) : t('invscan.title')}</h2>
        {#if rows.length}<p class="sum">{t('invscan.total')} <b>{money(view.totalEx, view.divineEx)}</b></p>{/if}
      </div>
      {#if rows.length}
        <div class="columns" class:laid bind:this={list}>
          {#each columns as column, i (i)}
            <table>
              <tbody>
                {#each column as row (row.name)}
                  <tr class:unpriced={!row.eachEx}>
                    <td class="count">{row.count}×</td>
                    <td class="name">
                      <span
                        class="chip"
                        style:background={row.bg || undefined}
                        style:color={row.color || undefined}
                        style:border-color={row.border || undefined}
                      >{row.name}</span>
                    </td>
                    <td class="each">{row.eachEx ? money(row.eachEx, view.divineEx) : '?'}</td>
                    <td class="total">{row.eachEx ? money(row.totalEx, view.divineEx) : ''}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {/each}
        </div>
        {#if rest.length}<p class="note rest">{t('stashscan.more', rest.length)}{#if restEx > 0}&nbsp;· {money(restEx, view.divineEx)}{/if}</p>{/if}
      {:else}
        <p class="message">{t('invscan.none')}</p>
      {/if}
      {#if view.unsure && view.stash}
        <p class="note warn">{t('stashscan.unknown', view.unsure)}</p>
      {:else if view.unsure}
        <p class="note warn">{t('invscan.unsure', view.unsure)}</p>
        {#each (view.doubts ?? []).slice(0, doubtsShown) as d (`${d.row},${d.col}`)}<p class="note warn doubt">{doubtText(d)}</p>{/each}
        {#if (view.doubts?.length ?? 0) > doubtsShown}<p class="note warn doubt">{t('stashscan.more', (view.doubts?.length ?? 0) - doubtsShown)}</p>{/if}
      {/if}
      {#if view.unpriced}<p class="note">{t('invscan.unpriced', view.unpriced)}</p>{/if}
      {#if view.off}<p class="note">{t('invscan.off', view.off)}</p>{/if}
    {/if}
  </div>
{/if}

<style>
  .card {
    position: fixed;
    overflow: hidden;
    padding: 0.5em 0.8em 0.6em;
    border: 1px solid color-mix(in srgb, var(--ui-line-strong, #555042) 80%, transparent);
    border-radius: 4px;
    background: color-mix(in srgb, var(--ui-sunk, #111310) 92%, transparent);
    color: var(--ui-gold-bright, #e2d6b8);
    line-height: 1.35;
    white-space: nowrap;
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 1.5em;
    margin: 0 0 0.35em;
  }
  h2 {
    margin: 0;
    font-size: 0.85em;
    font-weight: 600;
    letter-spacing: 0.04em;
    color: var(--ui-muted, #9a9484);
    text-transform: uppercase;
  }
  .columns { display: flex; align-items: flex-start; width: max-content; }
  .columns.laid { min-width: 100%; }
  .laid table { flex: 1; }
  .columns table + table { margin-left: 0.8em; border-left: 1px solid color-mix(in srgb, var(--ui-line, #3e3a2f) 80%, transparent); }
  .columns table + table .count { padding-left: 0.8em; }
  .laid .name { width: 99%; }
  table { border-collapse: collapse; }
  td { padding: 0.08em 0.35em; vertical-align: middle; }
  .count, .each, .total { text-align: right; font-variant-numeric: tabular-nums; }
  .count { color: var(--ui-muted, #9a9484); }
  .each { color: var(--ui-muted, #9a9484); font-size: 0.85em; }
  .total { font-weight: 600; }
  .chip {
    display: inline-block;
    padding: 0 0.4em;
    border: 1px solid transparent;
    border-radius: 2px;
  }
  .unpriced .chip { color: var(--ui-muted, #9a9484); }
  .sum { margin: 0; }
  .sum b { font-size: 1.15em; }
  .rest { text-align: right; }
  .note { margin: 0.25em 0 0; font-size: 0.8em; color: var(--ui-muted, #9a9484); }
  .warn { color: #e0a060; }
  .loss, .map b.loss { color: #e08a7a; }
  .message { margin: 0; }
  .map {
    margin: 0 0 0.5em;
    padding-bottom: 0.4em;
    border-bottom: 1px solid color-mix(in srgb, var(--ui-line, #3e3a2f) 80%, transparent);
  }
  .map p { margin: 0; }
  .map b { font-size: 1.15em; color: var(--ui-gold-bright, #e2d6b8); }
</style>
