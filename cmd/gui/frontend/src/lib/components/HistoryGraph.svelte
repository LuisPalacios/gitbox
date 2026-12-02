<script lang="ts">
  // The History tab (#548): the clone's history as a calm vertical graph,
  // read-only. Go reads and lays out one page at a time (GetRepoGraph); I
  // draw only the rows in view, so thousands of loaded rows scroll smoothly.
  import { onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { bridgeFor } from '../bridge';
  import { activeSession, themeStore } from '../stores';
  import { t, languageStore } from '../i18n';
  import { statusColor } from '../status';
  import { gitTerms } from '../gitterms';
  import { caughtIssue, errorInfo } from '../explain';
  import type { ErrorActions, ErrorInfo } from '../explain';
  import {
    ROW_HEIGHT, GIT_TERMS, commitCount, lanes, laneWidth, nextStep, pageRows, pills, rowPaths, shortHash, visibleRange,
  } from '../graph';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import HistoryPanel from './HistoryPanel.svelte';
  import type { GraphRow, RepoGraph, RepoState } from '../types';

  export let source: string;
  export let repo: string;
  export let state: RepoState;
  export let variant: 'inline' | 'page' = 'inline';
  export let accountKey: string | undefined = undefined;
  export let actions: ErrorActions = {};

  // The graph belongs to the session that opened it: a read that ends after
  // the window shows another tab still lands here.
  const own = bridgeFor(get(activeSession));

  let rows: GraphRow[] = [];
  let graph: RepoGraph | null = null;
  let problem: ErrorInfo | null = null;
  let loading = false;
  let loadingOlder = false;
  let request = 0;
  onDestroy(() => { request++; });

  $: unsaved = (state.modified || 0) + (state.untracked || 0) > 0;
  // A new status (a fetch, a save made elsewhere, a branch switch) reads the
  // graph again from its newest commit.
  $: signature = [source, repo, state.status, state.ahead, state.behind, state.branch ?? '', unsaved].join('|');
  $: void reload(signature);

  async function reload(_signature: string) {
    const id = ++request;
    loading = true;
    try {
      const page = await own.getRepoGraph(source, repo, 0, unsaved);
      if (id !== request) return;
      apply(page, []);
    } catch (e) {
      if (id === request) { rows = []; graph = null; problem = caughtIssue(e); }
    } finally {
      if (id === request) loading = false;
    }
  }

  async function loadOlder() {
    const id = request;
    loadingOlder = true;
    try {
      const page = await own.getRepoGraph(source, repo, commitCount(rows), unsaved);
      if (id !== request) return;
      apply(page, rows);
    } catch (e) {
      if (id === request) problem = caughtIssue(e);
    } finally {
      if (id === request) loadingOlder = false;
    }
  }

  function apply(page: RepoGraph, before: GraphRow[]) {
    problem = page.error || page.problem ? errorInfo(page.problem, page.error) : null;
    graph = page;
    rows = problem ? before : [...before, ...pageRows(page)];
  }

  // ── Virtual list ──
  let scrollTop = 0;
  let viewHeight = 0;
  let frame = 0;
  function onScroll(event: Event) {
    const target = event.currentTarget as HTMLElement;
    if (frame) return;
    frame = requestAnimationFrame(() => { frame = 0; scrollTop = target.scrollTop; viewHeight = target.clientHeight; });
  }
  // measure follows the list's height where the platform can watch it.
  function measure(node: HTMLElement) {
    viewHeight = node.clientHeight;
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => { viewHeight = node.clientHeight; });
    observer?.observe(node);
    return { destroy: () => observer?.disconnect() };
  }
  onDestroy(() => { if (frame) cancelAnimationFrame(frame); });
  // jsdom and a first paint report no height: render a screenful anyway.
  $: [start, end] = visibleRange(scrollTop, viewHeight || 640, rows.length);
  $: shown = rows.slice(start, end);

  // ── Drawing ──
  $: laneCount = lanes(rows);
  $: lw = laneWidth(laneCount);
  $: gutter = laneCount * lw + 6;
  $: dark = $themeStore !== 'light';
  $: accent = dark ? '#67d4ec' : '#0e7490';
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: step = nextStep(state, graph);
  $: dateFormat = new Intl.DateTimeFormat($languageStore, { year: 'numeric', month: 'short', day: 'numeric' });

  function nodeTitle(row: GraphRow): string {
    if (row.unsaved) return $t('history.unsaved');
    if (row.head) return $t('history.youAreHere');
    if (row.unpublished) return $t('history.unpublished');
    if (row.incoming) return $t('history.incoming');
    return '';
  }

  function x(lane: number): number { return lane * lw + lw / 2; }
</script>

