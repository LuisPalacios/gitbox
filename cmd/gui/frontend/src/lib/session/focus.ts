// Sessions Go shows in this window (#388). Go opens a session that another
// process hands over (--open-session) or that Connect opens here, as its
// owner, and tells the window with session:focus; the session controller
// passes it to the shell, which opens it in the registry. A launch with
// --open-session opens its session before the shell listens, and the
// hosts of the last quit reopen in the background (#523):
// showHeldSessions gives those their tabs at start, shows the one Go
// shows, and asks Go again for the connection logs such a launch asked
// for (#461).
import type { SessionInfo } from '../bridge';

export interface HeldSessionsDeps {
  /** The registry's open: shows the session, as Go does. */
  open(id: string): Promise<unknown>;
  /**
   * The registry's adopt: a tab for each session Go holds, without showing
   * it. It returns Go's open sessions, the default one first.
   */
  adopt(): Promise<SessionInfo[]>;
  /**
   * Tells Go the window hears remote:show-log: Go sends again the log
   * requests made before then, and later ones live.
   */
  replayLogRequests(): Promise<void>;
}

/**
 * showHeldSessions gives a tab to every session Go holds beside the
 * default one, closed tabs aside, shows the one Go shows, and has Go
 * replay the log requests the window missed. Call it once the window
 * listens to remote:show-log. A failure of one part leaves the other.
 */
export async function showHeldSessions({ open, adopt, replayLogRequests }: HeldSessionsDeps): Promise<void> {
  const openHeld = async () => {
    try {
      const held = (await adopt()).slice(1);
      const shown = held.find((s) => s.active && !s.closed);
      if (shown) await open(shown.id);
    } catch (e) {
      console.error(e);
    }
  };
  await Promise.all([openHeld(), replayLogRequests().catch((e) => console.error(e))]);
}
