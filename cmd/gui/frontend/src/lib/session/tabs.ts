// The tabs of a --multi-session window (#387), as the components inside it
// see them: the host switcher opens a host as a tab, or shows the tab it
// already has, instead of opening another window. Window.svelte provides
// them; outside a window with tabs the store holds null.
import { getContext, setContext } from 'svelte';
import { readable } from 'svelte/store';
import type { Readable } from 'svelte/store';
import type { SessionInfo } from '../bridge';

export interface SessionTabs {
  /** The Go id of the window's default session, whose tab never closes. */
  defaultID: string;
  /** The Go id of the session on screen. */
  active: Readable<string>;
  /** Every session with a tab, the default one first, closed tabs still alive included. */
  sessions: Readable<SessionInfo[]>;
  /** Shows the session id in its tab, opening or reopening it first. */
  open(id: string): Promise<void>;
}

const key = Symbol('session-tabs');

export function provideSessionTabs(tabs: Readable<SessionTabs | null>) {
  setContext(key, tabs);
}

export function sessionTabs(): Readable<SessionTabs | null> {
  return getContext<Readable<SessionTabs | null> | undefined>(key) ?? readable(null);
}
