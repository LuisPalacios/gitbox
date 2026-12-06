<script lang="ts">
  // First launch previews the root, connects an account, and prepares one
  // project.
  import { onDestroy, onMount } from 'svelte';
  import { bridge, bridgeFor } from './bridge';
  import { get } from 'svelte/store';
  import type { DoctorPrecheckDTO } from './bridge';
  import type { CredentialStepReport } from './types';
  import { providerLabel, providerURLs } from './theme';
  import Logo from './Logo.svelte';
  import { t } from './i18n';
  import { openExternal } from './external';
  import { remoteTextHost, capabilities, activeSession } from './stores';
  import { gcmOffered } from './gcmRemote';
  import ErrorExplanation from './components/ErrorExplanation.svelte';
  import { accountIssue, caughtIssue, errorInfo } from './explain';
  import type { ErrorInfo } from './explain';
  import CredentialSteps from './CredentialSteps.svelte';
  import FirstProject from './FirstProject.svelte';
  import { firstProjectRoute } from './first-project';

  export let onDone: (result: { sourceKey: string; repos: string[] } | null) => void;

  type Step = 'folder' | 'connect' | 'projects';
  const steps: Step[] = ['folder', 'connect', 'projects'];
  let step: Step = steps[0];
  $: stepNumber = steps.indexOf(step) + 1;

  // ── Step 1: folder ──
  let folder = '';
  let rootPreview: Awaited<ReturnType<typeof bridge.previewRoot>> | null = null;
  let route: 'download' | 'adopt' = 'download';
  let previewTimer: ReturnType<typeof setTimeout>;
  let folderRevision = 0;
  let destroyed = false;
  let folderError = '';
  let folderProblem: ErrorInfo | undefined;
  let folderBusy = false;
  function previewFolder(path: string) {
    clearTimeout(previewTimer);
    const rev = ++folderRevision;
    rootPreview = null;
    folderError = '';
    folderProblem = undefined;
    if (!path.trim()) return;
    previewTimer = setTimeout(async () => {
      try {
        const result = await bridge.previewRoot(path);
        if (rev === folderRevision && !destroyed) rootPreview = result;
      } catch {
        if (rev === folderRevision && !destroyed) folderError = $t('onboard.previewFailed');
      }
    }, 250);
  }
  $: if (step === 'folder') previewFolder(folder);
  async function browse() {
    const dir = await bridge.pickFolder($t('onboard.folderPick'));
    if (dir) folder = dir;
  }

  // Both choices save the root, which is the only required setting: the
  // guide goes on to connect an account and the first project, which starts
  // on an existing clone when the root holds one; Skip opens gitbox (#355).
  async function saveFolder(next: 'guided' | 'skip') {
    if (!rootPreview?.writable || folderBusy) return;
    route = firstProjectRoute(rootPreview);
    folderError = '';
    folderProblem = undefined;
    if (!folder.trim()) { folderError = $t('onboard.folderRequired'); return; }
    folderBusy = true;
    try {
      // Also switches config saving on.
      await bridge.initRoot(folder.trim());
    } catch (err) {
      folderProblem = caughtIssue(err);
      folderBusy = false;
      return;
    }
    folderBusy = false;
    if (next === 'skip') onDone(null);
    else step = 'connect';
  }

  // ── Step 2: connect ──
  const tiles = ['github', 'gitlab', 'bitbucket', 'other'];
  let choice = 'github';
  let otherKind: 'forgejo' | 'gitea' = 'forgejo';
  let serverURL = '';
  let username = '';
  let name = '';
  let email = '';
  $: provider = choice === 'other' ? otherKind : choice;
  $: url = choice === 'other' ? serverURL.trim() : providerURLs[choice];

  let gcm: DoctorPrecheckDTO | null = null; // null while checking
  let useToken = false;
  let switchingToToken = false;
  let switchReport: CredentialStepReport | null = null;
  let switchSaved = false;
  // 'form' → editing details; 'signing-in' → GCM browser flow running;
  // 'failed' → sign-in failed; 'token' → paste a token.
  let phase: 'form' | 'signing-in' | 'failed' | 'token' = 'form';
  let accountKey = ''; // set once the account exists
  let connectError = '';
  let connectProblem: ErrorInfo | undefined;
  let tokenURL = '';
  let tokenScopes = '';
  let token = '';
  let tokenInput: HTMLInputElement;
  let busy = false;

  async function checkGCM() {
    gcm = null;
    // A remote host refuses GCM (#242): the person connects with a token,
    // and nothing asks the host whether GCM is installed.
    if (!gcmOffered($capabilities)) {
      gcm = { ok: false };
      useToken = true;
      return;
    }
    try {
      gcm = await bridge.doctorPrecheck('gcm');
    } catch {
      gcm = { ok: false };
    }
    if (!gcm.ok) useToken = true;
  }

  onMount(async () => {
    checkGCM();
    try {
      const suggested = await bridge.previewRoot('');
      if (!folder && !destroyed) folder = suggested.abs;
    } catch { folderError = $t('onboard.previewFailed'); }
    try {
      const id = await bridge.checkGlobalIdentity();
      if (!name) name = id?.name || '';
      if (!email) email = id?.email || '';
    } catch { /* nothing to prefill */ }
  });

  let suggestedKey = '';
  let customKey = '';
  let editingKey = false;
  let keyRevision = 0;
  async function suggestKey(kind: string, user: string) {
    const rev = ++keyRevision;
    suggestedKey = '';
    if (!user.trim()) return;
    try {
      const suggestion = await bridge.suggestAccountKey(kind, user.trim());
      if (rev === keyRevision && !destroyed) suggestedKey = suggestion;
    } catch { /* Connect can request a new suggestion. */ }
  }
  $: if (phase === 'form') suggestKey(provider, username);

  async function createAccount(credentialType: 'gcm' | 'token') {
    // The session the action started in, captured before any await (#382).
    const api = bridgeFor(get(activeSession));
    accountKey = (editingKey && customKey.trim()) || await api.suggestAccountKey(provider, username.trim());
    await api.addAccount({
      key: accountKey, provider, url, username: username.trim(),
      name: name.trim(), email: email.trim(), defaultBranch: 'main', credentialType,
    });
  }

  async function connect() {
    connectError = '';
    connectProblem = undefined;
    if (!url || !username.trim() || !name.trim() || !email.trim()) {
      connectError = $t('onboard.fieldsRequired');
      return;
    }
    if (editingKey && customKey.trim() && !/^[a-zA-Z0-9][a-zA-Z0-9-]*$/.test(customKey.trim())) {
      connectError = $t('onboard.invalidFolderName');
      return;
    }
    busy = true;
    try {
      switchingToToken = false;
      switchReport = null;
      switchSaved = false;
      await createAccount(useToken ? 'token' : 'gcm');
    } catch (err) {
      connectProblem = caughtIssue(err);
      accountKey = '';
      busy = false;
      return;
    }
    // The account exists from here on; errors stay on this account (no
    // second Connect) and Change details discards it.
    try {
      if (useToken) await showTokenStep();
      else await signIn();
    } catch (err) {
      connectProblem = caughtIssue(err);
    }
    busy = false;
  }

  async function signIn() {
    phase = 'signing-in';
    connectError = '';
    connectProblem = undefined;
    let res: Awaited<ReturnType<typeof bridge.credentialSetupGCM>>;
    try {
      res = await bridge.credentialSetupGCM(accountKey);
    } catch (err) {
      phase = "failed";
      connectProblem = caughtIssue(err);
      return;
    }
    if (res?.ok) {
      startProjects();
    } else {
      phase = 'failed';
      connectProblem = {};
    }
  }

  async function switchToToken() {
    busy = true;
    try {
      switchingToToken = true;
      useToken = true;
      await showTokenStep();
    } catch (err) {
      connectProblem = caughtIssue(err);
    }
    busy = false;
  }

  async function showTokenStep() {
    phase = 'token';
    connectError = '';
    connectProblem = undefined;
    await loadTokenGuide();
  }

  async function loadTokenGuide() {
    const key = accountKey;
    const guide = await bridge.getTokenGuide(key);
    if (key !== accountKey || destroyed) return;
    tokenURL = guide?.creationURL || '';
    tokenScopes = guide?.scopes || '';
  }

  async function saveToken() {
    connectError = '';
    connectProblem = undefined;
    busy = true;
    try {
      const res = switchingToToken
        ? await bridge.changeCredentialType(accountKey, 'token', token.trim()).then(report => {
          switchReport = report;
          if (report.steps.some(step => step.name === 'save' && step.ok)) {
            switchSaved = true;
            token = '';
          }
          return { ok: report.ok, message: report.ok ? '' : $t('cred.transitionFailed') };
        })
        : await bridge.credentialStoreToken(accountKey, token.trim());
      if (res?.ok) {
        // Stored: the token leaves the window's memory (#163, #242).
        token = '';
        await verifyToken();
      } else {
        connectProblem = errorInfo(undefined, res?.message);
      }
    } catch (err) {
      connectProblem = caughtIssue(err);
    } finally {
      busy = false;
    }
  }

  async function verifyToken() {
    busy = true;
    connectProblem = undefined;
    try {
      const status = await bridge.credentialVerify(accountKey);
      if (status.status === 'ok' || (status.status === 'warning' && !status.problem)) startProjects();
      else connectProblem = accountIssue(status);
    } catch (err) {
      connectProblem = caughtIssue(err);
    } finally {
      busy = false;
    }
  }

  // Back to the form: drop the half-made account from the config (never
  // from disk) so Connect can create it again with the new details.
  async function changeDetails() {
    busy = true;
    try {
      if (accountKey) await bridge.discardAccount(accountKey);
      accountKey = '';
      phase = 'form';
      connectError = '';
      connectProblem = undefined;
      token = '';
      tokenURL = '';
      tokenScopes = '';
      useToken = !gcm?.ok;
    } catch (err) {
      connectProblem = caughtIssue(err);
    }
    busy = false;
  }

  // ── Step 3: first project ──
  function startProjects() {
    step = 'projects';
    if (!tokenURL) void loadTokenGuide().catch(() => {});
  }

  async function reopenCredential() {
    step = 'connect';
    if (useToken) {
      try { await showTokenStep(); }
      catch (error) { connectProblem = caughtIssue(error); }
    } else {
      await signIn();
    }
  }

  function openTokenPage() {
    if (tokenURL) void openExternal(tokenURL);
  }

  onDestroy(() => {
    destroyed = true;
    clearTimeout(previewTimer);
  });

  function skip() {
    onDone(accountKey ? { sourceKey: accountKey, repos: [] } : null);
  }
