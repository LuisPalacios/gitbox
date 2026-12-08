<script lang="ts">
  // The History tab (#548): the clone's history as a calm vertical graph.
  // Go reads and lays out one page at a time (GetRepoGraph); I draw only
  // the rows in view, so thousands of loaded rows scroll smoothly. A branch
  // pill or a row opens its menu (#549), built from the action registry
  // (lib/graphActions.ts); an action's outcome goes to the status bar.
  import { onDestroy, tick } from 'svelte';
  import { get } from 'svelte/store';
  import { bridgeFor } from '../bridge';
  import { activeSession, themeStore } from '../stores';
  import { t, languageStore } from '../i18n';
  import { statusColor } from '../status';
  import { gitTerms } from '../gitterms';
  import { caughtIssue, errorInfo } from '../explain';
  import type { ErrorActions, ErrorInfo } from '../explain';
  import {
    ROW_HEIGHT, GIT_TERMS, authorStarts, authorTones, commitCount, hereScrollTop, herePlace, lanes, lanesInView, laneWidth, nextStep, pageRows, pills,
    prefersReducedMotion, rowPaths, shortHash, visibleRange,
  } from '../graph';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import HistoryPanel from './HistoryPanel.svelte';
  import GraphMenu from './GraphMenu.svelte';
  import VersionDetail from './VersionDetail.svelte';
  import PaneDivider from './PaneDivider.svelte';
  import { graphActionDef, reasonText } from '../graphActions';
  import type { MenuEntry, Outcome } from '../graphActions';
  import type { Pill } from '../graph';
  import { historyDetail, changeHistoryDetail, detailDock, detailWasOpen, rememberVersion, rememberedVersion, setDetailOpen } from '../historydetail';
  import { DETAIL_WIDTH_DEFAULT, DOCK_HEIGHT_DEFAULT, GRAPH_HEIGHT_DEFAULT, clampDock, clampHeight, clampWidth, neighbour, placeIn } from '../versiondetail';
  import { portal } from '../portal';
  import type { DetailPlace } from '../versiondetail';
  import { openExternal } from '../external';
  import type { CommitDetailAnswer, GraphNode, GraphRow, RepoGraph, RepoState } from '../types';

  export let source: string;
  export let repo: string;
  export let state: RepoState;
  export let variant: 'inline' | 'page' = 'inline';
  export let accountKey: string | undefined = undefined;
  export let actions: ErrorActions = {};
  // The clone's details, read again after each status refresh while the
  // clone is open. A new read refreshes the graph too: a refresh can change
  // branches without changing the status (a branch deleted in a terminal).
  export let detail: unknown = null;
  // Opens the clone's Git configuration tab, from the identity warning of
  // a version's detail (#574).
  export let onIdentity: (() => void) | undefined = undefined;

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

  // A new read of the details refreshes the graph quietly: the same depth
  // of history, no loading note, and the rows on screen until the new ones
  // arrive. A read that fails leaves the graph as it was.
  let seenDetail = detail;
  $: if (detail !== seenDetail) { seenDetail = detail; void refreshQuietly(); }
  async function refreshQuietly() {
    if (loading || loadingOlder || !graph) return;
    const id = ++request;
    const depth = commitCount(rows);
    try {
      let before: GraphRow[] = [];
      let page = await own.getRepoGraph(source, repo, 0, unsaved);
      while (id === request && !page.error && !page.problem && page.more && commitCount(before) + commitCount(pageRows(page)) < depth) {
        before = [...before, ...pageRows(page)];
        page = await own.getRepoGraph(source, repo, commitCount(before), unsaved);
      }
      if (id === request) apply(page, before);
    } catch {
      // The graph on screen stays; the next refresh tries again.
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
    // The open version's place may have moved (a publish, a switch).
    if (openHash && !problem) void readVersion(openHash, true);
    // The first rows of a clone opened while the detail was open bring the
    // detail back (#580).
    if (!restored && !problem && newestHash()) {
      restored = true;
      if (!openHash && detailWasOpen(session.id)) void restoreVersion();
    }
  }

  // ── Virtual list ──
  let scrollTop = 0;
  let viewHeight = 0;
  let frame = 0;
  function onScroll(event: Event) {
    const target = event.currentTarget as HTMLElement;
    if (menu) closeMenu(false);
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0; scrollTop = target.scrollTop; viewHeight = target.clientHeight;
      if (jumpTarget !== null && Math.abs(scrollTop - jumpTarget) < 2) endJump();
    });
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

  // ── Finding "You are here" (#570) ──
  // While the row is out of view, a control at the foot of the list points
  // to it and takes me there; once there, it takes me back to the most
  // recent version. A tick on the right edge shows where the row sits.
  let scroller: HTMLElement | undefined;
  let jumpTarget: number | null = null;
  let jumpTimer: ReturnType<typeof setTimeout> | undefined;
  let seeking = false;
  let flash = false;
  let flashTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => { clearTimeout(jumpTimer); clearTimeout(flashTimer); });
  $: spaceHeight = rows.length * ROW_HEIGHT + (graph?.more || graph?.capped ? 48 : 0);
  $: headIndex = rows.findIndex((r) => r.head);
  $: place = jumpTarget === null ? herePlace(rows, scrollTop, viewHeight || 640, !!graph?.more && !problem) : null;
  $: hereName = graph?.branch || (headIndex >= 0 ? shortHash(rows[headIndex].hash) : '');
  $: markTop = headIndex >= 0 && spaceHeight > (viewHeight || 640) ? ((headIndex + 0.5) * ROW_HEIGHT / spaceHeight) * 100 : null;

  function endJump() {
    clearTimeout(jumpTimer);
    jumpTarget = null;
  }
  // scrollList moves the list smoothly, or at once with reduced motion.
  function scrollList(top: number) {
    const el = scroller;
    if (!el) return;
    if (!prefersReducedMotion() && typeof el.scrollTo === 'function') {
      jumpTarget = top;
      clearTimeout(jumpTimer);
      jumpTimer = setTimeout(endJump, 1000);
      el.scrollTo({ top, behavior: 'smooth' });
    } else {
      el.scrollTop = top;
    }
    scrollTop = top;
  }
  async function jumpHere() {
    if (seeking) return;
    if (headIndex < 0) {
      // HEAD lies in older history: read pages until it arrives.
      seeking = true;
      try {
        while (rows.findIndex((r) => r.head) < 0 && graph?.more && !problem) {
          const before = rows.length;
          await loadOlder();
          if (rows.length === before) break;
        }
      } finally {
        seeking = false;
      }
      await tick();
      if (headIndex < 0) return;
    }
    scrollList(hereScrollTop(headIndex, scroller?.clientHeight || viewHeight || 640, spaceHeight));
    clearTimeout(flashTimer);
    flash = false;
    await tick();
    flash = true;
    flashTimer = setTimeout(() => { flash = false; }, 1400);
  }
  function jumpTop() {
    scrollList(0);
  }

  // ── Drawing ──
  // The lane spacing follows every loaded row, so a lane never moves as I
  // scroll. The gutter fits the lanes of the rows in view and glides as
  // they widen or narrow, so the text never sits past an empty gap.
  $: laneCount = lanes(rows);
  $: lw = laneWidth(laneCount);
  $: gutter = lanesInView(rows, scrollTop, viewHeight || 640) * lw + 6;
  $: dark = $themeStore !== 'light';
  // You are here carries the current branch's name: a solid mint chip in
  // dark; in light a pale green chip with a green border and a dot. The
  // node, its halo and the row's band take the same green, and the
  // branch's copy on the server a softer tone of the chip.
  $: accent = dark ? '#62e3b0' : '#1a7f37';
  $: hereStyle = dark
    ? `--chip-bg: ${accent}; --chip-fg: var(--bg-base); --chip-border: ${accent}`
    : `--chip-bg: #e5ffeb; --chip-fg: #1a5c2e; --chip-border: ${accent}`;
  $: upstreamStyle = dark ? `--up-bg: ${accent}33; --up-fg: ${accent}` : '--up-bg: #e5ffeb; --up-fg: #1a5c2e';
  // The default branch, while I am on another one: a light blue pill, so
  // it stands out in the history (Primer's accent tones). Its copy on
  // origin takes an even lighter blue, unless it is my branch's upstream.
  $: homeStyle = dark
    ? '--home-bg: #a5d6ff; --home-fg: #0a3069; --copy-bg: #cae8ff; --copy-fg: #0a3069'
    : '--home-bg: #ddf4ff; --home-fg: #0550ae; --copy-bg: #f0f8ff; --copy-fg: #0969da';
  const homeKind = (pill: { remote: boolean; cloud: boolean; default: boolean }) =>
    !pill.default || (pill.remote && pill.cloud) ? '' : pill.remote ? 'copy' : 'branch';
  const pillStyle = (pill: { remote: boolean; cloud: boolean; default: boolean }, up: string, home: string) =>
    pill.remote && pill.cloud ? up : homeKind(pill) ? home : undefined;
  // Two author tones, Primer's display brown and indigo: apart from the
  // status colours and the accent.
  $: authorColors = dark ? ['#b69a6d', '#9899ec'] : ['#755f43', '#494edf'];
  $: tones = authorTones(rows);
  // A change of person draws a hairline in the new author's tone across
  // the text, and a commit by the same person as the one above it dims its
  // name: the names that stand out are the changes.
  $: starts = authorStarts(rows);
  // The first commit starts a run too, with nothing above it to set apart.
  $: commitIndex0 = rows.findIndex((r) => !r.unsaved);
  // A hex colour with a light alpha, for a tinted band or chip.
  const tint = (hex: string, alpha = '24') => `${hex}${alpha}`;
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: step = nextStep(state, graph);
  // The date and the time (#580): two versions of one day read apart.
  $: dateFormat = new Intl.DateTimeFormat($languageStore, { year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });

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

  // ── The version detail (#574) ──
  // A left click on a version opens its detail to the right of the graph
  // or below it, as global.history_detail says; a History too narrow for
  // the detail beside it shows it below without changing the preference.
  // In the split layout it can also sit under both the list and the
  // History (#580), in the dock the dashboard provides; a layout without
  // the dock, or a window too short for it, shows it below the graph.
  let panel: HistoryPanel | undefined;
  let body: HTMLElement | undefined;
  let bodyWidth = 0;
  let bodyHeight = 0;
  let openHash = '';
  let answer: CommitDetailAnswer | null = null;
  let versionProblem: ErrorInfo | null = null;
  let versionLoading = false;
  let versionRequest = 0;
  onDestroy(() => { versionRequest++; });

  function watchBody(node: HTMLElement) {
    const read = () => { bodyWidth = node.clientWidth; bodyHeight = node.clientHeight; };
    read();
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(read);
    observer?.observe(node);
    return { destroy: () => observer?.disconnect() };
  }

  const dock = detailDock();
  // The height the list, the History and the full-width detail share.
  let stageHeight = 0;
  let stageObserver: ResizeObserver | null = null;
  $: watchStage($dock);
  function watchStage(el: HTMLElement | null) {
    stageObserver?.disconnect();
    stageObserver = null;
    const stage = el?.parentElement;
    if (!stage) { stageHeight = 0; return; }
    const read = () => { stageHeight = stage.clientHeight; };
    read();
    if (typeof ResizeObserver !== 'undefined') {
      stageObserver = new ResizeObserver(read);
      stageObserver.observe(stage);
    }
  }
  onDestroy(() => stageObserver?.disconnect());

  $: pref = $historyDetail;
  $: shownPlace = placeIn(pref, bodyWidth, $dock ? stageHeight : null);
  // The switch offers the full width only where the layout has the dock;
  // elsewhere a saved full width reads as below, where it shows.
  $: switchPlace = pref.place === 'full' && !$dock ? 'below' : pref.place;
  // The dividers' live sizes: the preference until a drag moves them.
  let detailWidth = get(historyDetail).width;
  let graphHeight = get(historyDetail).height;
  let dockHeight = get(historyDetail).dock;
  $: syncSizes(pref.width, pref.height, pref.dock);
  function syncSizes(width: number, height: number, docked: number) { detailWidth = width; graphHeight = height; dockHeight = docked; }
  const fitWidth = (value: number, size: number) => clampWidth(value, size);
  $: fitHeight = (value: number, size: number) => clampHeight(value, variant === 'page' ? size : 0);
  $: shownWidth = clampWidth(detailWidth, bodyWidth);
  $: shownHeight = fitHeight(graphHeight, bodyHeight);
  $: shownDock = clampDock(dockHeight, stageHeight);

  $: openIndex = openHash ? rows.findIndex((r) => r.hash === openHash) : -1;
  $: openRow = openIndex >= 0 ? rows[openIndex] : undefined;
  $: newer = openHash ? neighbour(rows, openHash, -1) : '';
  $: older = openHash ? neighbour(rows, openHash, 1) : '';
  $: switchPill = openRow ? switchTarget(openRow) : null;

  async function readVersion(hash: string, quiet = false) {
    const id = ++versionRequest;
    if (!quiet) versionLoading = true;
    try {
      const next = await own.getCommitDetail(source, repo, hash);
      if (id !== versionRequest) return;
      if (quiet && (next.error || next.problem)) return;
      answer = next;
      versionProblem = next.error || next.problem ? errorInfo(next.problem, next.error) : null;
    } catch (e) {
      if (id === versionRequest && !quiet) { answer = null; versionProblem = caughtIssue(e); }
    } finally {
      if (id === versionRequest) versionLoading = false;
    }
  }
  // ── The detail across clones (#580) ──
  // Changing clones while the detail is open keeps it open: this clone
  // shows the version it showed last, read as deep as it was, or its
  // newest version when that one is gone or none was kept.
  let restored = false;
  const clone = `${source}/${repo}`;
  const newestHash = () => rows.find((r) => r.hash && !r.unsaved)?.hash ?? '';
  async function restoreVersion() {
    const kept = rememberedVersion(session.id, clone);
    const loaded = () => !!kept && rows.some((r) => r.hash === kept.hash);
    while (kept && !loaded() && graph?.more && !problem && commitCount(rows) < kept.depth) {
      const before = rows.length;
      await loadOlder();
      if (rows.length === before) break;
    }
    // A click while older pages arrived wins.
    if (openHash) return;
    const hash = loaded() ? kept!.hash : newestHash();
    if (hash) openVersion(hash);
  }

  function openVersion(hash: string) {
    if (!hash) return;
    if (menu) closeMenu(false);
    setDetailOpen(session.id, true);
    rememberVersion(session.id, clone, hash, newestHash(), commitCount(rows));
    openHash = hash;
    versionProblem = null;
    void readVersion(hash);
    revealRow(rows.findIndex((r) => r.hash === hash));
  }
  function closeVersion() {
    setDetailOpen(session.id, false);
    versionRequest++;
    openHash = '';
    answer = null;
    versionProblem = null;
    versionLoading = false;
  }
  function moveVersion(step: -1 | 1) {
    const next = step < 0 ? newer : older;
    if (next) openVersion(next);
  }
  // revealRow scrolls a row into view when it lies outside it.
  function revealRow(index: number) {
    const el = scroller;
    if (!el || index < 0) return;
    const top = index * ROW_HEIGHT;
    const height = el.clientHeight || viewHeight || 640;
    if (top < el.scrollTop) el.scrollTop = top;
    else if (top + ROW_HEIGHT > el.scrollTop + height) el.scrollTop = top + ROW_HEIGHT - height;
    scrollTop = el.scrollTop;
  }
  // A left click on a row opens its version; the unsaved changes row opens
  // the save panel instead. A branch label keeps its own menu.
  function onRowClick(event: MouseEvent, row: GraphRow) {
    if (event.button !== 0 || (event.target as HTMLElement | null)?.closest('button')) return;
    if (row.unsaved) { panel?.openSave(); return; }
    // The list keeps the keyboard from here: ↑ and ↓ move the open version.
    pointerFocus = true;
    scroller?.focus({ preventScroll: true });
    pointerFocus = false;
    if (row.hash === openHash) return;
    openVersion(row.hash);
  }
  // The keyboard arriving in the list (Tab) brings the marker with it: with
  // no version open, You are here opens. A click opens its own row instead.
  let pointerFocus = false;
  function markPointer() {
    pointerFocus = true;
    setTimeout(() => (pointerFocus = false));
  }
  function onListFocus() {
    const byPointer = pointerFocus;
    pointerFocus = false;
    if (!byPointer && !openHash) openVersion(hereHash());
  }
  function hereHash(): string {
    return rows.find((r) => r.head && r.hash)?.hash ?? rows.find((r) => r.hash)?.hash ?? '';
  }
  // While the list has the focus, ↑ and ↓ belong to it: they move the open
  // version, or open You are here (or the newest version) when none is open,
  // and never reach the window, where they would change the clone.
  function onListKey(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      event.preventDefault();
      if (!openHash) openVersion(hereHash());
      else moveVersion(event.key === 'ArrowUp' ? -1 : 1);
    }
    if (event.key === 'Escape' && openHash) { event.preventDefault(); closeVersion(); }
  }

  // The switch action offers a local branch pointing at the version, other
  // than the current one, or else a server branch with no local twin here.
  function switchTarget(row: GraphRow): Pill | null {
    const labels = pills(row.refs);
    const local = labels.filter((p) => !p.remote && !p.current);
    if (local.length) return local.find((p) => p.default) ?? local[0];
    const names = new Set(labels.filter((p) => !p.remote).map((p) => p.name));
    return labels.find((p) => p.remote && !names.has(p.name.slice(p.name.indexOf('/') + 1))) ?? null;
  }
  // The detail's switch asks Go first, as the menu does, so a refusal reads
  // the same sentence.
  async function switchFromDetail(pill: Pill) {
    const node = pillNode(pill);
    const tr = get(t);
    try {
      const found = await own.getGraphActions(source, repo, node.kind, node.name, '');
      const state = found.actions?.find((a) => a.id === 'switch');
      if (found.error || found.problem || !state) {
        actionProblem = errorInfo(found.problem, found.error || tr('history.reason.unknown'));
        return;
      }
      if (!state.available) { session.pushNotice('warning', repo, [reasonText(state, tr)]); return; }
      const def = graphActionDef('switch');
      if (def) void perform(() => def.run({ bridge: own, source, repo, node, state, t: tr }));
    } catch (e) {
      actionProblem = caughtIssue(e);
    }
  }
  function moreFromDetail(event: MouseEvent) {
    if (openHash) openMenu(event, { kind: 'commit', name: '', hash: openHash }, $t('history.menuCommit'));
  }
  function setPlace(place: DetailPlace) { changeHistoryDetail({ place }); }

  // ── Running an action; its result goes to the status bar ──
  // The notice goes to the session this graph belongs to, which is the
  // one the click came from even if another tab is in front later.
  const session = get(activeSession);
  let actionProblem: ErrorInfo | null = null;
  let running = false;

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
    let outcome: Outcome;
    try {
      outcome = await action();
    } catch (e) {
      outcome = { failure: { problem: caughtIssue(e), error: e instanceof Error ? e.message : String(e) } };
    }
    running = false;
    if (outcome.failure) {
      actionProblem = errorInfo(outcome.failure.problem, outcome.failure.error);
    } else if (outcome.refused) {
      session.pushNotice('warning', repo, [outcome.refused]);
    } else if (outcome.done) {
      const { text, undo, undoLabel } = outcome.done;
      session.pushNotice('success', repo, [text], undefined, undo && undoLabel ? { label: undoLabel, run: () => void perform(undo) } : undefined);
      glideFrom = from;
      void reload(signature);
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
    <HistoryPanel bind:this={panel} {step} {source} {repo} {state} {actions} />
    <label class="terms" title={$t('history.gitTermsTip')}>
      <input type="checkbox" role="switch" bind:checked={$gitTerms} />
      <span>{$t('history.gitTerms')}</span>
    </label>
  </div>
  <div class="history-body" class:with-detail={!!openHash} class:right={!!openHash && shownPlace === 'right'} class:below={!!openHash && shownPlace === 'below'}
    bind:this={body} use:watchBody style="--detail-width: {shownWidth}px; --graph-height: {shownHeight}px">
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
      <div class="graph-wrap" style="--here-accent: {accent}">
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions a11y_no_noninteractive_tabindex (the list is a focus stop: the arrow keys move the open version.) -->
      <div class="graph-scroll" role="list" tabindex="0" aria-label={$t('history.list')} aria-busy={loading || loadingOlder}
        bind:this={scroller} on:scroll={onScroll} on:keydown={onListKey} on:pointerdown={markPointer} on:focus={onListFocus} use:measure>
        <div class="graph-space" style="height: {spaceHeight}px">
          {#each shown as row, i (row.hash || 'unsaved')}
            {@const index = start + i}
            {@const labels = pills(row.refs)}
            {@const mine = row.head ? labels.find((p) => p.current && !p.remote) : undefined}
            <!-- svelte-ignore a11y_no_noninteractive_element_interactions a11y_click_events_have_key_events (the keys move the open version from the list and the detail.) -->
            <div class="graph-row" role="listitem" class:selected={!!row.hash && row.hash === openHash} aria-current={!!row.hash && row.hash === openHash ? 'true' : undefined} class:head={row.head} class:flash={row.head && flash} class:unsaved={row.unsaved} class:incoming={row.incoming}
              class:author-start={starts[index] && index > commitIndex0} class:author-repeat={!row.unsaved && !starts[index]}
              style="top: {index * ROW_HEIGHT}px; --here-band: {tint(accent, '1f')}; --here-glow: {tint(accent, '4d')}; --author-line: {tint(authorColors[tones[index]], '59')}" on:contextmenu={(e) => onRowMenu(e, row)} on:click={(e) => onRowClick(e, row)}>
              <svg class="gutter" style="width: {gutter}px" height={ROW_HEIGHT} aria-hidden="true">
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
                    {#if mine}
                      <button type="button" class="here" class:default={mine.default} style={hereStyle} aria-haspopup="menu" data-branch={mine.name}
                        title={mine.cloud ? $t('history.cloudTip', { name: graph?.upstream ?? mine.name }) : $t('history.branchTip')}
                        on:click={(e) => openMenu(e, pillNode(mine), $t('history.menuFor', { name: mine.name }))}
                        on:contextmenu={(e) => openMenu(e, pillNode(mine), $t('history.menuFor', { name: mine.name }))}
                        on:keydown={(e) => onPillKey(e, mine)}>
                        {#if !dark}<span class="here-dot" aria-hidden="true"></span>{/if}
                        {$t('history.youAreHere')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.head}</span>{/if}
                        <span class="here-sep" aria-hidden="true">·</span>
                        <span class="here-branch" translate="no">
                          {#if mine.default}
                            <svg class="home" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 11l8-7 8 7M6 9.5V20h12V9.5" /></svg>
                          {/if}
                          {#if mine.cloud}
                            <svg class="cloud" viewBox="0 0 16 11" aria-hidden="true"><path d="M4.5 10h7.3a3.2 3.2 0 0 0 .4-6.4A4.3 4.3 0 0 0 4 4.4 2.8 2.8 0 0 0 4.5 10z" /></svg>
                          {/if}
                          {mine.name}
                        </span>
                      </button>
                    {:else if row.head}
                      <span class="here" style={hereStyle}>{#if !dark}<span class="here-dot" aria-hidden="true"></span>{/if}{$t('history.youAreHere')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.head}</span>{/if}</span>
                    {/if}
                    {#each labels.filter((p) => p !== mine) as pill (pill.name)}
                      <button type="button" class="pill" class:remote={pill.remote} class:current={pill.current} class:default={pill.default}
                        class:upstream={pill.remote && pill.cloud} class:home-branch={homeKind(pill) === 'branch'} class:home-copy={homeKind(pill) === 'copy'}
                        style={pillStyle(pill, upstreamStyle, homeStyle)} translate="no"
                        aria-haspopup="menu" data-branch={pill.name}
                        title={pill.cloud ? $t('history.cloudTip', { name: graph?.upstream ?? pill.name }) : pill.remote ? $t('history.remoteTip') : $t('history.branchTip')}
                        on:click={(e) => openMenu(e, pillNode(pill), $t('history.menuFor', { name: pill.name }))}
                        on:contextmenu={(e) => openMenu(e, pillNode(pill), $t('history.menuFor', { name: pill.name }))}
                        on:keydown={(e) => onPillKey(e, pill)}>
                        {#if pill.default}
                          <svg class="home" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 11l8-7 8 7M6 9.5V20h12V9.5" /></svg>
                        {/if}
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
                    {#if row.incoming}<span class="incoming-chip" style="color: {sc('behind')}; background: {tint(sc('behind'))}"><svg class="arrow" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M6 13l6 6 6-6" /></svg>{$t('history.incoming')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.incomingRow}</span>{/if}</span>{/if}
                    <span class="author" translate="no" style="color: {authorColors[tones[index]]}">{row.author}</span>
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
      {#if markTop !== null}
        <span class="here-mark" style="top: {markTop}%" aria-hidden="true"></span>
      {/if}
      {#if place}
        {#if place === 'top'}
          <button type="button" class="here-jump" title={$t('history.mostRecentTip')} on:click={jumpTop}>
            <svg class="jump-arrow" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5M6 11l6-6 6 6" /></svg>
            <span>{$t('history.mostRecent')}</span>
          </button>
        {:else}
          <button type="button" class="here-jump" title={$t('history.jumpTip')} aria-busy={seeking} disabled={seeking} on:click={jumpHere}>
            <svg class="jump-arrow" viewBox="0 0 24 24" aria-hidden="true">
              {#if place === 'above'}<path d="M12 19V5M6 11l6-6 6 6" />{:else}<path d="M12 5v14M6 13l6 6 6-6" />{/if}
            </svg>
            <span class="jump-dot" aria-hidden="true"></span>
            <span>{$t('history.youAreHere')}{#if $gitTerms}<span class="git-term inline" translate="no">{GIT_TERMS.head}</span>{/if}</span>
            {#if hereName}<span class="jump-branch" translate="no">{hereName}</span>{/if}
          </button>
        {/if}
      {/if}
      </div>
    {/if}
  </div>
  {#if openHash && shownPlace !== 'full'}
    {#if shownPlace === 'right'}
      <PaneDivider axis="x" container={body} bind:value={detailWidth} clamp={fitWidth} reset={DETAIL_WIDTH_DEFAULT}
        label={$t('version.widthLabel')} onSave={(width) => changeHistoryDetail({ width })} />
    {:else}
      <PaneDivider axis="y" container={body} bind:value={graphHeight} clamp={fitHeight} reset={GRAPH_HEIGHT_DEFAULT}
        label={$t('version.heightLabel')} onSave={(height) => changeHistoryDetail({ height })} />
    {/if}
    {@render versionDetail()}
  {/if}
  </div>
</div>
<!-- Under the list and the History (#580): the pane lives in the
     dashboard's dock, its divider counted from the window's foot. It is
     the block's only node, so the portal can move it. -->
{#if openHash && shownPlace === 'full' && $dock}
  <div class="dock-pane" use:portal={$dock} style="--dock-height: {shownDock}px">
    <PaneDivider axis="y" fromBottom container={$dock.parentElement ?? undefined} bind:value={dockHeight} clamp={clampDock} reset={DOCK_HEIGHT_DEFAULT}
      label={$t('version.dockLabel')} onSave={(height) => changeHistoryDetail({ dock: height })} />
    <div class="dock-body">{@render versionDetail()}</div>
  </div>
{/if}
{#snippet versionDetail()}
  <VersionDetail hash={openHash} {answer} loading={versionLoading} problem={versionProblem} row={openRow} {accountKey} {actions}
    place={switchPlace} canFull={!!$dock} canNewer={!!newer} canOlder={!!older} {switchPill}
    onClose={closeVersion} onMove={moveVersion} onOpen={openVersion} onPlace={setPlace} onSwitch={switchFromDetail}
    onMore={moreFromDetail} {onIdentity} onView={(url) => void openExternal(url)} />
{/snippet}
{#if menu}
  <!-- Each node gets its own menu, which asks Go about that node. -->
  {#key menu}
    <!-- Optional reads: a close in the middle of another update (a version opening) may reach the props before the block goes. -->
    <GraphMenu bridge={own} {source} {repo} node={menu?.node ?? { kind: 'commit', name: '', hash: '' }} title={menu?.title ?? ''} x={menu?.x ?? 0} y={menu?.y ?? 0}
      on:close={() => closeMenu()} on:choose={(e) => menu && runEntry(e.detail.entry, menu.node)} />
  {/key}
{/if}

<style>
  /* The next step sits in one line above the graph, so the graph keeps the
     tab's whole width. */
  .history { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  /* Two lines are always reserved for the next step, so the graph stays
     put when the clone or the branch changes. */
  .history-head { display: flex; flex-wrap: wrap; align-items: stretch; gap: 6px 12px; min-width: 0; min-height: 56px; }
  .history-main { position: relative; min-width: 0; }
  /* The version detail (#574): beside the graph, the History keeps 300 px
     and the detail its chosen width; below it, the graph takes its chosen
     height and the detail the rest. */
  .history-body { display: flex; flex-direction: column; min-width: 0; }
  .history-body.right { flex-direction: row; align-items: stretch; gap: 0; }
  .history-body.right .history-main { flex: 1; min-width: 300px; padding-right: 8px; }
  .history-body.right :global(.version-detail) { flex: none; width: var(--detail-width); margin-left: 8px; max-height: 480px; }
  .history-body.below { gap: 8px; }
  .history-body.below .graph-scroll { height: var(--graph-height); }
  .history-body.below :global(.version-detail) { max-height: 520px; }
  .page .history-body { flex: 1; min-height: 0; }
  .page .history-body.right :global(.version-detail) { max-height: none; }
  .page .history-body.below .history-main { flex: none; }
  .page .history-body.below .graph-scroll { flex: none; height: var(--graph-height); min-height: 0; }
  .page .history-body.below :global(.version-detail) { flex: 1; min-height: 200px; max-height: none; }
  /* Under the list and the History (#580): the pane takes its chosen
     height across the window; the detail fills it. */
  .dock-pane { flex: none; display: flex; flex-direction: column; height: var(--dock-height); min-height: 0; }
  .dock-body { flex: 1; min-height: 0; display: flex; padding: 8px 16px 10px; }
  .dock-body :global(.version-detail) { flex: 1; max-height: none; }
  .graph-row { cursor: default; }
  .graph-row:not(.unsaved) { cursor: pointer; }
  /* The open version wears the same marker as the open clone: soft, and
     solid while the list has the keyboard. */
  .graph-row.selected { box-shadow: inset 0 0 0 2px var(--marker-soft); background: var(--bg-hover); }
  .graph-row.head.selected { background: var(--here-band); }
  .graph-scroll:focus .graph-row.selected { box-shadow: inset 0 0 0 2px var(--marker); }
  /* On the page the graph takes the height left under the next step, so
     its foot never hides under the status bar. */
  .history.page { flex: 1; min-height: 0; }
  .page .history-main { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .terms { flex: none; align-self: center; margin-left: auto; display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-secondary); cursor: pointer; white-space: nowrap; }
  .history-note { margin: 8px 0; font-size: 12px; color: var(--text-muted); }

  .graph-wrap { position: relative; min-width: 0; }
  .page .graph-wrap { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .graph-scroll { position: relative; overflow-y: auto; height: 320px; border-radius: 8px; outline: none; }
  .page .graph-scroll { flex: 1; height: auto; min-height: 320px; }
  /* The jump control: a calm card at the foot of the list, in the tone of
     You are here. */
  .here-jump {
    position: absolute; left: 50%; bottom: 12px; transform: translateX(-50%); z-index: 2;
    display: inline-flex; align-items: center; gap: 6px; height: 30px; max-width: calc(100% - 32px); padding: 0 12px;
    box-sizing: border-box; border-radius: 999px; border: 1px solid var(--border); background: var(--bg-base);
    box-shadow: var(--card-shadow); color: var(--text-primary); font: inherit; font-size: 12px; font-weight: 600;
    white-space: nowrap; overflow: hidden; cursor: pointer; transition: border-color 120ms ease;
  }
  .here-jump:hover, .here-jump:focus-visible { border-color: var(--here-accent); outline: none; }
  .here-jump:disabled { cursor: progress; opacity: 0.8; }
  .jump-arrow { width: 13px; height: 13px; flex: none; fill: none; stroke: var(--here-accent); stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
  .jump-dot { width: 6px; height: 6px; border-radius: 50%; flex: none; background: var(--here-accent); }
  .jump-branch {
    min-width: 0; overflow: hidden; text-overflow: ellipsis; color: var(--here-accent);
    font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11.5px;
  }
  /* Where You are here sits along the list, like a tick on its scrollbar. */
  .here-mark {
    position: absolute; right: 0; width: 10px; height: 3px; margin-top: -1px; border-radius: 2px;
    background: var(--here-accent); pointer-events: none; z-index: 1;
  }
  /* After a jump the row's band glows for a moment. */
  .graph-row.head.flash { animation: here-flash 1.4s ease-out; }
  @keyframes here-flash {
    0%, 30% { box-shadow: inset 0 0 0 2px var(--here-accent); background: var(--here-glow); }
    100% { box-shadow: inset 0 0 0 0 transparent; background: var(--here-band); }
  }
  @keyframes here-flash-fade { from { background: var(--here-glow); } to { background: var(--here-band); } }
  .graph-space { position: relative; }
  .graph-row {
    position: absolute; left: 0; right: 0; height: 44px; display: flex; align-items: stretch; gap: 8px;
    border-radius: 8px; padding-right: 8px; box-sizing: border-box;
  }
  .graph-row:hover { background: var(--bg-row-hover); }
  /* You are here: a band in the accent's tint, under the solid chip. */
  .graph-row.head { background: var(--here-band); }
  /* No viewBox: one unit is one pixel, and a lane past the width still
     draws, so the width can glide without scaling the lanes. */
  .gutter { flex: none; display: block; overflow: visible; transition: width 220ms ease; }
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
    .gutter { transition: none; }
    .node { transition: opacity 120ms ease; }
    .halo { animation: halo-fade 120ms ease; }
  }

  .row-text { flex: 1; min-width: 0; display: flex; flex-direction: column; justify-content: center; gap: 2px; }
  .row-line { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .subject { font-size: 13.5px; font-weight: 500; color: var(--text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .incoming .subject { color: var(--text-secondary); }
  .row-meta { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; }
  .author { overflow: hidden; text-overflow: ellipsis; min-width: 0; font-weight: 600; }
  /* The same person again reads lighter, at full colour (#580): the names
     that stand out are the changes, and every name stays crisp. */
  .author-repeat .author { font-weight: 400; }
  .author-start .row-text { box-shadow: inset 0 1px 0 var(--author-line); }
  .incoming-chip {
    flex: none; display: inline-flex; align-items: center; gap: 3px; font-size: 11px; font-weight: 600; line-height: 16px;
    padding: 0 7px; border-radius: 999px;
  }
  .arrow, svg.home { width: 11px; height: 11px; flex: none; fill: none; stroke: currentColor; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
  .hash, .git-term, .pill { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; }
  .hash { font-size: 11px; color: var(--text-muted); }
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
  /* The current branch's copy on the server: a softer solid pill in the
     tone of You are here, so the two read together. The house marks the
     default branch; while I am elsewhere it also turns light blue, and its
     copy on origin a lighter blue. */
  .pill.remote.upstream { background: var(--up-bg); border-color: transparent; color: var(--up-fg); font-weight: 600; }
  button.pill.remote.upstream:hover, button.pill.remote.upstream:focus-visible { color: var(--up-fg); border-color: var(--up-fg); }
  .pill.home-branch { background: var(--home-bg); color: var(--home-fg); font-weight: 600; }
  button.pill.home-branch:hover, button.pill.home-branch:focus-visible { color: var(--home-fg); border-color: var(--home-fg); }
  .pill.remote.home-copy { background: var(--copy-bg); border-color: transparent; color: var(--copy-fg); font-weight: 600; }
  button.pill.remote.home-copy:hover, button.pill.remote.home-copy:focus-visible { color: var(--copy-fg); border-color: var(--copy-fg); }

  .glide {
    position: absolute; width: 18px; height: 18px; border-radius: 50%; opacity: 0; pointer-events: none;
    animation: glide 360ms cubic-bezier(0.3, 0, 0.2, 1);
  }
  @keyframes glide {
    from { transform: translate(var(--dx), var(--dy)); opacity: 0.35; }
    to { transform: translate(0, 0); opacity: 0; }
  }
  @keyframes glide-fade { from { opacity: 0.3; } to { opacity: 0; } }

  .pill.remote { background: transparent; border-color: var(--border); color: var(--text-muted); }
  .cloud { width: 13px; height: 9px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.4; }
  .here {
    flex: none; display: inline-flex; align-items: center; gap: 4px; max-width: 22rem; overflow: hidden; white-space: nowrap;
    font: inherit; font-size: 11px; font-weight: 600; line-height: 16px; padding: 0 7px; border-radius: 999px;
    background: var(--chip-bg); color: var(--chip-fg); border: 1px solid var(--chip-border);
  }
  button.here { cursor: pointer; }
  button.here:hover, button.here:focus-visible { outline: 2px solid var(--chip-border); outline-offset: 1px; }
  .here-dot { width: 6px; height: 6px; border-radius: 50%; flex: none; background: var(--chip-border); }
  .here-sep { opacity: 0.55; }
  .here-branch {
    display: inline-flex; align-items: center; gap: 4px; min-width: 0; overflow: hidden; text-overflow: ellipsis;
    font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace;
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
    .graph-row.head.flash { animation: here-flash-fade 1s ease-out; }
    .here-jump { transition: none; }
  }
</style>
