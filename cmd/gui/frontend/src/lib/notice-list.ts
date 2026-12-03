// Session status notices: what a finished operation did or why an action
// failed. Info and success notices dismiss themselves after a few seconds;
// warnings and errors stay until I dismiss them. A warning is for something
// that worked but needs my attention, such as a launch whose GitHub CLI
// acts as another account (#520).
//
// Each session keeps its own list (#381): createNotices makes one. Kept
// free of runtime imports so lib/notices.test.mjs can load it on its own:
// a list implements the Svelte store contract (subscribe) itself.

export type NoticeKind = 'info' | 'success' | 'warning' | 'error';

// A button a notice offers next to its ×, such as Go back after a branch
// switch (#549). Pressing it dismisses the notice first.
export interface NoticeAction {
  label: string;
  run: () => void;
}

export interface Notice {
  id: number;
  kind: NoticeKind;
  title: string;
  lines: string[];
  retry?: () => void;
  action?: NoticeAction;
}

// How long info and success notices stay, and how many show at once (the
// oldest goes first).
export const AUTO_DISMISS_MS = 8000;
export const MAX_NOTICES = 4;

type Subscriber = (value: Notice[]) => void;

export interface NoticeList {
  notices: { subscribe(fn: Subscriber): () => void };
  /** Shows a notice and returns its id. Empty lines are dropped. */
  pushNotice(kind: NoticeKind, title: string, lines?: Array<string | false | null | undefined>, retry?: () => void, action?: NoticeAction): number;
  dismissNotice(id: number): void;
}

export function createNotices(): NoticeList {
  let list: Notice[] = [];
  let nextId = 1;
  const subscribers = new Set<Subscriber>();
  const timers = new Map<number, ReturnType<typeof setTimeout>>();

  function publish(next: Notice[]) {
    list = next;
    for (const fn of subscribers) fn(list);
  }

  function dismissTimer(id: number) {
    const timer = timers.get(id);
    if (timer !== undefined) {
      clearTimeout(timer);
      timers.delete(id);
    }
  }

  function dismissNotice(id: number) {
    dismissTimer(id);
    if (list.some((n) => n.id === id)) publish(list.filter((n) => n.id !== id));
  }

  function pushNotice(kind: NoticeKind, title: string, lines: Array<string | false | null | undefined> = [], retry?: () => void, action?: NoticeAction): number {
    const id = nextId++;
    const notice: Notice = { id, kind, title, lines: lines.filter((l): l is string => !!l) };
    if (retry) notice.retry = retry;
    if (action) notice.action = action;
    const kept = [...list, notice];
    while (kept.length > MAX_NOTICES) dismissTimer(kept.shift()!.id);
    publish(kept);
    if (kind === 'info' || kind === 'success') timers.set(id, setTimeout(() => dismissNotice(id), AUTO_DISMISS_MS));
    return id;
  }

  return {
    notices: {
      subscribe(fn: Subscriber): () => void {
        subscribers.add(fn);
        fn(list);
        return () => { subscribers.delete(fn); };
      },
    },
    pushNotice,
    dismissNotice,
  };
}

// errorText turns a thrown value into its message.
export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (e && typeof e === 'object' && 'message' in e) return String((e as { message: unknown }).message);
  return String(e);
}
