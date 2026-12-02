<script lang="ts">
  // The All view: one collapsible group per source (header with its
  // account ⋯ menu and summary), then its clones as a tree (RepoTree), in
  // alphabetical order.
  import { accounts, sources, repoStates, themeStore } from '../stores';
  import { statusColor } from '../status';
  import { derivePresentation, CALM_RANK } from '../presentation';
  import { providerColor } from '../theme';
  import { t } from '../i18n';
  import { onActivateKey } from '../keyboard';
  import { ro } from '../ro';
  import UIIcon from '../UIIcon.svelte';
  import RepoTree from './RepoTree.svelte';
  import AccountMenu from './AccountMenu.svelte';
  import type { RowProps } from './RepoRow.svelte';
  import type { RepoRow as TreeRow } from '../repo-tree';

  export let treeRows: Record<string, TreeRow[]>;
  export let collapsedSources: Set<string>;
  export let credStatuses: Record<string, any>;
  export let actionMenuAccount: string | null;
  export let toggleSourceCollapsed: (sourceKey: string) => void;
  export let toggleAccountMenu: (accountKey: string) => void;
  export let closeAccountMenu: () => void;
  export let askDeleteAccount: (key: string) => Promise<void>;
  export let openDiscover: (accountKey: string) => void;
  export let openCreateRepo: (accountKey: string) => Promise<void>;
  export let openEditAccount: (accountKey: string) => void;
  export let openCredChange: (accountKey: string, currentType: string) => void;
  export let rowProps: RowProps;

  $: sc = (s: string) => statusColor(s, $themeStore);
  // Repos that need me (as in Needs attention); unknown ones are still checking.
  $: needsMe = (key: string) => derivePresentation($repoStates[key]).attention < CALM_RANK;
  $: total = Object.values($sources).reduce((n, s) => n + Object.keys(s.repos).length, 0);
  // Calm rows fade only when another row in the list needs me.
  $: anyNeedsMe = Object.entries($sources).some(([sk, s]) => Object.keys(s.repos).some((r) => needsMe(`${sk}/${r}`)));
  $: accountCount = new Set(Object.values($sources).map((s) => s.account)).size;
  $: what = $t('collapse.clones', { n: total });
</script>

<section class="view-scroll">
  <div class="view-head">
    <h3 class="view-title">{$t('nav.all')}</h3>
    <span class="view-sub">{$t(accountCount === 1 ? 'view.acrossOne' : 'view.across', { what, m: accountCount })}</span>
  </div>
  {#each Object.entries($sources) as [sourceKey, source] (sourceKey)}
    {@const accountKey = source.account}
    {@const sourceCollapsed = collapsedSources.has(sourceKey)}
    {@const sourceRepoKeys = [...new Set((treeRows[sourceKey] || []).filter(row => !row.placeholder).flatMap(row => [row.key, ...row.descendants]))]}
    {@const sourceIssues = sourceRepoKeys.filter(needsMe).length}
    {#if sourceRepoKeys.length > 0}
    <div class="acct-group">
      <div class="acct-group-h" role="button" tabindex="0"
        aria-expanded={!sourceCollapsed}
        title={sourceCollapsed ? $t('collapse.expand') : $t('collapse.collapse')}
        on:click={(e) => { if (!(e.target instanceof Element && e.target.closest('.source-header-kebab'))) toggleSourceCollapsed(sourceKey); }}
        on:keydown={onActivateKey(() => toggleSourceCollapsed(sourceKey))}>
        <span class="acct-caret" class:collapsed={sourceCollapsed} aria-hidden="true"><UIIcon name="caret" size={14} /></span>
        <span class="source-header-title" style:color={providerColor($accounts[accountKey]?.provider, $themeStore) || null}>{sourceKey}</span>
        <span class="source-header-kebab">
          <AccountMenu {accountKey} credStatus={credStatuses[accountKey]?.status} {actionMenuAccount} {rowProps}
            {toggleAccountMenu} {closeAccountMenu} {askDeleteAccount} {openDiscover} {openCreateRepo} {openEditAccount} {openCredChange} />
        </span>
        <span class="collapse-summary">
          {$t('collapse.clones', { n: sourceRepoKeys.length })} ·
          {#if sourceRepoKeys.some(key => derivePresentation($repoStates[key]).stale)}
            {$t('status.checking')}
          {:else if sourceIssues === 0}
            <span style="color:{sc('clean')}">{$t('account.allUpToDate')}</span>
          {:else}
            <span style="color:{sc('behind')}">{$t(sourceIssues === 1 ? 'account.needYouOne' : 'account.needYou', { n: sourceIssues })}</span>
          {/if}
        </span>
        {#if rowProps.deleteMode}
          <button use:ro={'deleteAccount'} class="icon-btn icon-btn-danger btn-delete-x" on:click|stopPropagation={() => askDeleteAccount(accountKey)} on:keydown|stopPropagation
            title="{$t('account.delete')} {accountKey}" aria-label="{$t('account.delete')} {accountKey}"><UIIcon name="x" /></button>
        {/if}
      </div>
      {#if !sourceCollapsed}
      <RepoTree rows={treeRows[sourceKey] || []} groupSource={sourceKey} {rowProps} fadeHealthy={anyNeedsMe} showWorktrees />
      {/if}
    </div>
    {/if}
  {/each}

</section>

<style>
  /* The card, header and filled caret are shared (.acct-group in style.css). */
  .source-header-title { flex: 0 0 auto; }
  .collapse-summary { flex: 0 0 auto; font-size: 11px; font-weight: normal; opacity: 0.8; }
  .source-header-kebab { flex: 0 0 auto; margin-right: auto; display: inline-flex; align-items: center; }
</style>
