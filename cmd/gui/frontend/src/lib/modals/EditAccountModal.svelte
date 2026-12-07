<script lang="ts">
  import UIIcon from '../UIIcon.svelte';
  // Edit an account's key, provider, URL, username and commit identity,
  // how many fetches may run at once on its server, and its AI harness
  // folders (#520).
  import { fade, slide } from 'svelte/transition';
  import { bridge, bridgeFor } from '../bridge';
  import { get } from 'svelte/store';
  import { accounts, activeSession, configStore } from '../stores';
  import { dismiss } from '../dismiss';
  import CredentialSteps from '../CredentialSteps.svelte';
  import type { CredentialStepReport, HarnessProfileTarget } from '../types';
  import { ro } from '../ro';
  import Rich from '../Rich.svelte';
  import { t } from '../i18n';

  export let reloadFromDisk: () => Promise<void>;
  // maxFetchConcurrency is the backend's global fetch cap
  // (fetchAllConcurrency in cmd/gui/limits.go) and defaultFetchConcurrency
  // its per-server default (fetchPerHostConcurrency); a Go test keeps them
  // equal.
  const maxFetchConcurrency = 8;
  const defaultFetchConcurrency = 2;
  const fetchLimits = Array.from({ length: maxFetchConcurrency }, (_, i) => i + 1);

  let editAccountModal: string | null = null;
  let editAccountError = '';
  let report: CredentialStepReport | null = null;
  let busy = false;
  let editAcct = { key: '', provider: '', url: '', username: '', name: '', email: '', fetchConcurrency: 0 };
  // A Bitbucket account's user name is the workspace that discovery lists (#533).
  $: workspaceField = editAcct.provider === 'bitbucket';
  // The account's harness folders by harness command, edited as text; the
  // host checks each one when it saves.
  let profiles: Record<string, string> = {};
  let profileTargets: HarnessProfileTarget[] = [];
  $: profileIssues = (editAccountModal && $configStore?.harnessProfileIssues?.[editAccountModal]) || {};
  // A configured folder whose harness this build does not list stays
  // editable, so it can be cleared.
  $: profileRows = [
    ...profileTargets,
    ...Object.keys(profiles).filter((command) => !profileTargets.some((p) => p.command === command)).map((command) => ({ command, name: command, variable: '' })),
  ];

  export function openEditAccount(key: string) {
    const acct = $accounts[key];
    if (!acct) return;
    editAcct = {
      key: acct.credential_transition?.rename_to || key,
      provider: acct.provider || '',
      url: acct.url || '',
      username: acct.username || '',
      name: acct.name || '',
      email: acct.email || '',
      fetchConcurrency: acct.fetch_concurrency || 0,
    };
    profiles = { ...(acct.harness_profiles ?? {}) };
    if (!profileTargets.length) bridge.harnessProfileTargets().then((list) => { profileTargets = list ?? []; }).catch(() => { profileTargets = []; });
    editAccountError = '';
    report = null;
    editAccountModal = key;
  }

  async function submitEditAccount() {
    // The session the action started in, captured before any await (#382).
    const api = bridgeFor(get(activeSession));
    if (!editAccountModal || busy) return;
    editAccountError = '';
    const newKey = editAcct.key.trim();
    if (!newKey) { editAccountError = $t('accountForm.keyRequired'); return; }
    if (!/^[a-zA-Z0-9][a-zA-Z0-9-]*$/.test(newKey)) { editAccountError = $t('accountForm.keyFormat'); return; }
    if (!editAcct.url.trim()) { editAccountError = $t('accountForm.urlRequired'); return; }
    if (!editAcct.username.trim()) { editAccountError = $t(workspaceField ? 'accountForm.workspaceRequired' : 'accountForm.usernameRequired'); return; }
    busy = true;
    try {
      const pending = $accounts[editAccountModal]?.credential_transition;
      const oldKey = pending?.previous_key || editAccountModal;
      if (newKey !== oldKey) {
        report = await api.renameAccount(oldKey, newKey);
        if (report.steps.some(step => step.name === 'save' && step.ok)) editAccountModal = newKey;
        await reloadFromDisk();
        if (!report.ok) return;
        editAccountModal = newKey;
      }
      const harnessProfiles = Object.fromEntries(Object.entries(profiles).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v));
      await api.updateAccount({ ...editAcct, key: newKey, harnessProfiles });
      await reloadFromDisk();
      editAccountModal = null;
    } catch (e: any) {
      editAccountError = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
</script>

{#if editAccountModal}
  <div class="overlay" use:dismiss={() => { if (!busy) editAccountModal = null; }} transition:fade={{ duration: 120 }}>
    <div class="modal modal-account" role="dialog" aria-modal="true" transition:slide={{ duration: 180 }}>
      <div class="modal-head">
        <h3>{$t('account.edit')}</h3>
        <button class="btn-x" on:click={() => { if (!busy) editAccountModal = null; }} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        {#if report}
          <CredentialSteps {report} />
        {/if}
        {#if editAccountError}
          <p class="form-error">{editAccountError}</p>
        {/if}
        <div class="form-row">
          <label class="form-label" for="ea-key">{$t('accountForm.key')}</label>
          <input class="form-input" id="ea-key" bind:value={editAcct.key} disabled={busy || !!$accounts[editAccountModal]?.credential_transition} placeholder={$t('editAccount.keyPlaceholder')} />
        </div>
        <div class="form-row">
          <label class="form-label" for="ea-provider">{$t('accountForm.provider')}</label>
          <select class="form-input" id="ea-provider" bind:value={editAcct.provider}>
            <option value="github">GitHub</option>
            <option value="gitlab">GitLab</option>
            <option value="gitea">Gitea</option>
            <option value="forgejo">Forgejo</option>
            <option value="bitbucket">Bitbucket</option>
          </select>
        </div>
        <div class="form-row">
          <label class="form-label" for="ea-url">URL</label>
          <input class="form-input" id="ea-url" bind:value={editAcct.url} />
        </div>
        <div class="form-row">
          <label class="form-label" for="ea-user">{$t(workspaceField ? 'accountForm.workspace' : 'accountForm.username')}</label>
          <input class="form-input" id="ea-user" bind:value={editAcct.username} />
        </div>
        <p class="form-hint">{$t(workspaceField ? 'accountForm.workspaceHint' : 'accountForm.usernameHint')}</p>
        <fieldset class="form-fieldset">
          <legend class="form-fieldset-legend">{$t('accountForm.identity')}</legend>
          <p class="form-fieldset-hint"><Rich key="editAccount.identityHint" /></p>
          <div class="form-row">
            <label class="form-label" for="ea-name">{$t('accountForm.name')}</label>
            <input class="form-input" id="ea-name" bind:value={editAcct.name} />
          </div>
          <div class="form-row">
            <label class="form-label" for="ea-email">{$t('onboard.email')}</label>
            <input class="form-input" id="ea-email" bind:value={editAcct.email} />
          </div>
        </fieldset>
        <div class="form-row">
          <label class="form-label" for="ea-fetch">{$t('editAccount.fetchConcurrency')}</label>
          <select class="form-input" id="ea-fetch" bind:value={editAcct.fetchConcurrency}>
            <option value={0}>{$t('editAccount.fetchConcurrencyDefault', { n: defaultFetchConcurrency })}</option>
            {#each fetchLimits as n}
              <option value={n}>{n}</option>
            {/each}
          </select>
        </div>
        <p class="form-hint">{$t('editAccount.fetchConcurrencyHint', { n: defaultFetchConcurrency })}</p>
        {#if profileRows.length}
          <fieldset class="form-fieldset" data-harness-profiles>
            <legend class="form-fieldset-legend">{$t('editAccount.harnessProfiles')}</legend>
            <p class="form-fieldset-hint">{$t('editAccount.harnessProfilesHint')}</p>
            {#each profileRows as target (target.command)}
              <div class="form-row">
                <label class="form-label" for="ea-profile-{target.command}" translate="no">{target.name}</label>
                <input class="form-input" id="ea-profile-{target.command}" bind:value={profiles[target.command]}
                  placeholder={target.variable} spellcheck="false" autocomplete="off" />
              </div>
              {#if profileIssues[target.command] === 'missing'}
                <p class="form-hint profile-issue" data-profile-issue={target.command}>{$t('editAccount.harnessProfileMissing')}</p>
              {:else if profileIssues[target.command] === 'invalid'}
                <p class="form-hint profile-issue" data-profile-issue={target.command}>{$t('editAccount.harnessProfileInvalid')}</p>
              {/if}
            {/each}
          </fieldset>
        {/if}
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" on:click={() => { if (!busy) editAccountModal = null; }}>{$t('common.cancel')}</button>
        <button use:ro={['renameAccount', 'updateAccount']} class="btn-add" on:click={submitEditAccount} disabled={busy}>{report && !report.ok || ($accounts[editAccountModal]?.credential_transition?.previous_key || $accounts[editAccountModal]?.credential_transition?.rename_to) ? $t('cred.transitionRetry') : $t('common.save')}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .profile-issue { background: var(--acct-warn-bg); padding: 2px 6px; border-radius: 4px; }
</style>
