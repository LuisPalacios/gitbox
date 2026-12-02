<script lang="ts">
  // The window (#387): the shell of its default session (App.svelte) and,
  // in the main window, where tabs are the default (#389), one shell per
  // session opened beside it. The shell on screen draws the tab bar below
  // its logo bar (#474), from the strip the window hands every shell. Every shell stays mounted while
  // its session lives, closed tabs included, so a hidden tab keeps its
  // timers, events and modals, and a reopened one shows its status at once.
  // Only the active shell renders its dashboard. In pill view (#390) the
  // window holds the same shells with no tab bar: the host switcher in the
  // top bar, the pill, chooses the session on screen. A window without tabs
  // shows its default shell alone.
  import { onDestroy, onMount } from 'svelte';
  import { derived, get, writable } from 'svelte/store';
  import App from './App.svelte';
  import { bridgeFor, sessionEvents } from './lib/bridge';
  import { activeSession, defaultBundle } from './lib/session/active';
  import { createSessionRegistry } from './lib/session/registry';
  import { showHeldSessions } from './lib/session/focus';
  import type { OpenedSession, SessionRegistry } from './lib/session/registry';
  import type { SessionController } from './lib/session/controller';
  import { arrange, moveTab, provideSessionTabs } from './lib/session/tabs';
  import type { SessionTabs as Tabs } from './lib/session/tabs';
  import { t } from './lib/i18n';
  import { errorText } from './lib/notices';
  import { watchAway } from './lib/away';
  import { WindowIsFullscreen } from '../wailsjs/runtime/runtime';
  import type { TabStrip } from './lib/session/tabs';

  const calls = bridgeFor(defaultBundle);
  const tabsContext = writable<Tabs | null>(null);
  provideSessionTabs(tabsContext);
  // The sessions whose connection log was asked for (#388) and whose tab
  // has not shown it yet.
  const logRequests = writable<ReadonlySet<string>>(new Set());
  const takeLog = (id: string) => logRequests.update((ids) => {
    if (!ids.has(id)) return ids;
    const left = new Set(ids);
    left.delete(id);
    return left;
  });

  let localShell: App;
  let registry: SessionRegistry | null = null;
  let opened: OpenedSession[] = [];
  // The order I dragged the host tabs to (#460), by session id; a session
  // that leaves leaves it, so a host opened again comes last. It lasts for
  // the process; Go saves the open host tabs in the order they show at
  // quit (#523).
  const order = writable<string[]>([]);
  let activeID = '';
  let defaultInfo: OpenedSession['info'] | null = null;
  // The controller each shell built, by session id; '' until the window
  // knows its default session's id.
  let controllers: Record<string, SessionController> = {};
  let primaryController: SessionController | null = null;
  const offs: (() => void)[] = [];
  let stopAway = () => {};
  let timer: ReturnType<typeof setInterval> | undefined;
  let destroyed = false;
  // pill is true when Go's view mode is the pill (#390): no tab bar, and
  // no --tabs-h. session:view tells the window to read the mode again; the
  // last read wins, so a slow answer cannot undo a newer one.
  const pill = writable(false);
  let viewReads = 0;
  async function readView() {
    const read = ++viewReads;
    try {
      const { mode } = await calls.getViewMode();
      if (read === viewReads && !destroyed) pill.set(mode === 'pill');
    } catch (e) {
      console.error(e);
    }
  }

  // The tab bar the shell on screen draws below its logo bar (#474); null
  // in pill view and in a window without tabs.
  let strip: TabStrip | null = null;
  $: strip = registry && defaultInfo && !$pill
    ? { tabs, activeID, defaultID: registry.defaultID, onSelect: select, onClose: endTab, onMove: move }
    : null;

  // On macOS the window controls sit in the logo bar, except in full
  // screen, where macOS hides them (main.go, style.css).
  const mac = typeof navigator !== 'undefined' && /Mac/.test(navigator.userAgent);
  async function readFullscreen() {
    if (!mac) return;
    let full = false;
    try { full = await WindowIsFullscreen(); } catch { /* no runtime: not full screen */ }
    if (destroyed) return;
    if (full) delete document.documentElement.dataset.macInset;
    else document.documentElement.dataset.macInset = '';
  }

  // Go learns the order of the open host tabs as it changes (#523).
  let sentOrder = '';
  $: hostOrder = arrange(opened, $order).filter((o) => !o.info.closed).map((o) => o.info.id);
  $: if (registry) sendOrder(hostOrder);
  function sendOrder(ids: string[]) {
    const key = ids.join('\n');
    if (key === sentOrder) return;
    sentOrder = key;
    void calls.setTabOrder(ids).catch((e) => console.error(e));
  }

  $: tabs = registry && defaultInfo
    ? [{ info: defaultInfo, stores: defaultBundle, controller: primaryController ?? undefined },
       ...arrange(opened, $order).filter((o) => !o.info.closed).map((o) => ({ ...o, controller: controllers[o.info.id] }))]
    : [];

  onMount(async () => {
    void readFullscreen();
    window.addEventListener('resize', readFullscreen);
    offs.push(() => window.removeEventListener('resize', readFullscreen));
    // The window tells Go whether it is in use (#436): Go passes it to
    // every session it holds, and the idle sweep runs while it is away.
    stopAway = watchAway(window, document, (away, at) => { void calls.setWindowAway(away, at).catch(() => {}); },
      // The app's activation, which macOS gives the page no other way.
      (back) => sessionEvents.everySession('window:activated', (id) => { if (id === '') back(); }));
    // Go asks for a tab's connection log right after it shows the tab
    // (#388), before the tab's shell is on screen to hear it: the window
    // keeps the request for the tab. It listens from the start, since a
    // launch's own request can come before the window knows its tabs.
    offs.push(sessionEvents.everySession('remote:show-log', (id) => {
      if (id === '') return;
      logRequests.update((asked) => (asked.has(id) ? asked : new Set([...asked, id])));
    }));
    try {
      if (!(await calls.multiSessionEnabled())) { for (const off of offs.splice(0)) off(); return; }
      // The mode is the window's: Go sends session:view untagged.
      offs.push(sessionEvents.everySession('session:view', (id) => { if (id === '') void readView(); }));
      await readView();
      const [own] = await calls.listSessions();
      if (!own || destroyed) return;
      const r = createSessionRegistry({ calls, defaultInfo: own });
      offs.push(r.sessions.subscribe((list) => {
        const ids = new Set(list.map((o) => o.info.id));
        controllers = Object.fromEntries(Object.entries(controllers).filter(([id]) => ids.has(id)));
        // A session that left takes its log request with it.
        const gone = opened.filter((o) => !ids.has(o.info.id)).map((o) => o.info.id);
        opened = list;
        order.update((was) => (was.every((id) => ids.has(id)) ? was : was.filter((id) => ids.has(id))));
        for (const id of gone) takeLog(id);
      }));
      offs.push(r.active.subscribe((id) => { activeID = id; }));
      offs.push(r.defaultSession.subscribe((info) => { defaultInfo = info; }));
      registry = r;
      tabsContext.set({
        defaultID: own.id,
        active: r.active,
        // In tab order (#460), so the + menu lists the open hosts as the tabs show them.
        sessions: derived([r.defaultSession, r.sessions, order], ([d, list, o]) => [d, ...arrange(list, o).map((s) => s.info)]),
        open: select,
        pill: { subscribe: pill.subscribe },
        close: closeTab,
        disconnect: endTab,
        logRequests: { subscribe: logRequests.subscribe },
        takeLog,
      });
      // The hosts of the last quit reopen in the background (#523): each
      // gets its tab, and the window stays where it is. The window listens
      // first, so a host Go holds after the catch-up below still shows.
      offs.push(sessionEvents.everySession('session:held', (id) => {
        if (id === '') void r.adopt().catch((e) => console.error(e));
      }));
      // A session Go opened before the window listened, from a launch with
      // --open-session (#388) or the last quit, gets its tab.
      await showHeldSessions({ open: r.open, adopt: r.adopt, replayLogRequests: calls.replayLogRequests });
      if (destroyed) return;
      // A launch or a menu can ask before this listener exists. Go holds
      // the request until this shell takes it, including during catch-up.
      const manageRemotes = async () => {
        try {
          if (!(await calls.takeManageRemotesRequest()) || destroyed) return;
          if (get(r.active) !== own.id) await r.open(own.id);
          if (!destroyed) localShell.openRemoteHosts();
        } catch (e) { failed('tabs.openFailed', e); }
      };
      offs.push(sessionEvents.everySession('remote:manage', (id) => { if (id === '') void manageRemotes(); }));
      void manageRemotes();
      // A closed tab ends in Go after its lifetime: following Go's list now
      // and then unmounts its shell, which stops its controller.
      timer = setInterval(() => { void r.sync().catch(() => {}); }, 30_000);
    } catch (e) {
      console.error(e);
    }
  });

  onDestroy(() => {
    destroyed = true;
    stopAway();
    clearInterval(timer);
    for (const off of offs.splice(0)) off();
    registry?.stopAll();
  });

  // failed tells the session on screen why a tab did not open or close.
  function failed(key: string, e: unknown) {
    get(activeSession).pushNotice('error', get(t)(key), [errorText(e)]);
  }

  async function select(id: string) {
    if (!registry || id === activeID) return;
    try { await registry.open(id); } catch (e) { failed(get(pill) ? 'pill.openFailed' : 'tabs.openFailed', e); }
  }

  async function closeTab(id: string) {
    if (!registry) return;
    try { await registry.close(id); } catch (e) { failed(get(pill) ? 'pill.closeFailed' : 'tabs.closeFailed', e); }
  }

  // endTab ends a host's session with its tab (#474): the ✕ disconnects it.
  async function endTab(id: string) {
    if (!registry) return;
    try { await registry.disconnect(id); } catch (e) { failed('tabs.closeFailed', e); }
  }

  // move puts the host tab of session id at position to among the host
  // tabs (#460); this computer's tab stays first.
  function move(id: string, to: number) {
    const now = arrange(opened, get(order));
    const visible = now.filter((o) => !o.info.closed).map((o) => o.info.id);
    order.set(moveTab(now.map((o) => o.info.id), visible, id, to));
  }

  const ownController = (c: SessionController) => { primaryController = c; };
  const tabController = (id: string) => (c: SessionController) => { controllers = { ...controllers, [id]: c }; };
</script>

<div class="window" class:tabbed={!!strip}>
  <App bind:this={localShell} active={!registry || activeID === registry.defaultID} onSession={ownController} {strip} />
  {#each opened as s (s.info.id)}
    <App stores={s.stores} info={s.info} active={activeID === s.info.id} update={primaryController} onSession={tabController(s.info.id)} {strip} />
  {/each}
</div>

<style>
  /* The frame above a session's screen (#474): the logo bar, which
     style.css sizes in the windows that have one, and the tab bar. */
  .window { --frame-top: calc(var(--logo-h, 0px) + var(--tabs-h, 0px)); }
  .window.tabbed { --tabs-h: 38px; }
</style>
