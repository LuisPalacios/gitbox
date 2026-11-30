<script lang="ts">
  // The connection log of the remote session on screen, in a drawer over the
  // window (#239). The host switcher (#330) and the + menu of the tabs
  // (#474) open it, and both keep listening for a request to show it: the
  // Remote hosts window asks an open remote window for its log, and in a
  // window with tabs the window keeps the request until this tab shows
  // (#388). remote is false in a local session, which has no log, and in a
  // tab whose shell has not learned yet that its session is remote: the
  // drawer takes a request only while it can show the log (#461).
  import { onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { fade, fly } from 'svelte/transition';
  import { bridge, events } from '../bridge';
  import ConnectionLog from './ConnectionLog.svelte';
  import { onLogRequest, sessionTabs } from '../session/tabs';
  import { activeSession } from '../session/active';

  export let remote = false;

  let shown = false;
  let lines: string[] = [];
  let offLog: (() => void) | null = null;

  const tabs = get(sessionTabs());
  // The session this drawer belongs to: the one on screen when it mounts.
  const id = get(activeSession).id;
  let offShowLog = () => {};
  function listen(on: boolean) {
    offShowLog();
    offShowLog = !on ? () => {}
      : tabs ? onLogRequest(tabs, id, () => { void show(); })
      : events.on('remote:show-log', () => { void show(); });
  }
  $: listen(remote);

  /** Opens the drawer with the log so far, and follows the new lines. */
  export async function show() {
    shown = true;
    if (!offLog) offLog = events.on('remote:log', (line: string) => { lines = [...lines.slice(-1999), line]; });
    try { lines = await bridge.remoteLog(); } catch (e) { console.error(e); }
  }

  onDestroy(() => { offLog?.(); offShowLog(); });
</script>

{#if shown}
  <div class="log-overlay" transition:fade={{ duration: 120 }}>
    <div class="log-drawer" transition:fly={{ x: 40, duration: 180 }}>
      <ConnectionLog {lines} onClose={() => (shown = false)} />
    </div>
  </div>
{/if}

<style>
  .log-overlay { position: fixed; inset: 0; z-index: 60; background: var(--overlay); display: flex; justify-content: flex-end; }
  .log-drawer { width: 100%; height: 100%; padding: 16px; box-sizing: border-box; display: flex; flex-direction: column; }
</style>