<div class="history" class:page={variant === 'page'}>
  <div class="history-main">
    <div class="history-toolbar">
      <label class="terms" title={$t('history.gitTermsTip')}>
        <input type="checkbox" role="switch" bind:checked={$gitTerms} />
        <span>{$t('history.gitTerms')}</span>
      </label>
    </div>
    {#if problem}
      <ErrorExplanation info={problem} {accountKey} {actions} />
    {/if}
    {#if loading && rows.length === 0}
      <p class="history-note">{$t('history.loading')}</p>
    {:else if !problem && rows.length === 0}
      <p class="history-note">{$t('history.empty')}</p>
    {/if}
    {#if rows.length > 0}
      <div class="graph-scroll" role="list" aria-label={$t('history.list')} aria-busy={loading || loadingOlder}
        on:scroll={onScroll} use:measure>
        <div class="graph-space" style="height: {rows.length * ROW_HEIGHT + (graph?.more || graph?.capped ? 48 : 0)}px">
          {#each shown as row, i (row.hash || 'unsaved')}
            {@const index = start + i}
            {@const labels = pills(row.refs)}
            <div class="graph-row" role="listitem" class:head={row.head} class:unsaved={row.unsaved} class:incoming={row.incoming}
              style="top: {index * ROW_HEIGHT}px">
              <svg class="gutter" width={gutter} height={ROW_HEIGHT} viewBox="0 0 {gutter} {ROW_HEIGHT}" aria-hidden="true">
                {#each rowPaths(row, lw, ROW_HEIGHT) as p}
                  <path d={p.d} class="lane" class:main={p.main} class:dashed={p.dashed} />
                {/each}
                {#if row.head}
                  <circle class="halo" cx={x(row.col)} cy={ROW_HEIGHT / 2} r="9" fill={accent} />
                  <circle class="node" cx={x(row.col)} cy={ROW_HEIGHT / 2} r="5" fill={accent} />
                {:else if row.unsaved}
                  <circle class="node ring dashed" cx={x(row.col)} cy={ROW_HEIGHT / 2} r="5" stroke={sc('dirty')} />
                {:else if row.unpublished}
                  <circle class="node ring" cx={x(row.col)} cy={ROW_HEIGHT / 2} r="4.5" stroke={sc('ahead')} />
                {:else if row.incoming}
                  <circle class="node ring dashed" cx={x(row.col)} cy={ROW_HEIGHT / 2} r="4.5" stroke={sc('behind')} />
                {:else}
                  <circle class="node plain" class:main={row.main} cx={x(row.col)} cy={ROW_HEIGHT / 2} r="3.5" />
                {/if}
                {#if nodeTitle(row)}<title>{nodeTitle(row)}</title>{/if}
              </svg>
              <div class="row-text">
                <div class="row-line">
                  {#if row.unsaved}
                    <span class="subject unsaved-label" style="color: {sc('dirty')}">{$t('history.unsaved')}</span>
                    {#if $gitTerms}<span class="git-term" translate="no">{GIT_TERMS.unsavedRow}</span>{/if}
                  {:else}
                    {#if row.head}
                      <span class="here" style="color: {accent}; border-color: {accent}">{$t('history.youAreHere')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.head}</span>{/if}</span>
                    {/if}
                    {#each labels as pill (pill.name)}
                      <span class="pill" class:remote={pill.remote} class:current={pill.current} translate="no"
                        title={pill.cloud ? $t('history.cloudTip', { name: graph?.upstream ?? pill.name }) : pill.remote ? $t('history.remoteTip') : $t('history.branchTip')}>
                        {#if pill.cloud}
                          <svg class="cloud" viewBox="0 0 16 11" aria-hidden="true"><path d="M4.5 10h7.3a3.2 3.2 0 0 0 .4-6.4A4.3 4.3 0 0 0 4 4.4 2.8 2.8 0 0 0 4.5 10z" /></svg>
                        {/if}
                        {pill.name}
                      </span>
                    {/each}
                    <span class="subject" translate="no">{row.subject}</span>
                  {/if}
                </div>
                <div class="row-meta">
                  {#if row.unsaved}
                    <span>{$t('history.unsavedCount', { n: (state.modified || 0) + (state.untracked || 0) })}</span>
                  {:else}
                    {#if row.unpublished && !row.head}<span style="color: {sc('ahead')}">{$t('history.unpublished')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.unpublishedRow}</span>{/if}</span>{/if}
                    {#if row.incoming}<span style="color: {sc('behind')}">{$t('history.incoming')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.incomingRow}</span>{/if}</span>{/if}
                    <span class="author" translate="no">{row.author}</span>
                    <span class="date">{dateFormat.format(new Date(row.time * 1000))}</span>
                    {#if $gitTerms}<span class="hash" translate="no">{shortHash(row.hash)}</span>{/if}
                  {/if}
                </div>
              </div>
            </div>
          {/each}
          {#if graph?.more || graph?.capped}
            <div class="graph-foot" style="top: {rows.length * ROW_HEIGHT}px">
              {#if graph?.more}
                <button type="button" class="older" on:click={loadOlder} disabled={loadingOlder}>
                  {loadingOlder ? $t('history.loadingOlder') : $t('history.loadOlder')}
                </button>
              {:else}
                <span class="history-note">{$t('history.capped', { n: commitCount(rows) })}</span>
              {/if}
            </div>
          {/if}
        </div>
      </div>
    {/if}
  </div>
  <HistoryPanel {step} />
</div>

<style>
  .history {
    container: history / inline-size;
    display: grid; grid-template-columns: minmax(0, 1fr) 260px; gap: 16px; align-items: start; min-width: 0;
  }
  @container history (max-width: 640px) {
    .history { grid-template-columns: minmax(0, 1fr); }
    .history > :global(.history-panel) { order: -1; }
  }
  .history-main { min-width: 0; }
  .history-toolbar { display: flex; justify-content: flex-end; margin-bottom: 4px; }
  .terms { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-secondary); cursor: pointer; }
  .history-note { margin: 8px 0; font-size: 12px; color: var(--text-muted); }

  .graph-scroll { position: relative; overflow-y: auto; height: 320px; border-radius: 8px; }
  .page .graph-scroll { height: max(320px, calc(100vh - 260px)); }
  .graph-space { position: relative; }
  .graph-row {
    position: absolute; left: 0; right: 0; height: 44px; display: flex; align-items: stretch; gap: 8px;
    border-radius: 8px; padding-right: 8px; box-sizing: border-box;
  }
  .graph-row:hover { background: var(--bg-row-hover); }
  .gutter { flex: none; display: block; overflow: visible; }
  .lane { fill: none; stroke: var(--text-dim); stroke-width: 1.8; stroke-linecap: round; }
  .lane.main { stroke: var(--text-secondary); }
  .lane.dashed { stroke-dasharray: 3 3; }
  .node { transition: fill 160ms ease, stroke 160ms ease, opacity 160ms ease; }
  .node.plain { fill: var(--text-dim); }
  .node.plain.main { fill: var(--text-secondary); }
  .node.ring { fill: var(--bg-base); stroke-width: 2; }
  .node.ring.dashed { stroke-dasharray: 2 2; }
  .halo { opacity: 0.18; animation: halo-in 260ms ease-out; transform-origin: center; transform-box: fill-box; }
  @keyframes halo-in { from { opacity: 0; transform: scale(0.6); } to { opacity: 0.18; transform: scale(1); } }
  @keyframes halo-fade { from { opacity: 0; } to { opacity: 0.18; } }
  @media (prefers-reduced-motion: reduce) {
    .node { transition: opacity 120ms ease; }
    .halo { animation: halo-fade 120ms ease; }
  }

  .row-text { flex: 1; min-width: 0; display: flex; flex-direction: column; justify-content: center; gap: 2px; }
  .row-line { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .subject { font-size: 13.5px; font-weight: 500; color: var(--text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .incoming .subject { color: var(--text-secondary); }
  .row-meta { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; }
  .author { overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .hash, .git-term, .pill { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; }
  .hash { font-size: 11px; color: var(--text-dim); }
  .git-term { font-size: 11px; color: var(--text-muted); }
  .git-term.inline { margin-left: 5px; }
  .pill {
    flex: none; display: inline-flex; align-items: center; gap: 4px; max-width: 14rem; overflow: hidden; text-overflow: ellipsis;
    white-space: nowrap; font-size: 11px; line-height: 16px; padding: 0 7px; border-radius: 999px;
    background: var(--bg-hover); color: var(--text-secondary); border: 1px solid transparent;
  }
  .pill.current { color: var(--text-primary); font-weight: 600; }
  .pill.remote { background: transparent; border-color: var(--border); color: var(--text-muted); }
  .cloud { width: 13px; height: 9px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.4; }
  .here {
    flex: none; display: inline-flex; align-items: center; font-size: 11px; font-weight: 600; line-height: 16px;
    padding: 0 7px; border-radius: 999px; border: 1px solid;
  }
  .unsaved-label { font-weight: 600; }

  .graph-foot { position: absolute; left: 0; right: 0; height: 48px; display: flex; align-items: center; justify-content: center; }
  .older {
    font: inherit; font-size: 12px; padding: 5px 12px; border-radius: 10px; border: 1px solid var(--border);
    background: var(--bg-card); color: var(--text-secondary); cursor: pointer;
  }
  .older:hover:not(:disabled) { color: var(--text-primary); border-color: var(--border-hover); }
  .older:disabled { cursor: default; opacity: 0.7; }
</style>
