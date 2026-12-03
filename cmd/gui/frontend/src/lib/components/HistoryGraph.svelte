<script lang="ts">
  // The History tab (#548): the clone's history as a calm vertical graph.
  // Go reads and lays out one page at a time (GetRepoGraph); I draw only
  // the rows in view, so thousands of loaded rows scroll smoothly. A branch
  // pill or a row opens its menu (#549), built from the action registry
  // (lib/graphActions.ts); an action's outcome shows as a toast here.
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
  import GraphMenu from './GraphMenu.svelte';
  import { graphActionDef } from '../graphActions';
  import type { MenuEntry, Outcome, Toast } from '../graphActions';
  import type { Pill } from '../graph';
  import type { GraphNode, GraphRow, RepoGraph, RepoState } from '../types';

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
    if (glideFrom && !problem && before.length === 0) startGlide(glideFrom);
  }

  // ── Virtual list ──
  let scrollTop = 0;
  let viewHeight = 0;
  let frame = 0;
  function onScroll(event: Event) {
    const target = event.currentTarget as HTMLElement;
    if (menu) closeMenu(false);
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

  // ── The node menu (#549) ──
  type MenuAt = { node: GraphNode; title: string; x: number; y: number; anchor: HTMLElement | null };
  let menu: MenuAt | null = null;

  function openMenu(event: MouseEvent | KeyboardEvent, node: GraphNode, title: string) {
    event.preventDefault();
    event.stopPropagation();
    const anchor = event.currentTarget as HTMLElement | null;
    const pointer = 'clientX' in event && (event.clientX || event.clientY);
    const box = anchor?.getBoundingClientRect();
    menu = {
      node, title, anchor,
      x: pointer ? (event as MouseEvent).clientX : box?.left ?? 0,
      y: pointer ? (event as MouseEvent).clientY : (box?.bottom ?? 0) + 4,
    };
  }
  function closeMenu(refocus = true) {
    const anchor = menu?.anchor;
    menu = null;
    if (refocus && anchor?.isConnected) anchor.focus();
  }
  function pillNode(pill: Pill): GraphNode {
    return { kind: pill.remote ? 'remote' : 'local', name: pill.name, hash: '' };
  }
  function onPillKey(event: KeyboardEvent, pill: Pill) {
    if (event.key === 'ContextMenu' || (event.key === 'F10' && event.shiftKey)) openMenu(event, pillNode(pill), $t('history.menuFor', { name: pill.name }));
  }
  function onRowMenu(event: MouseEvent, row: GraphRow) {
    if (row.unsaved || !row.hash) return;
    openMenu(event, { kind: 'commit', name: '', hash: row.hash }, $t('history.menuCommit'));
  }

  // ── Running an action and its toast ──
  type Shown = Toast & { id: number; refused?: boolean };
  let toast: Shown | null = null;
  let actionProblem: ErrorInfo | null = null;
  let running = false;
  let toastTimer: ReturnType<typeof setTimeout> | undefined;
  let toastId = 0;
  const TOAST_MS = 8000;
  onDestroy(() => clearTimeout(toastTimer));

  function showToast(next: Toast, refused = false, stay = false) {
    clearTimeout(toastTimer);
    const id = ++toastId;
    toast = { ...next, id, refused };
    if (!stay) toastTimer = setTimeout(() => { if (toast?.id === id) toast = null; }, TOAST_MS);
  }
  function dismissToast() {
    clearTimeout(toastTimer);
    toast = null;
  }

  function runEntry(entry: MenuEntry, node: GraphNode) {
    const def = graphActionDef(entry.id);
    closeMenu();
    if (def) void perform(() => def.run({ bridge: own, source, repo, node, state: entry.state, t: get(t) }));
  }

  async function perform(action: () => Promise<Outcome>) {
    if (running) return;
    const from = headPlace();
    running = true;
    actionProblem = null;
    showToast({ text: get(t)('history.working') }, false, true);
    let outcome: Outcome;
    try {
      outcome = await action();
    } catch (e) {
      outcome = { failure: { problem: caughtIssue(e), error: e instanceof Error ? e.message : String(e) } };
    }
    running = false;
    if (outcome.failure) {
      dismissToast();
      actionProblem = errorInfo(outcome.failure.problem, outcome.failure.error);
    } else if (outcome.refused) {
      showToast({ text: outcome.refused }, true);
    } else if (outcome.toast) {
      glideFrom = from;
      showToast(outcome.toast);
      void reload(signature);
    } else {
      dismissToast();
    }
  }

  // ── "You are here" moves to its new row (360 ms; a fade with reduced
  // motion) ──
  type Place = { index: number; col: number };
  let glideFrom: Place | null = null;
  let glide: { id: number; from: Place; to: Place } | null = null;
  let glideTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(glideTimer));

  function headPlace(): Place | null {
    const index = rows.findIndex((r) => r.head);
    return index < 0 ? null : { index, col: rows[index].col };
  }
  function startGlide(from: Place) {
    glideFrom = null;
    const to = headPlace();
    if (!to || (to.index === from.index && to.col === from.col)) return;
    const id = (glide?.id ?? 0) + 1;
    glide = { id, from, to };
    clearTimeout(glideTimer);
    glideTimer = setTimeout(() => { if (glide?.id === id) glide = null; }, 600);
  }
