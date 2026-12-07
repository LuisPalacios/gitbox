<script lang="ts">
  // Needs attention: accounts whose credential needs a fix, with their fix
  // action, then every repo that needs me, grouped needs help → local work
  // → behind → not cloned. Inside a group, rows sit under a foldable header
  // per account, and a container nests the clones beside it (#148); a clone
  // whose container is elsewhere keeps its parent tag. A row that turns fine
  // (after a clone or a pull, say) leaves at once.
  import { accounts, sources, themeStore, configStore } from '../stores';
  import { statusColor, accountHealth } from '../status';
  import { ATTENTION_GROUPS, CALM_RANK } from '../presentation';
  import { providerColor } from '../theme';
  import type { HealthFix } from '../status';
  import { attentionItems, accountView } from '../views';
  import { t } from '../i18n';
  import { ro } from '../ro';
  import { onActivateKey } from '../keyboard';
  import UIIcon from '../UIIcon.svelte';
  import AccountIssue from './AccountIssue.svelte';
  import RepoTree from './RepoTree.svelte';
  import type { RowProps } from './RepoRow.svelte';
  import { compareRepoKeys, groupTreeRows } from '../repo-tree';

  export let rankOf: (key: string) => number;
  export let repoNesting: Record<string, string>;
  export let credStatuses: Record<string, any>;
  export let rowProps: RowProps;
  export let setView: (view: string) => void;
  export let fixCredential: (accountKey: string, fix: HealthFix) => void;
  export let onAddAccount: () => void;
  export let askDeleteAccount: (accountKey: string) => Promise<void>;

  $: sc = (s: string) => statusColor(s, $themeStore);

  // Every clone in alphabetical order; attentionItems keeps that order inside a group.
  $: keys = Object.entries($sources).flatMap(([sk, s]) => Object.keys(s.repos).map((r) => `${sk}/${r}`)).sort(compareRepoKeys);

  $: items = attentionItems(keys, rankOf, CALM_RANK);

  $: groups = ATTENTION_GROUPS.map((name, rank) => {
    const keys = items.filter((i) => i.rank === rank).map((i) => i.key);
    return { name, count: keys.length, accounts: groupTreeRows(keys, $sources, repoNesting, rowProps.collapsedRepos) };
  }).filter((g) => g.count > 0);
  // Top-level rows whose container sits in another group or account.
  $: parentLabels = Object.fromEntries(groups.flatMap((g) => g.accounts.flatMap((a) => a.rows))
    .filter((r) => r.depth === 0 && repoNesting[r.key] && repoNesting[r.key] !== r.key).map((r) => [r.key, repoNesting[r.key]]));

  // Folded account headers, keyed "group|source", for as long as the app runs.
  let folded = new Set<string>();
  function toggleFold(key: string) {
    folded.has(key) ? folded.delete(key) : folded.add(key);
    folded = folded;
  }
  $: broken = Object.keys($accounts).filter((k) => accountHealth(credStatuses[k]?.status).attention || credStatuses[k]?.problem);
  $: accountCount = Object.keys($accounts).length;
  $: conflicts = $configStore?.pathConflicts ?? [];
  $: needYou = conflicts.length + items.length + broken.length;
</script>

