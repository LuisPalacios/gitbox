<script lang="ts">
  // Account check (#635): one account's health in one place. Health lists
  // what works and what needs me: the credential, the provider's API, the
  // identity, the account folder in each root and the clones that need me.
  // Clone locations says where the clones live and offers Tidy up for the
  // ones outside the account folder. Nothing here changes anything on its
  // own; Tidy up opens its own window.
  import { fade, slide } from 'svelte/transition';
  import { get } from 'svelte/store';
  import UIIcon from '../UIIcon.svelte';
  import { bridgeFor } from '../bridge';
  import { accounts, activeSession, configStore, repoStates, sources, themeStore } from '../stores';
  import { accountHealth, canDiscoverWith, DISCOVER_DISABLED, statusColor } from '../status';
  import { derivePresentation, CALM_RANK } from '../presentation';
  import { accountCheckFor } from '../accountCheck';
  import { t } from '../i18n';
  import { ro } from '../ro';
  import { dismiss } from '../dismiss';
  import type { AccountCheckDTO, CredentialStatus } from '../types';

  export let credStatuses: Record<string, CredentialStatus>;
  export let rankOf: (key: string) => number;
  export let openTidy: (accountKey: string, repos?: string[]) => void;
  export let retryCredential: (accountKey: string) => void;

  // At most this many clones that need me are named; the rest are counted.
  const NAMED = 8;

  let accountKey: string | null = null;
  let session = get(activeSession);
  let data: AccountCheckDTO | null = null;
  let loading = false;
  let error = '';
  let seenRevision: number | undefined;

  $: if ($accountCheckFor) {
    open($accountCheckFor);
    accountCheckFor.set(null);
  }

  function open(key: string) {
    session = get(activeSession);
    accountKey = key;
    data = null;
    seenRevision = get(configStore)?.revision;
    void load(key);
  }

  async function load(key: string) {
    loading = true;
    error = '';
    try {
      const result = await bridgeFor(session).accountCheck(key);
      if (accountKey === key) data = result;
    } catch (e: any) {
      if (accountKey === key) error = e?.message || String(e);
    } finally {
      loading = false;
    }
  }

  // A saved config, a tidy-up for example, reads the locations again.
  $: if (accountKey && $configStore && $configStore.revision !== seenRevision) {
    seenRevision = $configStore.revision;
    void load(accountKey);
  }

  function checkAgain() {
    if (!accountKey) return;
    retryCredential(accountKey);
    void load(accountKey);
  }

  function close() {
    accountKey = null;
  }

  function tidy() {
    if (accountKey) openTidy(accountKey);
  }

  $: acct = accountKey ? $accounts[accountKey] : undefined;
  $: cred = (accountKey && credStatuses[accountKey]) || ({ status: 'unknown' } as CredentialStatus);
  $: health = accountHealth(cred.status, cred.expiresAt);
  $: credType = acct?.default_credential_type || 'gcm';
  $: expiresOn = cred.expiresAt ? $t('health.expiresOn', { date: new Date(cred.expiresAt).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }) }) : '';
  $: apiOk = canDiscoverWith(cred.status);
  $: identity = acct?.name && acct?.email ? `${acct.name} <${acct.email}>` : '';
  $: keys = Object.entries($sources)
    .filter(([, s]) => s.account === accountKey)
    .flatMap(([sk, s]) => Object.keys(s.repos).map((r) => `${sk}/${r}`));
  $: needing = keys.filter((k) => rankOf(k) < CALM_RANK).map((k) => ({ key: k, p: derivePresentation($repoStates[k]) }));
  $: sc = (s: string) => statusColor(s, $themeStore);
</script>

