<script lang="ts">
  import { t } from './i18n.svelte'
  import type { State as AppUpdateState } from '../../bindings/poe2filter/internal/appupdate/models'

  // The application-update card on the Settings > Updates page. All state and
  // error handling live in App; the panel only renders a state it receives and
  // calls back into, which keeps the update flow out of App's body.
  let {
    update,
    actionError,
    onCheck,
    onDownload,
    onInstall,
    onOpenPage,
  }: {
    update: AppUpdateState | null
    actionError: string
    onCheck: () => Promise<void>
    onDownload: () => Promise<void>
    onInstall: () => Promise<void>
    onOpenPage: () => Promise<void>
  } = $props()

  // Statuses in which a background operation makes the Check button meaningless.
  const busy = $derived(update?.status === 'checking' || update?.status === 'downloading' || update?.status === 'installing')
</script>

{#if update?.status !== 'disabled'}
  <section class="card">
    <h2>{t('appUpdate.title')}</h2>
    <p class="desc">{t('appUpdate.desc')}</p>
    {#if update?.status === 'checking'}
      <p class="desc hint">{t('appUpdate.checking')}</p>
    {:else if update?.status === 'downloading'}
      <p class="desc hint">{t('appUpdate.downloading', update.progress ?? 0)}</p>
    {:else if update?.status === 'available'}
      <p class="notice">{t('appUpdate.available', update.latestVersion ?? '')}</p>
      {#if !update.canInstall}<p class="desc warn">{t('appUpdate.noPermission')}</p>{/if}
    {:else if update?.status === 'ready'}
      <p class="notice">{t('appUpdate.ready', update.latestVersion ?? '')}</p>
      <p class="desc hint">{t('appUpdate.installNote')}</p>
    {:else if update?.status === 'up_to_date'}
      <p class="desc hint">{t('appUpdate.upToDate', update.currentVersion)}</p>
    {:else if update?.status === 'error'}
      <p class="error">{t('appUpdate.error')} {update.error}</p>
    {/if}
    {#if update?.error && update.status !== 'error'}
      <p class="error">{t('appUpdate.error')} {update.error}</p>
    {/if}
    {#if actionError}<p class="error">{actionError}</p>{/if}
    <div class="presets top-gap">
      {#if update?.status === 'available' && update.canInstall}
        <button type="button" onclick={onDownload}>{t('appUpdate.download')}</button>
      {/if}
      {#if update?.status === 'ready'}
        <button type="button" class="primary" onclick={onInstall}>{t('appUpdate.install')}</button>
      {/if}
      {#if update?.releaseUrl}
        <button type="button" onclick={onOpenPage}>{t('appUpdate.release')}</button>
      {/if}
      {#if !busy}
        <button type="button" onclick={onCheck}>{t('appUpdate.check')}</button>
      {/if}
    </div>
  </section>
{/if}

<style>
  /* Duplicated from App's styles because Svelte scopes them; these few rules
     are the card's own vocabulary, not shared layout. */
  .card {
    background: var(--ui-tint,rgba(0, 0, 0, 0.22));
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    padding: 12px 14px;
  }
  h2 {
    margin: -12px -14px 10px;
    padding: 7px 14px 6px;
    border-bottom: 1px solid var(--line);
    background: var(--ui-tint,rgba(255, 255, 255, 0.025));
    font-family: var(--serif);
    font-weight: 600;
    font-size: 11.5px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    color: var(--gold);
  }
  .desc {
    margin: 4px 0 10px;
    color: var(--muted);
    font-size: 12px;
  }
  .desc.warn {
    color: var(--gold);
  }
  .hint {
    margin-top: 8px;
  }
  .notice {
    margin: 10px 0 0;
    padding: 7px 9px;
    border-radius: var(--radius-sm);
    background: var(--ui-tint,rgba(224, 166, 74, 0.1));
    border: 1px solid var(--ui-line-strong,rgba(224, 166, 74, 0.25));
    color: var(--warn);
    font-size: 12px;
  }
  .error {
    margin: 8px 0 0;
    color: var(--bad);
    font-size: 12px;
  }
  .top-gap {
    margin-top: 10px;
  }
  .presets {
    display: flex;
    gap: 6px;
    margin-bottom: 10px;
  }
  .presets button {
    flex: 1;
    padding: 6px 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 11.5px;
  }
  .presets button:hover:not(:disabled) {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  .primary {
    width: 100%;
    margin-top: 12px;
    padding: 9px;
    border: 1px solid var(--ui-line-strong,#8d7f5c);
    border-radius: var(--radius-sm);
    background: linear-gradient(180deg, var(--ui-surface-3,#2c333b), var(--ui-surface-2,#191d22));
    box-shadow: inset 0 0 0 1px var(--ui-shadow,#000);
    color: var(--gold-bright);
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    transition: filter 0.12s;
  }
  .primary:hover:not(:disabled) {
    filter: brightness(1.25);
  }
</style>