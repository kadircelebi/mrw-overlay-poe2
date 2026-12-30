<script lang="ts">
  // The last seven days of an item's price as a small line: the change over
  // the week and what the item cost at its start. Pointing at a day shows
  // that day's price and change instead.
  import type { CurrencyTrend } from '../../bindings/poe2filter/internal/overlay/models'
  import { locale, t } from './i18n.svelte'
  import { rateAmount } from './rateSheet'
  import { changeText, nearest, trendDate, trendPoints, type TrendPoint } from './trend'

  let { trend, generatedAt }: { trend: CurrencyTrend; generatedAt: string } = $props()

  const W = 108
  const H = 26

  const points = $derived(trendPoints(trend.price, W, H, 4))
  let picked = $state<number | null>(null)
  const last = $derived(points.at(-1))
  const over = $derived(points.find((p) => p.day === picked))
  const shown = $derived(over ?? last)

  // "26 Dec: 3.31 div"; the start of the week reads "7 days ago: 3.26 div".
  function priceOn(p: TrendPoint, dated: boolean): string {
    const price = `${rateAmount(p.price)} ${trend.in}`
    const back = (trend.price?.length ?? 0) - 1 - p.day
    const date = dated || p.day > 0 ? trendDate(generatedAt, back) : null
    if (!date) return t('ov.cc.trendWas', price)
    return `${date.toLocaleDateString(locale(), { day: 'numeric', month: 'short', timeZone: 'UTC' })}: ${price}`
  }

  function point(event: PointerEvent) {
    const box = (event.currentTarget as Element).getBoundingClientRect()
    picked = nearest(points, ((event.clientX - box.left) / box.width) * W)?.day ?? null
  }
</script>

{#if last && shown}
  <div class="trend" title={t('ov.cc.trendTitle')}>
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="{changeText(last.change)}, {priceOn(points[0], false)}"
      onpointermove={point} onpointerleave={() => (picked = null)}>
      <rect width={W} height={H} fill="transparent" />
      <polyline points={points.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')} />
      <circle cx={shown.x} cy={shown.y} r="3" />
    </svg>
    <b><i class:up={shown.change > 0} class:down={shown.change < 0}>{shown.change > 0 ? '▲' : shown.change < 0 ? '▼' : ''}</i>{changeText(shown.change)}</b>
    <small class:over>{over ? priceOn(over, true) : priceOn(points[0], false)}</small>
  </div>
{/if}

<style>
  .trend { display: grid; justify-items: end; gap: 1px; color: var(--muted); font-size: 10px; line-height: 1.25; }
  svg { display: block; width: 108px; height: 26px; overflow: visible; }
  polyline { fill: none; stroke: var(--gold); stroke-width: 1.6; stroke-linejoin: round; stroke-linecap: round; }
  circle { fill: var(--gold-bright); stroke: var(--ui-item-bg,#0b0c0d); stroke-width: 1.5; }
  b { color: var(--gold-bright); font-size: 11px; font-variant-numeric: tabular-nums; }
  i { margin-right: 3px; font-size: 8px; font-style: normal; }
  .up { color: var(--ui-ok,#8fd18a); }
  .down { color: var(--ui-bad,#df8179); }
  small { font-size: 10px; white-space: nowrap; font-variant-numeric: tabular-nums; }
  small.over { color: var(--gold-bright); }
</style>
