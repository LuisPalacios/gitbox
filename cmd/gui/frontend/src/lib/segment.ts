// The clone row's status segment (#569), read like a shell prompt:
// ( upstream mark  branch  ↑a ↓b | ≡  ✎ ~m ?u ). The row draws it; this
// module only decides what it holds and its one colour. No runtime imports,
// so the pure tests can load it.

export interface SegmentState {
  status: string;
  branch?: string;
  head?: string;
  // The branch follows no branch on the server, whatever its status says:
  // a dirty local branch reports "dirty", not "no upstream".
  noUpstream?: boolean;
  isDefault?: boolean;
  ahead?: number;
  behind?: number;
  modified?: number;
  untracked?: number;
}

// The symbols of the hover help's key, in the order the segment shows them.
export type SegmentSymbol = 'ahead' | 'behind' | 'sync' | 'changed' | 'untracked';

export interface Segment {
  // What the pill shows: the branch shortened to BRANCH_MAX, the short
  // commit id of a detached HEAD, or '' for a detached HEAD whose id is
  // unknown (the row shows its "detached" word instead).
  label: string;
  // The full branch name or commit id, for the hover help.
  name: string;
  detached: boolean;
  // The clone follows a branch on the server: the pill shows the upstream
  // mark and ≡ when nothing differs.
  upstream: boolean;
  ahead: number;
  behind: number;
  modified: number;
  untracked: number;
  sync: boolean;
  // Palette entry of statusColor.
  colour: string;
  // The state's own word follows the pill (conflict, error, upstream gone).
  word: boolean;
  symbols: SegmentSymbol[];
  // The one glyph the pill keeps in the narrowest list.
  glyph: string;
}

// The single glyph of a segment in the narrowest list, by its colour: the
// prompt's own symbols, and the row dot's shape for the other states.
export const STATE_GLYPH: Record<string, string> = {
  clean: '≡', behind: '↓', ahead: '↑', dirty: '✎', diverged: '⚠',
  'no upstream': '~', conflict: '⚡', error: '✕', 'upstream gone': '⊗',
};

export const BRANCH_MAX = 25;
export const DETACHED = '(detached)';

// Branch names over BRANCH_MAX characters end in an ellipsis, BRANCH_MAX
// characters in all.
export function shortBranch(name: string): string {
  const chars = [...name];
  return chars.length > BRANCH_MAX ? chars.slice(0, BRANCH_MAX - 1).join('') + '…' : name;
}

// States that compare the branch with its upstream.
const COMPARED = new Set(['clean', 'dirty', 'ahead', 'behind', 'diverged']);
// States the pill cannot say alone: it shows in their colour, before their word.
const WORDED = new Set(['conflict', 'error', 'upstream gone']);

// segmentOf returns the segment of a clone, or null when the row keeps its
// words, its progress or its "Checking…" instead: not cloned, root offline,
// busy states, a branch not known yet.
export function segmentOf(state: SegmentState | undefined): Segment | null {
  if (!state?.branch) return null;
  const { status } = state;
  const detached = state.branch === DETACHED;
  const noUpstream = status === 'no upstream';
  // A branch without upstream waits for its default-branch answer.
  if (noUpstream && !detached && state.isDefault === undefined) return null;
  if (!COMPARED.has(status) && !WORDED.has(status) && !noUpstream) return null;

  const ahead = state.ahead ?? 0;
  const behind = state.behind ?? 0;
  const modified = state.modified ?? 0;
  const untracked = state.untracked ?? 0;
  const upstream = COMPARED.has(status) && !detached && !state.noUpstream;
  const sync = upstream && ahead === 0 && behind === 0;
  const name = detached ? (state.head ?? '') : state.branch;

  let colour: string;
  if (WORDED.has(status)) colour = status;
  else if (modified + untracked > 0) colour = 'dirty';
  else if (detached || noUpstream || state.noUpstream) colour = 'no upstream';
  else if (status === 'diverged' || (ahead > 0 && behind > 0)) colour = 'diverged';
  else if (behind > 0) colour = 'behind';
  else if (ahead > 0) colour = 'ahead';
  else colour = 'clean';

  const symbols: SegmentSymbol[] = [];
  if (ahead > 0) symbols.push('ahead');
  if (behind > 0) symbols.push('behind');
  if (sync) symbols.push('sync');
  if (modified > 0) symbols.push('changed');
  if (untracked > 0) symbols.push('untracked');

  return {
    label: detached ? name : shortBranch(name), name, detached, upstream,
    ahead, behind, modified, untracked, sync, colour, word: WORDED.has(status), symbols,
    glyph: STATE_GLYPH[colour],
  };
}

// The pill's text without its marks, as a screen reader and the tests read
// it: "main ↑1 ↓2 ~3 ?4", "main ≡".
export function segmentText(seg: Segment, detachedWord: string): string {
  const parts = [seg.label || detachedWord];
  if (seg.ahead > 0) parts.push(`↑${seg.ahead}`);
  if (seg.behind > 0) parts.push(`↓${seg.behind}`);
  if (seg.sync) parts.push('≡');
  if (seg.modified > 0) parts.push(`~${seg.modified}`);
  if (seg.untracked > 0) parts.push(`?${seg.untracked}`);
  return parts.join(' ');
}
