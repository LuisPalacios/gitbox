<script lang="ts">
  // Tidy up (#635): the clones of an account that live outside its folder,
  // each with its current path → its place in the account folder. A clone
  // that cannot move says why and cannot be chosen. Move reports each clone;
  // Retry runs the ones that failed again.
  import { fade, slide } from 'svelte/transition';
  import { get } from 'svelte/store';
  import UIIcon from '../UIIcon.svelte';
  import { bridgeFor } from '../bridge';
  import { activeSession } from '../stores';
  import { t } from '../i18n';
  import { ro } from '../ro';
  import { dismiss } from '../dismiss';
  import type { CloneTidyDTO, FolderCode } from '../types';

  export let reloadFromDisk: () => Promise<void>;

  let accountKey: string | null = null;
  let session = get(activeSession);
  let rows: CloneTidyDTO[] = [];
  let loading = false;
  let busy = false;
  let error = '';
  let selected = new Set<string>();
  // What the last Move did to each clone: '' moved, else a folder code.
  let results: Record<string, string> = {};

  const ref = (row: CloneTidyDTO) => `${row.source}/${row.repo}`;

  // Each reason with its literal catalog key.
  const reasonKey: Record<FolderCode, string> = {
    exists: 'tidy.reason.exists',
    otherVolume: 'tidy.reason.otherVolume',
    unavailable: 'tidy.reason.unavailable',
    inUse: 'tidy.reason.inUse',
    failed: 'tidy.result.failed',
    worktrees: 'tidy.result.worktrees',
  };
  const reasonText = (code: string, tr: (key: string) => string) =>
    tr(reasonKey[code as FolderCode] ?? 'tidy.result.failed');

  // openTidy lists the account's clones outside its folder; repos narrows
  // the list to those clones ("source/repo").
  export async function openTidy(key: string, repos: string[] = []) {
    session = get(activeSession);
    accountKey = key;
    rows = [];
    results = {};
    error = '';
    selected = new Set();
    loading = true;
    try {
      const plan = await bridgeFor(session).cloneTidyPlan(key, repos);
      if (accountKey !== key) return;
      rows = plan;
      selected = new Set(plan.filter((r) => !r.reason).map(ref));
    } catch (e: any) {
      error = e?.message || String(e);
    } finally {
      loading = false;
    }
  }

  function close() {
    if (busy) return;
    accountKey = null;
  }

  function toggle(row: CloneTidyDTO) {
    const key = ref(row);
    if (selected.has(key)) selected.delete(key);
    else selected.add(key);
    selected = selected;
  }

  // A clone can be chosen while it has no reason to stay and has not moved.
  const movable = (row: CloneTidyDTO, done: Record<string, string>) => {
    const result = done[ref(row)];
    if (result === '' || result === 'worktrees') return false;
    return !row.reason;
  };

  $: chosen = rows.filter((r) => movable(r, results) && selected.has(ref(r))).map(ref);
  $: retrying = Object.values(results).some((code) => code !== '' && code !== 'worktrees');
  $: finished = rows.length > 0 && rows.every((r) => !movable(r, results));

  async function move() {
    if (!accountKey || busy || chosen.length === 0) return;
    const key = accountKey;
    busy = true;
    error = '';
    try {
      const done = await bridgeFor(session).tidyClones(key, chosen);
      const next = { ...results };
      for (const r of done) next[`${r.source}/${r.repo}`] = r.code ?? '';
      results = next;
      await reloadFromDisk();
    } catch (e: any) {
      error = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
</script>

{#if accountKey}
  <div class="overlay" use:dismiss={close} transition:fade={{ duration: 120 }}>
    <div class="modal modal-tidy" role="dialog" aria-modal="true" data-tidy transition:slide={{ duration: 180 }}>
      <div class="modal-head">
        <h3>{$t('tidy.title')}</h3>
        <button class="btn-x" on:click={close} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        {#if loading}
          <p class="tidy-text">{$t('tidy.loading')}</p>
        {:else if rows.length === 0 && !error}
          <p class="tidy-text" data-tidy-empty>{$t('tidy.empty')}</p>
        {:else}
          <p class="tidy-text">{$t('tidy.intro')}</p>
          <p class="tidy-note" data-tidy-note><UIIcon name="warning" inline /> {$t('tidy.note')}</p>
          <ul class="tidy-rows">
            {#each rows as row (ref(row))}
              {@const key = ref(row)}
              {@const result = results[key]}
              <li class="tidy-row" data-tidy-row={key} class:blocked={!!row.reason}>
                <input type="checkbox" checked={movable(row, results) && selected.has(key)} disabled={!movable(row, results) || busy}
                  on:change={() => toggle(row)} aria-label={row.repo} />
                <div class="tidy-paths">
                  <span class="tidy-name">{row.repo}</span>
                  <code class="tidy-path" title={row.from}><bdi dir="ltr">{row.from}</bdi></code>
                  <div class="tidy-next"><span class="tidy-arrow">→</span><code class="tidy-path" title={row.to}><bdi dir="ltr">{row.to}</bdi></code></div>
                  {#if result === ''}
                    <span class="tidy-ok" data-tidy-result="moved">{$t('tidy.result.moved')}</span>
                  {:else if result !== undefined}
                    <span class={result === 'worktrees' ? 'tidy-warn' : 'tidy-bad'} data-tidy-result={result}>{reasonText(result, $t)}</span>
                  {:else if row.reason}
                    <span class="tidy-bad" data-tidy-reason={row.reason}>{reasonText(row.reason, $t)}</span>
                  {/if}
                </div>
              </li>
            {/each}
          </ul>
        {/if}
        {#if error}<p class="tidy-bad">{error}</p>{/if}
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" on:click={close} disabled={busy}>{$t(finished || rows.length === 0 ? 'common.close' : 'common.cancel')}</button>
        {#if !finished && rows.length > 0}
          <button use:ro={'tidyClones'} class="btn-add" data-tidy-move on:click={move} disabled={busy || chosen.length === 0}>
            {$t(retrying ? 'tidy.retry' : 'tidy.move')}
          </button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .modal-tidy { width: 560px; max-width: calc(100vw - 32px); }
  .tidy-text { font-size: 13px; color: var(--text-secondary); margin: 0 0 8px; line-height: 1.5; }
  .tidy-note { background: var(--acct-warn-bg); border-radius: 6px; padding: 8px 10px; font-size: 12px; margin: 0 0 10px; line-height: 1.5; }
  .tidy-rows { list-style: none; margin: 0; padding: 0; max-height: 50vh; overflow-y: auto; display: flex; flex-direction: column; gap: 8px; }
  .tidy-row { display: flex; gap: 8px; align-items: flex-start; min-width: 0; }
  .tidy-row input { margin-top: 3px; flex: none; }
  .tidy-row.blocked .tidy-name { color: var(--text-muted); }
  .tidy-paths { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
  .tidy-name { font-size: 13px; font-weight: 600; color: var(--text-primary); }
  /* A long path keeps its end in sight: the ellipsis eats its start. */
  .tidy-path { font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; direction: rtl; text-align: left; min-width: 0; }
  .tidy-next { display: flex; gap: 6px; min-width: 0; align-items: baseline; }
  .tidy-arrow { flex: none; font-size: 12px; }
  .tidy-ok { font-size: 12px; color: var(--state-success); }
  .tidy-warn { font-size: 12px; color: var(--state-attention); }
  .tidy-bad { font-size: 12px; color: var(--state-danger); }
</style>
