<script lang="ts">
  // The Sessions panel (#386): only with the hidden --multi-session flag,
  // until the tab bar replaces it (#387). It lists the window's default
  // session and the sessions opened beside it, each with what its own
  // controller says, opens a configured remote host as another session and
  // closes or reopens its tab. The shell keeps showing the default session.
  import { onDestroy, onMount } from 'svelte';
  import { bridge } from '../bridge';
  import type { SessionInfo } from '../bridge';
  import { t } from '../i18n';
  import { errorText } from '../notices';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';
  import type { SessionRegistry } from '../session/registry';
  import SessionsRow from './SessionsRow.svelte';

  export let registry: SessionRegistry;
  export let defaultInfo: SessionInfo;
  export let defaultStores: StoreBundle;
  export let defaultController: SessionController;

  const sessions = registry.sessions;
  let expanded = true;
  let aliases: string[] = [];
  let pick = '';
  let busy = false;
  let error = '';

  $: openIDs = new Set([defaultInfo.id, ...$sessions.map((s) => s.info.id)]);
  $: choices = aliases.filter((alias) => !openIDs.has(`remote:${alias}`));
  $: if (pick && !choices.includes(pick)) pick = '';

  async function loadAliases() {
    try { aliases = (await bridge.listRemotes()).remotes.map((r) => r.alias); } catch { aliases = []; }
  }

  async function open(id: string) {
    busy = true;
    error = '';
    try {
      await registry.open(id);
      pick = '';
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = false;
    }
  }

  // A closed tab ends in Go after its lifetime; following Go's list now
  // and then stops its controller here too.
  const timer = setInterval(() => { void registry.sync().catch(() => {}); }, 30_000);
  onMount(loadAliases);
  onDestroy(() => clearInterval(timer));
</script>

<aside class="sessions-panel" aria-label={$t('sessions.title')}>
  <button type="button" class="title" aria-expanded={expanded} on:click={() => { expanded = !expanded; if (expanded) void loadAliases(); }}>
    {$t('sessions.title')} ({1 + $sessions.length})
  </button>
  {#if expanded}
    <ul>
      <SessionsRow info={defaultInfo} stores={defaultStores} controller={defaultController} pinned />
      {#each $sessions as s (s.info.id)}
        <SessionsRow info={s.info} stores={s.stores} controller={s.controller}
          onClose={() => registry.close(s.info.id)} onReopen={async () => { await registry.open(s.info.id); }} />
      {/each}
    </ul>
    <form class="open" on:submit|preventDefault={() => pick && open(`remote:${pick}`)}>
      <select bind:value={pick} disabled={busy || choices.length === 0} aria-label={$t('sessions.pick')}>
        <option value="">{choices.length ? $t('sessions.pick') : $t('sessions.none')}</option>
        {#each choices as alias (alias)}<option value={alias}>{alias}</option>{/each}
      </select>
      <button type="submit" disabled={busy || !pick}>{$t('sessions.open')}</button>
    </form>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  {/if}
</aside>

<style>
  .sessions-panel {
    position: fixed; right: 12px; bottom: 40px; z-index: 50; width: 280px; max-height: 60vh; overflow: auto;
    background: var(--bg-card); border: 1px dashed var(--border-hover); border-radius: 6px;
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.35); padding: 8px 10px; color: var(--text-primary);
  }
  .title {
    background: none; border: none; color: var(--text-secondary); cursor: pointer; font-size: 11px;
    font-weight: 600; letter-spacing: 0.04em; padding: 0; text-transform: uppercase;
  }
  ul { margin: 6px 0 0; padding: 0; }
  .open { display: flex; gap: 6px; margin-top: 8px; }
  .open select { flex: 1; font-size: 11px; }
  .open button { font-size: 11px; }
  .error { color: #f87171; font-size: 11px; margin: 4px 0 0; }
</style>
