<script lang="ts">
  // One version of the History, in detail (#574): its message and state,
  // who made it, where it lives, what it changed, where it comes from, and
  // the happy-path actions. HistoryGraph reads it (GetCommitDetail) and
  // places it to the right of the graph, below it or under the list and the
  // History (#580); this panel only shows
  // what it is given and says what the user asked for.
  import UIIcon from '../UIIcon.svelte';
  import { onDestroy } from 'svelte';
  import { t, languageStore } from '../i18n';
  import { gitTerms } from '../gitterms';
  import { ro } from '../ro';
  import { shortHash } from '../graph';
  import type { Pill } from '../graph';
  import {
    DETAIL_TERMS, distanceKey, fileAnchor, fileBar, providerName, savedByOther, versionLocation, versionState,
  } from '../versiondetail';
  import type { DetailPlace } from '../versiondetail';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import type { ErrorActions, ErrorInfo } from '../explain';
  import type { CommitDetailAnswer, GraphRow } from '../types';

  // The version asked for, and what Go answered for it. While the answer
  // names another version, the panel shows it dimmed.
  export let hash: string;
  export let answer: CommitDetailAnswer | null;
  export let loading = false;
  export let problem: ErrorInfo | null = null;
  // The version's row in the loaded History, when it is loaded.
  export let row: GraphRow | undefined = undefined;
  export let accountKey: string | undefined = undefined;
  export let actions: ErrorActions = {};
  // The saved place, which the switch shows even while a narrow window
  // shows the detail below.
  export let place: DetailPlace;
  // The layout offers the place under the list and the History (#580).
  export let canFull = false;
  export let canNewer = false;
  export let canOlder = false;
  // The branch label the switch action offers, if any.
  export let switchPill: Pill | null = null;
  export let onClose: () => void;
  export let onMove: (step: -1 | 1) => void;
  export let onOpen: (hash: string) => void;
  export let onPlace: (place: DetailPlace) => void;
  export let onSwitch: (pill: Pill) => void;
  export let onMore: (event: MouseEvent) => void;
  export let onIdentity: (() => void) | undefined = undefined;
  export let onView: (url: string) => void;

  $: d = answer?.detail;
  $: stale = !!d && d.hash !== hash;
  $: parents = d?.parents ?? [];
  $: refs = d?.refs ?? [];
  $: files = d?.files ?? [];
  $: merge = parents.length > 1;
  $: state = d ? versionState(row, d) : 'published';
  $: location = d ? versionLocation(d) : 'local';
  $: distance = d ? distanceKey(d) : { key: 'off' as const, n: 0 };
  $: largest = files.reduce((m, f) => Math.max(m, f.added + f.removed), 0);
  $: dateFormat = new Intl.DateTimeFormat($languageStore, { dateStyle: 'full', timeStyle: 'short' });
  const when = (time: number) => dateFormat.format(new Date(time * 1000));

  let copied = false;
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(copyTimer));
  async function copy() {
    if (!d) return;
    try {
      await navigator.clipboard.writeText(d.hash);
      copied = true;
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => { copied = false; }, 1400);
    } catch (e) {
      console.error(e);
    }
  }

  // Up and down move to the newer and older version, Esc closes.
  function onKey(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const target = event.target as HTMLElement | null;
    if (target?.closest('[role="separator"], [role="radiogroup"], input, textarea')) return;
    if (event.key === 'Escape') { event.preventDefault(); onClose(); return; }
    if (event.key === 'ArrowUp' && canNewer) { event.preventDefault(); onMove(-1); }
    if (event.key === 'ArrowDown' && canOlder) { event.preventDefault(); onMove(1); }
  }

  // A published version's file opens the provider's commit page at that
  // file; the page opens at its top when the provider has no anchor.
  async function viewFile(path: string) {
    const url = answer?.webURL;
    if (!url) return;
    onView(url + (await fileAnchor(answer?.provider, path)));
  }

  const kindMark = (kind: string) => (kind === 'A' ? '+' : kind === 'D' ? '−' : kind === 'R' || kind === 'C' ? '→' : '~');
  const parentLine = (branch: string | undefined) => branch || $t('version.lineUnknown');
  $: places = (canFull ? ['right', 'below', 'full'] : ['right', 'below']) as DetailPlace[];
  const placeLabel: Record<DetailPlace, string> = { right: 'version.placeRight', below: 'version.placeBelow', full: 'version.placeFull' };
  function onPlaceKey(event: KeyboardEvent, index: number) {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    onPlace(places[(index + step + places.length) % places.length]);
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions (the panel's keys move between versions, as its buttons do.) -->
<aside class="version-detail" class:stale aria-label={$t('version.title')} aria-busy={loading} on:keydown={onKey}>
  <!-- The top stays in view while the detail scrolls: a row with what the
       version is, its id, Copy, the provider page and ⋯, then the moves,
       the place and close; under it, the version's title. -->
  <div class="vd-top">
    <div class="vd-bar">
      {#if d}
        <span class="vd-state {state}">{state === 'here' ? $t('history.youAreHere') : $t(`version.state.${state}`)}</span>
        {#if merge}<span class="vd-state merge">{$t('version.state.merge')}</span>{/if}
        <span class="vd-hash" translate="no" title={d.hash}>{shortHash(d.hash)}</span>
        <button type="button" class="vd-small" title={$t('version.copyTip')} on:click={copy}>{copied ? $t('version.copied') : $t('version.copy')}</button>
        {#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.commit}</span>{/if}
        {#if answer?.webURL}
          <button type="button" class="vd-small" on:click={() => answer?.webURL && onView(answer.webURL)}>{$t('version.viewOn', { provider: providerName(answer.provider) })}</button>
        {/if}
        <button type="button" class="vd-small vd-more" aria-haspopup="menu" title={$t('version.more')} aria-label={$t('version.more')} on:click={onMore}><UIIcon name="dots" size={14} /></button>
      {/if}
      <span class="vd-tools">
        <button type="button" class="vd-icon" title={$t('version.newer')} aria-label={$t('version.newer')} disabled={!canNewer} on:click={() => onMove(-1)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 15l6-6 6 6" /></svg>
        </button>
        <button type="button" class="vd-icon" title={$t('version.older')} aria-label={$t('version.older')} disabled={!canOlder} on:click={() => onMove(1)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
        </button>
        <span class="vd-place" role="radiogroup" aria-label={$t('version.place')}>
          {#each places as choice, i (choice)}
            <button type="button" role="radio" aria-checked={place === choice} tabindex={place === choice ? 0 : -1}
              title={$t(placeLabel[choice])} aria-label={$t(placeLabel[choice])}
              on:click={() => onPlace(choice)} on:keydown={(e) => onPlaceKey(e, i)}>
              <svg viewBox="0 0 16 12" aria-hidden="true">
                <rect class="frame" x="0.75" y="0.75" width="14.5" height="10.5" rx="1.5" />
                {#if choice === 'right'}
                  <line class="ink" x1="9.5" y1="1" x2="9.5" y2="11" />
                  <rect class="fill" x="10.75" y="2.5" width="3" height="7" rx="0.6" />
                {:else if choice === 'full'}
                  <!-- The list and the History side by side, the detail
                       across both. -->
                  <line class="ink" x1="6" y1="1" x2="6" y2="6.5" />
                  <line class="ink" x1="1" y1="6.5" x2="15" y2="6.5" />
                  <rect class="fill" x="2" y="7.75" width="12" height="2.5" rx="0.6" />
                {:else}
                  <line class="ink" x1="1" y1="6" x2="15" y2="6" />
                  <rect class="fill" x="2.5" y="7.25" width="11" height="2.75" rx="0.6" />
                {/if}
              </svg>
            </button>
          {/each}
        </span>
        <button type="button" class="vd-icon" title={$t('version.close')} aria-label={$t('version.close')} on:click={onClose}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </button>
      </span>
    </div>
    {#if d}<h3 class="vd-subject" translate="no" title={d.subject}>{d.subject}</h3>{/if}
  </div>
  {#if d?.body}<p class="vd-body" translate="no">{d.body}</p>{/if}

  {#if problem}
    <ErrorExplanation info={problem} {accountKey} {actions} />
  {:else if !d}
    <p class="vd-note">{$t('version.loading')}</p>
  {:else}
    <section class="vd-block">
      <h4>{$t('version.who')}{#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.author}</span>{/if}</h4>
      <p class="vd-person"><span class="vd-name" translate="no">{d.author.name}</span> <span class="vd-email" translate="no">&lt;{d.author.email}&gt;</span></p>
      <p class="vd-meta">{when(d.author.time)}</p>
      {#if savedByOther(d)}
        <p class="vd-meta">{$t('version.savedBy', { name: d.committer.name, date: when(d.committer.time) })}{#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.committer}</span>{/if}</p>
      {/if}
      {#if answer?.identity === 'match'}
        <p class="vd-identity ok"><span><UIIcon name="check" size={13} inline /></span> {$t('version.identity.match', { account: accountKey ?? '' })}</p>
      {:else if answer?.identity === 'other'}
        <p class="vd-identity">{$t('version.identity.other')}</p>
      {:else if answer?.identity === 'mismatch'}
        <div class="vd-identity warn" role="note">
          <span>{$t('version.identity.mismatch', { email: d.author.email, expected: answer.expectedEmail ?? '' })}</span>
          {#if onIdentity}<button type="button" class="vd-link" on:click={onIdentity}>{$t('version.identity.open')}</button>{/if}
        </div>
      {/if}
      {#if d.signed}<p class="vd-meta">{$t('version.signed')}</p>{/if}
    </section>

    <section class="vd-block">
      <h4>{$t('version.where')}{#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.contains}</span>{/if}</h4>
      <p class="vd-line">{$t(`version.location.${location}`)}</p>
      <p class="vd-meta">{$t(`version.distance.${distance.key}`, { n: distance.n })}</p>
      {#if refs.length}
        <ul class="vd-refs" aria-label={$t('version.contains')}>
          {#each refs as ref (ref.name + (ref.tag ? ':t' : ref.remote ? ':r' : ''))}
            <li class="vd-ref" class:remote={ref.remote} class:tag={ref.tag} translate="no">{ref.name}</li>
          {/each}
        </ul>
      {:else}
        <p class="vd-meta">{$t('version.containsNone')}</p>
      {/if}
    </section>

    <section class="vd-block">
      <h4>{$t('version.files')}{#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.files}</span>{/if}</h4>
      {#if d.filesUnavailable}
        <p class="vd-meta">{$t('version.filesUnavailable')}</p>
      {:else if d.filesTotal === 0}
        <p class="vd-meta">{$t('version.filesNone')}</p>
      {:else}
        <p class="vd-meta vd-totals">
          <span>{$t('version.filesTotal', { n: d.filesTotal })}</span>
          <span class="add">+{d.added}</span><span class="del">−{d.removed}</span>
        </p>
        {#if merge}<p class="vd-meta">{$t('version.filesMerge')}</p>{/if}
        <ul class="vd-files">
          {#each files as f (f.path)}
            {@const bar = fileBar(f, largest)}
            <li class="vd-file">
              <span class="vd-kind k-{f.kind}" title={$t(`version.kind.${f.kind}`)} aria-label={$t(`version.kind.${f.kind}`)}>{kindMark(f.kind)}</span>
              {#if answer?.webURL}
                <button type="button" class="vd-path vd-path-link" translate="no" title={`${f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}\n${$t('version.fileView', { provider: providerName(answer.provider) })}`} on:click={() => viewFile(f.path)}>{#if f.oldPath}<span class="old">{`${f.oldPath} → `}</span>{/if}{f.path}</button>
              {:else}
                <span class="vd-path" translate="no" title={f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}>{#if f.oldPath}<span class="old">{`${f.oldPath} → `}</span>{/if}{f.path}</span>
              {/if}
              {#if f.binary}
                <span class="vd-bin">{$t('version.binary')}</span>
              {:else}
                <span class="vd-counts"><span class="add">+{f.added}</span> <span class="del">−{f.removed}</span></span>
                <span class="vd-bar-track" aria-hidden="true"><span class="vd-bar-add" style="width: {bar.added * 100}%"></span><span class="vd-bar-del" style="width: {bar.removed * 100}%"></span></span>
              {/if}
            </li>
          {/each}
        </ul>
        {#if files.length < d.filesTotal}<p class="vd-meta">{$t('version.filesCapped', { shown: files.length, n: d.filesTotal })}</p>{/if}
      {/if}
    </section>

    <section class="vd-block">
      <h4>{$t('version.parents')}{#if $gitTerms}<span class="git-term" translate="no">{DETAIL_TERMS.parent}</span>{/if}</h4>
      {#if parents.length === 0}
        <p class="vd-meta">{$t('version.parentsNone')}</p>
      {:else}
        {#if merge}<p class="vd-line">{$t('version.joins', { a: parentLine(parents[0].branch), b: parentLine(parents[1].branch) })}</p>{/if}
        <ul class="vd-parents">
          {#each parents as p (p.hash)}
            <li>
              <button type="button" class="vd-parent" title={$t('version.parentOpen')} on:click={() => onOpen(p.hash)}>
                <span class="vd-hash" translate="no">{shortHash(p.hash)}</span>
                <span class="vd-parent-subject" translate="no">{p.subject}</span>
                {#if merge && p.branch}<span class="vd-ref" translate="no">{p.branch}</span>{/if}
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    {#if switchPill || state !== 'here'}
      <footer class="vd-actions">
        {#if switchPill}
          <button type="button" class="vd-action primary" use:ro={'switchBranch'} on:click={() => switchPill && onSwitch(switchPill)}>
            {$t('version.switchTo', { branch: switchPill.name })}{#if $gitTerms}<span class="git-term" translate="no">switch</span>{/if}
          </button>
        {:else}
          <p class="vd-meta vd-wide">{$t('version.noBranch')}</p>
        {/if}
      </footer>
    {/if}
  {/if}
</aside>

<style>
  .version-detail {
    min-width: 0; min-height: 0; display: flex; flex-direction: column; gap: 10px; overflow-y: auto;
    padding: 10px 14px 14px; box-sizing: border-box; background: var(--bg-card); border-radius: 8px;
    transition: opacity 120ms ease;
  }
  .version-detail.stale { opacity: 0.6; }
  /* The top sticks to the panel's scroll, over its padding, on the panel's
     own background, with a hairline under it. A long title keeps two
     lines here and shows whole on hover. */
  .vd-top {
    position: sticky; top: -10px; z-index: 1; display: flex; flex-direction: column; gap: 6px;
    margin: -10px -14px 0; padding: 10px 14px 8px; background: var(--bg-card); border-bottom: 1px solid var(--border);
  }
  .vd-bar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; min-width: 0; }
  .vd-top .vd-subject { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .vd-more { padding: 2px 7px; display: inline-flex; align-items: center; }
  .vd-tools { margin-left: auto; display: inline-flex; align-items: center; gap: 2px; }
  .vd-state {
    font-size: 11px; font-weight: 600; line-height: 16px; padding: 0 7px; border-radius: 999px;
    background: var(--bg-hover); color: var(--text-secondary); white-space: nowrap;
  }
  .vd-state.here { background: var(--here-accent, var(--ring-accent)); color: var(--bg-base); }
  .vd-state.unpublished { color: var(--text-primary); border: 1px dashed var(--border-hover); }
  .vd-state.merge { background: transparent; border: 1px solid var(--border); }
  .vd-hash, .vd-email, .vd-path, .vd-ref, .git-term, .vd-counts { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; }
  .vd-hash { font-size: 11.5px; color: var(--text-secondary); }
  .git-term { margin-left: 6px; font-size: 11px; font-weight: 500; color: var(--text-muted); }
  .vd-small, .vd-action, .vd-link {
    font: inherit; font-size: 12px; cursor: pointer; border-radius: 8px; white-space: nowrap;
    border: 1px solid var(--border); background: transparent; color: var(--text-secondary); padding: 2px 9px;
  }
  .vd-small:hover, .vd-action:hover, .vd-link:hover { color: var(--text-primary); border-color: var(--border-hover); }
  .vd-icon {
    display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 22px; padding: 0;
    border: none; border-radius: 5px; background: transparent; color: var(--text-muted); cursor: pointer;
  }
  .vd-icon:hover:enabled { color: var(--text-primary); background: var(--bg-hover); }
  .vd-icon:disabled { opacity: 0.35; cursor: default; }
  .vd-icon svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .vd-place {
    display: inline-flex; gap: 1px; padding: 2px; margin: 0 2px; border: 1px solid var(--border); border-radius: 6px;
  }
  .vd-place button {
    display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 18px; padding: 0;
    border: none; border-radius: 4px; background: transparent; color: var(--text-muted); cursor: pointer;
  }
  .vd-place button:hover, .vd-place button[aria-checked="true"] { color: var(--text-secondary); background: var(--bg-hover); }
  .vd-place button:focus-visible, .vd-icon:focus-visible { outline: 2px solid var(--border-hover); outline-offset: 1px; }
  .vd-place svg { width: 16px; height: 12px; display: block; }
  .frame { fill: none; stroke: currentColor; stroke-width: 1; }
  .ink { stroke: currentColor; stroke-width: 1; }
  .fill { fill: currentColor; opacity: 0.3; }
  button[aria-checked="true"] .fill { opacity: 0.6; }
  .vd-subject { margin: 0; font-size: 14.5px; font-weight: 650; line-height: 1.35; color: var(--text-primary); overflow-wrap: anywhere; }
  .vd-body { margin: 0; font-size: 12.5px; line-height: 1.45; color: var(--text-secondary); white-space: pre-wrap; overflow-wrap: anywhere; }
  .vd-block { display: flex; flex-direction: column; gap: 4px; padding-top: 9px; border-top: 1px solid var(--border); }
  h4 {
    margin: 0 0 2px; font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted);
  }
  h4 .git-term { text-transform: none; letter-spacing: 0; }
  p { margin: 0; }
  .vd-person { font-size: 13px; color: var(--text-primary); overflow-wrap: anywhere; }
  .vd-name { font-weight: 600; }
  .vd-email { font-size: 11.5px; color: var(--text-secondary); }
  .vd-line { font-size: 13px; color: var(--text-primary); }
  .vd-meta, .vd-note { font-size: 12px; color: var(--text-muted); line-height: 1.4; }
  .vd-identity { font-size: 12px; color: var(--text-secondary); }
  .vd-identity.ok span { color: var(--state-success); }
  .vd-identity.warn {
    display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 6px 9px; border-radius: 7px;
    color: var(--text-primary); background: var(--acct-warn-bg); border: 1px solid var(--state-attention);
  }
  .vd-link { border-color: currentColor; color: inherit; }
  .vd-refs, .vd-files, .vd-parents { list-style: none; margin: 0; padding: 0; }
  .vd-refs { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 2px; }
  .vd-ref {
    font-size: 11px; line-height: 16px; padding: 0 7px; border-radius: 999px; background: var(--bg-hover); color: var(--text-secondary);
    max-width: 14rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .vd-ref.remote { background: transparent; border: 1px solid var(--border); color: var(--text-muted); }
  .vd-ref.tag { border: 1px dashed var(--border-hover); background: transparent; }
  .vd-totals { display: flex; gap: 8px; }
  .add { color: var(--state-success); }
  .del { color: var(--state-danger); }
  .vd-files { display: flex; flex-direction: column; gap: 2px; }
  .vd-file { display: grid; grid-template-columns: 14px minmax(0, 1fr) auto 44px; align-items: center; gap: 6px; font-size: 12px; min-height: 20px; }
  .vd-kind { text-align: center; font-weight: 700; color: var(--text-muted); }
  .vd-kind.k-A { color: var(--state-success); } .vd-kind.k-D { color: var(--state-danger); }
  .vd-path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-primary); font-size: 11.5px; direction: ltr; }
  .vd-path .old { color: var(--text-muted); }
  .vd-path-link { min-width: 0; padding: 0; border: none; background: none; font-family: inherit; text-align: left; cursor: pointer; }
  .vd-path-link:hover, .vd-path-link:focus-visible { color: var(--marker); text-decoration: underline; outline: none; }
  .vd-counts { font-size: 11px; white-space: nowrap; }
  .vd-bin { grid-column: 3 / 5; font-size: 11px; color: var(--text-muted); justify-self: end; }
  .vd-bar-track { display: flex; height: 6px; border-radius: 3px; background: var(--bg-hover); overflow: hidden; }
  .vd-bar-add { background: var(--state-success); }
  .vd-bar-del { background: var(--state-danger); }
  .vd-parents { display: flex; flex-direction: column; gap: 3px; }
  .vd-parent {
    width: 100%; display: flex; align-items: center; gap: 8px; min-width: 0; padding: 3px 6px; border-radius: 6px;
    font: inherit; font-size: 12.5px; text-align: left; cursor: pointer; border: 1px solid transparent; background: transparent; color: var(--text-primary);
  }
  .vd-parent:hover, .vd-parent:focus-visible { background: var(--bg-hover); border-color: var(--border); outline: none; }
  .vd-parent-subject { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vd-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; padding-top: 10px; border-top: 1px solid var(--border); }
  .vd-action.primary { background: var(--bg-hover); border-color: var(--border-hover); color: var(--text-primary); font-weight: 600; }
  .vd-wide { flex: 1 0 100%; }
  @media (prefers-reduced-motion: reduce) {
    .version-detail { transition: none; }
  }
</style>
