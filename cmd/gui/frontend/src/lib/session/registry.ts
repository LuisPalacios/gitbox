// The sessions a window holds beside its default one, one tab each (#353,
// #386, #387), the main window's default view (#389). Each has its own store bundle; the shell of each
// (App.svelte) builds its controller, event router and timers, and keeps
// running while another tab shows. The registry follows Go: the session
// the window shows is Go's active session too, so the LOCAL bindings that
// follow Go's active session (open in an app, the connection log, the
// pull-plan setting) act on the tab on screen. A closed tab keeps its
// session alive for its lifetime; sync follows Go when it closes one for
// good.
import { get, readonly, writable } from 'svelte/store';
import { createStoreBundle } from './bundle';
import type { StoreBundle } from './bundle';
import type { SessionInfo } from '../bridge';

/** The session bindings the registry calls. */
export interface RegistryCalls {
  openSession(id: string): Promise<SessionInfo>;
  closeSession(id: string): Promise<void>;
  endSession(id: string): Promise<void>;
  listSessions(): Promise<SessionInfo[]>;
}

/** A session the registry opened beside the default one: what Go reports and its bundle. */
export interface OpenedSession {
  info: SessionInfo;
  stores: StoreBundle;
}

export interface RegistryDeps {
  calls: RegistryCalls;
  /** The window's default session, the first one ListSessions reports: its tab never closes. */
  defaultInfo: SessionInfo;
}

export type SessionRegistry = ReturnType<typeof createSessionRegistry>;

export function createSessionRegistry({ calls, defaultInfo }: RegistryDeps) {
  const opened = writable<OpenedSession[]>([]);
  const def = writable<SessionInfo>(defaultInfo);
  // active is the Go id of the session the window shows.
  const active = writable(defaultInfo.id);
  const pending = new Map<string, Promise<SessionInfo>>();
  let stopped = false;

  const find = (id: string) => get(opened).find((o) => o.info.id === id);

  // open shows the session id in its tab: it opens it first when it is not
  // open, reopens its closed tab, which keeps its bundle and status, or
  // switches to its open tab. OpenSession makes it Go's active session too.
  function open(id: string): Promise<SessionInfo> {
    const inFlight = pending.get(id);
    if (inFlight) return inFlight;
    const run = openNow(id).finally(() => pending.delete(id));
    pending.set(id, run);
    return run;
  }

  async function openNow(id: string): Promise<SessionInfo> {
    // A closed tab may have ended in Go since the last sync: forget it
    // first, so its reopening starts a fresh session here too.
    if (find(id)?.info.closed) await sync();
    const info = await calls.openSession(id);
    if (stopped) return info;
    if (info.id !== defaultInfo.id && !find(info.id)) {
      const stores = createStoreBundle(info.id);
      stores.capabilities.set(info.capabilities);
      opened.update((list) => [...list, { info, stores }]);
    }
    active.set(info.id);
    await sync();
    return info;
  }

  // adopt gives a tab to each session Go holds that the registry does not
  // know yet, closed tabs aside, without showing it (#523): Go reopens the
  // hosts of the last quit in the background. It returns Go's list.
  async function adopt(): Promise<SessionInfo[]> {
    const live = await calls.listSessions();
    if (stopped) return live;
    const fresh = live.filter((s) => s.id !== defaultInfo.id && !s.closed && !find(s.id));
    if (fresh.length) {
      opened.update((list) => [...list, ...fresh.map((info) => {
        const stores = createStoreBundle(info.id);
        stores.capabilities.set(info.capabilities);
        return { info, stores };
      })]);
    }
    return live;
  }

  // close closes the session's tab: Go keeps the session alive for the
  // closed-tab lifetime, and so does its bundle here. Go shows the default
  // session again when the closed tab was on screen; so does the window.
  async function close(id: string) {
    if (id === defaultInfo.id) return;
    await calls.closeSession(id);
    if (get(active) === id) active.set(defaultInfo.id);
    await sync();
  }

  // disconnect ends the session id with its connection (#474): Go keeps
  // nothing for a reopening, and its bundle leaves here with the sync.
  async function disconnect(id: string) {
    if (id === defaultInfo.id) return;
    await calls.endSession(id);
    if (get(active) === id) active.set(defaultInfo.id);
    await sync();
  }

  // sync follows Go's list: a session Go closed for good (a closed tab past
  // its lifetime, or the one an open evicted at the cap) leaves here too;
  // the others take Go's state, closed flag and capabilities.
  async function sync() {
    const live = new Map((await calls.listSessions()).map((s) => [s.id, s]));
    if (stopped) return;
    const own = live.get(defaultInfo.id);
    if (own) def.set(own);
    const kept: OpenedSession[] = [];
    for (const o of get(opened)) {
      const info = live.get(o.info.id);
      if (!info) continue;
      o.stores.capabilities.set(info.capabilities);
      kept.push({ ...o, info });
    }
    opened.set(kept);
    const shown = get(active);
    if (shown !== defaultInfo.id && !kept.some((o) => o.info.id === shown && !o.info.closed)) active.set(defaultInfo.id);
  }

  // stopAll forgets every session the registry opened, with the window;
  // their shells unmount and stop their controllers.
  function stopAll() {
    stopped = true;
    opened.set([]);
  }

  return {
    /** The sessions opened beside the default one, closed tabs still alive included, in the order they opened. */
    sessions: readonly(opened),
    /** The default session as Go last reported it. */
    defaultSession: readonly(def),
    /** The Go id of the session the window shows. */
    active: readonly(active),
    defaultID: defaultInfo.id,
    open,
    adopt,
    close,
    disconnect,
    sync,
    stopAll,
  };
}
