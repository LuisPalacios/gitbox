// The window's away signal (#436): whether nobody is using this window.
// The window is away while it is hidden, minimized or unfocused, or after
// AWAY_AFTER_NO_INPUT_MS without keyboard, pointer or wheel input. It is
// apart from the process lifetimes (the daemon's idle time, the Remote
// hosts window's timeout): those end a process, this lets gitbox use the
// time I am elsewhere to sweep its clones. Window.svelte reports each change
// to Go (SetWindowAway), which tells every session the window holds. It has
// no runtime imports, so away.test.mjs can load it alone.

/** How long the window may go without input before it counts as away. */
export const AWAY_AFTER_NO_INPUT_MS = 5 * 60_000;

/**
 * The input events that show somebody is using the window. A key or a
 * click reaches only the window in use, so it also ends a blur whose focus
 * event never came: Wails v2 on macOS forwards no window focus of its own
 * (its window delegate handles only full screen), and WKWebView may not
 * fire `focus` when a click into the page brings the app back. A pointer
 * or a wheel can cross a window in the background, so it ends a blur only
 * while the document has the focus.
 */
export const PRESENCE_EVENTS = ['keydown', 'pointerdown'] as const;
export const HOVER_EVENTS = ['pointermove', 'wheel'] as const;
export const INPUT_EVENTS = [...PRESENCE_EVENTS, ...HOVER_EVENTS] as const;

/** How often an away window asks whether the document has the focus again, in case no event says so. */
export const FOCUS_CHECK_MS = 5_000;

export interface AwayTarget {
  addEventListener(type: string, listener: () => void, options?: { signal?: AbortSignal }): void;
}

export interface AwayDocument extends AwayTarget {
  readonly hidden: boolean;
  hasFocus(): boolean;
}

/**
 * awayClock returns when each report happened, in milliseconds: strictly
 * increasing within a page and across reloads (performance.timeOrigin +
 * performance.now()), so Go can drop a report that arrives after a newer
 * one.
 */
export function awayClock(now: () => number = () => performance.timeOrigin + performance.now()): () => number {
  let last = 0;
  return () => (last = Math.max(last + 0.001, now()));
}

/**
 * watchAway calls report with the window's away state whenever it changes.
 * It starts active, as a window that just opened is in use, and reports
 * that at once, then follows the
 * events: blur, a hidden document or the input timer make it away. Focus,
 * a visible document, a key or a click end the first two, and so do the
 * app's activation (onActivate) and a check every FOCUS_CHECK_MS that finds
 * the document focused; any input ends the third. A pointer that only crosses an unfocused window does not
 * bring it back. It returns the function that stops it.
 */
export function watchAway(
  win: AwayTarget, doc: AwayDocument, report: (away: boolean, at: number) => void,
  onActivate?: (back: () => void) => () => void,
): () => void {
  const clock = awayClock();
  const lifetime = new AbortController();
  const signal = lifetime.signal;
  let away = false;
  let elsewhere = false; // blurred, hidden or minimized
  let quiet = false; // no input for AWAY_AFTER_NO_INPUT_MS
  let timer: ReturnType<typeof setTimeout> | undefined;
  let check: ReturnType<typeof setInterval> | undefined;
  const update = () => {
    const next = elsewhere || quiet;
    if (next !== away) {
      away = next;
      report(away, clock());
    }
  };
  const armTimer = () => {
    clearTimeout(timer);
    timer = setTimeout(() => { quiet = true; update(); }, AWAY_AFTER_NO_INPUT_MS);
  };
  const input = () => {
    quiet = false;
    armTimer();
    update();
  };
  const back = () => {
    elsewhere = false;
    clearInterval(check);
    check = undefined;
    input();
  };
  const leave = () => {
    elsewhere = true;
    check ??= setInterval(() => { if (!doc.hidden && doc.hasFocus()) back(); }, FOCUS_CHECK_MS);
    update();
  };
  const hover = () => { if (elsewhere && !doc.hidden && doc.hasFocus()) back(); else input(); };
  win.addEventListener('focus', back, { signal });
  win.addEventListener('blur', leave, { signal });
  doc.addEventListener('visibilitychange', () => { if (doc.hidden) leave(); else back(); }, { signal });
  for (const name of PRESENCE_EVENTS) win.addEventListener(name, back, { signal });
  for (const name of HOVER_EVENTS) win.addEventListener(name, hover, { signal });
  // macOS delivers neither the click that activates the app nor a focus
  // event to the page, and the document reports no focus: Go sends the
  // app's activation (window:activated), which is as good as focus.
  const offActivate = onActivate?.(back);
  armTimer();
  // Go may still hold away from before a reload: the page says at once
  // that it starts in use.
  report(false, clock());
  return () => {
    lifetime.abort();
    clearTimeout(timer);
    clearInterval(check);
    offActivate?.();
  };
}
