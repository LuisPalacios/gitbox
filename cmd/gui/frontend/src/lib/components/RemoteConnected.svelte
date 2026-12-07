<script lang="ts">
  // The view of a remote window before its first connection, and while a
  // window setting up a host without a config is not connected (#239,
  // #240, #349): who it talks to and how the connection is doing, with
  // Disconnect, Show log and Run doctor (in the log). Uninstalling the
  // server lives in the context menu of the Remote hosts page (#330).
  // Error codes appear only in the connection log.
  import UIIcon from '../UIIcon.svelte';
  import { onMount, onDestroy } from 'svelte';
  import { fade } from 'svelte/transition';
  import { bridge, events, bridgeFor } from '../bridge';
  import { get } from 'svelte/store';
  import { activeSession } from '../stores';
  import type { RemoteState } from '../bridge';
  import { t } from '../i18n';
  import { errorText } from '../notices';
  import ConnectionLog from './ConnectionLog.svelte';
  import { sessionTabs } from '../session/tabs';

  let st: RemoteState = { state: 'connecting', alias: '' };
  let lines: string[] = [];
  let showLog = false;
  let busy = false;
  let actionError = '';
  // Two-step confirmations, inline: the webview has no reliable confirm().
  let confirmReinstall = false;
  const offs: (() => void)[] = [];
  const tabs = get(sessionTabs());

  $: working = st.state === 'connecting' || st.state === 'installing';
  $: headline =
    st.state === 'connected' ? $t('remote.connectedTo', { alias: st.alias })
    : st.state === 'installing' ? $t('remote.installing', { alias: st.alias })
    : st.state === 'connecting' ? $t('remote.connecting', { alias: st.alias })
    : st.state === 'failed' ? $t('remote.failed', { alias: st.alias })
    : $t('remote.disconnected', { alias: st.alias });
  $: reason = st.state === 'failed' && st.hint ? $t(st.hint) : '';
  $: waiting = st.state === 'connecting' && st.waiting ? $t(`remote.waiting.${st.waiting}`) : '';

  onMount(async () => {
    // The session the action started in, captured before any await (#382).
    const api = bridgeFor(get(activeSession));
    offs.push(events.on('remote:state', (s) => { st = s as RemoteState; if (s.state === 'failed') showLog = true; }));
    offs.push(events.on('remote:log', (line: string) => { lines = [...lines.slice(-1999), line]; }));
    // The Remote hosts page asks a remote window for the log (#330). In
    // a window with tabs the drawer of the window frame takes the request
    // instead (#388, #461): it stays when this card gives way to the
    // host's dashboard.
    if (!tabs) {
      offs.push(events.on('remote:show-log', () => { showLog = true; }));
      // A remote window launched with --show-log asked before this card
      // listened: Go sends that request again now (#461).
      void api.replayLogRequests().catch((e) => console.error(e));
    }
    try {
      st = await api.remoteInfo();
      lines = await api.remoteLog();
    } catch (e) { console.error(e); }
  });
  onDestroy(() => offs.forEach((off) => off()));

  async function run(action: () => Promise<void>) {
    busy = true;
    actionError = '';
    try { await action(); } catch (e) { actionError = errorText(e); } finally { busy = false; }
  }

  const disconnect = () => run(() => bridge.remoteDisconnect());
  const reconnect = () => run(() => bridge.remoteReconnect());

  function reinstall() {
    confirmReinstall = false;
    run(async () => {
      const res = await bridge.remoteReinstall();
      if (res.error) actionError = res.hint ? $t(res.hint) : res.error;
    });
  }
</script>

