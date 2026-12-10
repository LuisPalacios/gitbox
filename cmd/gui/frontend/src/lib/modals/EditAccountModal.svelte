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
  import type { AccountRenamePlanDTO, CredentialStepReport, HarnessProfileTarget } from '../types';
  import { ro } from '../ro';
  import { openAccountCheck } from '../accountCheck';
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
  // The account folder as it is (#634), and the plan of a rename waiting
  // for the user's go-ahead in the warning.
  let folder: AccountRenamePlanDTO | null = null;
  let renamePlan: AccountRenamePlanDTO | null = null;
  // While I type a new key, a folder that follows the key shows where it
  // goes: the last part of its path becomes the key. The warning on Save
  // still asks the host what really moves.
  const keyPattern = /^[a-zA-Z0-9][a-zA-Z0-9-]*$/;
  $: typedKey = editAcct.key.trim();
  $: keyChanged = !!editAccountModal && typedKey !== '' && typedKey !== editAccountModal;
  // A key the host would refuse says so as I type, instead of the folder
  // quietly showing its old place.
  $: keyInvalid = keyChanged && !keyPattern.test(typedKey);
  $: folderAfter = folder?.follows && keyChanged && !keyInvalid
    ? folder.target.replace(/[^/\\]+$/, typedKey)
    : '';
  const conflictKey: Record<string, string> = {
    exists: 'renameAccount.conflict.exists',
    otherVolume: 'renameAccount.conflict.otherVolume',
    unavailable: 'renameAccount.conflict.unavailable',
  };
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
    renamePlan = null;
    folder = null;
    editAccountModal = key;
    bridgeFor(get(activeSession)).accountRenamePlan(key, key).then((p) => { if (editAccountModal === key) folder = p; }).catch(() => { folder = null; });
  }

  function close() {
    if (busy) return;
    if (renamePlan) { renamePlan = null; return; }
    editAccountModal = null;
  }

  // validate returns the first problem of the form, or ''.
  function validate(newKey: string): string {
    if (!newKey) return $t('accountForm.keyRequired');
    if (!keyPattern.test(newKey)) return $t('accountForm.keyFormat');
    if (!editAcct.url.trim()) return $t('accountForm.urlRequired');
    if (!editAcct.username.trim()) return $t(workspaceField ? 'accountForm.workspaceRequired' : 'accountForm.usernameRequired');
    return '';
  }

  // A new key renames the account and its folder: show what changes first.
  async function requestSave() {
    if (!editAccountModal || busy) return;
    editAccountError = '';
    const newKey = editAcct.key.trim();
    const problem = validate(newKey);
    if (problem) { editAccountError = problem; return; }
    if ($accounts[editAccountModal]?.credential_transition || newKey === editAccountModal) {
      await submitEditAccount();
      return;
    }
    busy = true;
    try {
      renamePlan = await bridgeFor(get(activeSession)).accountRenamePlan(editAccountModal, newKey);
    } catch (e: any) {
      editAccountError = e?.message || String(e);
    } finally {
      busy = false;
    }
  }

  async function submitEditAccount() {
    // The session the action started in, captured before any await (#382).
    const api = bridgeFor(get(activeSession));
    if (!editAccountModal || busy) return;
    editAccountError = '';
    renamePlan = null;
    const newKey = editAcct.key.trim();
    const problem = validate(newKey);
    if (problem) { editAccountError = problem; return; }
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
  <div class="overlay" use:dismiss={close} transition:fade={{ duration: 120 }}>
    <div class="modal modal-account" role="dialog" aria-modal="true" transition:slide={{ duration: 180 }}>
      <div class="modal-head">
        <h3>{$t('account.edit')}</h3>
        {#if editAccountModal}
          {@const checked = editAccountModal}
          <button use:ro={'accountCheck'} class="text-btn head-check" data-edit-check on:click={() => openAccountCheck(checked)}>{$t('check.menu')}</button>
        {/if}
        <button class="btn-x" on:click={close} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        {#if renamePlan}
          <div class="rename-warning" data-rename-warning>
            <p class="rename-title"><UIIcon name="warning" size={14} inline /> {$t('renameAccount.title')}: <code translate="no">{editAccountModal}</code> → <code translate="no">{editAcct.key.trim()}</code></p>
            {#if renamePlan.conflict}
              <p class="form-error" data-rename-conflict>{$t(conflictKey[renamePlan.conflict], { to: renamePlan.target })}</p>
            {:else}
              <p class="rename-head">{$t('renameAccount.updates')}</p>
              <ul>
                {#if !renamePlan.follows}
                  <li>{$t('renameAccount.keepsFolder', { to: renamePlan.target })}</li>
                {:else if !renamePlan.moves.length}
                  <li>{$t('renameAccount.noFolder', { to: renamePlan.target })}</li>
                {:else}
                  {#each renamePlan.moves as move}
                    <li><span translate="no">{renamePlan.clones === 0 ? $t('renameAccount.moveEmpty', move) : $t(renamePlan.clones === 1 ? 'renameAccount.move.one' : 'renameAccount.move', { ...move, n: renamePlan.clones })}</span></li>
                  {/each}
                {/if}
                <li>{$t(renamePlan.follows && renamePlan.moves.length ? 'renameAccount.links' : 'renameAccount.credentials')}</li>
              </ul>
              <p class="rename-head">{$t('renameAccount.cannot')}</p>
              <ul>
                <li>{$t('renameAccount.openApps')}</li>
                <li>{$t('renameAccount.otherPaths')}</li>
              </ul>
            {/if}
          </div>
        {:else}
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
        {#if folder}
          <div class="form-row">
            <span class="form-label">{$t('editAccount.folder')}</span>
            <div class="account-folder" data-account-folder translate="no">
              <!-- Each path keeps one line; a long one loses its start, so
                   the folder name at its end stays in view. -->
              <code class="folder-path" title={folder.target}><bdi dir="ltr">{folder.target}</bdi></code>
              {#if folderAfter}
                <div class="folder-next"><span class="folder-arrow">→</span><code class="folder-path" title={folderAfter}><bdi dir="ltr">{folderAfter}</bdi></code></div>
              {/if}
            </div>
          </div>
          {#if keyInvalid}
            <p class="form-error" data-key-format>{$t('accountForm.keyFormat')}</p>
          {:else}
            <p class="form-hint">{$t(folderAfter ? 'editAccount.folderRenameHint' : folder.follows ? 'editAccount.folderHint' : 'editAccount.folderFixedHint')}</p>
          {/if}
        {/if}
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
        {/if}
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" on:click={close}>{$t('common.cancel')}</button>
        {#if renamePlan}
          <button use:ro={['renameAccount', 'updateAccount']} class="btn-add" data-rename-confirm on:click={submitEditAccount} disabled={busy || !!renamePlan.conflict}>{$t('renameAccount.confirm')}</button>
        {:else}
        <button use:ro={['renameAccount', 'updateAccount']} class="btn-add" on:click={requestSave} disabled={busy}>{report && !report.ok || ($accounts[editAccountModal]?.credential_transition?.previous_key || $accounts[editAccountModal]?.credential_transition?.rename_to) ? $t('cred.transitionRetry') : $t('common.save')}</button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .profile-issue { background: var(--acct-warn-bg); padding: 2px 6px; border-radius: 4px; }
  .account-folder { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; align-self: center; }
  .folder-path { font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; direction: rtl; text-align: left; min-width: 0; }
  .folder-next { display: flex; gap: 6px; min-width: 0; align-items: baseline; }
  .folder-arrow { flex-shrink: 0; font-size: 12px; }
  .rename-warning { background: var(--acct-warn-bg); border-radius: 6px; padding: 10px 12px; font-size: 13px; }
  .rename-warning ul { margin: 2px 0 8px; padding-left: 18px; }
  .rename-title { font-weight: 600; margin: 0 0 8px; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .rename-head { margin: 4px 0 0; font-weight: 600; }
  .head-check { margin-left: auto; margin-right: 8px; }
</style>
