<script lang="ts">
  // The clone's Git configuration, explained (#476): a file-style box with
  // each effective value, its Git key and where it comes from. Repair, Fix
  // credential and Open .git/config appear only when a value does not match
  // the account; a credential that failed or expires keeps Fix credential.
  import UIIcon from '../UIIcon.svelte';
  import { onDestroy } from 'svelte';
  import { bridge } from '../bridge';
  import { t, languageStore } from '../i18n';
  import { ro } from '../ro';
  import { capabilities, themeStore } from '../stores';
  import { statusColor } from '../status';
  import type { CredentialStatus, IdentityProof, ProofOverride, ProofSetting } from '../types';

  export let source: string;
  export let repo: string;
  export let credentialStatus: CredentialStatus | undefined;
  export let onFixCredential: () => void;

  let proof: IdentityProof | null = null;
  let loading = false;
  let busy = false;
  let actionError = '';
  let request = 0;
  onDestroy(() => { request++; });

  $: void load(source, repo, credentialStatus);

  // Every value matches unless the proof is unsafe (a mismatch, or settings
  // Gitbox could not read). A warning is about the credential, not a value.
  $: matches = !!proof && proof.verdict !== 'unsafe';
  $: credentialProblem = !!proof && (proof.reason === 'checkFailed' || proof.reason === 'expires');
  $: settings = proof?.settings ?? [];
  $: differing = settings.filter((s) => s.conflicts.length > 0).length;

  const SOURCES = new Set(['local', 'worktree', 'global', 'system', 'include', 'command', 'environment', 'url', 'account', 'unset']);
  function sourceLabel(scope: string): string {
    return $t(`proof.from.${SOURCES.has(scope) ? scope : 'unknown'}`);
  }

  function shown(s: ProofSetting): string {
    if (s.key === 'credential.helper') {
      return proof?.helperChain.map((helper) => $t(`proof.helper.${helper}`)).join(' → ') || $t('proof.notSet');
    }
    if (s.value === 'redacted') return $t('proof.helper.redacted');
    return s.value || $t('proof.notSet');
  }

  function conflictText(c: ProofOverride, s: ProofSetting): string {
    if (c.scope === 'environment') return $t('proof.conflict.environment', { key: c.key });
    if (c.key === 'url.*.insteadOf') return $t('proof.conflict.rewrite');
    if (!c.scope) return $t('proof.conflict.missing');
    if (c.key === s.key) return $t('proof.conflict.differs', { source: sourceLabel(c.scope) });
    return $t('proof.conflict.overrides', { key: c.key, source: sourceLabel(c.scope) });
  }

  function expectedFromProject(s: ProofSetting): boolean {
    return (s.key === 'user.name' && proof?.nameSource === 'repo') || (s.key === 'user.email' && proof?.emailSource === 'repo');
  }

  $: accountLine = proof ? [proof.account, proof.username && proof.server ? `${proof.username} @ ${proof.server}` : proof.server].filter(Boolean).join(' · ') : '';

  async function load(source: string, repo: string, _credentialStatus: CredentialStatus | undefined) {
    const id = ++request;
    loading = true;
    try {
      const result = await bridge.getIdentityProof(source, repo);
      if (id === request) proof = result;
    } catch {
      if (id === request) proof = null;
    } finally {
      if (id === request) loading = false;
    }
  }

  async function runAction(action: () => Promise<void>, errorKey: string, refresh: boolean) {
    busy = true;
    actionError = '';
    try {
      await action();
    } catch {
      actionError = errorKey;
    } finally {
      if (refresh) await load(source, repo, credentialStatus);
      busy = false;
    }
  }
</script>

