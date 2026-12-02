<script lang="ts">
  // GraphMenu (#549): the menu of a History graph node, built from the
  // action registry. Go says which actions apply to the node and whether
  // each can run (GetGraphActions); lib/graphActions.ts says how each looks
  // and runs. An unavailable entry shows a lock and the one sentence that
  // says why. The menu knows no action by name.
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte';
  import { t } from '../i18n';
  import { capabilities } from '../stores';
  import { isBlocked } from '../readonly';
  import { ro } from '../ro';
  import { gitTerms } from '../gitterms';
  import { menuEntries } from '../graphActions';
  import type { MenuEntry } from '../graphActions';
  import type { Bridge } from '../bridge';
  import type { GraphActionState, GraphNode } from '../types';

  export let bridge: Bridge;
  export let source: string;
  export let repo: string;
  export let node: GraphNode;
  export let title: string;
  export let x: number;
  export let y: number;

  const dispatch = createEventDispatcher<{ close: void; choose: { entry: MenuEntry } }>();

  let states: GraphActionState[] | null = null;
  let failed = '';
  let menu: HTMLDivElement;
  let left = x;
  let top = y;
  let alive = true;
  onDestroy(() => { alive = false; });

  $: entries = states ? menuEntries(states, node, (call) => isBlocked(call, $capabilities), $t) : [];

  onMount(async () => {
    place();
    try {
      const answer = await bridge.getGraphActions(source, repo, node.kind, node.name, node.hash);
      if (!alive) return;
      failed = answer.error ?? '';
      states = answer.actions ?? [];
    } catch (e) {
      if (!alive) return;
      failed = e instanceof Error ? e.message : String(e);
      states = [];
    }
    await tick();
    place();
    focusAt(0);
  });

  // place keeps the menu inside the window.
  function place() {
    if (!menu) return;
    const width = menu.offsetWidth || 280;
    const height = menu.offsetHeight || 120;
    const view = menu.ownerDocument.defaultView;
    const maxX = Math.max(8, (view?.innerWidth ?? width + 16) - width - 8);
    const maxY = Math.max(8, (view?.innerHeight ?? height + 16) - height - 8);
    left = Math.min(Math.max(8, x), maxX);
    top = Math.min(Math.max(8, y), maxY);
  }

  function items(): HTMLElement[] {
    return menu ? [...menu.querySelectorAll<HTMLElement>('[role="menuitem"]')] : [];
  }
  function focusAt(i: number) {
    const list = items();
    if (list.length) list[(i + list.length) % list.length].focus();
    else menu?.focus();
  }

  function onKey(event: KeyboardEvent) {
    const list = items();
    const at = list.indexOf(event.target as HTMLElement);
    switch (event.key) {
      case 'ArrowDown': event.preventDefault(); focusAt(at + 1); break;
      case 'ArrowUp': event.preventDefault(); focusAt(at < 0 ? -1 : at - 1); break;
      case 'Home': event.preventDefault(); focusAt(0); break;
      case 'End': event.preventDefault(); focusAt(-1); break;
      case 'Escape': event.preventDefault(); event.stopPropagation(); dispatch('close'); break;
      case 'Tab': event.preventDefault(); dispatch('close'); break;
    }
  }

  function onOutside(event: PointerEvent) {
    if (menu && !menu.contains(event.target as Node)) dispatch('close');
  }
  onMount(() => {
    const doc = menu.ownerDocument;
    doc.addEventListener('pointerdown', onOutside, true);
    return () => doc.removeEventListener('pointerdown', onOutside, true);
  });

  // choose hands an available entry to the graph, which runs it: the menu
  // closes at once and the action outlives it.
  function choose(entry: MenuEntry) {
    if (entry.available) dispatch('choose', { entry });
  }
</script>

<!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
<div class="graph-menu" role="menu" tabindex="-1" aria-label={title} bind:this={menu}
  style="left: {left}px; top: {top}px" on:keydown={onKey} on:contextmenu|preventDefault>
  <div class="menu-title" translate="no">{title}</div>
  {#if states === null}
    <p class="menu-note">{$t('history.menuChecking')}</p>
  {:else if failed}
    <p class="menu-note">{failed}</p>
  {:else if entries.length === 0}
    <p class="menu-note">{$t('history.menuEmpty')}</p>
  {:else}
    {#each entries as entry (entry.id)}
      <button type="button" role="menuitem" class="menu-item" class:locked={!entry.available}
        aria-disabled={entry.available ? undefined : 'true'} data-action={entry.id}
        use:ro={entry.call} on:click={() => choose(entry)}>
        <span class="item-line">
          {#if !entry.available}
            <svg class="lock" viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>
          {/if}
          <span class="item-label">{entry.label}</span>
          {#if $gitTerms}<span class="git-term" translate="no">{entry.gitTerm}</span>{/if}
        </span>
        {#if !entry.available}
          <span class="item-reason" title={entry.state.worktree || undefined}>{entry.reason}</span>
        {:else if entry.note}
          <span class="item-note">{entry.note}</span>
        {/if}
      </button>
    {/each}
  {/if}
</div>

<style>
  .graph-menu {
    position: fixed; z-index: 60; min-width: 240px; max-width: min(380px, calc(100vw - 16px));
    padding: 6px; border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.18), 0 2px 6px rgba(0, 0, 0, 0.08);
    animation: menu-in 160ms ease-out; outline: none;
  }
  @keyframes menu-in { from { opacity: 0; transform: translateY(-4px); } to { opacity: 1; transform: none; } }
  @keyframes menu-fade { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .graph-menu { animation: menu-fade 120ms ease; } }
  .menu-title {
    padding: 6px 10px 4px; font-size: 12px; font-weight: 600;
    color: var(--text-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .menu-note { margin: 4px 10px 8px; font-size: 12px; color: var(--text-muted); }
  .menu-item {
    display: flex; flex-direction: column; align-items: stretch; gap: 2px; width: 100%; text-align: left;
    font: inherit; padding: 7px 10px; border: 0; border-radius: 10px; background: transparent; color: var(--text-primary); cursor: pointer;
  }
  .menu-item:hover, .menu-item:focus-visible { background: var(--bg-hover); outline: none; }
  .menu-item.locked { cursor: default; }
  .menu-item.locked .item-label { color: var(--text-muted); }
  .item-line { display: flex; align-items: center; gap: 6px; font-size: 13.5px; font-weight: 500; }
  .lock { width: 14px; height: 14px; flex: none; fill: none; stroke: var(--text-muted); stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; color: var(--text-muted); }
  .item-reason, .item-note { font-size: 12px; color: var(--text-secondary); line-height: 1.35; overflow-wrap: anywhere; }
  .locked .item-reason { padding-left: 20px; }
</style>