<div class="remote-window">
  <main class="remote-card" in:fade={{ duration: 180 }}>
    <div class="status-line">
      <span class="dot dot-{st.state}" class:pulse={working} aria-hidden="true"></span>
      <h1>{headline}</h1>
    </div>
    {#if reason}<p class="reason">{reason}</p>{/if}
    {#if waiting}
      <div class="waiting" role="status" in:fade={{ duration: 180 }}>
        <span class="waiting-icon"><UIIcon name="warning" size={16} /></span>
        <span>{waiting}</span>
      </div>
    {/if}

    {#if st.state === 'connected'}
      <dl class="facts" translate="no">
        <dt>{$t('remote.fact.host')}</dt><dd>{st.alias}</dd>
        <dt>{$t('remote.fact.system')}</dt><dd>{st.serverOS}/{st.serverArch}</dd>
        <dt>{$t('remote.fact.server')}</dt><dd>{st.serverVersion}</dd>
      </dl>
    {/if}

    {#if actionError}<p class="reason">{actionError}</p>{/if}

    <div class="actions">
      {#if st.state === 'connected' || working}
        <button class="btn" on:click={disconnect} disabled={busy}>{$t('remote.disconnect')}</button>
      {:else}
        <button class="btn btn-primary" on:click={reconnect} disabled={busy}>{$t('remote.reconnect')}</button>
      {/if}
      <button class="btn" on:click={() => (showLog = !showLog)}>{showLog ? $t('remote.hideLog') : $t('remote.showLog')}</button>
      {#if st.state === 'failed' && st.code === 'hash_mismatch'}
        <button class="btn" on:click={() => (confirmReinstall = true)} disabled={busy}>{$t('remote.reinstall')}</button>
      {/if}
    </div>

    {#if confirmReinstall}
      <div class="confirm" transition:fade={{ duration: 120 }}>
        <p>{$t('remote.reinstallConfirm', { alias: st.alias })}</p>
        <button class="btn btn-danger" on:click={reinstall} disabled={busy}>{$t('remote.reinstall')}</button>
        <button class="btn" on:click={() => (confirmReinstall = false)}>{$t('common.cancel')}</button>
      </div>
    {/if}
  </main>

  {#if showLog}
    <ConnectionLog {lines} onClose={() => (showLog = false)} />
  {/if}
</div>

<style>
  .remote-window {
    height: calc(100vh - var(--frame-top, 0px)); box-sizing: border-box; padding: 28px 28px 20px;
    display: flex; flex-direction: column; gap: 16px;
    background:
      radial-gradient(1200px 500px at 0% -10%, rgba(var(--state-accent-rgb), 0.10), transparent 60%),
      var(--bg-base);
    color: var(--text-primary);
  }
  .remote-card {
    border: 1px solid var(--border); border-radius: 14px; background: var(--bg-card);
    box-shadow: var(--card-shadow); padding: 22px 24px;
  }
  .status-line { display: flex; align-items: center; gap: 12px; }
  h1 { margin: 0; font-size: 20px; font-weight: 650; letter-spacing: -0.01em; }
  .dot { width: 11px; height: 11px; border-radius: 50%; flex-shrink: 0; background: var(--text-muted); }
  .dot-connected { background: var(--state-success); box-shadow: 0 0 0 4px rgba(var(--state-success-rgb), 0.18); }
  .dot-connecting, .dot-installing { background: var(--state-accent); }
  .dot-failed { background: var(--alert); box-shadow: 0 0 0 4px rgba(var(--state-danger-rgb), 0.16); }
  .pulse { animation: pulse 1.2s ease-in-out infinite; }
  @keyframes pulse { 50% { box-shadow: 0 0 0 7px rgba(var(--state-accent-rgb), 0.0); opacity: 0.55; } 0%, 100% { box-shadow: 0 0 0 2px rgba(var(--state-accent-rgb), 0.35); } }
  .reason { margin: 10px 0 0 23px; font-size: 13px; color: var(--alert); line-height: 1.5; }
  /* The colors of the global warnings (Banners.svelte): an action waits. */
  .waiting {
    display: flex; align-items: center; gap: 8px; margin: 12px 0 0 23px; padding: 8px 12px;
    background: rgba(var(--state-severe-rgb), 0.12); border: 1px solid var(--state-severe); border-radius: 8px;
    font-size: 13px; color: var(--state-severe); line-height: 1.4;
  }
  .waiting-icon { display: inline-flex; flex-shrink: 0; }
  .facts {
    margin: 16px 0 0 23px; display: grid; grid-template-columns: max-content 1fr; gap: 4px 16px;
    font-size: 12px;
  }
  .facts dt { color: var(--text-muted); }
  .facts dd { margin: 0; font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; color: var(--text-secondary); }
  .actions { margin: 20px 0 0 23px; display: flex; flex-wrap: wrap; gap: 8px; }
  .confirm {
    margin: 14px 0 0 23px; padding: 10px 12px; border: 1px solid var(--border); border-radius: 8px;
    display: flex; flex-wrap: wrap; align-items: center; gap: 8px; background: var(--bg-hover);
  }
  .confirm p { margin: 0 8px 0 0; flex-basis: 100%; font-size: 13px; color: var(--text-secondary); }
  .btn {
    padding: 6px 14px; font-size: 12px; font-weight: 500; border-radius: 7px; cursor: pointer;
    border: 1px solid var(--border); background: transparent; color: var(--text-primary);
    transition: background 0.12s, border-color 0.12s;
  }
  .btn:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }
  .btn:disabled { opacity: 0.55; cursor: default; }
  .btn-primary { background: var(--fill-accent); border-color: var(--fill-accent); color: #fff; }
  .btn-primary:hover:not(:disabled) { filter: brightness(1.12); }
  .btn-danger { background: var(--fill-danger); border-color: var(--fill-danger); color: #fff; }
  .btn-danger:hover:not(:disabled) { filter: brightness(1.12); }
</style>
