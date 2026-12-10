<script lang="ts">
  // Tidy up (#635), a panel of the account's Check page: the clones of the
  // account that live outside its folder, each with its current path → its
  // place in the account folder. A clone that cannot move says why and
  // cannot be chosen. After Move the panel lists the clones that moved,
  // then the ones that did not and why, until I close it.
  import { slide } from 'svelte/transition';
  import { get } from 'svelte/store';
  import UIIcon from '../../UIIcon.svelte';
  import { bridgeFor } from '../../bridge';
  import { activeSession } from '../../stores';
  import { t } from '../../i18n';
  import { ro } from '../../ro';
  import type { CloneTidyDTO, FolderCode } from '../../types';

  export let accountKey: string;
  // Narrows the list to these clones ("source/repo"); empty lists them all.
  export let repos: string[] = [];
  export let reloadFromDisk: () => Promise<void>;
  export let onClose: () => void;
  // Busy while Move runs, so the page keeps the panel open.
  export let busy = false;

  const session = get(activeSession);
  let rows: CloneTidyDTO[] = [];
  let loading = true;
  let error = '';
  let selected = new Set<string>();
  // What Move did to each clone it ran: '' moved, else a folder code.
  // null until Move answers.
  let results: Record<string, string> | null = null;

  const ref = (row: CloneTidyDTO) => `${row.source}/${row.repo}`;

  // Each reason with its literal catalog key.
  const reasonKey: Record<FolderCode | 'notSelected', string> = {
    exists: 'tidy.reason.exists',
    otherVolume: 'tidy.reason.otherVolume',
    unavailable: 'tidy.reason.unavailable',
    inUse: 'tidy.reason.inUse',
    failed: 'tidy.result.failed',
    worktrees: 'tidy.result.worktrees',
    notSelected: 'tidy.reason.notSelected',
  };
  const reasonText = (code: string, tr: (key: string) => string) =>
    tr(reasonKey[code as FolderCode | 'notSelected'] ?? 'tidy.result.failed');

  async function load() {
    try {
      const plan = await bridgeFor(session).cloneTidyPlan(accountKey, repos);
      rows = plan;
      selected = new Set(plan.filter((r) => !r.reason).map(ref));
    } catch (e: any) {
      error = e?.message || String(e);
    } finally {
      loading = false;
    }
  }
  void load();

  function toggle(row: CloneTidyDTO) {
    const key = ref(row);
    if (selected.has(key)) selected.delete(key);
    else selected.add(key);
    selected = selected;
  }

  $: chosen = rows.filter((r) => !r.reason && selected.has(ref(r))).map(ref);

  // After Move: the clones that moved (a 'worktrees' code moved too), then
  // the rest with why each stayed.
  const hasMoved = (code: string | undefined) => code === '' || code === 'worktrees';
  $: moved = results ? rows.filter((r) => hasMoved(results?.[ref(r)])) : [];
  $: stayed = results
    ? rows.filter((r) => !hasMoved(results?.[ref(r)])).map((r) => ({ row: r, why: results?.[ref(r)] ?? r.reason ?? 'notSelected' }))
    : [];

  async function move() {
    if (busy || chosen.length === 0) return;
    busy = true;
    error = '';
    try {
      const done = await bridgeFor(session).tidyClones(accountKey, chosen);
      const next: Record<string, string> = {};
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

<section class="tidy" data-tidy aria-labelledby="tidy-title" transition:slide={{ duration: 160 }}>
  <h4 class="tidy-title" id="tidy-title" data-tidy-title>{$t(results ? (moved.length > 0 ? 'tidy.done.title' : 'tidy.done.none') : 'tidy.title')}</h4>
  {#if loading}
    <p class="tidy-text">{$t('tidy.loading')}</p>
  {:else if results}
    {#if moved.length > 0}
      <p class="tidy-note" data-tidy-note><UIIcon name="warning" inline /> {$t('tidy.done.note')}</p>
      <ul class="tidy-rows" data-tidy-moved>
        {#each moved as row (ref(row))}
          <li class="tidy-row" data-tidy-row={ref(row)}>
            <span class="tidy-mark ok"><UIIcon name="check" size={16} inline /></span>
            <div class="tidy-paths">
              <span class="tidy-name">{row.repo}</span>
              <code class="tidy-path" title={row.from}><bdi dir="ltr">{row.from}</bdi></code>
              <div class="tidy-next"><span class="tidy-arrow">→</span><code class="tidy-path tidy-dest" title={row.to}><bdi dir="ltr">{row.to}</bdi></code></div>
              {#if results[ref(row)] === 'worktrees'}
                <span class="tidy-warn" data-tidy-result="worktrees">{$t('tidy.result.worktrees')}</span>
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    {#if stayed.length > 0}
      <p class="tidy-heading" data-tidy-stayed>{$t('tidy.done.notMoved')}</p>
      <ul class="tidy-rows">
        {#each stayed as { row, why } (ref(row))}
          <li class="tidy-row" data-tidy-row={ref(row)}>
            <div class="tidy-paths">
              <span class="tidy-name">{row.repo}</span>
              <code class="tidy-path" title={row.from}><bdi dir="ltr">{row.from}</bdi></code>
              <span class={why === 'notSelected' ? 'tidy-muted' : 'tidy-bad'} data-tidy-result={why}>{reasonText(why, $t)}</span>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {:else if rows.length === 0 && !error}
    <p class="tidy-text" data-tidy-empty>{$t('tidy.empty')}</p>
  {:else}
    <p class="tidy-text">{$t('tidy.intro')}</p>
    <p class="tidy-note" data-tidy-note><UIIcon name="warning" inline /> {$t('tidy.note')}</p>
    <ul class="tidy-rows">
      {#each rows as row (ref(row))}
        {@const key = ref(row)}
        <li class="tidy-row" data-tidy-row={key} class:blocked={!!row.reason}>
          <input type="checkbox" checked={!row.reason && selected.has(key)} disabled={!!row.reason || busy}
            on:change={() => toggle(row)} aria-label={row.repo} />
          <div class="tidy-paths">
            <span class="tidy-name">{row.repo}</span>
            <code class="tidy-path" title={row.from}><bdi dir="ltr">{row.from}</bdi></code>
            <div class="tidy-next"><span class="tidy-arrow">→</span><code class="tidy-path" title={row.to}><bdi dir="ltr">{row.to}</bdi></code></div>
            {#if row.reason}
              <span class="tidy-bad" data-tidy-reason={row.reason}>{reasonText(row.reason, $t)}</span>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="tidy-bad">{error}</p>{/if}
  <div class="tidy-foot">
    <button class="btn-cancel" data-tidy-close on:click={onClose} disabled={busy}>{$t(results || rows.length === 0 ? 'common.close' : 'common.cancel')}</button>
    {#if !results && rows.length > 0}
      <button use:ro={'tidyClones'} class="btn-add" data-tidy-move on:click={move} disabled={busy || chosen.length === 0}>{$t('tidy.move')}</button>
    {/if}
  </div>
</section>

<style>
  .tidy { margin: 2px 0 4px 22px; padding: 10px 14px; border: 1px solid var(--border-hover); border-left: 3px solid var(--state-attention); border-radius: 8px; background: var(--bg-card); }
  .tidy-title { margin: 0 0 8px; font-size: 13px; font-weight: 600; color: var(--text-primary); }
  .tidy-text { font-size: 13px; color: var(--text-secondary); margin: 0 0 8px; line-height: 1.5; }
  .tidy-note { background: var(--acct-warn-bg); border-radius: 6px; padding: 8px 10px; font-size: 12px; margin: 0 0 10px; line-height: 1.5; }
  .tidy-rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .tidy-row { display: flex; gap: 8px; align-items: flex-start; min-width: 0; }
  .tidy-row input { margin-top: 3px; flex: none; }
  /* A clone that cannot move reads dimmed, its reason included. */
  .tidy-row.blocked { opacity: 0.4; }
  .tidy-row.blocked .tidy-bad { color: var(--text-secondary); }
  .tidy-paths { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
  .tidy-name { font-size: 13px; font-weight: 600; color: var(--text-primary); }
  /* A long path keeps its end in sight: the ellipsis eats its start. */
  .tidy-path { font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; direction: rtl; text-align: left; min-width: 0; }
  .tidy-next { display: flex; gap: 6px; min-width: 0; align-items: baseline; }
  .tidy-arrow { flex: none; font-size: 12px; }
  .tidy-mark { flex: none; margin-top: 1px; }
  .tidy-mark.ok { color: var(--state-success); }
  .tidy-mark.ok :global(svg path) { stroke-width: 3.2; }
  .tidy-dest { color: var(--state-success); }
  .tidy-muted { font-size: 12px; color: var(--text-secondary); }
  .tidy-heading { font-size: 12px; font-weight: 600; color: var(--text-secondary); text-transform: uppercase; letter-spacing: 0.04em; margin: 14px 0 6px; }
  .tidy-warn { font-size: 12px; color: var(--state-attention); }
  .tidy-bad { font-size: 12px; color: var(--state-danger); }
  .tidy-foot { display: flex; justify-content: flex-end; gap: 8px; margin-top: 12px; }
</style>
