// The tabs of the main window (#387, #389), as the components inside it
// see them: the host switcher opens a host as a tab, or shows the tab it
// already has, instead of opening another window, and a tab shows its
// connection log when asked, even if the request came while it was
// hidden. In pill view (#390) the same sessions have no tab bar: the host
// switcher, the pill, shows one at a time and closes it. Window.svelte
// provides them; outside a window with tabs the store holds null.
import { getContext, setContext } from 'svelte';
import { readable } from 'svelte/store';
import type { Readable } from 'svelte/store';
import type { SessionInfo } from '../bridge';
import type { StoreBundle } from './bundle';
import type { SessionController } from './controller';

export interface SessionTabs {
  /** The Go id of the window's default session, whose tab never closes. */
  defaultID: string;
  /** The Go id of the session on screen. */
  active: Readable<string>;
  /** Every session with a tab, the default one first, closed tabs still alive included. */
  sessions: Readable<SessionInfo[]>;
  /** Shows the session id in its tab, opening or reopening it first. */
  open(id: string): Promise<void>;
  /** True when the window shows its sessions through the pill, with no tab bar (#390). */
  pill: Readable<boolean>;
  /** Closes the tab of session id; its session stays alive for the closed-tab lifetime. */
  close(id: string): Promise<void>;
  /** Ends session id with its connection, as the ✕ of its tab does (#474). */
  disconnect(id: string): Promise<void>;
  /**
   * The sessions whose connection log was asked for (remote:show-log,
   * #388) and is not shown yet: the request reaches the window before
   * the tab it opens or shows is on screen.
   */
  logRequests: Readable<ReadonlySet<string>>;
  /** Forgets the log request of session id once its tab shows the log. */
  takeLog(id: string): void;
}

/**
 * The tab bar of the window (#474): Window.svelte hands it to every shell,
 * and the shell on screen draws it below its logo bar. Null in pill view
 * and in a window without tabs.
 */
export interface TabStrip {
  /** One entry per tab, the default session first: its info, bundle and controller. */
  tabs: { info: SessionInfo; stores: StoreBundle; controller?: SessionController }[];
  activeID: string;
  defaultID: string;
  onSelect(id: string): void;
  /** The ✕ of a host's tab: ends its session with its connection. */
  onClose(id: string): void;
  /**
   * Moves the host tab of session id to position to among the host tabs,
   * 0 being the first one after this computer's (#460).
   */
  onMove(id: string, to: number): void;
}

/**
 * arrange puts the sessions in the order the tabs were dragged to (#460):
 * the ids of order first, in that order, then the sessions order does not
 * know yet, as they opened. The order lasts for the process; Go saves the
 * open host tabs in it at quit, and the next launch reopens them in that
 * order (#523).
 */
export function arrange<T extends { info: { id: string } }>(list: T[], order: readonly string[]): T[] {
  const at = new Map(order.map((id, i) => [id, i]));
  return list
    .map((item, i) => ({ item, key: at.get(item.info.id) ?? order.length + i }))
    .sort((a, b) => a.key - b.key)
    .map(({ item }) => item);
}

/**
 * moveTab returns the order after moving id to position to among the
 * visible host tabs. Ids in order that have no visible tab, a tab the pill
 * closed that is still alive (#390), keep their places.
 */
export function moveTab(order: readonly string[], visible: readonly string[], id: string, to: number): string[] {
  if (!visible.includes(id)) return [...order];
  const next = visible.filter((v) => v !== id);
  next.splice(Math.max(0, Math.min(to, next.length)), 0, id);
  const shown = new Set(visible);
  let i = 0;
  return order.map((o) => (shown.has(o) ? next[i++] : o));
}

const key = Symbol('session-tabs');

export function provideSessionTabs(tabs: Readable<SessionTabs | null>) {
  setContext(key, tabs);
}

/**
 * onLogRequest calls show when the connection log of session id is asked
 * for: at once for a request that came while its tab was hidden or not
 * open yet, and later for each new one. It returns the unsubscribe.
 */
export function onLogRequest(tabs: SessionTabs, id: string, show: () => void): () => void {
  return tabs.logRequests.subscribe((ids) => {
    if (!ids.has(id)) return;
    tabs.takeLog(id);
    show();
  });
}

export function sessionTabs(): Readable<SessionTabs | null> {
  return getContext<Readable<SessionTabs | null> | undefined>(key) ?? readable(null);
}
