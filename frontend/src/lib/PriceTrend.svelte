<script lang="ts">
  // The last seven days of an item's price as a small line. What it cost at
  // the start stands under the left end, the change since under the right one,
  // and a dashed line keeps the starting price in sight. Pointing at a day
  // shows that day's price and change instead.
  import type { CurrencyTrend } from '../../bindings/poe2filter/internal/overlay/models'
  import { locale, t } from './i18n.svelte'
  import { rateAmount } from './rateSheet'
  import { changeText, nearest, trendDate, trendPoints, type TrendPoint } from './trend'

  let { trend, generatedAt }: { trend: CurrencyTrend; generatedAt: string } = $props()

  const W = 120
  const H = 26

  const points = $derived(trendPoints(trend.price, W, H, 4))
  let picked = $state<number | null>(null)
  const first = $derived(points[0])
  const last = $derived(points.at(-1))
  const over = $derived(points.find((p) => p.day === picked))

  const price = (p: TrendPoint) => `${rateAmount(p.price)} ${trend.in}`

  function date(p: TrendPoint): string {
    const day = trendDate(generatedAt, (trend.price?.length ?? 0) - 1 - p.day)
    return day?.toLocaleDateString(locale(), { day: 'numeric', month: 'short', timeZone: 'UTC' }) ?? ''
  }

  // The ends are named, not dated, unless the item was not traded on them.
  const startName = $derived(first?.day === 0 ? t('ov.cc.trendStart') : first ? date(first) : '')
  const endName = $derived(last && last.day === (trend.price?.length ?? 0) - 1 ? t('ov.cc.trendToday') : last ? date(last) : '')

  function point(event: PointerEvent) {
    const box = (event.currentTarget as Element).getBoundingClientRect()
    picked = nearest(points, ((event.clientX - box.left) / box.width) * W)?.day ?? null
  }
</script>

{#snippet change(p: TrendPoint)}
  <i class:up={p.change > 0} class:down={p.change < 0}>{p.change > 0 ? '▲' : p.change < 0 ? '▼' : ''}</i>{changeText(p.change)}
{/snippet}

{#if first && last}
  {@const dot = over ?? last}
  <div class="trend" title={t('ov.cc.trendTitle')}>
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="{startName}: {price(first)}, {endName}: {changeText(last.change)}"
      onpointermove={point} onpointerleave={() => (picked = null)}>
      <rect width={W} height={H} fill="transparent" />
      <line class="start" x1={first.x} x2={W} y1={first.y} y2={first.y} />
      <polyline points={points.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')} />
      <circle class="from" cx={first.x} cy={first.y} r="2" />
      <circle cx={dot.x} cy={dot.y} r="3" />
    </svg>
    {#if over}
      <div class="day"><div><b>{price(over)}</b><b>{@render change(over)}</b></div><small>{date(over)}</small></div>
    {:else}
      <div class="ends">
        <span><b>{price(first)}</b><small>{startName}</small></span>
        <span><b>{@render change(last)}</b><small>{endName}</small></span>
      </div>
    {/if}
  </div>
{/if}

<style>
  .trend { width: 120px; color: var(--muted); font-size: 10px; line-height: 1.25; font-variant-numeric: tabular-nums; white-space: nowrap; }
  svg { display: block; width: 120px; height: 26px; margin-bottom: 2px; overflow: visible; }
  polyline { fill: none; stroke: var(--gold); stroke-width: 1.6; stroke-linejoin: round; stroke-linecap: round; }
  .start { stroke: var(--muted); stroke-width: 1; stroke-dasharray: 2 3; opacity: .6; }
  circle { fill: var(--gold-bright); stroke: var(--ui-item-bg,#0b0c0d); stroke-width: 1.5; }
  .from { fill: var(--muted); stroke: none; }
  .ends { display: flex; justify-content: space-between; gap: 4px; }
  .ends span { text-align: left; }
  .ends span:last-child { text-align: right; }
  .day { text-align: center; }
  .day div { display: flex; justify-content: center; gap: 6px; }
  b { color: var(--gold-bright); font-size: 11px; }
  i { margin-right: 2px; font-size: 8px; font-style: normal; }
  .up { color: var(--ui-ok,#8fd18a); }
  .down { color: var(--ui-bad,#df8179); }
  small { display: block; font-size: 9px; }
</style>
