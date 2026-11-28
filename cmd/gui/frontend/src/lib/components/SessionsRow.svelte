<script lang="ts">
  // One session of the Sessions panel (#386): what its own controller and
  // store bundle say, whichever session the shell shows, and the actions
  // that run on that session alone.
  import { onDestroy } from 'svelte';
  import { t } from '../i18n';
  import { errorText } from '../notices';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';

  export let info: SessionInfo;
  export let stores: StoreBundle;
  export let controller: SessionController;
  /** The process's default session: shown by the shell, never closed. */
  export let pinned = false;
  export let onClose: (() => Promise<void>) | null = null;
  export let onReopen: (() => Promise<void>) | null = null;

  $: summary = stores.summary;
  $: fetchingAll = controller.fetchingAll;
  $: lastFetchTime = controller.lastFetchTime;
  $: remoteState = controller.remoteState;
  $: state = $remoteState?.state ?? info.state;
  $: label = info.kind === 'local' ? $t('sessions.local') : info.alias;

  // changedAt is when the session's repository states last changed: a
  // session in the background that keeps refreshing keeps moving it.
  let changedAt = '';
  let changes = 0;
  const off = stores.repoStates.subscribe(() => {
    changes++;
    changedAt = new Date().toLocaleTimeString();
  });
  onDestroy(off);

  let error = '';
  async function run(action: () => Promise<unknown>) {
    error = '';
    try { await action(); } catch (e) { error = errorText(e); }
  }
</script>

<li class="session" class:closed={info.closed} data-session={info.id}>
  <div class="head">
    <strong>{label}</strong>
    <span class="state">{$t(`remote.state.${state}`)}{#if info.closed} · {$t('sessions.closed')}{/if}</span>
  </div>
  <div class="facts">
    <span data-fact="repos">{$t('sessions.repos', { n: String($summary.total) })}</span>
    {#if $fetchingAll}<span data-fact="fetching">{$t('sessions.fetching')}</span>{/if}
    {#if $lastFetchTime}<span data-fact="last-fetch">{$lastFetchTime}</span>{/if}
    <span data-fact="changed" title={$t('sessions.changesTip')}>{$t('sessions.changed', { time: changedAt, n: String(changes) })}</span>
  </div>
  <div class="actions">
    <button type="button" disabled={$fetchingAll} on:click={() => run(() => controller.runFetchAll(true))}>{$t('sessions.fetch')}</button>
    {#if !pinned && info.closed && onReopen}
      <button type="button" on:click={() => onReopen && run(onReopen)}>{$t('sessions.reopen')}</button>
    {:else if !pinned && onClose}
      <button type="button" on:click={() => onClose && run(onClose)}>{$t('sessions.close')}</button>
    {/if}
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</li>

<style>
  .session { border-top: 1px solid var(--border); padding: 8px 0; list-style: none; }
  .session.closed { opacity: 0.6; }
  .head { display: flex; justify-content: space-between; gap: 8px; font-size: 12px; }
  .state { color: var(--text-muted); }
  .facts { display: flex; flex-wrap: wrap; gap: 4px 10px; color: var(--text-secondary); font-size: 11px; margin: 4px 0; }
  .actions { display: flex; gap: 6px; }
  .actions button {
    background: var(--bg-hover); border: 1px solid var(--border); border-radius: 4px;
    color: var(--text-primary); cursor: pointer; font-size: 11px; padding: 2px 8px;
  }
  .actions button:hover:not(:disabled) { border-color: var(--border-hover); }
  .actions button:disabled { cursor: default; opacity: 0.5; }
  .error { color: #f87171; font-size: 11px; margin: 4px 0 0; }
</style>
