<script lang="ts">
  // The tab bar of --multi-session (#387): one tab per open session, the
  // window's default session first. Choosing a tab shows its session;
  // closing one keeps its session alive for the closed-tab lifetime, so
  // the host switcher reopens it as it was. Arrow keys move between tabs.
  import { tick } from 'svelte';
  import { t } from '../i18n';
  import type { SessionInfo } from '../bridge';
  import type { StoreBundle } from '../session/bundle';
  import type { SessionController } from '../session/controller';
  import SessionTab from './SessionTab.svelte';

  export let tabs: { info: SessionInfo; stores: StoreBundle; controller?: SessionController }[];
  export let activeID: string;
  export let defaultID: string;
  export let onSelect: (id: string) => void;
  export let onClose: (id: string) => void;

  let bar: HTMLDivElement;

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
    bar?.querySelector<HTMLElement>(`[role="tab"][data-session="${id}"]`)?.focus();
  }
</script>

<div class="session-tabs" role="tablist" aria-label={$t('tabs.label')} bind:this={bar} on:keydown={onKey} tabindex="-1">
  {#each tabs as tab (tab.info.id)}
    <SessionTab info={tab.info} stores={tab.stores} controller={tab.controller} selected={tab.info.id === activeID}
      pinned={tab.info.id === defaultID} onSelect={() => onSelect(tab.info.id)} onClose={() => onClose(tab.info.id)} />
  {/each}
</div>

<style>
  .session-tabs {
    display: flex; align-items: flex-end; gap: 2px; height: var(--tabs-h, 34px); box-sizing: border-box;
    padding: 0 10px; overflow-x: auto; overflow-y: hidden; scrollbar-width: none;
    background: var(--bg-card); border-bottom: 1px solid var(--border);
  }
  .session-tabs:focus { outline: none; }
</style>
