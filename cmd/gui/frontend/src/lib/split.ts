// The divider of the split clone layout (#570): the list's share of the
// width, as global.clone_split saves it (mirror pkg/config CloneSplitOf and
// cmd/gui SetCloneSplit). No runtime imports, so the Node tests load it.

export const SPLIT_DEFAULT = 0.42;
export const SPLIT_MIN = 0.15;
export const SPLIT_MAX = 0.85;
// One arrow key moves the divider this much.
export const SPLIT_STEP = 0.02;
// Neither side gets narrower than its minimum, whatever the share. The
// list's minimum follows its content: the row (#569) publishes it as
// --list-min on .clones, and LIST_MIN_PX stands in until it does. The
// clone's is fixed. App.svelte hands both fallbacks to the CSS, so each
// number lives only here.
export const LIST_MIN_PX = 300;
export const CLONE_MIN_PX = 380;
// The line between them: the list's 1 px border. The divider's hit area
// lies over it and takes no width of its own.
export const DIVIDER_PX = 1;

// splitTooNarrow reports whether a container this wide cannot hold the
// list and the clone side by side at their minimums. The opened clone then
// covers the list until the container widens again; the saved layout and
// share stay as they are. An unknown width (0) never covers.
export function splitTooNarrow(width: number, listMin: number = LIST_MIN_PX): boolean {
  return width > 0 && width < listMin + DIVIDER_PX + CLONE_MIN_PX;
}

// listMinOf reads a --list-min value such as "480px": a positive number of
// pixels, or the fallback when it is missing or unreadable.
export function listMinOf(value: string | null | undefined): number {
  const px = Number.parseFloat(value ?? '');
  return Number.isFinite(px) && px > 0 ? px : LIST_MIN_PX;
}

// cloneSplitOf is the share a saved global.clone_split stands for: the
// value when it lies in the allowed range, otherwise the default.
export function cloneSplitOf(saved: number | null | undefined): number {
  return typeof saved === 'number' && saved >= SPLIT_MIN && saved <= SPLIT_MAX ? saved : SPLIT_DEFAULT;
}

const round = (ratio: number) => Math.round(ratio * 1000) / 1000;

// splitBounds is the narrowest and widest share the list may take in a
// container this wide. An unknown width (0) leaves only the allowed range;
// a container too narrow for both minimums keeps the list's.
export function splitBounds(width: number, listMin: number = LIST_MIN_PX): [number, number] {
  if (!(width > 0)) return [SPLIT_MIN, SPLIT_MAX];
  const lo = Math.min(SPLIT_MAX, Math.max(SPLIT_MIN, listMin / width));
  const hi = Math.max(lo, Math.min(SPLIT_MAX, 1 - CLONE_MIN_PX / width));
  return [lo, hi];
}

// clampSplit keeps a share within the bounds of the container, rounded as
// Go saves it.
export function clampSplit(ratio: number, width: number, listMin: number = LIST_MIN_PX): number {
  const [lo, hi] = splitBounds(width, listMin);
  const value = Number.isFinite(ratio) ? ratio : SPLIT_DEFAULT;
  return round(Math.min(hi, Math.max(lo, value)));
}

// stepSplit moves the share one step left (-1) or right (+1), from where the
// divider shows.
export function stepSplit(ratio: number, direction: -1 | 1, width: number, listMin: number = LIST_MIN_PX): number {
  return clampSplit(clampSplit(ratio, width, listMin) + direction * SPLIT_STEP, width, listMin);
}
