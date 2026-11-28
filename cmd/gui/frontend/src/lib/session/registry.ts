// The sessions a window opens beside its default one (#353, #386), behind
// the hidden --multi-session flag until the tab bar (#387). Each has its own
// store bundle, controller, event router and timers, and keeps running
// while the shell shows another session. The shell still shows the default
// session: Go's active session stays on it, so the LOCAL bindings that
// follow Go's active session (open in an app, the pull-plan setting) stay
// on what the shell shows. A closed tab keeps its session alive for its
// lifetime; sync follows Go when it closes one for good.
import { get, readonly, writable } from 'svelte/store';
import { createStoreBundle } from './bundle';
import type { StoreBundle } from './bundle';
import type { SessionController } from './controller';
import type { SessionInfo } from '../bridge';

/** The session bindings the registry calls. */
export interface RegistryCalls {
  openSession(id: string): Promise<SessionInfo>;
  closeSession(id: string): Promise<void>;
  listSessions(): Promise<SessionInfo[]>;
}

/** A session the registry opened: what Go reports, its bundle and its controller. */
export interface OpenedSession {
  info: SessionInfo;
  stores: StoreBundle;
  controller: SessionController;
}

export interface RegistryDeps {
  calls: RegistryCalls;
  /** The controller of a session the registry opened, over its own bundle. */
  controllerFor(info: SessionInfo, stores: StoreBundle): SessionController;
}

export type SessionRegistry = ReturnType<typeof createSessionRegistry>;

export function createSessionRegistry({ calls, controllerFor }: RegistryDeps) {
  const opened = writable<OpenedSession[]>([]);
  const pending = new Map<string, Promise<OpenedSession>>();
  // shown is the Go id of the session the shell shows: the default one.
  let shown = '';
  let stopped = false;

  const find = (id: string) => get(opened).find((o) => o.info.id === id);

  async function shownID(): Promise<string> {
    if (!shown) shown = (await calls.listSessions())[0]?.id ?? '';
    return shown;
  }

  // open opens the session id, or reopens its closed tab, which keeps its
  // controller and status. OpenSession also makes it Go's active session;
  // the shell still shows its own, so Go's goes back to that one at once.
  function open(id: string): Promise<OpenedSession> {
    const inFlight = pending.get(id);
    if (inFlight) return inFlight;
    const run = openNow(id).finally(() => pending.delete(id));
    pending.set(id, run);
    return run;
  }

  async function openNow(id: string): Promise<OpenedSession> {
    const back = await shownID();
    const info = await calls.openSession(id);
    if (back && back !== info.id) await calls.openSession(back);
    let entry = find(info.id);
    if (!entry && !stopped) {
      const stores = createStoreBundle(info.id);
      stores.capabilities.set(info.capabilities);
      entry = { info, stores, controller: controllerFor(info, stores) };
      opened.update((list) => [...list, entry as OpenedSession]);
      entry.controller.listen();
      void entry.controller.start(info.kind === 'remote');
    }
    await sync();
    return find(info.id) ?? (entry as OpenedSession);
  }

  // close closes the session's tab: Go keeps the session alive for the
  // closed-tab lifetime, and so does its controller here.
  async function close(id: string) {
    await calls.closeSession(id);
    await sync();
  }

  // sync follows Go's list: a session Go closed for good (a closed tab past
  // its lifetime, or the one an open evicted at the cap) stops here too;
  // the others take Go's state and capabilities.
  async function sync() {
    const live = new Map((await calls.listSessions()).map((s) => [s.id, s]));
    const kept: OpenedSession[] = [];
    for (const o of get(opened)) {
      const info = live.get(o.info.id);
      if (!info) {
        o.controller.stop();
        continue;
      }
      o.stores.capabilities.set(info.capabilities);
      kept.push({ ...o, info });
    }
    opened.set(kept);
  }

  // stopAll stops every session the registry opened, with the window.
  function stopAll() {
    stopped = true;
    for (const o of get(opened)) o.controller.stop();
    opened.set([]);
  }

  return { sessions: readonly(opened), open, close, sync, stopAll };
}
