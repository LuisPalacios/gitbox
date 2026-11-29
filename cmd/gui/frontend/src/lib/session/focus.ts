// Sessions Go shows in this window (#388). Go opens a session that another
// process hands over (--open-session) or that Connect opens here, as its
// owner, and tells the window with session:focus; the session controller
// passes it to the shell, which opens it in the registry. A launch with
// --open-session opens its session before the shell listens:
// showHeldSessions opens those at start.
import type { SessionInfo } from '../bridge';

export interface HeldSessionsDeps {
  /** The registry's open: the session's bundle and controller. */
  open(id: string): Promise<unknown>;
  /** Go's open sessions, the default one first. */
  listSessions(): Promise<SessionInfo[]>;
}

/** showHeldSessions opens every session Go holds beside the default one, closed tabs aside. */
export async function showHeldSessions({ open, listSessions }: HeldSessionsDeps): Promise<void> {
  try {
    const held = (await listSessions()).slice(1).filter((s) => !s.closed);
    await Promise.all(held.map((s) => open(s.id).catch((e) => console.error(e))));
  } catch (e) {
    console.error(e);
  }
}
