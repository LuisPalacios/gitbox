<script lang="ts">
  // The tab bar (#387, #389, #474): one tab per open session, the window's
  // default session first, below the logo bar. Choosing a tab shows its
  // session; the ✕ of a host's tab ends its session with its connection.
  // The + after the tabs opens, connects and manages the hosts. Arrow keys
  // move between tabs. The shell on screen draws it, so a switch draws it
  // anew in the shell of the tab chosen.
  //
  // Its keys (#460), ⌘ on macOS and Ctrl elsewhere: 1…8 choose the n-th
  // tab and 9 the last, T opens the + menu, W disconnects the host on
  // screen. The bar exists only in the tabs view of the main window, and
  // only the shell on screen draws it, so the keys never act in pill view
  // or in another window; they wait while I type in a field or a dialog is
  // open. Dragging a host tab, or Shift+←/→ on it, moves it among the host
  // tabs; this computer's tab stays first and the + stays last.
  import { onDestroy, onMount, tick } from 'svelte';
  import { t } from '../i18n';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';
  import { commandKey, dialogOnScreen, shortcutLabel, typingIn } from '../keyboard';
  import SessionTab from './SessionTab.svelte';
  import HostMenu from './HostMenu.svelte';
  import type { RemoteState } from '../bridge';

  export let tabs: { info: SessionInfo; stores: StoreBundle; controller?: SessionController }[];
  export let activeID: string;
  export let defaultID: string;
  export let onSelect: (id: string) => void;
  export let onClose: (id: string) => void;
  /** Moves a host tab to a position among the host tabs (#460). */
  export let onMove: (id: string, to: number) => void = () => {};
  /** The connection of the remote session on screen, for the + menu's log; null for this computer. */
  export let remote: RemoteState | null = null;
  /** True on macOS, where the keys take ⌘ instead of Ctrl. */
  export let mac = false;

  let bar: HTMLDivElement;
  let hostMenu: HostMenu;

  $: hosts = tabs.filter((tab) => tab.info.id !== defaultID).map((tab) => tab.info.id);

  // focusTab focuses the tab of id once the bar shows it: the shell of the
  // tab chosen draws the bar anew, and a moved tab moves in the DOM.
  // Session ids are "local" or "remote:<alias>", an alias with no quotes.
  async function focusTab(id: string) {
    await tick();
    document.querySelector<HTMLElement>(`[role="tablist"] [role="tab"][data-session="${id}"]`)?.focus();
  }

  async function onKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' && e.key !== 'Home' && e.key !== 'End') return;
    const pick = e.target instanceof Element ? e.target.closest<HTMLElement>('[role="tab"]') : null;
    if (!pick || tabs.length < 2) return;
    // Shift+←/→ moves the focused host tab one place among the host tabs.
    if (e.shiftKey) {
      const id = pick.dataset.session ?? '';
      const from = hosts.indexOf(id);
      if (from < 0 || e.key === 'Home' || e.key === 'End') return;
      e.preventDefault();
      const to = from + (e.key === 'ArrowRight' ? 1 : -1);
      if (to < 0 || to >= hosts.length) return;
      onMove(id, to);
      await focusTab(id);
      return;
    }
    e.preventDefault();
    const at = Math.max(0, tabs.findIndex((tab) => tab.info.id === activeID));
    const next = e.key === 'Home' ? 0
      : e.key === 'End' ? tabs.length - 1
      : e.key === 'ArrowRight' ? (at + 1) % tabs.length
      : (at - 1 + tabs.length) % tabs.length;
    const id = tabs[next].info.id;
    onSelect(id);
    await focusTab(id);
  }

  // The window's keys, while this bar is on screen.
  function onWindowKey(e: KeyboardEvent) {
    if (!commandKey(e, mac) || typingIn(e.target) || dialogOnScreen(document)) return;
    const digit = /^Digit([1-9])$/.exec(e.code)?.[1] ?? (/^[1-9]$/.test(e.key) ? e.key : '');
    if (digit) {
      e.preventDefault();
      const n = Number(digit);
      const tab = n === 9 ? tabs[tabs.length - 1] : tabs[n - 1];
      if (tab && tab.info.id !== activeID) onSelect(tab.info.id);
      return;
    }
    const key = e.code === 'KeyT' || e.key.toLowerCase() === 't' ? 't' : e.code === 'KeyW' || e.key.toLowerCase() === 'w' ? 'w' : '';
    if (!key) return;
    e.preventDefault();
    // A held key repeats: it must not open and close the menu, or end one
    // host after another.
    if (e.repeat) return;
    if (key === 't') void hostMenu?.show();
    else if (activeID !== defaultID) onClose(activeID);
  }

  // A drag of a host tab (#460): it follows the pointer past a few pixels,
  // a mark shows where it lands among the other host tabs, and releasing
  // it moves it there. The click that ends a drag chooses nothing.
  let drag: { id: string; startX: number; pointer: number; moved: boolean; to: number } | null = null;
  let dragX = 0;
  let mark: { id: string; side: 'before' | 'after' } | null = null;
  let swallowClick = false;

  const tabBox = (id: string) => bar?.querySelector(`[role="tab"][data-session="${id}"]`)?.closest('.tab')?.getBoundingClientRect();

  function onPointerDown(e: PointerEvent) {
    if (e.button !== 0 || !(e.target instanceof Element) || e.target.closest('.close')) return;
    // Anywhere on a host's tab but its ✕, which only disconnects.
    const id = e.target.closest('.tab')?.querySelector<HTMLElement>('[role="tab"]')?.dataset.session;
    if (!id || !hosts.includes(id)) return;
    swallowClick = false;
    drag = { id, startX: e.clientX, pointer: e.pointerId, moved: false, to: hosts.indexOf(id) };
    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('pointerup', onPointerUp);
    window.addEventListener('pointercancel', endDrag);
    window.addEventListener('keydown', onDragKey, true);
  }

  function onPointerMove(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointer) return;
    const dx = e.clientX - drag.startX;
    if (!drag.moved && Math.abs(dx) < 5) return;
    drag.moved = true;
    dragX = dx;
    // The other host tabs whose middle is left of the pointer come before it.
    const others = hosts.filter((id) => id !== drag?.id);
    const to = others.filter((id) => {
      const box = tabBox(id);
      return !!box && box.left + box.width / 2 < e.clientX;
    }).length;
    drag.to = to;
    mark = to === hosts.indexOf(drag.id) || !others.length ? null
      : to < others.length ? { id: others[to], side: 'before' } : { id: others[others.length - 1], side: 'after' };
  }

  function onPointerUp(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointer) return;
    const { id, moved, to } = drag;
    endDrag();
    if (!moved) return;
    swallowClick = true;
    setTimeout(() => { swallowClick = false; }, 0);
    if (to !== hosts.indexOf(id)) onMove(id, to);
  }

  // Escape puts a dragged tab back where it was.
  function onDragKey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !drag?.moved) return;
    e.preventDefault();
    e.stopPropagation();
    swallowClick = true;
    setTimeout(() => { swallowClick = false; }, 0);
    endDrag();
  }

  function endDrag() {
    drag = null;
    dragX = 0;
    mark = null;
    window.removeEventListener('pointermove', onPointerMove);
    window.removeEventListener('pointerup', onPointerUp);
    window.removeEventListener('pointercancel', endDrag);
    window.removeEventListener('keydown', onDragKey, true);
  }

  function onClickCapture(e: MouseEvent) {
    if (!swallowClick) return;
    swallowClick = false;
    e.preventDefault();
    e.stopPropagation();
  }

  // The click that ends a drag stops before it reaches a tab.
  onMount(() => {
    bar.addEventListener('click', onClickCapture, true);
    return () => bar.removeEventListener('click', onClickCapture, true);
  });
  onDestroy(endDrag);
