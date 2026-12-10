<script lang="ts">
  // The account card at the top of an account view, three lines:
  //   1. health mark and name (opens Edit account) |
  //      provider, the account ⋯ menu and, in delete mode, its ✕
  //   2. health in words | the fix action, when one is needed
  //   3. repo counts | Pull, Find and + New
  import { accounts, configStore, themeStore } from '../stores';
  import { statusColor, accountHealth, canDiscoverWith, canCreateWith, DISCOVER_DISABLED, CREATE_DISABLED } from '../status';
  import type { HealthFix } from '../status';
  import { providerLabel } from '../theme';
  import { t } from '../i18n';
  import { ro } from '../ro';
  import UIIcon from '../UIIcon.svelte';
  import AccountIssue from './AccountIssue.svelte';
  import AccountMenu from './AccountMenu.svelte';
  import type { RowProps } from './RepoRow.svelte';

  export let accountKey: string;
  export let credStatuses: Record<string, any>;
  // Repos in this account, how many need me, and whether any is still checking.
  export let total: number;
  export let needYou: number;
  export let checking: boolean;
  export let actionMenuAccount: string | null;
  export let rowProps: RowProps;
  export let toggleAccountMenu: (accountKey: string) => void;
  export let closeAccountMenu: () => void;
  export let askDeleteAccount: (accountKey: string) => Promise<void>;
  export let openEditAccount: (accountKey: string) => void;
  export let openCredChange: (accountKey: string, currentType: string) => void;
  export let openDiscover: (accountKey: string) => void;
  export let openCreateRepo: (accountKey: string) => Promise<void>;
  export let fixCredential: (accountKey: string, fix: HealthFix) => void;
  // Pull covers only this account's clones. pullable: a clone is behind or
  // missing; pullBusy: a pull runs, a plan is open or the host is away.
  export let pullable: boolean;
  export let pullBusy: boolean;
  export let pullAccount: (accountKey: string) => void;

  $: ({ deleteMode } = rowProps);
  $: acct = $accounts[accountKey];
  $: cred = credStatuses[accountKey] || { status: 'unknown' };
  $: health = accountHealth(cred.status, cred.expiresAt);
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: expiresOn = cred.expiresAt ? $t('health.expiresOn', { date: new Date(cred.expiresAt).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }) }) : '';
  $: credTip = [`${acct?.default_credential_type || 'gcm'} — ${cred.status}`, expiresOn].filter(Boolean).join('\n');
  $: canDiscover = canDiscoverWith(cred.status);
  $: canCreate = canCreateWith(cred.status);
  // A harness profile folder missing or invalid on the host (#520), flagged
  // before any launch uses it.
  $: profileIssue = Object.keys($configStore?.harnessProfileIssues?.[accountKey] ?? {}).length > 0;
  // Clones of this account outside its folder, which Tidy up moves in (#635).
  $: outside = ($configStore?.outsideFolder ?? []).filter((ref) => $configStore?.sources?.[ref.slice(0, ref.indexOf('/'))]?.account === accountKey).length;
</script>

