<script lang="ts">
  // One tab of the tab bar (#387, #474): the session's host, its connection
  // state and tint, and how many repositories need me there, from that
  // session's own controller and bundle, whichever tab is on screen. The
  // selected tab takes its session's colour (style.css --session-band) and
  // merges into the band of the card below; the others are detached
  // rounded tabs, a remote one with a mark of its tint. A host's tab can be
  // dragged (#460): it follows the pointer, and the tab it lands next to
  // shows a mark on that side.
  import { t } from '../i18n';
  import { ariaShortcut } from '../keyboard';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';

  export let info: SessionInfo;
  export let stores: StoreBundle;
  /** The session's controller, once its shell has built it. */
  export let controller: SessionController | undefined = undefined;
  export let selected = false;
  /** The window's default session: its tab has no ✕. */
  export let pinned = false;
  /** The key that disconnects the host on screen, ⌘W or Ctrl+W (#460), for the ✕ of the selected tab. */
  export let closeKey = '';
  /** How far a dragged tab has moved, in pixels; null when it is not dragged. */
  export let dragX: number | null = null;
  /** The side of this tab where a dragged tab would land. */
  export let drop: 'before' | 'after' | null = null;
  export let onSelect: () => void;
  export let onClose: () => void;

  const summary = stores.summary;
  $: remoteState = controller?.remoteState;
  $: remoteTint = controller?.remoteTint;
  $: state = $remoteState?.state ?? info.state;
  $: label = info.kind === 'local' ? $t('tabs.local') : (info.alias ?? info.id);
  $: pending = $summary.attention;
  $: tip = info.kind === 'local' ? label : `${label} · ${$t(`remote.state.${state}`)}`;
  $: keyed = selected && !!closeKey;
  $: closeTip = keyed ? $t('tabs.disconnectTip', { name: label, key: closeKey }) : $t('tabs.disconnect', { name: label });
</script>

<div class="tab" class:selected class:dragging={dragX !== null} style:--tab-tint={$remoteTint || null}
  style:--drag-x={dragX !== null ? `${dragX}px` : null} role="presentation">
  {#if drop}<span class="drop-mark {drop}" aria-hidden="true"></span>{/if}
  {#if $remoteTint && !selected}<span class="tint-mark" aria-hidden="true"></span>{/if}
  <button type="button" class="pick" role="tab" aria-selected={selected} tabindex={selected ? 0 : -1}
    data-session={info.id} title={tip} on:click={onSelect}>
    {#if info.kind === 'remote'}<span class="dot state-{state}" aria-hidden="true"></span>{/if}
    <span class="label" translate={info.kind === 'remote' ? 'no' : undefined}>{label}</span>
    {#if info.kind === 'remote'}<span class="sr">{$t(`remote.state.${state}`)}</span>{/if}
    {#if pending > 0}<span class="count" title={$t('tabs.pendingTip', { n: String(pending) })}>{pending > 99 ? '99+' : pending}</span>{/if}
  </button>
  {#if !pinned}
    <button type="button" class="close" aria-label={$t('tabs.disconnect', { name: label })} title={closeTip}
      aria-keyshortcuts={keyed ? ariaShortcut(closeKey) : undefined} on:click={onClose}>
      <svg viewBox="0 0 10 10" aria-hidden="true"><path d="M2.5 2.5l5 5M7.5 2.5l-5 5" /></svg>
    </button>
  {/if}
</div>

<style>
  /* An unselected tab: detached from the band, rounded, darker on hover. */
  .tab {
    position: relative; display: flex; align-items: center; min-width: 0; max-width: 220px; flex: none;
    height: 26px; margin-bottom: 5px; border-radius: 7px;
    color: var(--text-secondary); transition: background 0.12s, color 0.12s; user-select: none; -webkit-user-select: none;
  }
  /* A dragged tab follows the pointer above the others (#460). */
  .tab.dragging { transform: translateX(var(--drag-x, 0)); z-index: 2; opacity: 0.85; transition: none; }
  .drop-mark {
    position: absolute; top: 4px; bottom: 4px; width: 2px; border-radius: 1px;
    background: var(--text-primary); pointer-events: none;
  }
  .drop-mark.before { left: -3px; }
  .drop-mark.after { right: -3px; }
  .tab:hover { background: var(--tab-hover); color: var(--text-primary); }
  /* The selected tab: its session's colour, standing on the band, with
     inverted corners where it meets it. */
  .tab.selected {
    height: 30px; margin-bottom: 0; border-radius: 8px 8px 0 0;
    background: var(--session-band); color: var(--session-band-fg);
  }
  .tab.selected::before, .tab.selected::after {
    content: ''; position: absolute; bottom: 0; width: 8px; height: 8px; pointer-events: none;
  }
  .tab.selected::before { left: -8px; background: radial-gradient(circle at 0 0, transparent 7.5px, var(--session-band) 8px); }
  .tab.selected::after { right: -8px; background: radial-gradient(circle at 100% 0, transparent 7.5px, var(--session-band) 8px); }
  /* The tint of a remote session (#331) marks its tab while another shows. */
  .tint-mark {
    position: absolute; left: 8px; right: 8px; bottom: 2px; height: 2px; border-radius: 1px;
    background: var(--tab-tint); pointer-events: none;
  }
  .pick {
    display: flex; align-items: center; gap: 6px; min-width: 0; height: 100%; padding: 0 8px 0 10px;
    border: none; background: none; color: inherit; font: inherit; font-size: 12px; cursor: pointer;
  }
  .pick:focus-visible { outline: 1px solid var(--border-hover); outline-offset: -2px; border-radius: 6px; }
  .selected .pick:focus-visible { outline-color: var(--session-band-fg); }
  .label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .selected .label { font-weight: 600; }
  .dot { width: 7px; height: 7px; border-radius: 50%; flex: none; background: var(--text-muted); }
  .dot.state-connected { background: var(--state-success); }
  .dot.state-connecting, .dot.state-installing { background: var(--state-accent); animation: pulse 1.2s ease-in-out infinite; }
  .dot.state-failed, .dot.state-disconnected { background: var(--alert); }
  /* On the session's colour the dot keeps a ring, as on the pill's badge. */
  .selected .dot { box-shadow: 0 0 0 2px var(--session-band-fg); }
  @keyframes pulse { 50% { opacity: 0.35; } }
  .count {
    min-width: 16px; height: 15px; padding: 0 4px; box-sizing: border-box; border-radius: 8px;
    background: var(--bg-hover); color: var(--text-primary); font-size: 9px; font-weight: 700;
    line-height: 15px; text-align: center; font-variant-numeric: tabular-nums;
  }
  .selected .count { background: var(--session-band-fg); color: var(--session-band); }
  .close {
    display: inline-flex; align-items: center; justify-content: center; width: 18px; height: 18px; margin-right: 4px;
    padding: 0; border: none; border-radius: 4px; background: none; color: inherit; cursor: pointer;
    opacity: 0; transition: opacity 0.12s, background 0.12s;
  }
  .tab:hover .close, .tab.selected .close, .close:focus-visible { opacity: 0.75; }
  .close:hover { opacity: 1; background: var(--tab-hover); color: var(--text-primary); }
  .selected .close:hover { background: var(--session-band-fg); color: var(--session-band); }
  .close svg { width: 9px; height: 9px; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; fill: none; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>
