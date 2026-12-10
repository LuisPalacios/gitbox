<script lang="ts">
  // An account's page in the content area (#635), laid out like
  // Preferences: Back, the account and the session it belongs to, an index
  // with Settings and Check, and the chosen section. A remote session's
  // header takes its tint, so I always see which computer's account I am
  // looking at.
  import UIIcon from '../../UIIcon.svelte';
  import AccountSettings from './AccountSettings.svelte';
  import AccountCheck from './AccountCheck.svelte';
  import { remoteTextHost } from '../../stores';
  import { t } from '../../i18n';
  import type { HealthFix } from '../../status';
  import type { CredentialStatus } from '../../types';

  export let accountKey: string;
  export let section: 'settings' | 'check';
  export let tidyRequest: { repos: string[]; n: number } | null = null;
  export let credStatuses: Record<string, CredentialStatus>;
  export let rankOf: (key: string) => number;
  export let retryCredential: (accountKey: string) => void;
  export let fixCredential: (accountKey: string, fix: HealthFix) => void;
  export let reloadFromDisk: () => Promise<void>;
  // onRenamed follows a rename; onClose goes back to the account's clones.
  export let onRenamed: (newKey: string) => void;
  export let onClose: (accountKey: string) => void;

  const SECTIONS = [
    { id: 'settings', title: 'accountPage.settings' },
    { id: 'check', title: 'accountPage.check' },
  ] as const;

  let check: AccountCheck;
  let checking = false;
</script>

<div class="acct-page" data-account-page={accountKey}>
  <header class="acct-head" class:remote={!!$remoteTextHost}>
    <button type="button" class="acct-back" data-account-back on:click={() => onClose(accountKey)}><UIIcon name="arrow-left" size={14} inline /> {$t('prefs.back')}</button>
    <h2 class="acct-title"><bdi translate="no">{accountKey}</bdi></h2>
    <span class="acct-session" data-account-session>{$remoteTextHost || $t('tabs.local')}</span>
  </header>

  <div class="acct-body">
    <nav class="acct-index" aria-label={$t('accountPage.index')}>
      <ul>
        {#each SECTIONS as s (s.id)}
          <li>
            <button type="button" class="index-btn" class:index-current={section === s.id} aria-current={section === s.id ? 'page' : undefined}
              data-account-section={s.id} on:click={() => { section = s.id; }}>{$t(s.title)}</button>
          </li>
        {/each}
      </ul>
    </nav>

    <div class="acct-main">
      <div class="acct-crumbs">
        <nav class="crumbs" aria-label={$t('prefs.breadcrumb')}>
          <span translate="no">{accountKey}</span><span aria-hidden="true">›</span><span>{$t(section === 'check' ? 'accountPage.check' : 'accountPage.settings')}</span>
        </nav>
        {#if section === 'check'}
          <button class="btn-cancel" data-check-again on:click={() => check?.checkAgain()} disabled={checking}>{$t('prefs.systemCheck.again')}</button>
        {/if}
      </div>
      {#if section === 'check'}
        <AccountCheck bind:this={check} bind:loading={checking} {accountKey} {credStatuses} {rankOf} {retryCredential} {fixCredential}
          {reloadFromDisk} {tidyRequest} onShowClones={onClose} onSettings={() => { section = 'settings'; }} />
      {:else}
        <AccountSettings {accountKey} {reloadFromDisk} {onRenamed} onDone={onClose} />
      {/if}
    </div>
  </div>
</div>

<style>
  .acct-page { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .acct-head { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; padding: 4px 24px 12px; border-bottom: 1px solid var(--border); }
  .acct-back {
    padding: 4px 10px; font: inherit; font-size: 12px; border-radius: 6px; cursor: pointer;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-primary);
  }
  .acct-back:hover { background: var(--bg-hover); }
  .acct-title { margin: 0; font-size: 15px; font-weight: 700; color: var(--text-primary); }
  .acct-session { font-size: 12px; color: var(--text-muted); }
  .acct-session::before { content: '·'; margin-right: 8px; }
  /* A remote session's header takes the solid shade of its tint, as
     Preferences does (#618). */
  :global(html[data-remote-tint]) .acct-head.remote { padding-top: 10px; background: var(--tint-chip-bg); border-bottom-color: var(--tint-chip-bg); }
  :global(html[data-remote-tint]) .acct-head.remote .acct-title,
  :global(html[data-remote-tint]) .acct-head.remote .acct-session { color: var(--tint-chip-fg); }
  :global(html[data-remote-tint]) .acct-head.remote .acct-back { color: var(--tint-chip-fg); border-color: var(--tint-chip-fg2); }
  :global(html[data-remote-tint]) .acct-head.remote .acct-back:hover { background: var(--tint-chip-hover); }
  .acct-body { flex: 1; min-height: 0; display: flex; }
  .acct-index { width: 180px; flex-shrink: 0; overflow-y: auto; padding: 12px 8px 12px 16px; border-right: 1px solid var(--border); }
  .acct-index ul { list-style: none; margin: 0; padding: 0; }
  .index-btn {
    display: block; width: 100%; text-align: left; border: none; background: none; cursor: pointer;
    font: inherit; font-size: 12px; border-radius: 5px; padding: 4px 8px; color: var(--text-secondary);
  }
  .index-btn:hover { background: var(--bg-hover); color: var(--text-primary); }
  .index-current { background: var(--bg-hover); color: var(--text-primary); font-weight: 600; }
  .acct-main { flex: 1; min-width: 0; overflow-y: auto; padding: 8px 24px 24px; }
  .acct-crumbs { display: flex; align-items: center; gap: 12px; padding: 8px 0 10px; max-width: 820px; }
  .crumbs { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-muted); }
  .acct-crumbs .btn-cancel { margin-left: auto; }
  /* A narrow window keeps the sections as a row above the content. */
  @container content (max-width: 620px) {
    .acct-body { flex-direction: column; }
    .acct-index { width: auto; border-right: none; border-bottom: 1px solid var(--border); padding: 6px 12px; }
    .acct-index ul { display: flex; gap: 4px; }
    .acct-head, .acct-main { padding-left: 12px; padding-right: 12px; }
  }
</style>
