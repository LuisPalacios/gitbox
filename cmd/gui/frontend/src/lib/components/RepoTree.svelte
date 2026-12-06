<script lang="ts">
  // A list of clone rows from repo-tree.ts. In the inline layout an open
  // clone's detail panel follows its row; the other layouts (#547) show it
  // on its own page and only mark the row. Every repo view renders its
  // rows through here.
  import { sources, repoStates } from '../stores';
  import { opensDetail } from '../status';
  import RepoRow from './RepoRow.svelte';
  import type { RowProps } from './RepoRow.svelte';
  import RepoDetail from './RepoDetail.svelte';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import { repoIssue } from '../explain';
  import PlaceholderRow from './PlaceholderRow.svelte';
  import WorktreeRow from './WorktreeRow.svelte';
  import { worktreeRows } from '../repo-tree';
  import type { RepoRow as TreeRow } from '../repo-tree';
  import { t } from '../i18n';

  export let rows: TreeRow[];
  // The source whose group holds these rows: a row from another source (a
  // nested clone under this group's container) shows its account.
  export let groupSource = '';
  export let rowProps: RowProps;
  export let showAccount = false;
  // Fade calm rows: the view sets it when some row in it needs me.
  export let fadeHealthy = false;
  export let showIssues = false;
  // Parent label per row key, for rows shown away from their container.
  export let parentLabels: Record<string, string> = {};
  // Show each clone's linked worktrees under it (#521): All repos and the
  // account view do, Needs attention does not.
  export let showWorktrees = false;

  // The clones whose coding agents' worktrees I opened with the mark on
  // their row (#597). They start hidden in every list.
  let agentsShown = new Set<string>();
  function toggleAgents(repoKey: string) {
    const next = new Set(agentsShown);
    if (!next.delete(repoKey)) next.add(repoKey);
    agentsShown = next;
  }

  $: ({ expandedRepo, repoDetail, detailLoading, cloneLayout, setCloneLayout, findWorkspaceFolder, repoActions, credentialStatuses, fixProofCredential, ...shared } = rowProps);
</script>

{#each rows as { key, sourceKey: rowSourceKey, repoName, depth, childCount, descendants, placeholders, placeholder } (key)}
  {#if placeholder}
    <PlaceholderRow {placeholder} {depth} onFind={findWorkspaceFolder} />
  {:else}
  {@const repoKey = `${rowSourceKey}/${repoName}`}
  {@const state = $repoStates[repoKey] || { status: 'unknown' as const, progress: 0, behind: 0, modified: 0, untracked: 0, ahead: 0 }}
  {@const accountKey = $sources[rowSourceKey]?.account}
  {@const accountStatus = credentialStatuses[accountKey]?.status}
  {@const issue = repoIssue(state)}
  {@const wtRows = showWorktrees ? worktreeRows(state.worktrees) : []}
  {@const agentCount = wtRows.filter((wt) => wt.agent).length}
  {@const agentsOpen = agentsShown.has(repoKey)}
  <RepoRow {...shared} sourceKey={groupSource || rowSourceKey} {rowSourceKey} {repoName} {depth} {childCount} {descendants} {placeholders}
    rowAccountKey={$sources[rowSourceKey]?.account || rowSourceKey} {repoKey}
    isContainer={!!$sources[rowSourceKey]?.repos[repoName]?.container} {state} rowOpensDetail={opensDetail(state.status)}
    {showAccount} parentLabel={parentLabels[repoKey] || ''} {fadeHealthy} open={cloneLayout !== 'inline' && expandedRepo === repoKey}
    agentWorktrees={agentCount} agentWorktreesShown={agentsOpen} onToggleAgentWorktrees={() => toggleAgents(repoKey)} />
  {#if cloneLayout === 'inline' && expandedRepo === repoKey}
    <RepoDetail {state} {repoDetail} {detailLoading} {accountKey} onLayout={setCloneLayout} actions={repoActions(rowSourceKey, repoName, state, true, accountStatus)}
      issueActions={repoActions(rowSourceKey, repoName, state, false, accountStatus)}
      source={rowSourceKey} repo={repoName} credentialStatus={credentialStatuses[accountKey]}
      onFixCredential={() => fixProofCredential(accountKey || rowSourceKey)} onPull={() => shared.syncRepo(rowSourceKey, repoName)} />
  {:else if showIssues && issue}
    <div class="row-explanation"><ErrorExplanation info={issue} {accountKey} path={state.path || ''} actions={repoActions(rowSourceKey, repoName, state, false, accountStatus)} /></div>
  {/if}
  {#if showWorktrees && state.worktrees?.length}
    {#each wtRows.filter((wt) => !wt.agent || agentsOpen) as wt (wt.worktree.path)}
      <WorktreeRow row={wt} depth={depth + 1} accountKey={accountKey || rowSourceKey} menuKey={`${repoKey}@worktree:${wt.worktree.path}`}
        deleteMode={shared.deleteMode} revealLabel={shared.revealLabel} configEditors={shared.configEditors} configProfiles={shared.configProfiles}
        configAIHarnesses={shared.configAIHarnesses} actionMenuRepo={shared.actionMenuRepo} toggleActionMenu={shared.toggleActionMenu}
        closeActionMenu={shared.closeActionMenu} {fadeHealthy} />
    {/each}
    {#if (state.worktreesOmitted ?? 0) > 0}
      <div class="worktrees-more" style="--depth: {depth + 1}">{$t('worktree.more', { n: state.worktreesOmitted ?? 0 })}</div>
    {/if}
  {/if}
  {/if}
{/each}

<style>
  .row-explanation { padding: 0 10px 8px 30px; }
  .worktrees-more { padding: 2px 6px 4px calc(30px + var(--depth) * 16px); font-size: 11px; color: var(--text-muted); }
</style>
