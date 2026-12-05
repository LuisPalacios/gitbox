// The divider of the split clone layout (#570): the list's share of the
// width, as global.clone_split saves it (mirror pkg/config CloneSplitOf and
// cmd/gui SetCloneSplit). No runtime imports, so the Node tests load it.

export const SPLIT_DEFAULT = 0.42;
export const SPLIT_MIN = 0.15;
export const SPLIT_MAX = 0.85;
// One arrow key moves the divider this much.
export const SPLIT_STEP = 0.02;
// Neither side gets narrower than these, whatever the share.
export const LIST_MIN_PX = 300;
export const CLONE_MIN_PX = 380;

// cloneSplitOf is the share a saved global.clone_split stands for: the
// value when it lies in the allowed range, otherwise the default.
export function cloneSplitOf(saved: number | null | undefined): number {
  return typeof saved === 'number' && saved >= SPLIT_MIN && saved <= SPLIT_MAX ? saved : SPLIT_DEFAULT;
}

const round = (ratio: number) => Math.round(ratio * 1000) / 1000;

// splitBounds is the narrowest and widest share the list may take in a
// container this wide. An unknown width (0) leaves only the allowed range;
// a container too narrow for both minimums keeps the list's.
export function splitBounds(width: number): [number, number] {
  if (!(width > 0)) return [SPLIT_MIN, SPLIT_MAX];
  const lo = Math.min(SPLIT_MAX, Math.max(SPLIT_MIN, LIST_MIN_PX / width));
  const hi = Math.max(lo, Math.min(SPLIT_MAX, 1 - CLONE_MIN_PX / width));
  return [lo, hi];
}

// clampSplit keeps a share within the bounds of the container, rounded as
// Go saves it.
export function clampSplit(ratio: number, width: number): number {
  const [lo, hi] = splitBounds(width);
  const value = Number.isFinite(ratio) ? ratio : SPLIT_DEFAULT;
  return round(Math.min(hi, Math.max(lo, value)));
}

// stepSplit moves the share one step left (-1) or right (+1), from where the
// divider shows.
export function stepSplit(ratio: number, direction: -1 | 1, width: number): number {
  return clampSplit(clampSplit(ratio, width) + direction * SPLIT_STEP, width);
}
