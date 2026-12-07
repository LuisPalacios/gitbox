<script lang="ts">
  // A clone on its own page (#547): Back, the clone's row with every action
  // it offers in the list, then its Changes, History and Git configuration
  // tabs. It covers the list, or sits beside it in the split layout, where
  // the list's marked row already shows the clone's state and actions, so
  // the header names the clone and repeats nothing.
  import UIIcon from '../UIIcon.svelte';
  import { onMount } from 'svelte';
  import { sources, repoStates } from '../stores';
  import { t } from '../i18n';
  import RepoRow from './RepoRow.svelte';
  import type { RowProps } from './RepoRow.svelte';
  import RepoDetail from './RepoDetail.svelte';
  import CloneLayoutSwitch from './CloneLayoutSwitch.svelte';
  import { compactRows } from '../compact';

  // "source/repo": the source key has no slash, the repo name may.
  export let repoKey: string;
  export let rowProps: RowProps;
  // Over the list (the page layouts) or beside it (split).
  export let cover = true;
  export let onBack: () => void;

  $: slash = repoKey.indexOf('/');
  $: sourceKey = repoKey.slice(0, slash);
  $: repoName = repoKey.slice(slash + 1);
  // The row here never opens anything: the page is already open.
  $: ({ expandedRepo, repoDetail, detailLoading, cloneLayout, setCloneLayout, findWorkspaceFolder, repoActions, credentialStatuses,
    fixProofCredential, activateRepoRow, ...shared } = rowProps);
  $: state = $repoStates[repoKey] || { status: 'unknown' as const, progress: 0, behind: 0, modified: 0, untracked: 0, ahead: 0 };
  $: accountKey = $sources[sourceKey]?.account;
  $: accountStatus = accountKey ? credentialStatuses[accountKey]?.status : undefined;

  // A page over the list takes the focus, so Esc and Tab start here; beside
  // the list the focus stays on the row I picked.
  let back: HTMLButtonElement;
  onMount(() => { if (cover) back?.focus(); });
</script>

<section class="clone-page" class:cover aria-label={repoName}>
  <header class="clone-head">
    <button bind:this={back} type="button" class="clone-back" title={$t('detail.backTip')} on:click={onBack}><UIIcon name="arrow-left" size={14} inline /> {$t('detail.back')}</button>
    {#if cover}
      <div class="clone-row" use:compactRows={{ publishMin: false }}>
        <RepoRow {...shared} activateRepoRow={() => {}} {sourceKey} rowSourceKey={sourceKey} {repoName} depth={0} childCount={0} descendants={[]}
          rowAccountKey={accountKey || sourceKey} {repoKey} isContainer={!!$sources[sourceKey]?.repos[repoName]?.container} {state}
          rowOpensDetail={false} showAccount />
      </div>
    {:else}
      <h2 class="clone-title" translate="no">{repoName}</h2>
    {/if}
    <span class="clone-layout" class:after-row={cover}><CloneLayoutSwitch layout={cloneLayout} onSelect={setCloneLayout} /></span>
  </header>
  <div class="clone-body">
    <RepoDetail variant="page" {state} {repoDetail} {detailLoading} {accountKey}
      actions={repoActions(sourceKey, repoName, state, true, accountStatus)}
      issueActions={repoActions(sourceKey, repoName, state, false, accountStatus)}
      source={sourceKey} repo={repoName} credentialStatus={accountKey ? credentialStatuses[accountKey] : undefined}
      onFixCredential={() => fixProofCredential(accountKey || sourceKey)} onPull={() => shared.syncRepo(sourceKey, repoName)} />
  </div>
</section>

<style>
  .clone-page { display: flex; flex-direction: column; min-width: 0; min-height: 0; background: var(--bg-base); }
  .clone-page.cover { position: absolute; inset: 0; z-index: 2; }
  .clone-page:not(.cover) { flex: 1 1 58%; }
  .clone-head {
    display: flex; align-items: center; gap: 12px;
    padding: 4px 24px 10px; border-bottom: 1px solid var(--border);
  }
  /* The row answers the same narrow-width rules as in the list. */
  .clone-row { flex: 1; min-width: 0; container: content / inline-size; }
  .clone-back {
    flex: none; padding: 4px 10px; font: inherit; font-size: 12px; border-radius: 6px; cursor: pointer;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-primary);
  }
  .clone-back:hover { background: var(--bg-hover); }
  .clone-title {
    flex: 1; min-width: 0; margin: 0; font-size: 13px; font-weight: 600; color: var(--text-repo);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  /* After the row, a thin rule keeps the switch apart from its launchers. */
  .clone-layout { flex: none; display: inline-flex; }
  .clone-layout.after-row { padding-left: 10px; border-left: 1px solid var(--border); }
  /* A column, so the history tab can fill exactly the visible height. */
  .clone-body { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; }
</style>
