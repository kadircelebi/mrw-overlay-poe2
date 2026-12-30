<script lang="ts">
  // A map loot session beside a note: the figures the tracker has for it, and
  // what came in most. Deleted there, it stays here as it was last seen.
  import type { Session } from '../../bindings/poe2filter/internal/notes/models'
  import { t, locale } from './i18n.svelte'
  import { clock, money } from './format'
  import { fieldLabel, fieldValue, type FarmData } from './farm'
  import { sessionFarm } from './notes'

  let { session, name, other, gone, onopen, onremove }: {
    session: Session
    name: string
    // Of a league that is not the one played now.
    other: boolean
    gone: boolean
    onopen: () => void
    onremove: () => void
  } = $props()

  const data = $derived<FarmData>({
    farm: sessionFarm(session), session: session.total, divineEx: session.divineEx, lastRun: null, costEx: session.costEx, expLeft: null,
  })
  const figures = $derived(
    ['sessionGain', ...(session.costEx > 0 ? ['sessionNet'] : []), 'maps', 'sessionTime', 'perMap', 'perHour', ...(session.total.expMaps ? ['sessionExp'] : []), ...(session.total.goldMaps ? ['sessionGold'] : [])]
      .map((key) => ({ key, label: fieldLabel(key, data), value: fieldValue(key, data, data.farm.at) })),
  )
  const drops = $derived((session.top ?? []).filter((one) => one.eachEx > 0 && one.count > 0).slice(0, 6))
  const when = $derived(
    `${new Date(session.start).toLocaleDateString(locale(), { day: 'numeric', month: 'short' })} ${clock(session.start)}–${session.end ? clock(session.end) : t('loot.sessionNow')}`,
  )
</script>

<div class="card">
  <div class="top">
    <b>{name}</b>
    <span class="when">{when}{#if other}&nbsp;· <span lang="en">{session.league}</span>{/if}</span>
    <span class="grow"></span>
    {#if gone}
      <small>{t('notes.copy')}</small>
    {:else if !other}
      <button class="open" onclick={onopen}>{t('notes.openSession')}</button>
    {/if}
    <button class="x" title={t('notes.unlink')} aria-label={t('notes.unlink')} onclick={onremove}>×</button>
  </div>
  <dl>
    {#each figures as one (one.key)}
      <div class:main={one.key === 'sessionGain' || one.key === 'sessionNet'}><dt>{one.label}</dt><dd class="num">{one.value}</dd></div>
    {/each}
  </dl>
  {#if drops.length}
    <ul lang="en">
      {#each drops as one (one.name)}<li><span class="num">{one.count}×</span> {one.name} <i class="num">{money(one.eachEx * one.count, session.divineEx)}</i></li>{/each}
    </ul>
  {/if}
</div>

<style>
  .card {
    flex: none;
    padding: 7px 0 9px 10px;
    border: 1px solid var(--line);
    border-left: 2px solid var(--gold-dim);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .top {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .top b {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .when,
  small {
    flex: none;
    font-size: 11.5px;
    color: var(--muted);
  }
  .grow {
    flex: 1;
  }
  .open {
    flex: none;
    padding: 0;
    border: 0;
    background: none;
    font-size: 12px;
    color: var(--gold);
  }
  .open:hover {
    color: var(--gold-bright);
  }
  .x {
    flex: none;
    width: 28px;
    padding: 0;
    border: 0;
    background: transparent;
    font-size: 15px;
    line-height: 1;
    color: var(--muted);
  }
  .x:hover {
    color: var(--text);
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 6px 10px 0 0;
  }
  dt {
    font-size: 11px;
    color: var(--muted);
  }
  dd {
    margin: 0;
    color: var(--text);
  }
  .main dd {
    font-weight: 600;
    color: var(--gold-bright);
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    margin: 7px 10px 0 0;
    padding: 0;
    list-style: none;
    font-size: 12px;
    color: var(--text-2);
  }
  li .num {
    color: var(--muted);
  }
  i {
    font-style: normal;
  }
</style>