</script>

<div class="history" class:page={variant === 'page'}>
  <div class="history-head">
    <HistoryPanel {step} />
    <label class="terms" title={$t('history.gitTermsTip')}>
      <input type="checkbox" role="switch" bind:checked={$gitTerms} />
      <span>{$t('history.gitTerms')}</span>
    </label>
  </div>
  <div class="history-main">
    {#if problem}
      <ErrorExplanation info={problem} {accountKey} {actions} />
    {/if}
    {#if actionProblem}
      <ErrorExplanation info={actionProblem} {accountKey} {actions} />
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
            <!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
            <div class="graph-row" role="listitem" class:head={row.head} class:unsaved={row.unsaved} class:incoming={row.incoming}
              style="top: {index * ROW_HEIGHT}px" on:contextmenu={(e) => onRowMenu(e, row)}>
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
                      <button type="button" class="pill" class:remote={pill.remote} class:current={pill.current} translate="no"
                        aria-haspopup="menu" data-branch={pill.name}
                        title={pill.cloud ? $t('history.cloudTip', { name: graph?.upstream ?? pill.name }) : pill.remote ? $t('history.remoteTip') : $t('history.branchTip')}
                        on:click={(e) => openMenu(e, pillNode(pill), $t('history.menuFor', { name: pill.name }))}
                        on:contextmenu={(e) => openMenu(e, pillNode(pill), $t('history.menuFor', { name: pill.name }))}
                        on:keydown={(e) => onPillKey(e, pill)}>
                        {#if pill.cloud}
                          <svg class="cloud" viewBox="0 0 16 11" aria-hidden="true"><path d="M4.5 10h7.3a3.2 3.2 0 0 0 .4-6.4A4.3 4.3 0 0 0 4 4.4 2.8 2.8 0 0 0 4.5 10z" /></svg>
                        {/if}
                        {pill.name}
                      </button>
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
          {#if glide}
            {#key glide.id}
              <span class="glide" aria-hidden="true"
                style="left: {x(glide.to.col) - 9}px; top: {glide.to.index * ROW_HEIGHT + ROW_HEIGHT / 2 - 9}px; --dx: {x(glide.from.col) - x(glide.to.col)}px; --dy: {(glide.from.index - glide.to.index) * ROW_HEIGHT}px; background: {accent}"></span>
            {/key}
          {/if}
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
    {#if toast}
      <div class="action-toast" class:refused={toast.refused} role="status" aria-live="polite">
        {#if toast.refused}
          <svg class="lock" viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>
        {/if}
        <span class="toast-text">{toast.text}</span>
        {#if toast.undo && toast.undoLabel && !running}
          {@const undo = toast.undo}
          <button type="button" class="toast-undo" on:click={() => perform(undo)}>{toast.undoLabel}</button>
        {/if}
        {#if !running}
          <button type="button" class="toast-close" aria-label={$t('history.dismiss')} on:click={dismissToast}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        {/if}
      </div>
    {/if}
  </div>
</div>
{#if menu}
  <!-- Each node gets its own menu, which asks Go about that node. -->
  {#key menu}
    <GraphMenu bridge={own} {source} {repo} node={menu.node} title={menu.title} x={menu.x} y={menu.y}
      on:close={() => closeMenu()} on:choose={(e) => menu && runEntry(e.detail.entry, menu.node)} />
  {/key}
{/if}

<style>
  /* The next step sits in one line above the graph, so the graph keeps the
     tab's whole width. */
  .history { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .history-head { display: flex; align-items: center; gap: 12px; min-width: 0; }
  .history-main { position: relative; min-width: 0; }
  /* On the page the graph takes the height left under the next step, so
     the toast at its foot is always visible. */
  .history.page { flex: 1; min-height: 0; }
  .page .history-main { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .terms { flex: none; display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-secondary); cursor: pointer; white-space: nowrap; }
  .history-note { margin: 8px 0; font-size: 12px; color: var(--text-muted); }

  .graph-scroll { position: relative; overflow-y: auto; height: 320px; border-radius: 8px; }
  .page .graph-scroll { flex: 1; height: auto; min-height: 320px; }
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
  button.pill { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; cursor: pointer; }
  button.pill:hover, button.pill:focus-visible { border-color: var(--border-hover); color: var(--text-primary); outline: none; }

  .glide {
    position: absolute; width: 18px; height: 18px; border-radius: 50%; opacity: 0; pointer-events: none;
    animation: glide 360ms cubic-bezier(0.3, 0, 0.2, 1);
  }
  @keyframes glide {
    from { transform: translate(var(--dx), var(--dy)); opacity: 0.35; }
    to { transform: translate(0, 0); opacity: 0; }
  }
  @keyframes glide-fade { from { opacity: 0.3; } to { opacity: 0; } }

  .action-toast {
    position: absolute; left: 50%; bottom: 12px; transform: translateX(-50%); z-index: 5;
    display: flex; align-items: center; gap: 10px; max-width: min(560px, calc(100% - 24px));
    padding: 8px 10px 8px 14px; border-radius: 12px; border: 1px solid var(--border);
    background: var(--bg-card); color: var(--text-primary); font-size: 13px;
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.18), 0 2px 6px rgba(0, 0, 0, 0.08);
    animation: toast-in 200ms ease-out;
  }
  @keyframes toast-in { from { opacity: 0; transform: translate(-50%, 6px); } to { opacity: 1; transform: translate(-50%, 0); } }
  @keyframes toast-fade { from { opacity: 0; } to { opacity: 1; } }
  .action-toast.refused { color: var(--text-secondary); }
  .toast-text { min-width: 0; overflow-wrap: anywhere; }
  .lock { width: 14px; height: 14px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
  .toast-undo {
    flex: none; font: inherit; font-size: 12px; font-weight: 600; padding: 4px 10px; border-radius: 10px;
    border: 1px solid var(--border); background: transparent; color: var(--text-primary); cursor: pointer;
  }
  .toast-undo:hover { border-color: var(--border-hover); }
  .toast-close { flex: none; display: inline-flex; padding: 3px; border: 0; border-radius: 8px; background: transparent; color: var(--text-muted); cursor: pointer; }
  .toast-close svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; }
  .toast-close:hover { color: var(--text-primary); background: var(--bg-hover); }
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
  /* After the rules they override: reduced motion turns each move into a
     short fade. */
  @media (prefers-reduced-motion: reduce) {
    .glide { animation: glide-fade 120ms ease; }
    .action-toast { animation: toast-fade 120ms ease; }
  }
</style>
