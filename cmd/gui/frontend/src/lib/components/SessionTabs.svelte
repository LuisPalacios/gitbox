<script lang="ts">
  // The tab bar (#387, #389, #474): one tab per open session, the window's
  // default session first, below the logo bar. Choosing a tab shows its
  // session; the ✕ of a host's tab ends its session with its connection.
  // The + after the tabs opens, connects and manages the hosts. Arrow keys
  // move between tabs. The shell on screen draws it, so a switch draws it
  // anew in the shell of the tab chosen.
  import { tick } from 'svelte';
  import { t } from '../i18n';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';
  import SessionTab from './SessionTab.svelte';
  import HostMenu from './HostMenu.svelte';
  import type { RemoteState } from '../bridge';

  export let tabs: { info: SessionInfo; stores: StoreBundle; controller?: SessionController }[];
  export let activeID: string;
  export let defaultID: string;
  export let onSelect: (id: string) => void;
  export let onClose: (id: string) => void;
  /** The connection of the remote session on screen, for the + menu's log; null for this computer. */
  export let remote: RemoteState | null = null;

  async function onKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' && e.key !== 'Home' && e.key !== 'End') return;
    if (!(e.target instanceof Element) || !e.target.closest('[role="tab"]') || tabs.length < 2) return;
    e.preventDefault();
    const at = Math.max(0, tabs.findIndex((tab) => tab.info.id === activeID));
    const next = e.key === 'Home' ? 0
      : e.key === 'End' ? tabs.length - 1
      : e.key === 'ArrowRight' ? (at + 1) % tabs.length
      : (at - 1 + tabs.length) % tabs.length;
    const id = tabs[next].info.id;
    onSelect(id);
    await tick();
    // Session ids are "local" or "remote:<alias>", an alias with no quotes.
    // The shell of the tab chosen draws the bar anew.
    document.querySelector<HTMLElement>(`[role="tab"][data-session="${id}"]`)?.focus();
  }
</script>

<div class="tab-row">
  <div class="session-tabs" role="tablist" aria-label={$t('tabs.label')} on:keydown={onKey} tabindex="-1">
    {#each tabs as tab (tab.info.id)}
      <SessionTab info={tab.info} stores={tab.stores} controller={tab.controller} selected={tab.info.id === activeID}
        pinned={tab.info.id === defaultID} onSelect={() => onSelect(tab.info.id)} onClose={() => onClose(tab.info.id)} />
    {/each}
  </div>
  <HostMenu {remote} />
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
</style>