<section class="view-scroll">
  <div class="view-head">
    <h3 class="view-title">{$t('nav.attention')}</h3>
    {#if needYou > 0}<span class="view-sub">{$t(needYou === 1 ? 'account.needYouOne' : 'account.needYou', { n: needYou })}</span>{/if}
  </div>

  {#if conflicts.length}
    <div class="group-h">{$t('attention.pathCollision')}</div>
    {#each conflicts as conflict}
      <div class="acct-row"><span class="mark" aria-hidden="true">!</span><span>{conflict.first} · {conflict.second}</span></div>
    {/each}
  {/if}
  {#if accountCount === 0}
    <div class="empty">
      <p>{$t('attention.noAccounts')}</p>
      <button use:ro={['addAccount', 'credentialStoreToken']} class="text-btn" on:click={onAddAccount}>{$t('account.add')}</button>
    </div>
  {:else if broken.length === 0 && groups.length === 0 && conflicts.length === 0}
    <div class="empty">
      <p class="empty-title"><span style="color: {sc('clean')}"><UIIcon name="status-dot" size={12} inline /></span> {$t('attention.empty')}</p>
      <p>{$t('attention.emptyDetail')}</p>
    </div>
  {:else}
    {#if broken.length > 0}
      <div class="group-h">{$t('attention.accounts')}</div>
      {#each broken as key (key)}
        {@const h = accountHealth(credStatuses[key]?.status)}
        <div class="acct-row">
          <span class="mark" style="color: {sc(h.color)}"><UIIcon name={h.icon} size={12} /></span>
          <button class="acct-name" on:click={() => setView(accountView(key))}>{key}</button>
          <AccountIssue accountKey={key} credential={credStatuses[key]} {fixCredential} />
          {#if rowProps.deleteMode}
            <button use:ro={'deleteAccount'} class="icon-btn icon-btn-danger btn-delete-x" on:click|stopPropagation={() => askDeleteAccount(key)} on:keydown|stopPropagation
              title="{$t('account.delete')} {key}" aria-label="{$t('account.delete')} {key}"><UIIcon name="x" /></button>
          {/if}
        </div>
      {/each}
    {/if}
    {#each groups as g (g.name)}
      <div class="group-h">{$t(`attention.group.${g.name}`)} <span class="group-n">· {g.count}</span></div>
      {#each g.accounts as a (a.sourceKey)}
        {@const fold = `${g.name}|${a.sourceKey}`}
        {@const isFolded = folded.has(fold)}
        {@const ownerKey = $sources[a.sourceKey]?.account ?? a.sourceKey}
        <div class="acct-group">
          <div class="acct-group-h" role="button" tabindex="0" aria-expanded={!isFolded}
            title={isFolded ? $t('collapse.expand') : $t('collapse.collapse')}
            on:click={() => toggleFold(fold)} on:keydown={onActivateKey(() => toggleFold(fold))}>
            <span class="acct-caret" class:collapsed={isFolded} aria-hidden="true"><UIIcon name="caret" size={14} /></span>
            <span class="acct-h-name" style:color={providerColor($accounts[$sources[a.sourceKey]?.account]?.provider, $themeStore) || null}>{a.sourceKey}</span>
            <span class="group-n">· {a.count}</span>
            {#if rowProps.deleteMode}
              <button use:ro={'deleteAccount'} class="icon-btn icon-btn-danger btn-delete-x" on:click|stopPropagation={() => askDeleteAccount(ownerKey)} on:keydown|stopPropagation
                title="{$t('account.delete')} {ownerKey}" aria-label="{$t('account.delete')} {ownerKey}"><UIIcon name="x" /></button>
            {/if}
          </div>
          {#if !isFolded}
            <RepoTree rows={a.rows} groupSource={a.sourceKey} {rowProps} {parentLabels} showIssues fadeHealthy={items.length > 0} />
          {/if}
        </div>
      {/each}
    {/each}
  {/if}
</section>

<style>
  .group-h {
    display: flex; align-items: center; gap: 4px; padding: 10px 0 4px;
    font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.8px; color: var(--text-muted);
    border-bottom: 1px solid var(--border); margin-bottom: 2px;
  }
  .group-n { font-weight: 400; }
  /* The card, header (type included, as in All repos) and filled caret are
     shared (.acct-group in style.css). */
  .acct-row { display: flex; align-items: center; gap: 8px; min-height: 34px; padding: 3px 6px; border-radius: 6px; }
  .acct-row:hover { background: var(--bg-row-hover); }
  .mark { width: 18px; flex: none; display: inline-flex; justify-content: center; }
  .acct-name {
    padding: 0; border: none; background: none; cursor: pointer; text-align: left;
    font-size: 13px; font-weight: 600; color: var(--text-repo); white-space: nowrap;
  }
  .acct-name:hover { text-decoration: underline; text-underline-offset: 3px; }
  .empty { padding: 32px 8px; text-align: center; color: var(--text-muted); font-size: 13px; }
  .empty p { margin: 0 0 10px; }
  .empty-title { font-size: 15px; font-weight: 600; color: var(--text-primary); }
</style>