{#if accountKey}
  <div class="overlay" use:dismiss={close} transition:fade={{ duration: 120 }}>
    <div class="modal modal-check" role="dialog" aria-modal="true" data-account-check transition:slide={{ duration: 180 }}>
      <div class="modal-head">
        <h3>{$t('check.title', { account: accountKey })}</h3>
        <button class="btn-x" on:click={close} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        <div class="tiles">
          <div class="tile" class:bad={health.level === 'bad' || health.level === 'none'} class:warn={health.level === 'warn'} data-check-tile="credential">
            <span class="tile-mark" style="color: {sc(health.color)}"><UIIcon name={health.icon} size={14} /></span>
            <span>{$t(health.key, health.vars)}</span>
          </div>
          <div class="tile" class:warn={needing.length > 0} data-check-tile="clones">
            {#if needing.length === 0}
              <span class="tile-mark ok"><UIIcon name="check" size={14} /></span>
              <span>{$t('account.allUpToDate')}</span>
            {:else}
              <span class="tile-mark warn"><UIIcon name="warning" size={14} /></span>
              <span>{$t(needing.length === 1 ? 'account.needYouOne' : 'account.needYou', { n: needing.length })}</span>
            {/if}
          </div>
          {#if data}
            <div class="tile" data-check-tile="locations">
              {#if data.outside === 0}
                <span class="tile-mark ok"><UIIcon name="check" size={14} /></span>
                <span>{$t('check.tile.inFolder')}</span>
              {:else}
                <span class="tile-mark"><UIIcon name="folder" size={14} /></span>
                <span>{$t(data.outside === 1 ? 'tidy.hint.one' : 'tidy.hint', { n: data.outside })}</span>
              {/if}
            </div>
          {/if}
        </div>

        <h4 class="check-heading">{$t('check.health')}</h4>
        <ul class="check-rows" data-check-health>
          <li data-check-row="credential">
            <span class="row-mark" style="color: {sc(health.color)}"><UIIcon name={health.icon} size={14} /></span>
            <span>{$t('check.credential', { type: credType })}: {$t(health.key, health.vars)}{expiresOn ? ` · ${expiresOn}` : ''}</span>
          </li>
          <li data-check-row="api">
            {#if apiOk}
              <span class="row-mark ok"><UIIcon name="check" size={14} /></span>
              <span>{$t('check.api.ok')}</span>
            {:else}
              <span class="row-mark warn"><UIIcon name="warning" size={14} /></span>
              <span>{$t(DISCOVER_DISABLED)}</span>
            {/if}
          </li>
          <li data-check-row="identity">
            {#if identity}
              <span class="row-mark ok"><UIIcon name="check" size={14} /></span>
              <span>{$t('check.identity')}: <bdi>{identity}</bdi></span>
            {:else}
              <span class="row-mark warn"><UIIcon name="warning" size={14} /></span>
              <span>{$t('check.identity.missing')}</span>
            {/if}
          </li>
          {#if data}
            {#each data.folders as folder (folder.path)}
              <li data-check-row="folder">
                {#if folder.exists}
                  <span class="row-mark ok"><UIIcon name="check" size={14} /></span>
                  <span>{$t('check.folder')}: <code>{folder.path}</code></span>
                {:else}
                  <span class="row-mark muted"><UIIcon name="folder" size={14} /></span>
                  <span>{$t('check.folder')}: <code>{folder.path}</code> · {$t('check.folder.missing')}</span>
                {/if}
              </li>
            {/each}
          {/if}
          <li data-check-row="clones">
            {#if needing.length === 0}
              <span class="row-mark ok"><UIIcon name="check" size={14} /></span>
              <span>{$t('collapse.clones', { n: keys.length })} · {$t('account.allUpToDate')}</span>
            {:else}
              <span class="row-mark warn"><UIIcon name="warning" size={14} /></span>
              <span>{$t(needing.length === 1 ? 'account.needYouOne' : 'account.needYou', { n: needing.length })}:</span>
            {/if}
          </li>
          {#if needing.length > 0}
            <li class="sub">
              <ul class="needing" data-check-needing>
                {#each needing.slice(0, NAMED) as { key, p } (key)}
                  <li><span class="clone-name">{key.slice(key.indexOf('/') + 1)}</span> <span style="color: {sc(p.colour)}">{$t(p.labelKey, p.vars)}</span></li>
                {/each}
                {#if needing.length > NAMED}
                  <li class="more">{$t('check.clones.more', { n: needing.length - NAMED })}</li>
                {/if}
              </ul>
            </li>
          {/if}
        </ul>

        <h4 class="check-heading">{$t('check.locations')}</h4>
        {#if loading && !data}
          <p class="check-text">{$t('check.loading')}</p>
        {:else if data}
          <ul class="check-rows" data-check-locations>
            <li data-check-row="inside">
              <span class="row-mark ok"><UIIcon name="check" size={14} /></span>
              <span>{$t(data.inside === 1 ? 'check.inside.one' : 'check.inside', { n: data.inside })}</span>
            </li>
            {#if data.outside > 0}
              <li data-check-row="outside">
                <span class="row-mark"><UIIcon name="folder" size={14} /></span>
                <span>{$t(data.outside === 1 ? 'check.outside.one' : 'check.outside', { n: data.outside })}</span>
                <button use:ro={'tidyClones'} class="text-btn row-action" data-check-tidy title={$t('tidy.actionTip')} on:click={tidy}>{$t('tidy.action')}</button>
              </li>
            {/if}
            {#if data.stay > 0}
              <li data-check-row="stay">
                <span class="row-mark muted"><UIIcon name="container" size={14} /></span>
                <span>{$t(data.stay === 1 ? 'check.stay.one' : 'check.stay', { n: data.stay })}</span>
              </li>
            {/if}
            {#if data.missing > 0}
              <li data-check-row="missing">
                <span class="row-mark muted"><UIIcon name="status-dashed" size={14} /></span>
                <span>{$t(data.missing === 1 ? 'check.missing.one' : 'check.missing', { n: data.missing })}</span>
              </li>
            {/if}
          </ul>
        {/if}
        {#if error}<p class="check-bad">{error}</p>{/if}
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" data-check-again on:click={checkAgain} disabled={loading}>{$t('prefs.systemCheck.again')}</button>
        <button class="btn-add" on:click={close}>{$t('common.close')}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .modal-check { width: 600px; max-width: calc(100vw - 32px); }
  .tiles { display: flex; gap: 8px; flex-wrap: wrap; margin: 0 0 6px; }
  .tile { flex: 1 1 150px; display: flex; gap: 6px; align-items: center; padding: 8px 10px; border: 1px solid var(--border); border-radius: 8px; font-size: 12px; color: var(--text-primary); background: var(--bg-card); }
  .tile.bad { background: var(--acct-bad-bg); }
  .tile.warn { background: var(--acct-warn-bg); }
  .tile-mark, .row-mark { flex: none; display: inline-flex; color: var(--text-secondary); }
  .tile-mark.ok, .row-mark.ok { color: var(--state-success); }
  .tile-mark.warn, .row-mark.warn { color: var(--state-attention); }
  .row-mark.muted { color: var(--text-muted); }
  .row-mark.ok :global(svg path), .tile-mark.ok :global(svg path) { stroke-width: 3; }
  .check-heading { font-size: 12px; font-weight: 600; color: var(--text-secondary); text-transform: uppercase; letter-spacing: 0.04em; margin: 14px 0 6px; }
  .check-rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--text-primary); }
  .check-rows > li { display: flex; gap: 8px; align-items: center; min-width: 0; }
  .check-rows code { font-size: 12px; }
  .check-rows > li.sub { display: block; padding-left: 22px; }
  .needing { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; font-size: 12px; }
  .clone-name { font-weight: 600; }
  .more { color: var(--text-secondary); }
  .row-action { margin-left: auto; }
  .check-text { font-size: 13px; color: var(--text-secondary); margin: 0; }
  .check-bad { font-size: 12px; color: var(--state-danger); }
</style>
