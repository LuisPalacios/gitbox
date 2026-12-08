<script lang="ts">
  // I show incoming commits alongside the clone's local file details, under
  // the row (inline) or as the body of the clone's own page (#547).
  import UIIcon from '../UIIcon.svelte';
  import { onDestroy, setContext } from 'svelte';
  import { get } from 'svelte/store';
  import { slide } from 'svelte/transition';
  import { activeSession, themeStore } from '../stores';
  import { bridgeFor } from '../bridge';
  import { PULL_CONTEXT, planLoader } from '../saveplan';
  import { planFiles } from '../save';
  import SavePanel from './SavePanel.svelte';
  import PublishPanel from './PublishPanel.svelte';
  import { derivePresentation } from '../presentation';
  import { statusColor, countBadge } from '../status';
  import { t } from '../i18n';
  import IdentityProof from './IdentityProof.svelte';
  import HistoryGraph from './HistoryGraph.svelte';
  import CloneLayoutSwitch from './CloneLayoutSwitch.svelte';
  import type { CloneLayout } from '../bridge';
  import Rich from '../Rich.svelte';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import { errorInfo, repoIssue } from '../explain';
  import type { ErrorActions } from '../explain';
  import type { CredentialStatus, RepoState, RepoDetailView } from '../types';

  export let state: RepoState;
  export let repoDetail: RepoDetailView | null;
  export let detailLoading: boolean;
  export let actions: ErrorActions;
  export let issueActions: ErrorActions;
  export let accountKey: string | undefined = undefined;
  $: issue = repoDetail?.upstreamGone ? { code: "repo.upstream_gone" } : repoIssue(state);
  export let source: string;
  export let repo: string;
  export let credentialStatus: CredentialStatus | undefined;
  export let onFixCredential: () => void;
  // Inline under the row, or the body of the clone's page.
  export let variant: 'inline' | 'page' = 'inline';
  // The inline panel's mini layout switch (#547): it moves the clone beside
  // the list or over it, as Preferences does.
  export let onLayout: ((layout: CloneLayout) => void) | undefined = undefined;
  // The clone's Pull (fast-forward only), for Bring in updates (#550).
  export let onPull: (() => void) | undefined = undefined;
  const pull = () => onPull?.();
  setContext(PULL_CONTEXT, pull);

  // An opened clone always starts on its History (#548).
  let selected: 'changes' | 'history' | 'identity' | undefined;
  $: tab = selected ?? 'history';

  $: sc = (s: string) => statusColor(s, $themeStore);

  // Save version and Publish on the Changes tab (#550): the full form,
  // read again whenever the clone's status moves.
  const own = bridgeFor(get(activeSession));
  const plan = planLoader(() => own.getCommitPlan(source, repo));
  onDestroy(plan.stop);
  const reloadPlan = () => { void plan.load(); };
  $: planSignature = [source, repo, state.status, state.ahead, state.behind, state.modified, state.untracked, state.branch ?? ''].join('|');
  $: if (tab === 'changes') void loadPlanFor(planSignature);
  async function loadPlanFor(_signature: string) { await plan.load(); }
  $: savePlan = $plan.plan;
  $: showSave = planFiles(savePlan).length > 0;
  $: showPublish = !!savePlan && !(savePlan.publishBlocked === 'nothingToPublish' && savePlan.behind === 0) && savePlan.publishBlocked !== 'detached';

  function kindIcon(kind: string): string {
    return kind === 'deleted' ? '−' : kind === 'added' ? '+' : kind === 'renamed' ? '→' : '~';
  }

  function kindLabel(kind: string): string {
    return kind === 'deleted' ? $t('detail.kindDeleted') : kind === 'added' ? $t('detail.kindAdded') : kind === 'renamed' ? $t('detail.kindRenamed') : kind === 'conflict' ? $t('status.conflict') : $t('detail.kindChanged');
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex (I make the scrollable region reachable by keyboard.) -->
<div class="repo-detail" class:page={variant === 'page'} class:proof-panel={tab === 'identity'} class:history-tab={tab === 'history'} class:changes-tab={tab === 'changes'} role="region" aria-label={$t('detail.title')} tabindex="0" aria-busy={detailLoading} transition:slide={{ duration: variant === 'inline' ? 150 : 0 }}>
  <div class="detail-tabs" aria-label={$t('detail.title')}>
    <button type="button" aria-pressed={tab === 'changes'} on:click={() => selected = 'changes'}>{$t('proof.changes')}</button>
    <button type="button" aria-pressed={tab === 'history'} on:click={() => selected = 'history'}>{$t('detail.history')}</button>
    <button type="button" aria-pressed={tab === 'identity'} on:click={() => selected = 'identity'}>{$t('proof.tab')}</button>
    {#if onLayout}
      <span class="detail-layout"><CloneLayoutSwitch layout="inline" onSelect={onLayout} /></span>
    {/if}
  </div>
  {#if issue && state.status === 'error' && tab !== 'changes'}
    <!-- A clone in error says why on every tab (#629); Changes shows it below. -->
    <ErrorExplanation info={issue} {accountKey} path={state.path || ''} actions={issueActions} />
  {/if}
  {#if tab === 'history'}
    <HistoryGraph {source} {repo} {state} {variant} {accountKey} {actions} detail={repoDetail} onIdentity={() => selected = 'identity'} />
  {:else if tab === 'identity'}
    <IdentityProof {source} {repo} {credentialStatus} {onFixCredential} />
  {/if}
  {#if tab === 'changes' && issue}
    <ErrorExplanation info={issue} {accountKey} path={state.path || ''} actions={issueActions} />
  {/if}
  {#if tab === 'changes' && (showSave || showPublish || $plan.problem)}
    <div class="save-publish">
      {#if $plan.problem}
        <ErrorExplanation info={$plan.problem} {accountKey} {actions} />
      {/if}
      {#if showSave}
        <SavePanel {source} {repo} plan={savePlan} {actions} {accountKey} reload={reloadPlan} />
      {/if}
      {#if showPublish}
        <PublishPanel {source} {repo} plan={savePlan} {actions} {accountKey} onPull={onPull ? pull : undefined} reload={reloadPlan} />
      {/if}
    </div>
  {/if}
  {#if tab !== 'changes'}
    <!-- The identity read and the history are independent of commit and file details. -->
  {:else if detailLoading}
    <span class="detail-loading">{$t('detail.loading')}</span>
  {:else if repoDetail?.problem || repoDetail?.error}
    {#if !issue}<ErrorExplanation info={errorInfo(repoDetail.problem, repoDetail.error)} {accountKey} {actions} />{/if}
  {:else if repoDetail}
    <div class="detail-header">
      <span class="detail-branch"><Rich key="detail.branch" vars={{ branch: repoDetail.branch }} /></span>
      {#if repoDetail.ahead > 0}
        <span class="detail-badge" style="color:{sc(countBadge('ahead').color)}">{repoDetail.ahead} {$t(countBadge('ahead').word)}</span>
      {/if}
      {#if repoDetail.behind > 0}
        <span class="detail-badge" style="color:{sc(countBadge('behind').color)}">{repoDetail.behind} {$t(countBadge('behind').word)}</span>
      {/if}
    </div>
    {#if repoDetail.branch === '(detached)'}
      <!-- A detached HEAD names a commit: there is no branch to compare (#528). -->
      <p class="detail-freshness">{$t('detail.detached')}</p>
    {/if}
    {#if repoDetail.behind > 0 || repoDetail.incoming.length > 0 || repoDetail.incomingError || repoDetail.incomingProblem}
      <div class="detail-section-title">{$t('detail.incoming')} <span class="sbadge" style="color:{sc('behind')}">{repoDetail.incoming.length}</span></div>
      <p class="detail-freshness">{$t('detail.incomingFreshness')}</p>
      {#if repoDetail.incomingError || repoDetail.incomingProblem}
        <ErrorExplanation info={errorInfo(repoDetail.incomingProblem, repoDetail.incomingError)} {accountKey} {actions} />
      {:else if repoDetail.incoming.length === 0}
        <p class="detail-clean">{$t('detail.noIncoming')}</p>
      {:else}
        <ul class="detail-commits">
          {#each repoDetail.incoming as commit (commit.hash)}
            <li class="detail-commit">
              <span class="detail-subject" translate="no">{commit.subject}</span>
              <span class="detail-author" translate="no">{commit.author}</span>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
    {#if repoDetail.changed.length > 0}
      <div class="detail-section-title">{$t('detail.changedFiles')} <span class="sbadge" style="color:{sc(countBadge('modified').color)}">{#if countBadge('modified').icon}<UIIcon name={countBadge('modified').icon ?? ''} size={11} inline />{:else}{countBadge('modified').mark}{/if}{repoDetail.changed.length}</span></div>
      {#each repoDetail.changed as file}
        <div class="detail-file">
          <span class="detail-kind" class:kind-added={file.kind === 'added'} class:kind-deleted={file.kind === 'deleted'} class:kind-conflict={file.kind === 'conflict'} title={kindLabel(file.kind)}>{kindIcon(file.kind)}</span>
          <span class="detail-path">{file.path}</span>
        </div>
      {/each}
    {/if}
    {#if repoDetail.untracked.length > 0}
      <div class="detail-section-title">{$t('detail.newFilesUntracked')} <span class="sbadge" style="color:{sc(countBadge('untracked').color)}">{#if countBadge('untracked').icon}<UIIcon name={countBadge('untracked').icon ?? ''} size={11} inline />{:else}{countBadge('untracked').mark}{/if}{repoDetail.untracked.length}</span></div>
      {#each repoDetail.untracked as file}
        <div class="detail-file">
          <span class="detail-kind kind-untracked" title={$t('detail.untracked')}>?</span>
          <span class="detail-path detail-path-dim">{file}</span>
        </div>
      {/each}
    {/if}
    {#if repoDetail.changed.length === 0 && repoDetail.untracked.length === 0 && repoDetail.ahead === 0 && repoDetail.behind === 0}
      <!-- A quiet working tree alone cannot establish an upstream. -->
      {#if state.status === 'no upstream'}
        {@const row = derivePresentation(state)}
        <span class="detail-clean">{$t(row.labelKey)}</span>
      {:else}
        <span class="detail-clean">{$t('detail.upToDate')}</span>
      {/if}
    {/if}
  {:else if state.status === 'clean'}
    <span class="detail-clean">{$t('detail.upToDate')}</span>
  {/if}
</div>

<style>
  .detail-tabs { display: flex; gap: 5px; margin: 0 0 8px; }
  .detail-tabs button {
    background: transparent; color: var(--text-secondary); border: 1px solid transparent;
    border-radius: 4px; padding: 3px 8px; font: inherit; cursor: pointer;
  }
  .detail-tabs button[aria-pressed="true"] {
    background: var(--bg-hover); color: var(--text-primary); border-color: var(--border);
  }
  .sbadge { font-size: 11px; font-weight: 600; white-space: nowrap; }
  .repo-detail {
    margin: 0 0 2px 0; padding: 8px 16px 10px 30px;
    background: var(--bg-card); border: 1px solid var(--border); border-radius: 6px;
    max-height: 180px; overflow-y: auto; font-size: 12px;
  }
  .proof-panel { max-height: 440px; }
  .detail-tabs { align-items: center; }
  .detail-layout { margin-left: auto; display: inline-flex; }
  /* On the clone's page the panel fills the page and scrolls with it. */
  /* The graph scrolls inside its own list (#548). */
  .repo-detail.history-tab:not(.page) { max-height: none; }
  /* The save form needs room under the row (#550). */
  .repo-detail.changes-tab:not(.page) { max-height: 520px; }
  .save-publish {
    display: flex; flex-direction: column; gap: 12px; margin: 0 0 10px; padding: 10px 12px;
    border: 1px solid var(--border); border-radius: 10px; background: var(--bg-base);
  }
  .repo-detail.page {
    max-height: none; overflow: visible; margin: 0; padding: 12px 24px 24px;
    background: transparent; border: none; border-radius: 0; font-size: 13px;
  }
  /* The history fills the page, so the graph ends above the status bar. */
  .repo-detail.page.history-tab { flex: 1 1 0; min-height: 0; display: flex; flex-direction: column; }
  .detail-loading,
  .detail-clean {
    color: var(--text-muted); font-style: italic;
  }
  .detail-freshness { margin: 3px 0 6px; color: var(--text-muted); font-size: 11px; }
  .detail-commits { list-style: none; margin: 0; padding: 0; }
  .detail-commit { display: flex; flex-direction: column; gap: 2px; padding: 5px 0; }
  .detail-commit + .detail-commit { border-top: 1px solid var(--border); }
  .detail-subject { color: var(--text-primary); overflow-wrap: anywhere; }
  .detail-author { color: var(--text-secondary); font-size: 11px; overflow-wrap: anywhere; }

  .detail-header {
    display: flex; align-items: center; gap: 10px; margin-bottom: 6px;
    font-size: 11px; color: var(--text-secondary);
  }
  .detail-branch { color: var(--text-muted); }
  .detail-branch :global(strong) { color: var(--text-primary); font-weight: 600; }
  .detail-badge { font-weight: 600; font-size: 11px; }
  .detail-section-title {
    font-size: 10px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.5px;
    color: var(--text-muted); margin: 6px 0 3px 0;
  }
  .detail-file {
    display: flex; align-items: center; gap: 6px; padding: 1px 0;
    font-family: 'SF Mono', 'Cascadia Code', 'Consolas', monospace;
    font-size: 10px;
  }
  .detail-kind {
    width: 14px; text-align: center; font-weight: 700; flex-shrink: 0;
    color: var(--text-secondary);
  }
  .kind-added { color: var(--state-success); }
  .kind-deleted { color: var(--state-danger); }
  .kind-conflict { color: var(--state-danger); }
  .kind-untracked { color: var(--text-muted); }
  .detail-path { color: var(--text-repo); word-break: break-all; }
  .detail-path-dim { color: var(--text-muted); }
</style>
