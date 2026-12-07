<script lang="ts">
  import UIIcon from '../UIIcon.svelte';
  // Change credential (and the API-token-only variant): current status,
  // type switch, setup and delete. The credential state is shared with Add
  // account and lives in App.
  import { tick } from 'svelte';
  import { fade, slide } from 'svelte/transition';
  import { bridge, bridgeFor } from '../bridge';
  import { get } from 'svelte/store';
  import type { DoctorPrecheckDTO } from '../bridge';
  import { accounts, capabilities, activeSession } from '../stores';
  import { gcmOffered, gcmRemoteReasonKey } from '../gcmRemote';
  import { dismiss } from '../dismiss';
  import { openExternal } from '../external';
  import CredentialSteps from '../CredentialSteps.svelte';
  import type { CredentialStepReport } from '../types';
  import CredentialResult from '../CredentialResult.svelte';
  import SSHAgentNote from '../SSHAgentNote.svelte';
  import PrecheckBanner from '../PrecheckBanner.svelte';
  import Rich from '../Rich.svelte';
  import { t } from '../i18n';
  import { ro } from '../ro';

  // Shared credential operation state (App).
  export let credResult: { ok: boolean; message: string; needsPAT?: boolean; sshPublicKey?: string; sshAddURL?: string; sshVerified?: boolean } | null;
  export let credTokenInput: string;
  export let credPrecheck: DoctorPrecheckDTO | null;
  export let credTokenGuide: string;
  export let credTokenScopes: string;
  export let sshKeyCopied: boolean;
  export let copySSHKey: (text: string) => void;
  export let resetCredState: () => void;
  export let verifyAllCredentials: () => void;
  export let reloadFromDisk: () => Promise<void>;
  export let runCredentialPrecheck: (credType: string) => Promise<void>;
  export let fetchTokenGuide: (accountKey: string) => Promise<void>;
  export let verifySSHConnection: (accountKey: string) => Promise<void>;
  export let regenerateSSHKey: (accountKey: string) => Promise<void>;
  export let credBusy: boolean;
  export let credStatuses: Record<string, any>;
  export let credPostSetup: (accountKey: string) => Promise<void>;
  export let storeCredToken: (accountKey: string) => Promise<void>;
  // serverOS is the system of the host whose credentials these are: its
  // network hints apply there, not on the machine that shows the window.
  export let serverOS: string;
  let credChangeModal: string | null = null; // account key
  let credChangeType = '';
  let report: CredentialStepReport | null = null;
  let credDeleteBusy = false;
  let credSetupStarted = false;
  let credForceToken = false; // force PAT input (API token setup)

  let dialog: HTMLDivElement;
  let invoker: HTMLElement | null = null;

  function focusDialog() {
    if (!credChangeModal && document.activeElement instanceof HTMLElement) {
      invoker = document.activeElement;
    }
    void tick().then(() => { if (credChangeModal) dialog?.focus(); });
  }

  export function openCredChange(accountKey: string, currentType: string) {
    focusDialog();
    credChangeModal = accountKey;
    credChangeType = currentType;
    report = null;
    credForceToken = false;
    resetCredState();
    credDeleteBusy = false;
    credSetupStarted = false;
  }

  export async function openTokenSetup(accountKey: string) {
    focusDialog();
    credChangeModal = accountKey;
    credChangeType = 'token';
    report = null;
    credForceToken = true;
    resetCredState();
    credDeleteBusy = false;
    credSetupStarted = true;
    await fetchTokenGuide(accountKey);
  }

  async function deleteCredential() {
    if (!credChangeModal) return;
    const key = credChangeModal;
    credDeleteBusy = true;
    try {
      await bridge.credentialDelete(key);
      await reloadFromDisk();
      credStatuses[key] = {status: 'none', primary: 'none', pat: 'none', primaryMsg: '', patMsg: ''};
      credStatuses = credStatuses;
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
      credDeleteBusy = false;
      return;
    }
    dismissCredChange();
  }

  function dismissCredChange() {
    credChangeModal = null;
    if (invoker?.isConnected) invoker.focus();
    invoker = null;
    credDeleteBusy = false;
  }

  function closeCredChange() {
    dismissCredChange();
    resetCredState();
    verifyAllCredentials();
  }

  // Clear the DOM value when the input leaves the form. After success the
  // conditional removes it in the same flush as the bound state changes.
  function clearTokenField(input: HTMLInputElement) {
    return { destroy: () => { input.value = ''; } };
  }

  // Detect the specific pattern of "OS-level network-permission denial"
  // inside a credential-status error message and return the catalog key of
  // a friendly hint with the right platform-specific advice. Returns null
  // when the error doesn't match the pattern.
  //
  // Why this exists: the raw Go error says "dial tcp 192.168.x.x:443: connect:
  // no route to host". On macOS that's almost always TCC blocking Local
  // Network access for an unsigned / untracked app bundle — not an actual
  // routing problem — and the user-facing recovery is entirely different
  // from a real network outage. This helper makes that distinction visible.
  function detectLANPermissionHint(msg: string | undefined): { summaryKey: string; link: string } | null {
    if (!msg) return null;
    const m = msg.toLowerCase();
    const looksLikeLAN = m.includes('192.168.') || m.includes('10.0.') || m.includes('.local');
    const isConnectRefused = m.includes('no route to host') || m.includes('host is unreachable') || m.includes('wsaehostunreach') || m.includes('host is down');
    if (!isConnectRefused) return null;
    const docBase = 'https://github.com/LuisPalacios/gitbox/blob/main/docs/credentials.md';
    if (serverOS === 'darwin') {
      return {
        summaryKey: 'cred.lanMac',
        link: docBase + '#macos-local-network-permission',
      };
    }
    if (serverOS === 'windows') {
      return {
        summaryKey: 'cred.lanWindows',
        link: docBase + '#windows-firewall',
      };
    }
    if (looksLikeLAN) {
      return {
        summaryKey: 'cred.lanLinux',
        link: docBase + '#linux-network-troubleshooting',
      };
    }
    return null;
  }

  // Map a credential status string to the catalog key of the short human
  // label shown in the status panel of the Change Credential modal.
  function credStatusKey(state: string): string {
    switch (state) {
      case 'ok':       return 'cred.state.ok';
      case 'warning':  return 'cred.state.warning';
      case 'offline':  return 'cred.state.offline';
      case 'error':    return 'cred.state.error';
      case 'none':     return 'cred.state.none';
      case 'checking': return 'health.checking';
      default:         return 'cred.state.unknown';
    }
  }

  // Re-verify credential for the account shown in the Change Credential modal.
  // Shows a "Checking…" state while the RPC runs.
  function verifyCredentialForModal(accountKey: string | null) {
    if (!accountKey) return;
    const prev = credStatuses[accountKey] || {};
    credStatuses[accountKey] = {...prev, primary: 'checking', pat: 'checking', status: 'checking'};
    credStatuses = credStatuses;
    bridge.credentialVerify(accountKey).then((cs) => {
      credStatuses[accountKey] = { ...cs };
      credStatuses = credStatuses;
    }).catch((err: any) => {
      credStatuses[accountKey] = {status: 'error', primary: 'error', pat: 'error', primaryMsg: String(err?.message || err), patMsg: ''};
      credStatuses = credStatuses;
    });
  }

  async function applyCredChange() {
    // The session the action started in, captured before any await (#382).
    const api = bridgeFor(get(activeSession));
    const key = credChangeModal;
    if (!key) return;
    const current = $accounts[key];
    const pending = current?.credential_transition;
    const switching = !!pending || credChangeType !== (current?.default_credential_type || '');
    if (!pending) {
      await runCredentialPrecheck(credChangeType);
      if (credPrecheck && !credPrecheck.ok) return;
    }
    credSetupStarted = true;
    if (credChangeType === 'token' && !pending && !credTokenGuide) {
      await fetchTokenGuide(key);
      return;
    }
    credBusy = true;
    credResult = null;
    report = null;
    try {
      if (pending?.previous_key) {
        report = await api.renameAccount(pending.previous_key, key);
      } else if (pending?.rename_to) {
        report = await api.renameAccount(key, pending.rename_to);
      } else if (switching) {
        if (credChangeType === 'gcm' && !gcmOffered($capabilities)) throw new Error($t(gcmRemoteReasonKey(serverOS)));
        report = await api.changeCredentialType(key, credChangeType, credTokenInput.trim());
        if (report.ok || report.steps.some(step => step.name === 'save' && step.ok)) credTokenInput = '';
      } else if (credChangeType === 'gcm') {
        credResult = await api.credentialSetupGCM(key);
      } else if (credChangeType === 'ssh') {
        credResult = await api.credentialSetupSSH(key);
      } else if (credChangeType === 'token') {
        await storeCredToken(key);
      }
      if (report) {
        credResult = { ...report, message: $t(report.ok ? 'cred.transitionDone' : 'cred.transitionFailed') };
        await reloadFromDisk();
      }
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
    } finally {
      credBusy = false;
    }
    if (credResult?.ok) await credPostSetup(key);
  }

  // switchToToken is the way out of a GCM account on a remote host (#242):
  // the host refuses GCM, so the account changes to a token.
  async function switchToToken() {
    credChangeType = 'token';
    await applyCredChange();
  }
