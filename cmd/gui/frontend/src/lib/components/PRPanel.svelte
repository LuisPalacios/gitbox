<script lang="ts">
  // The pull requests behind a PR badge, in a small panel under the badge
  // itself, so the answer to a click shows where I clicked. Each one opens
  // on the provider; the foot opens the provider's whole list. Esc, a click
  // elsewhere or the badge again closes it (App.svelte).
  import UIIcon from '../UIIcon.svelte';
  import { onMount, tick } from 'svelte';
  import { t } from '../i18n';
  import type { PRAnchor, PRPanel } from '../pr-status';

  export let panel: PRPanel;
  export let anchor: PRAnchor | undefined;
  export let onOpen: (url: string) => void;
  export let onClose: () => void;

  let el: HTMLDivElement;
  let left = 8;
  let top = 8;

  // place opens the panel under the badge, its right edge on the badge's,
  // above it when there is no room below, and always inside the window.
  function place() {
    if (!el) return;
    const view = el.ownerDocument.defaultView;
    const width = el.offsetWidth || 320;
    const height = el.offsetHeight || 160;
    const vw = view?.innerWidth ?? width + 16;
    const vh = view?.innerHeight ?? height + 16;
    const a = anchor ?? { left: 8, right: 8 + width, top: 8, bottom: 8 };
    left = Math.min(Math.max(8, a.right - width), Math.max(8, vw - width - 8));
    top = a.bottom + 4 + height > vh - 8 && a.top - 4 - height >= 8 ? a.top - 4 - height : a.bottom + 4;
    top = Math.min(Math.max(8, top), Math.max(8, vh - height - 8));
  }
  $: if (el && (anchor || panel)) void tick().then(place);

  function items(): HTMLElement[] {
    return el ? [...el.querySelectorAll<HTMLElement>('button')] : [];
  }
  // ↑ and ↓ move between the panel's buttons; Tab leaves it.
  function onKey(event: KeyboardEvent) {
    const list = items();
    const at = list.indexOf(event.target as HTMLElement);
    const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0;
    if (step && list.length) {
      event.preventDefault();
      list[(at + step + list.length) % list.length].focus();
    } else if (event.key === 'Tab') {
      event.preventDefault();
      onClose();
    }
  }

  // The badge moves with the list: a scroll anywhere but in the panel, or
  // a resize, closes it rather than leaving it behind.
  function onScroll(event: Event) {
    if (el && event.target instanceof Node && el.contains(event.target)) return;
    onClose();
  }
  onMount(() => {
    const doc = el.ownerDocument;
    const view = doc.defaultView;
    doc.addEventListener('scroll', onScroll, true);
    view?.addEventListener('resize', onClose);
    return () => {
      doc.removeEventListener('scroll', onScroll, true);
      view?.removeEventListener('resize', onClose);
    };
  });

  $: title = $t(panel.kind === 'authored' ? 'pr.authored' : 'pr.review');
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions (↑ and ↓ move between the panel's buttons.) -->
<div class="pr-panel" id="pr-status" role="dialog" aria-label={`${title} · ${panel.repoName}`} tabindex="-1"
  bind:this={el} style="left: {left}px; top: {top}px" on:keydown={onKey}>
  <div class="pr-head">
    <span class="pr-title">{title}</span>
    <span class="pr-repo" translate="no">{panel.repoName}</span>
  </div>
  <ul class="pr-list">
    {#each panel.items as pr (pr.number)}
      <li>
        <button type="button" class="pr-item" title={pr.url} on:click={() => onOpen(pr.url)}>
          <span class="pr-num">#{pr.number}</span>
          <span class="pr-text" translate="no">{pr.title}</span>
          {#if pr.draft}<span class="pr-draft">{$t('pr.draft')}</span>{/if}
          <span class="pr-out"><UIIcon name="external" size={14} /></span>
        </button>
      </li>
    {/each}
  </ul>
  {#if panel.partial}<p class="pr-note">{$t('pr.partial')}</p>{/if}
  {#if panel.providerURL}
    <button type="button" class="pr-all" on:click={() => onOpen(panel.providerURL)}>{$t('pr.openAllProvider')} <UIIcon name="external" size={13} inline /></button>
  {/if}
</div>

<style>
  .pr-panel {
    position: fixed; z-index: 60; width: max-content; min-width: 260px; max-width: min(440px, calc(100vw - 16px));
    max-height: min(60vh, 420px); display: flex; flex-direction: column; gap: 2px; padding: 6px; box-sizing: border-box;
    border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.18), 0 2px 6px rgba(0, 0, 0, 0.08);
    animation: panel-in 160ms ease-out; outline: none;
  }
  @keyframes panel-in { from { opacity: 0; transform: translateY(-4px); } to { opacity: 1; transform: none; } }
  @keyframes panel-fade { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .pr-panel { animation: panel-fade 120ms ease; } }
  .pr-head { display: flex; align-items: baseline; gap: 8px; padding: 6px 10px 4px; min-width: 0; }
  .pr-title { flex: none; font-size: 12px; font-weight: 600; color: var(--text-muted); }
  .pr-repo { min-width: 0; font-size: 11.5px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pr-list { margin: 0; padding: 0; list-style: none; overflow-y: auto; min-height: 0; }
  .pr-item, .pr-all {
    display: flex; align-items: center; gap: 8px; width: 100%; text-align: left; font: inherit; font-size: 13px;
    padding: 7px 10px; border: 0; border-radius: 10px; background: transparent; color: var(--text-primary); cursor: pointer;
  }
  .pr-item:hover, .pr-item:focus-visible, .pr-all:hover, .pr-all:focus-visible { background: var(--bg-hover); outline: none; }
  .pr-num { flex: none; font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 12px; color: var(--text-secondary); }
  .pr-text { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pr-draft { flex: none; font-size: 11px; color: var(--text-muted); border: 1px solid var(--border); border-radius: 999px; padding: 0 6px; }
  .pr-out { flex: none; color: var(--text-muted); }
  .pr-note { margin: 2px 10px 4px; font-size: 12px; color: var(--text-muted); }
  .pr-all { margin-top: 2px; border-top: 1px solid var(--border); border-radius: 0 0 10px 10px; font-size: 12.5px; color: var(--text-secondary); }
</style>