</script>

<svelte:window on:keydown={onWindowKey} />

<div class="tab-row">
  <div class="session-tabs" class:dragging={drag?.moved} role="tablist" aria-label={$t('tabs.label')} tabindex="-1" bind:this={bar}
    on:keydown={onKey} on:pointerdown={onPointerDown}>
    {#each tabs as tab (tab.info.id)}
      <SessionTab info={tab.info} stores={tab.stores} controller={tab.controller} selected={tab.info.id === activeID}
        pinned={tab.info.id === defaultID} closeKey={shortcutLabel(mac, 'W')}
        dragX={drag?.moved && drag.id === tab.info.id ? dragX : null} drop={mark?.id === tab.info.id ? mark.side : null}
        onSelect={() => onSelect(tab.info.id)} onClose={() => onClose(tab.info.id)} />
    {/each}
  </div>
  <HostMenu bind:this={hostMenu} {remote} shortcut={shortcutLabel(mac, 'T')} />
</div>

<style>
  /* The tabs sit on the chrome, below the logo bar, and the selected one
     stands on the band of the card under them. The first tab starts past
     the card's rounded corner, so its inverted corner meets a straight
     band. The tab list scrolls on its own; the + stays after it. */
  .tab-row {
    display: flex; align-items: flex-end; height: var(--tabs-h, 38px); box-sizing: border-box;
    padding: 0 12px 0 18px; min-width: 0;
  }
  .session-tabs {
    display: flex; align-items: flex-end; gap: 4px; height: 100%; min-width: 0; flex: 0 1 auto;
    padding: 0 8px; overflow-x: auto; overflow-y: hidden; scrollbar-width: none;
  }
  .session-tabs::-webkit-scrollbar { display: none; }
  .session-tabs:focus { outline: none; }
  .session-tabs.dragging { cursor: grabbing; }
</style>