{#if acct}
<div class="acct-card" class:bad={health.level === 'bad' || health.level === 'none'} class:warn={health.level === 'warn'}>
  <div class="line">
    <span class="mark" style="color: {sc(health.color)}"><UIIcon name={health.icon} size={12} /></span>
    <button use:ro={['updateAccount', 'renameAccount']} class="name" title={$t('account.edit')} on:click={() => openEditAccount(accountKey)}>{accountKey}</button>
    <span class="right">
      <span class="provider">{providerLabel(acct.provider)}</span>
      <AccountMenu {accountKey} credStatus={cred.status} {actionMenuAccount} {rowProps}
        {toggleAccountMenu} {closeAccountMenu} {askDeleteAccount} {openDiscover} {openCreateRepo} {openEditAccount} {openCredChange} />
      {#if deleteMode}
        <button use:ro={'deleteAccount'} class="icon-btn icon-btn-danger btn-delete-x" on:click={() => askDeleteAccount(accountKey)}
          title="{$t('account.delete')} {accountKey}" aria-label="{$t('account.delete')} {accountKey}"><UIIcon name="x" /></button>
      {/if}
    </span>
  </div>
  {#if health.attention || cred.problem}
    <AccountIssue {accountKey} credential={cred} {fixCredential} />
  {:else}
  <div class="line">
    <span class="words" style={health.level === 'ok' || health.level === 'pending' ? '' : `color: ${sc(health.color)}`}
      title={credTip}>{$t(health.key, health.vars)}</span>
    {#if health.fix}
      <span class="right"><button use:ro={'credentialStoreToken'} class="text-btn" on:click={() => fixCredential(accountKey, health.fix)}>{$t(health.fixKey)}</button></span>
    {/if}
  </div>
  {/if}
  {#if profileIssue}
    <div class="line" data-profile-issue>
      <span class="words" style="color: {sc('dirty')}">{$t('account.harnessProfileIssue')}</span>
      <span class="right"><button use:ro={['updateAccount', 'renameAccount']} class="text-btn" on:click={() => openEditAccount(accountKey)}>{$t('account.edit')}</button></span>
    </div>
  {/if}
  {#if outside > 0 && !deleteMode}
    <div class="line" data-tidy-hint>
      <span class="words">{$t(outside === 1 ? 'tidy.hint.one' : 'tidy.hint', { n: outside })}</span>
      <span class="right"><button use:ro={'tidyClones'} class="text-btn" title={$t('tidy.actionTip')} on:click={() => rowProps.openTidy(accountKey)}>{$t('tidy.action')}</button></span>
    </div>
  {/if}
  <div class="line">
    <span class="counts">
      {$t('collapse.clones', { n: total })} ·
      {#if checking}
        {$t('status.checking')}
      {:else if needYou === 0}
        <span style="color: {sc('clean')}">{$t('account.allUpToDate')}</span>
      {:else}
        <span style="color: {sc('behind')}">{$t(needYou === 1 ? 'account.needYouOne' : 'account.needYou', { n: needYou })}</span>
      {/if}
    </span>
    <span class="right">
      {#if !deleteMode}
        <button use:ro={'pullAll'} class="text-btn" on:click={() => pullAccount(accountKey)} disabled={pullBusy || !pullable}
          title={pullable ? $t('account.pullTip') : $t('account.pullNothing')}>{$t('account.pull')}</button>
      {/if}
      <button class="text-btn" on:click={() => openDiscover(accountKey)} disabled={!canDiscover}
        title={canDiscover ? $t('account.findProjects') : $t(DISCOVER_DISABLED)}>{$t('account.find')}</button>
      <button use:ro={'createNewRepo'} class="text-btn" on:click={() => openCreateRepo(accountKey)} disabled={!canCreate}
        title={canCreate ? $t('account.createRepo') : $t(CREATE_DISABLED)}>+ {$t('account.new')}</button>
    </span>
  </div>
</div>
{/if}

<style>
  .acct-card {
    margin: 10px 0 6px; padding: 6px 12px; border: 1px solid var(--border); border-radius: 10px;
    background: var(--bg-card); box-shadow: var(--card-shadow);
    display: flex; flex-direction: column; gap: 1px;
  }
  .acct-card.bad { background: var(--acct-bad-bg); }
  .acct-card.warn { background: var(--acct-warn-bg); }
  /* Tight lines: the card's buttons are shorter than elsewhere, so the three
     lines sit together without gaps that read as blank lines. */
  .line { display: flex; align-items: center; gap: 8px; min-height: 20px; min-width: 0; }
  .acct-card :global(.icon-btn) { height: 22px; }
  .acct-card .text-btn { padding-top: 1px; padding-bottom: 1px; }
  .right { margin-left: auto; display: flex; align-items: center; gap: 6px; flex: none; }
  .mark { width: var(--icon-btn); flex: none; display: inline-flex; justify-content: center; }
  .name {
    min-width: 0; padding: 0; border: none; background: none; cursor: pointer; text-align: left;
    font-size: 15px; font-weight: 700; color: var(--text-primary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .name:hover { text-decoration: underline; text-underline-offset: 3px; }
  .provider { font-size: 11px; font-weight: 600; letter-spacing: 0.3px; color: var(--text-muted); }
  .words, .counts { padding-left: calc(var(--icon-btn) + 8px); font-size: 12px; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .counts { color: var(--text-muted); }
</style>
