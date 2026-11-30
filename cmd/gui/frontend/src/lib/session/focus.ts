// Sessions Go shows in this window (#388). Go opens a session that another
// process hands over (--open-session) or that Connect opens here, as its
// owner, and tells the window with session:focus; the session controller
// passes it to the shell, which opens it in the registry. A launch with
// --open-session opens its session before the shell listens:
// showHeldSessions opens those at start, and asks Go again for the
// connection logs such a launch asked for (#461).
import type { SessionInfo } from '../bridge';

export interface HeldSessionsDeps {
  /** The registry's open: the session's bundle and controller. */
  open(id: string): Promise<unknown>;
  /** Go's open sessions, the default one first. */
  listSessions(): Promise<SessionInfo[]>;
  /**
   * Tells Go the window hears remote:show-log: Go sends again the log
   * requests made before then, and later ones live.
   */
  replayLogRequests(): Promise<void>;
}

/**
 * showHeldSessions opens every session Go holds beside the default one,
 * closed tabs aside, and has Go replay the log requests the window missed.
 * Call it once the window listens to remote:show-log. A failure of one
 * part leaves the other.
 */
export async function showHeldSessions({ open, listSessions, replayLogRequests }: HeldSessionsDeps): Promise<void> {
  const openHeld = async () => {
    try {
      const held = (await listSessions()).slice(1).filter((s) => !s.closed);
      await Promise.all(held.map((s) => open(s.id).catch((e) => console.error(e))));
    } catch (e) {
      console.error(e);
    }
  };
  await Promise.all([openHeld(), replayLogRequests().catch((e) => console.error(e))]);
}