</script>

{#if credChangeModal}
  {@const currentAcct = $accounts[credChangeModal]}
  <div class="overlay" use:dismiss={() => { if (!credBusy && !credDeleteBusy) closeCredChange(); }} transition:fade={{ duration: 120 }}>
    <div class="modal modal-account" role="dialog" aria-modal="true" aria-labelledby="credential-title" tabindex="-1" bind:this={dialog} transition:slide={{ duration: 180 }}>
      <div class="modal-head">
        <h3 id="credential-title">{credForceToken ? $t('cred.apiToken') : $t('cred.change')} &mdash; {credChangeModal}</h3>
        <button class="btn-x" on:click={closeCredChange} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        {#if !credResult && !credBusy}
          {@const cs = credStatuses[credChangeModal] || {}}
          {@const primary = cs.primary || 'unknown'}
          {@const pat = cs.pat || 'unknown'}
          {@const overall = cs.status || 'unknown'}
          {@const primaryType = currentAcct?.default_credential_type || ''}
          {@const lanHint = detectLANPermissionHint(cs.primaryMsg) || detectLANPermissionHint(cs.patMsg)}
          <div class="cred-status-panel cred-status-panel-{overall}">
            <div class="cred-status-head">
              <span class="cred-status-title">{$t('cred.currentStatus')}</span>
              <button class="cred-status-recheck" title={$t('cred.reverify')} on:click={() => verifyCredentialForModal(credChangeModal)} disabled={primary === 'checking'}>
                {primary === 'checking' ? $t('health.checking') : $t('common.recheck')}
              </button>
            </div>
            <div class="cred-status-row">
              <span class="cred-status-dot cred-status-dot-{primary}"></span>
              <span class="cred-status-label">{primaryType ? $t('cred.primaryType', { type: primaryType.toUpperCase() }) : $t('cred.primary')}</span>
              <span class="cred-status-value">{$t(credStatusKey(primary))}</span>
            </div>
            {#if cs.primaryMsg}
              <p class="cred-status-detail">{cs.primaryMsg}</p>
            {/if}
            {#if primaryType === 'gcm' || primaryType === 'ssh'}
              {@const patCoveredByGCM = pat === 'ok' && (cs.patMsg || '').startsWith('API via GCM')}
              <div class="cred-status-row">
                <span class="cred-status-dot cred-status-dot-{pat === 'none' ? 'none' : pat}"></span>
                <span class="cred-status-label">{$t('cred.patLabel')}</span>
                <span class="cred-status-value">{patCoveredByGCM ? $t('cred.notCreated') : $t(credStatusKey(pat))}</span>
                {#if pat === 'none' || pat === 'warning'}
                  <button use:ro={'credentialStoreToken'} class="cred-status-pat-btn" on:click={() => credChangeModal && openTokenSetup(credChangeModal)} title={$t('cred.patTip')}>
                    {pat === 'warning' ? $t('cred.replacePat') : $t('cred.setupPat')}
                  </button>
                {/if}
              </div>
              {#if cs.patMsg}
                {#if cs.patMsg.startsWith('WARNING:')}
                  <hr class="cred-status-divider" />
                  <p class="cred-status-warning">{cs.patMsg}</p>
                {:else}
                  <p class="cred-status-detail">{cs.patMsg}</p>
                {/if}
              {/if}
            {/if}
            {#if primaryType === 'ssh' && primary !== 'checking'}
              <SSHAgentNote accountKey={credChangeModal || ''} tag={`${primary}:${cs.primaryMsg || ''}`} />
            {/if}
            {#if primaryType === 'gcm' && !gcmOffered($capabilities)}
              <div class="cred-status-lanhint cred-gcm-remote">
                <p class="cred-status-lanhint-title">{$t('cred.gcmRemoteUnavailable')}</p>
                <p>{$t(gcmRemoteReasonKey(serverOS))}</p>
                <button use:ro={'changeCredentialType'} class="cred-status-pat-btn" on:click={switchToToken} disabled={credBusy}>{$t('cred.switchToToken')}</button>
              </div>
            {/if}
            {#if lanHint}
              <div class="cred-status-lanhint">
                <p class="cred-status-lanhint-title"><UIIcon name="warning" size={14} inline /> {$t('cred.lanTitle')}</p>
                <p>{$t(lanHint.summaryKey)} <a href={lanHint.link} on:click|preventDefault={() => openExternal(lanHint.link)}>{$t('cred.troubleshooting')}</a>.</p>
              </div>
            {/if}
          </div>
        {/if}
        {#if credForceToken}
        <!-- Simplified PAT-only flow for the API token setup -->
        <p class="cred-step-desc"><Rich key="cred.patPurpose" vars={{ type: currentAcct?.default_credential_type || 'none' }} /></p>
        {:else}
        <p class="cred-doc-link"><a href="https://github.com/LuisPalacios/gitbox/blob/main/docs/credentials.md" on:click|preventDefault={() => openExternal('https://github.com/LuisPalacios/gitbox/blob/main/docs/credentials.md')}>{$t('cred.learnTypes')}</a></p>
        <div class="form-row">
          <label class="form-label" for="cc-type">{$t('cred.type')}</label>
          <select class="form-input" id="cc-type" bind:value={credChangeType} disabled={credBusy || !!currentAcct?.credential_transition}>
            <option value="gcm" translate="no" disabled={!gcmOffered($capabilities)}>{gcmOffered($capabilities) ? 'Git Credential Manager (GCM)' : $t('cred.gcmOptionRemote')}</option>
            <option value="ssh">SSH</option>
            <option value="token">{$t('onboard.token')}</option>
          </select>
        </div>

        {#if !credResult && credChangeType !== (currentAcct?.default_credential_type || '') && currentAcct?.default_credential_type}
          <p class="cred-change-warning">{$t('cred.changeWarn', { new: credChangeType.toUpperCase(), old: (currentAcct?.default_credential_type || '').toUpperCase() })}</p>
        {/if}

        {#if credPrecheck && !credPrecheck.ok}
          <PrecheckBanner precheck={credPrecheck} noteKey="cred.precheckNoteChange"
            onRecheck={() => runCredentialPrecheck(credChangeType)} />
        {/if}
        {/if}

        {#if (credForceToken || credChangeType === 'token') && credTokenGuide && !credResult?.ok && !currentAcct?.credential_transition}
          <p class="cred-step-desc">{$t('cred.tokenSteps')}</p>
          {#if credTokenScopes}
            <p class="cred-step-desc"><Rich key="cred.scopes" vars={{ scopes: credTokenScopes }} /></p>
          {/if}
          <p class="cred-step-link"><a href={credTokenGuide} on:click|preventDefault={() => openExternal(credTokenGuide)}>{credTokenGuide}</a></p>
          <div class="form-row">
            <label class="form-label" for="cc-token">{$t('onboard.token')}</label>
            <input class="form-input" id="cc-token" type="password" use:clearTokenField bind:value={credTokenInput} placeholder="ghp_..." translate="no" />
          </div>
        {/if}

        {#if credBusy}
          <div class="loading"><div class="spinner"></div><span>{$t('cred.settingUpCred')}</span></div>
        {/if}

        {#if report}
          <CredentialSteps {report} />
        {/if}

        {#if credResult}
          <CredentialResult {credResult} {credBusy} {sshKeyCopied} {copySSHKey} accountKey={credChangeModal || ''}
            verifySSHConnection={() => report ? applyCredChange() : credChangeModal && verifySSHConnection(credChangeModal)}
            regenerateSSHKey={() => credChangeModal && regenerateSSHKey(credChangeModal)} allowRegenerate={!report} />
        {/if}

      </div>
      <div class="modal-foot">
        {#if currentAcct?.default_credential_type && !credResult && !credSetupStarted && !currentAcct.credential_transition && credChangeType === (currentAcct?.default_credential_type || '')}
          <button use:ro={'credentialDelete'} class="btn-delete cred-delete-btn" on:click={deleteCredential} disabled={credDeleteBusy || credBusy}>
            {credDeleteBusy ? $t('cred.deleting') : $t('cred.deleteCurrent', { type: (currentAcct?.default_credential_type || '').toUpperCase() })}
          </button>
        {/if}
        {#if currentAcct?.credential_transition || (report && !report.ok && credChangeType !== 'token')}
          <button class="btn-cancel" on:click={closeCredChange}>{$t('common.close')}</button>
          <button use:ro={['renameAccount', 'changeCredentialType']} class="btn-add" on:click={applyCredChange} disabled={credBusy}>{$t('cred.transitionRetry')}</button>
        {:else if credResult && (credResult.ok || credChangeType !== 'token' || !credTokenGuide)}
          <button class="btn-cancel" on:click={closeCredChange}>{credResult.ok ? $t('onboard.done') : $t('common.close')}</button>
        {:else if credChangeType === 'token' && credTokenGuide}
          {#if credTokenInput.trim()}
            <button use:ro={['credentialStoreToken', 'changeCredentialType']} class="btn-add" on:click={() => credChangeModal && (credForceToken || currentAcct?.default_credential_type === 'token' ? storeCredToken(credChangeModal) : applyCredChange())} disabled={credBusy}>
              {credBusy ? $t('cred.storing') : $t('cred.storeToken')}
            </button>
          {:else}
            <button class="btn-cancel" on:click={closeCredChange}>{$t('common.cancel')}</button>
          {/if}
        {:else}
          <button class="btn-cancel" on:click={closeCredChange}>{$t('common.cancel')}</button>
          {@const setupOff = credBusy || (credChangeType === 'gcm' && !gcmOffered($capabilities)) || (credChangeType === (currentAcct?.default_credential_type || '') && credStatuses[credChangeModal || '']?.status === 'ok')}
          {#if credChangeType === 'ssh'}
            <button use:ro={['changeCredentialType', 'credentialSetupSSH']} class="btn-add" on:click={applyCredChange} disabled={setupOff}>
              {credBusy ? $t('cred.settingUp') : $t('cred.setup')}
            </button>
          {:else}
            <button use:ro={['changeCredentialType', 'credentialSetupGCM']} class="btn-add" on:click={applyCredChange} disabled={setupOff}>
              {credBusy ? $t('cred.settingUp') : $t('cred.setup')}
            </button>
          {/if}
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .cred-change-warning { font-size: 11px; color: var(--state-attention); margin: 8px 0; padding: 6px 10px; border-radius: 4px; background: rgba(var(--state-attention-rgb), 0.07); border: 1px solid rgba(var(--state-attention-rgb), 0.27); line-height: 1.4; }
  .cred-doc-link { font-size: 11px; margin: 0 0 12px; }
  .cred-doc-link a { color: var(--state-accent); text-decoration: underline; }
  .cred-doc-link a:hover { color: var(--state-accent); }
  /* Credential-status panel inside the Change Credential modal */
  .cred-status-panel {
    margin: 0 0 14px;
    padding: 10px 12px;
    border-radius: 6px;
    border: 1px solid var(--border-subtle, #27272a);
    background: var(--bg-panel, rgba(255,255,255,0.03));
    font-size: 12px;
  }
  .cred-status-panel-ok { border-color: rgba(var(--state-success-rgb), 0.4); background: rgba(var(--state-success-rgb), 0.08); }
  .cred-status-panel-warning { border-color: rgba(var(--state-attention-rgb), 0.4); background: rgba(var(--state-attention-rgb), 0.08); }
  .cred-status-panel-offline { border-color: rgba(var(--state-danger-rgb), 0.4); background: rgba(var(--state-danger-rgb), 0.10); }
  .cred-status-panel-error { border-color: rgba(var(--state-danger-rgb), 0.4); background: rgba(var(--state-danger-rgb), 0.10); }
  .cred-status-panel-none { border-color: #3f3f46; background: rgba(var(--state-muted-rgb), 0.08); }
  :global([data-theme="light"]) .cred-status-panel-ok { background: rgba(var(--state-success-rgb), 0.10); border-color: rgba(var(--state-success-rgb), 0.53); }
  :global([data-theme="light"]) .cred-status-panel-warning { background: rgba(var(--state-attention-rgb), 0.12); border-color: var(--state-attention); }
  :global([data-theme="light"]) .cred-status-panel-offline { background: rgba(var(--state-danger-rgb), 0.12); border-color: var(--state-danger); }
  :global([data-theme="light"]) .cred-status-panel-error { background: rgba(var(--state-danger-rgb), 0.12); border-color: var(--state-danger); }
  :global([data-theme="light"]) .cred-status-panel-none { background: rgba(var(--state-muted-rgb), 0.10); border-color: #a1a1aa; }
  .cred-status-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
  .cred-status-title { font-weight: 600; color: var(--text-primary); }
  .cred-status-recheck {
    background: transparent; color: var(--text-muted); border: 1px solid var(--border-subtle, #3f3f46);
    padding: 2px 10px; border-radius: 4px; cursor: pointer; font-size: 11px;
  }
  .cred-status-recheck:hover:not(:disabled) { background: var(--bg-hover); color: var(--text-primary); }
  .cred-status-recheck:disabled { opacity: 0.6; cursor: default; }
  .cred-status-row { display: flex; align-items: center; gap: 8px; margin: 4px 0; }
  .cred-status-dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; flex-shrink: 0; }
  .cred-status-dot-ok { background: var(--state-success); }
  .cred-status-dot-warning { background: var(--state-attention); }
  .cred-status-dot-offline { background: var(--state-danger); }
  .cred-status-dot-error { background: var(--state-danger); }
  .cred-status-dot-none { background: var(--state-muted); }
  .cred-status-dot-checking { background: var(--state-accent); }
  .cred-status-dot-unknown { background: var(--state-muted); }
  .cred-status-label { color: var(--text-muted); }
  .cred-status-value { color: var(--text-primary); font-weight: 500; }
  .cred-status-detail {
    margin: 2px 0 6px 16px; font-size: 11px; color: var(--text-muted);
    word-break: break-word; line-height: 1.4;
    font-family: ui-monospace, Menlo, Consolas, monospace;
  }
  /* Visual separator + distinct styling for messages that open with WARNING:
     so they don't read as a continuation of the row above. */
  .cred-status-divider {
    border: none;
    border-top: 1px dashed rgba(var(--state-attention-rgb), 0.45);
    margin: 10px 0 8px;
  }
  :global([data-theme="light"]) .cred-status-divider { border-top-color: rgba(var(--state-attention-rgb), 0.6); }
  .cred-status-warning {
    margin: 6px 0 4px;
    padding: 8px 10px;
    font-size: 12px;
    line-height: 1.5;
    color: var(--text-primary);
    background: rgba(var(--state-attention-rgb), 0.10);
    border-left: 3px solid var(--state-attention);
    border-radius: 0 4px 4px 0;
    word-break: break-word;
  }
  :global([data-theme="light"]) .cred-status-warning {
    background: rgba(var(--state-attention-rgb), 0.12);
    border-left-color: var(--state-attention);
  }
  .cred-status-pat-btn {
    margin-left: auto;
    background: var(--fill-accent); color: #fff; border: 0;
    padding: 3px 10px; border-radius: 4px; cursor: pointer; font-size: 11px;
    font-weight: 500; white-space: nowrap;
  }
  .cred-status-pat-btn:hover { filter: brightness(1.12); }
  .cred-status-lanhint {
    margin-top: 10px; padding: 10px 12px; border-radius: 6px;
    background: rgba(var(--state-accent-rgb), 0.10);
    border: 1px solid rgba(var(--state-accent-rgb), 0.40);
    font-size: 12px; line-height: 1.5;
  }
  :global([data-theme="light"]) .cred-status-lanhint {
    background: rgba(var(--state-accent-rgb), 0.08);
    border-color: rgba(var(--state-accent-rgb), 0.55);
  }
  .cred-status-lanhint-title { margin: 0 0 4px; font-weight: 600; color: var(--state-accent); }
  .cred-status-lanhint p { margin: 4px 0; color: var(--text-primary); }
  .cred-status-lanhint a { color: var(--state-accent); text-decoration: underline; }
  .cred-status-lanhint a:hover { color: var(--state-accent); }
  .cred-delete-btn { margin-right: auto; }
</style>