</script>

<div class="ob-screen">
  <div class="ob-card" role="dialog" aria-modal="true">
    {#if step === 'folder'}
      <Logo class="ob-logo" />
      <h1 class="ob-title">{$t('onboard.welcome')}</h1>
    {/if}
    <p class="ob-step">{$t('onboard.stepOf', { n: stepNumber, total: steps.length })}</p>

    {#if step === 'folder'}
      <h2 class="ob-heading">{$t('onboard.folderTitle')}</h2>
      <p class="ob-desc">{$t('onboard.folderDesc')}</p>
      {#if folderError}<p class="ob-error">{folderError}</p>{/if}
      {#if folderProblem}<ErrorExplanation info={folderProblem} />{/if}
      <div class="ob-row">
        <input class="ob-input" id="ob-root" bind:value={folder} aria-label={$t('onboard.folderPick')} translate="no" />
        {#if $capabilities.folderPicker}<button class="ob-btn" on:click={browse}>{$t('onboard.browse')}</button>{/if}
      </div>
      {#if rootPreview}
        <p class="ob-small"><code>{rootPreview.abs}</code> / {$t('onboard.tree')}</p>
        {#if !rootPreview.writable}<p class="ob-error">{$t('onboard.rootUnavailable')}</p>{/if}
        <p class="ob-desc">{$t(rootPreview.sampled ? 'onboard.sampledClones' : 'onboard.cloneCount', { count: rootPreview.existingClones })}</p>
      {/if}
      <p class="ob-hint">{$t('onboard.stayPut')}</p>
      <button class="ob-btn ob-primary ob-wide" on:click={() => saveFolder('guided')} disabled={folderBusy || !rootPreview?.writable}>{$t('onboard.guidedSetup')}</button>
      <p class="ob-hint ob-center">{$t('onboard.guidedHint')}</p>
      <div class="ob-links">
        <button class="ob-link" on:click={() => saveFolder('skip')} disabled={folderBusy || !rootPreview?.writable}>{$t('onboard.skipSetup')}</button>
      </div>

    {:else if step === 'connect'}
      <h2 class="ob-heading">{$t('onboard.connectTitle')}</h2>

      {#if phase === 'form'}
        <p class="ob-desc">{$t('onboard.connectDesc')}</p>
        <div class="ob-tiles">
          {#each tiles as tile}
            <button class="ob-tile" class:ob-tile-on={choice === tile} on:click={() => choice = tile}>
              {#if tile === 'other'}
                <span class="ob-tile-pair"><span>Forgejo</span><span>Gitea</span></span>
              {:else}
                {providerLabel(tile)}
              {/if}
            </button>
          {/each}
        </div>
        {#if choice === 'other'}
          <div class="ob-row">
            <select class="ob-input ob-kind" bind:value={otherKind}>
              <option value="forgejo">Forgejo</option>
              <option value="gitea">Gitea</option>
            </select>
            <input class="ob-input" bind:value={serverURL} placeholder={$t('onboard.serverURL') + ' (https://…)'} />
          </div>
        {/if}
        <!-- A Bitbucket account's user name is the workspace that discovery lists (#533). -->
        <label class="ob-label" for="ob-user">{$t(provider === 'bitbucket' ? 'onboard.workspace' : 'onboard.username', { provider: providerLabel(provider) })}</label>
        <input class="ob-input ob-full" id="ob-user" bind:value={username} autocomplete={provider === 'bitbucket' ? 'off' : 'username'} />
        {#if provider === 'bitbucket'}<p class="ob-hint">{$t('accountForm.workspaceHint')}</p>{/if}
        <div class="ob-pair">
          <div>
            <label class="ob-label" for="ob-name">{$t('onboard.name')}</label>
            <input class="ob-input ob-full" id="ob-name" bind:value={name} autocomplete="name" />
          </div>
          <div>
            <label class="ob-label" for="ob-email">{$t('onboard.email')}</label>
            <input class="ob-input ob-full" id="ob-email" bind:value={email} autocomplete="email" />
          </div>
        </div>
        <p class="ob-hint">{$t('onboard.identityHint')}</p>
        {#if username.trim()}
          {#if editingKey}
            <label class="ob-label" for="ob-account-folder">{$t('onboard.accountFolder')}</label>
            <input id="ob-account-folder" class="ob-input ob-full" bind:value={customKey} placeholder={suggestedKey} spellcheck="false" />
          {:else if suggestedKey}
            <div class="ob-row ob-folder"><span class="ob-hint">{$t('onboard.accountFolder')} <code>{suggestedKey}</code></span>
              <button class="ob-link" on:click={() => { customKey = suggestedKey; editingKey = true; }}>{$t('onboard.editFolder')}</button>
            </div>
          {/if}
        {/if}

        {#if !gcmOffered($capabilities)}
          <div class="ob-note">
            <p>{$t('onboard.gcmRemote', { host: $remoteTextHost || '' })}</p>
          </div>
        {:else if gcm && !gcm.ok}
          <div class="ob-note">
            <p>{$t('onboard.gcmMissing')}</p>
            {#each gcm.missing || [] as m}
              <p class="ob-small"><strong>{m.displayName}</strong>: <code>{m.installHint}</code></p>
            {/each}
            <button class="ob-btn" on:click={checkGCM}>{$t('onboard.checkAgain')}</button>
          </div>
        {/if}

        {#if connectError}<p class="ob-error">{connectError}</p>{/if}
        {#if connectProblem}<ErrorExplanation info={connectProblem} />{/if}
        <button class="ob-btn ob-primary ob-wide" on:click={connect} disabled={busy || gcm === null}>
          {useToken ? $t('onboard.connectToken') : $t('onboard.connect')}
        </button>
        <div class="ob-links">
          {#if gcm?.ok}
            <button class="ob-link" on:click={() => useToken = !useToken}>
              {useToken ? $t('onboard.useBrowser') : $t('onboard.useToken')}
            </button>
          {/if}
          <button class="ob-link" on:click={skip}>{$t('onboard.skip')}</button>
        </div>

      {:else if phase === 'signing-in'}
        <div class="ob-wait"><div class="ob-spinner"></div><span>{$t('onboard.signingIn')}</span></div>

      {:else if phase === 'failed'}
        {#if connectProblem}<ErrorExplanation info={connectProblem} />{/if}
        <button class="ob-btn ob-primary ob-wide" on:click={signIn} disabled={busy}>{$t('onboard.tryAgain')}</button>
        <div class="ob-links">
          <button class="ob-link" on:click={switchToToken} disabled={busy}>{$t('onboard.useToken')}</button>
          <button class="ob-link" on:click={changeDetails} disabled={busy}>{$t('onboard.changeDetails')}</button>
        </div>

      {:else if phase === 'token'}
        <p class="ob-desc">{$t('onboard.tokenSteps')}</p>
        {#if tokenURL && connectProblem?.code !== 'provider.scope_denied'}
          <p><a href={tokenURL} on:click|preventDefault={() => openExternal(tokenURL)}>{$t('onboard.tokenLink')}</a></p>
        {/if}
        {#if tokenScopes && connectProblem?.code !== 'provider.scope_denied'}<p class="ob-small">{$t('onboard.tokenScopes', { scopes: tokenScopes })}</p>{/if}
        {#if !switchSaved}
          <label class="ob-label" for="ob-token">{$t('onboard.token')}</label>
          <input class="ob-input ob-full" id="ob-token" type="password" bind:this={tokenInput} bind:value={token} />
        {/if}
        {#if switchReport}<CredentialSteps report={switchReport} />{/if}
        {#if connectError}<p class="ob-error">{connectError}</p>{/if}
        {#if connectProblem}
          <ErrorExplanation info={connectProblem} {busy} {accountKey} scopes={tokenScopes} actions={{
            retry: verifyToken,
            credential: () => tokenInput?.focus(),
            token: tokenURL ? () => void openExternal(tokenURL) : undefined,
          }} />
        {/if}
        <button class="ob-btn ob-primary ob-wide" on:click={saveToken} disabled={busy || (!switchSaved && !token.trim())}>{$t(switchSaved ? 'cred.transitionRetry' : 'onboard.tokenSave')}</button>
        <div class="ob-links">
          <button class="ob-link" on:click={changeDetails} disabled={busy || switchSaved}>{$t('onboard.changeDetails')}</button>
        </div>
      {/if}

    {:else if step === 'projects'}
      <FirstProject {reopenCredential} openTokenPage={tokenURL ? openTokenPage : undefined} {tokenScopes} {accountKey} {provider} {url} {username} {folder} initialRoute={route} onDone={skip} />
    {/if}
  </div>
</div>

<style>
  /* Below the tab bar (#387). */
  .ob-screen {
    position: fixed; inset: var(--frame-top, 0px) 0 0; background: var(--bg-base);
    display: flex; align-items: center; justify-content: center; z-index: 200;
    overflow-y: auto;
  }
  .ob-card {
    position: relative; display: flex; flex-direction: column; align-items: stretch;
    width: 440px; max-width: calc(100vw - 32px); max-height: calc(100vh - 32px); overflow-y: auto;
    padding: 32px 32px 24px; box-sizing: border-box;
  }
  .ob-card :global(.ob-logo) { width: 64px; height: 64px; margin: 0 auto 16px; }
  .ob-title { font-size: 22px; font-weight: 700; margin: 0 0 4px; letter-spacing: -0.5px; text-align: center; }
  .ob-step { font-size: 11px; color: var(--text-muted); margin: 0 0 14px; text-align: center; text-transform: uppercase; letter-spacing: 0.5px; }
  .ob-heading { font-size: 15px; font-weight: 600; margin: 0 0 6px; }
  .ob-desc { font-size: 13px; color: var(--text-secondary); margin: 0 0 14px; line-height: 1.4; }
  .ob-hint, .ob-small { font-size: 11px; color: var(--text-muted); margin: 4px 0 12px; line-height: 1.4; }
  .ob-center { text-align: center; margin: 8px 0 0; }
  .ob-error { font-size: 12px; color: var(--state-danger); margin: 8px 0; font-weight: 600; }

  .ob-label { display: block; font-size: 11px; font-weight: 600; color: var(--text-muted); margin: 10px 0 4px; }
  .ob-row { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; }
  .ob-folder { align-items: baseline; justify-content: space-between; }
  .ob-folder .ob-hint { margin: 0; min-width: 0; }
  .ob-folder code { overflow-wrap: anywhere; }
  .ob-folder .ob-link { flex-shrink: 0; font-size: 11px; }
  .ob-pair { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .ob-input {
    flex: 1; min-width: 0; padding: 6px 8px; font-size: 12px; border: 1px solid var(--border);
    background: var(--bg-base); color: var(--text-primary); border-radius: 5px;
    outline: none; font-family: inherit; transition: border-color 0.12s;
  }
  .ob-input:focus { border-color: var(--state-accent); }
  .ob-full { width: 100%; box-sizing: border-box; }
  .ob-kind { flex: 0 0 100px; cursor: pointer; }
  .ob-btn {
    padding: 6px 12px; background: var(--bg-hover); border: 1px solid var(--border-hover);
    color: var(--text-secondary); border-radius: 6px; cursor: pointer; font-size: 12px;
  }
  .ob-btn:hover:not(:disabled) { color: var(--text-primary); }
  .ob-btn:disabled { opacity: 0.4; cursor: default; }
  .ob-primary { background: var(--fill-accent); border-color: var(--fill-accent); color: #fff; font-weight: 600; }
  .ob-primary:hover:not(:disabled) { filter: brightness(1.12); color: #fff; }
  .ob-wide { width: 100%; padding: 9px 0; font-size: 13px; border-radius: 7px; margin-top: 8px; }
  .ob-links { display: flex; align-items: center; justify-content: center; gap: 16px; margin-top: 12px; }
  .ob-link { background: none; border: none; padding: 0; color: var(--text-muted); font-size: 12px; cursor: pointer; text-decoration: underline; }
  .ob-link:hover:not(:disabled) { color: var(--text-primary); }
  .ob-tiles { display: grid; grid-template-columns: repeat(4, 1fr); gap: 6px; margin-bottom: 12px; }
  .ob-tile {
    padding: 10px 4px; font-size: 12px; font-weight: 600; border-radius: 7px; cursor: pointer;
    background: var(--bg-base); border: 1px solid var(--border); color: var(--text-secondary);
  }
  .ob-tile:hover { border-color: var(--border-hover); color: var(--text-primary); }
  .ob-tile-pair { display: flex; flex-direction: column; align-items: center; line-height: 1.3; }
  .ob-tile-on { border-color: var(--state-accent); color: var(--text-primary); box-shadow: inset 0 0 0 1px var(--state-accent); }
  .ob-note { border: 1px solid rgba(var(--state-attention-rgb), 0.4); background: rgba(var(--state-attention-rgb), 0.08); border-radius: 7px; padding: 10px 12px; margin: 8px 0; font-size: 12px; }
  .ob-note p { margin: 0 0 6px; }
  .ob-wait { display: flex; align-items: center; gap: 10px; padding: 18px 0; font-size: 13px; color: var(--text-secondary); }
  .ob-spinner { width: 18px; height: 18px; flex-shrink: 0; border: 2px solid var(--border); border-top-color: var(--state-accent); border-radius: 50%; animation: ob-spin 0.7s linear infinite; }
  @keyframes ob-spin { to { transform: rotate(360deg); } }
</style>