{#if loading && !proof}
  <p class="identity-note" role="status">{$t('proof.loading')}</p>
{:else if !proof}
  <p class="identity-note" role="status">{$t('proof.unavailable')}</p>
{:else}
  <div class="identity-proof" aria-busy={loading}>
    <div class="summary" data-state={matches ? 'match' : 'mismatch'}>
      <p class="verdict" role="status">
        {#if matches}
          <span class="verdict-mark" style="color: {statusColor('clean', $themeStore)}" ><UIIcon name="check" size={14} inline /></span>
          {$t('proof.allMatch', { account: proof.account })}
        {:else if differing > 0}
          <span class="verdict-mark"><UIIcon name="x" size={14} inline /></span>
          {$t('proof.someDiffer', { n: differing, account: proof.account })}
        {:else}
          <span class="verdict-mark"><UIIcon name="x" size={14} inline /></span>
          {$t(`proof.reason.${proof.reason || 'unavailable'}`)}
        {/if}
        <button type="button" class="link-btn" disabled={busy || loading} on:click={() => load(source, repo, credentialStatus)}>{$t('proof.refresh')}</button>
      </p>
      {#if matches && proof.reason}<p class="identity-note">{$t(`proof.reason.${proof.reason}`)}</p>{/if}
      {#if !matches || credentialProblem}
        <div class="actions">
          {#if !matches}
            <button type="button" class="text-btn" use:ro={'repairRepoIdentity'} disabled={busy || loading}
              on:click={() => runAction(() => bridge.repairRepoIdentity(source, repo), 'proof.repairError', true)}>{$t('proof.repair')}</button>
          {/if}
          <button type="button" class="text-btn" disabled={busy || loading} on:click={onFixCredential}>{$t('proof.fix')}</button>
          {#if !matches && $capabilities.localEditor}
            <button type="button" class="text-btn" use:ro={'openRepoConfigInEditor'} disabled={busy}
              on:click={() => runAction(() => bridge.openRepoConfigInEditor(source, repo), 'proof.editorError', false)}>{$t('proof.edit')}</button>
          {/if}
        </div>
      {/if}
      {#if actionError}<p class="identity-note" role="alert">{$t(actionError)}</p>{/if}
    </div>

    {#if settings.length}
      <figure class="config-file" aria-labelledby="config-file-title-{source}-{repo}">
        <figcaption id="config-file-title-{source}-{repo}">{$t('proof.boxTitle')}</figcaption>
        <ul class="config-rows">
          <li class="config-row" data-key="account">
            <div class="row-head">
              <span class="row-name">{$t('proof.account')}</span>
              <span class="row-source" data-source="account">{$t('proof.from.account')}</span>
            </div>
            <code class="row-code" translate="no"># {accountLine}</code>
          </li>
          {#each settings as s (s.key)}
            <li class="config-row" data-key={s.key} data-mismatch={s.conflicts.length > 0 ? 'true' : undefined}>
              <div class="row-head">
                <span class="row-name">{$t(`proof.field.${s.key}`)}</span>
                <span class="row-source" data-source={s.source}>{sourceLabel(s.source)}</span>
              </div>
              <div class="row-code"><code translate="no">{s.key} =</code> <span class="row-value" class:hidden-value={s.value === 'redacted' || (!s.value && s.key !== 'credential.helper')} translate="no">{shown(s)}</span></div>
              {#if expectedFromProject(s)}<p class="row-note">{$t('proof.expectedFromProject')}</p>{/if}
              {#each s.conflicts as c}
                <p class="row-reason">{conflictText(c, s)}</p>
              {/each}
            </li>
            {#if s.key === 'credential.helper' && proof.credentialFile}
              <li class="config-row" data-key="credential-file">
                <div class="row-head">
                  <span class="row-name">{$t('proof.file')}</span>
                  <span class="row-source" data-source="account">{$t('proof.from.account')}</span>
                </div>
                <code class="row-code" translate="no">{proof.credentialFile}</code>
              </li>
            {/if}
          {/each}
        </ul>
      </figure>
    {/if}
    <p class="identity-note verified">
      {$t('proof.lastVerified')}: {proof.lastVerified ? new Date(proof.lastVerified).toLocaleString($languageStore) : $t('proof.never')}
    </p>
  </div>
{/if}

<style>
  .identity-note { margin: 0; color: var(--text-secondary); }
  .identity-proof { display: grid; gap: 8px; }
  .summary { display: grid; gap: 6px; }
  .verdict { margin: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px; color: var(--text-primary); }
  .verdict-mark { font-weight: 700; }
  .summary[data-state="mismatch"] .verdict-mark { color: var(--alert); }
  .link-btn {
    padding: 0; border: none; background: none; cursor: pointer; font: inherit;
    color: var(--text-workspace); text-decoration: underline; text-underline-offset: 2px;
  }
  .link-btn:hover:not(:disabled) { color: var(--text-primary); }
  .link-btn:disabled { opacity: 0.4; cursor: default; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; }
  .verified { font-size: 11px; color: var(--text-muted); }

  /* The file-style box: a title bar over monospace rows. */
  .config-file { margin: 0; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; background: var(--bg-base); }
  .config-file figcaption {
    padding: 4px 10px; border-bottom: 1px solid var(--border); background: var(--bg-hover);
    font-family: 'SF Mono', 'Cascadia Code', 'Consolas', monospace; font-size: 11px; color: var(--text-secondary);
  }
  .config-rows { list-style: none; margin: 0; padding: 2px 0; }
  .config-row { padding: 5px 10px; border-left: 3px solid transparent; }
  .config-row + .config-row { border-top: 1px solid var(--border); }
  .config-row[data-mismatch] { background: rgba(var(--alert-rgb), 0.1); border-left-color: var(--alert); }
  .row-head { display: flex; align-items: baseline; gap: 8px; }
  .row-name { color: var(--text-primary); font-weight: 600; }
  .row-source {
    margin-left: auto; flex: none; padding: 0 6px; border: 1px solid var(--border); border-radius: 9px;
    font-size: 10px; color: var(--text-secondary); white-space: nowrap;
  }
  .row-code {
    display: block; margin-top: 2px; overflow-wrap: anywhere;
    font-family: 'SF Mono', 'Cascadia Code', 'Consolas', monospace; font-size: 11px; color: var(--text-secondary);
  }
  .row-code code { font: inherit; color: var(--text-muted); }
  .row-value { color: var(--text-primary); }
  .row-value.hidden-value { color: var(--text-muted); font-style: italic; }
  .row-note { margin: 2px 0 0; font-size: 11px; color: var(--text-muted); }
  .row-reason { margin: 2px 0 0; font-size: 11px; color: var(--alert); }
</style>
