<script lang="ts">
  // One tab of the tab bar (#387): the session's host, its connection state
  // and tint, and how many repositories need me there, from that session's
  // own controller and bundle, whichever tab is on screen.
  import { t } from '../i18n';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';

  export let info: SessionInfo;
  export let stores: StoreBundle;
  /** The session's controller, once its shell has built it. */
  export let controller: SessionController | undefined = undefined;
  export let selected = false;
  /** The window's default session: its tab never closes. */
  export let pinned = false;
  export let onSelect: () => void;
  export let onClose: () => void;

  const summary = stores.summary;
  $: remoteState = controller?.remoteState;
  $: remoteTint = controller?.remoteTint;
  $: state = $remoteState?.state ?? info.state;
  $: label = info.kind === 'local' ? $t('tabs.local') : (info.alias ?? info.id);
  $: pending = $summary.attention;
  $: tip = info.kind === 'local' ? label : `${label} · ${$t(`remote.state.${state}`)}`;
</script>

<div class="tab" class:selected class:tinted={!!$remoteTint} style:--tab-tint={$remoteTint || null} role="presentation">
  <button type="button" class="pick" role="tab" aria-selected={selected} tabindex={selected ? 0 : -1}
    data-session={info.id} title={tip} on:click={onSelect}>
    {#if info.kind === 'remote'}<span class="dot state-{state}" aria-hidden="true"></span>{/if}
    <span class="label" translate={info.kind === 'remote' ? 'no' : undefined}>{label}</span>
    {#if info.kind === 'remote'}<span class="sr">{$t(`remote.state.${state}`)}</span>{/if}
    {#if pending > 0}<span class="count" title={$t('tabs.pendingTip', { n: String(pending) })}>{pending > 99 ? '99+' : pending}</span>{/if}
  </button>
  {#if !pinned}
    <button type="button" class="close" aria-label={$t('tabs.close', { name: label })} title={$t('tabs.close', { name: label })} on:click={onClose}>
      <svg viewBox="0 0 10 10" aria-hidden="true"><path d="M2.5 2.5l5 5M7.5 2.5l-5 5" /></svg>
    </button>
  {/if}
</div>

<style>
  .tab {
    position: relative; display: flex; align-items: center; min-width: 0; max-width: 220px; height: 26px;
    border: 1px solid transparent; border-bottom: none; border-radius: 7px 7px 0 0;
    color: var(--text-secondary); transition: background 0.12s, color 0.12s;
  }
  .tab:hover { background: var(--bg-hover); color: var(--text-primary); }
  .tab.selected { background: var(--bg-base); border-color: var(--border); color: var(--text-primary); }
  /* The tint of a remote session (#331) marks its tab as it marks its window. */
  .tab.tinted::before {
    content: ''; position: absolute; left: 6px; right: 6px; top: 0; height: 2px; border-radius: 0 0 2px 2px;
    background: var(--tab-tint);
  }
  .pick {
    display: flex; align-items: center; gap: 6px; min-width: 0; height: 100%; padding: 0 8px 0 10px;
    border: none; background: none; color: inherit; font: inherit; font-size: 12px; cursor: pointer;
  }
  .pick:focus-visible { outline: 1px solid var(--border-hover); outline-offset: -2px; border-radius: 6px; }
  .label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .selected .label { font-weight: 600; }
  .dot { width: 7px; height: 7px; border-radius: 50%; flex: none; background: var(--text-muted); }
  .dot.state-connected { background: #22c55e; }
  .dot.state-connecting, .dot.state-installing { background: #3b82f6; animation: pulse 1.2s ease-in-out infinite; }
  .dot.state-failed, .dot.state-disconnected { background: var(--alert); }
  @keyframes pulse { 50% { opacity: 0.35; } }
  .count {
    min-width: 16px; height: 15px; padding: 0 4px; box-sizing: border-box; border-radius: 8px;
    background: var(--bg-hover); color: var(--text-primary); font-size: 9px; font-weight: 700;
    line-height: 15px; text-align: center; font-variant-numeric: tabular-nums;
  }
  .close {
    display: inline-flex; align-items: center; justify-content: center; width: 18px; height: 18px; margin-right: 4px;
    padding: 0; border: none; border-radius: 4px; background: none; color: var(--text-muted); cursor: pointer;
    opacity: 0; transition: opacity 0.12s, background 0.12s;
  }
  .tab:hover .close, .tab.selected .close, .close:focus-visible { opacity: 1; }
  .close:hover { background: var(--bg-hover); color: var(--text-primary); }
  .close svg { width: 9px; height: 9px; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; fill: none; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>
