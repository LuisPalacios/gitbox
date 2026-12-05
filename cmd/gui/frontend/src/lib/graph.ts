// The History graph's pure helpers (#548): row normalisation, the lane
// curves of one row, the branch pills and the panel's next step. Go lays
// the lanes out (pkg/git/graph_layout.go); this file only draws them.
import type { GraphEdge, GraphRef, GraphRow, RepoGraph } from './types';

// Each row is this tall; the virtual list and the SVG gutter share it.
export const ROW_HEIGHT = 44;
// The widest a lane gets, and the narrowest, when many lanes share the gutter.
export const LANE_WIDTH = 14;
const MIN_LANE_WIDTH = 7;
const MAX_GUTTER = 168;

// normalizeRow turns Go's null lists into empty ones.
export function normalizeRow(row: GraphRow): GraphRow {
  return {
    ...row,
    in: row.in ?? [],
    through: row.through ?? [],
    out: row.out ?? [],
    parents: row.parents ?? [],
    refs: row.refs ?? [],
  };
}

export function pageRows(page: RepoGraph): GraphRow[] {
  return (page.rows ?? []).map(normalizeRow);
}

// commitCount is how many commits the window holds: the next page's skip.
export function commitCount(rows: GraphRow[]): number {
  return rows.filter((r) => !r.unsaved).length;
}

// lanes is how many lanes the rows use.
export function lanes(rows: GraphRow[]): number {
  let width = 1;
  for (const r of rows) {
    width = Math.max(width, r.col + 1);
    for (const set of [r.in, r.through, r.out]) {
      for (const e of set ?? []) width = Math.max(width, e.lane + 1);
    }
  }
  return width;
}

// lanesInView counts the lanes the rows on screen touch, so the gutter can
// fit what shows instead of the widest row loaded.
export function lanesInView(rows: GraphRow[], scrollTop: number, viewHeight: number): number {
  const [from, to] = visibleRange(scrollTop, viewHeight, rows.length, 0);
  return lanes(rows.slice(from, to));
}

// laneWidth shrinks the lanes when many of them would make the gutter wide.
export function laneWidth(count: number): number {
  return Math.max(MIN_LANE_WIDTH, Math.min(LANE_WIDTH, Math.floor(MAX_GUTTER / Math.max(1, count))));
}

export interface LanePath {
  d: string;
  main: boolean;
  dashed: boolean;
}

// rowPaths draws one row's lanes: straight lines for the lanes that cross,
// and smooth curves for the lanes that meet the node or leave it.
export function rowPaths(row: GraphRow, width: number = LANE_WIDTH, height: number = ROW_HEIGHT): LanePath[] {
  const x = (lane: number) => lane * width + width / 2;
  const mid = height / 2;
  const xc = x(row.col);
  const path = (e: GraphEdge, d: string): LanePath => ({ d, main: !!e.main, dashed: !!e.dashed });
  const paths: LanePath[] = [];
  for (const e of row.through ?? []) paths.push(path(e, `M${x(e.lane)} 0V${height}`));
  for (const e of row.in ?? []) {
    const xl = x(e.lane);
    paths.push(path(e, xl === xc ? `M${xc} 0V${mid}` : `M${xl} 0C${xl} ${mid / 2} ${xc} ${mid / 2} ${xc} ${mid}`));
  }
  for (const e of row.out ?? []) {
    const xp = x(e.lane);
    paths.push(path(e, xp === xc ? `M${xc} ${mid}V${height}` : `M${xc} ${mid}C${xc} ${mid + mid / 2} ${xp} ${mid + mid / 2} ${xp} ${height}`));
  }
  return paths;
}

export interface Pill {
  name: string;
  remote: boolean;
  current: boolean;
  // The default branch, or its copy on origin.
  default: boolean;
  // The cloud mark: the current branch's upstream reaches this commit.
  cloud: boolean;
}

// pills lists a commit's branch labels. The current branch's upstream on
// the same commit folds into the branch's own pill as its cloud mark.
export function pills(refs: GraphRef[] | null | undefined): Pill[] {
  const list = refs ?? [];
  const current = list.find((r) => r.current && !r.remote);
  const folded = !!current && list.some((r) => r.remote && r.upstream);
  const out: Pill[] = [];
  for (const r of list) {
    if (folded && r.remote && r.upstream) continue;
    out.push({ name: r.name, remote: !!r.remote, current: !!r.current, default: !!r.default, cloud: (!!r.current && folded) || (!!r.remote && !!r.upstream) });
  }
  const rank = (p: Pill) => (p.current ? 0 : p.remote ? 2 : 1);
  return out.sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

// authorTones gives each row one of two tones that flips each time the
// author changes from the row above, so a change of person shows at a
// glance without a colour per person. The unsaved row keeps the tone of
// the row below it.
export function authorTones(rows: readonly { author?: string; unsaved?: boolean }[]): number[] {
  const out: number[] = [];
  let tone = 0;
  let prev: string | undefined;
  for (const r of rows) {
    if (!r.unsaved) {
      if (prev !== undefined && r.author !== prev) tone ^= 1;
      prev = r.author;
    }
    out.push(tone);
  }
  return out;
}

// authorStarts marks the rows where a person's run of commits begins: the
// first commit of the list and each commit whose author differs from the
// commit above it. The unsaved row never starts a run.
export function authorStarts(rows: readonly { author?: string; unsaved?: boolean }[]): boolean[] {
  let prev: string | undefined;
  return rows.map((r) => {
    if (r.unsaved) return false;
    const start = prev === undefined || r.author !== prev;
    prev = r.author;
    return start;
  });
}

export type StepKey = 'upToDate' | 'unsaved' | 'unpublished' | 'incoming' | 'diverged' | 'detached' | 'noUpstream' | 'upstreamGone' | 'conflict';

// GIT_TERMS are the Git words beside each plain label while Git terms is on.
// They are Git's own vocabulary, the same in every language.
export const GIT_TERMS: Record<StepKey | 'head' | 'unsavedRow' | 'unpublishedRow' | 'incomingRow' | 'branch', string> = {
  upToDate: 'up to date',
  unsaved: 'working tree',
  unpublished: 'ahead',
  incoming: 'behind',
  diverged: 'diverged',
  detached: 'detached HEAD',
  noUpstream: 'no upstream',
  upstreamGone: 'upstream gone',
  conflict: 'conflict',
  head: 'HEAD',
  unsavedRow: 'working tree',
  unpublishedRow: 'ahead',
  incomingRow: 'behind',
  branch: 'branch',
};

export interface StepInput {
  status: string;
  ahead: number;
  behind: number;
  modified: number;
  untracked: number;
}

export interface Step {
  key: StepKey;
  count: number;
}

// nextStep names the one thing that fits the clone's state, in the order
// the panel shows them: conflicts first, unsaved work before publishing.
export function nextStep(state: StepInput, graph: Pick<RepoGraph, 'detached' | 'branch' | 'upstream'> | null): Step {
  const changes = (state.modified || 0) + (state.untracked || 0);
  if (state.status === 'conflict') return { key: 'conflict', count: 0 };
  if (graph?.detached) return { key: 'detached', count: 0 };
  if (changes > 0 || state.status === 'dirty') return { key: 'unsaved', count: changes };
  if (state.status === 'upstream gone') return { key: 'upstreamGone', count: 0 };
  if ((state.ahead > 0 && state.behind > 0) || state.status === 'diverged') return { key: 'diverged', count: 0 };
  if (state.ahead > 0) return { key: 'unpublished', count: state.ahead };
  if (state.behind > 0) return { key: 'incoming', count: state.behind };
  if (state.status === 'no upstream' || (graph?.branch && !graph.upstream)) return { key: 'noUpstream', count: 0 };
  return { key: 'upToDate', count: 0 };
}

// shortHash is the hash Git shows by default.
export function shortHash(hash: string): string {
  return hash.slice(0, 7);
}

// prefersReducedMotion reports the system's reduced motion setting.
export function prefersReducedMotion(): boolean {
  try {
    return !!globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  } catch {
    return false;
  }
}

// visibleRange is the slice of rows the virtual list renders: the rows in
// view plus a few above and below.
export function visibleRange(scrollTop: number, viewHeight: number, total: number, overscan = 8): [number, number] {
  const start = Math.max(0, Math.floor(scrollTop / ROW_HEIGHT) - overscan);
  const end = Math.min(total, Math.ceil((scrollTop + viewHeight) / ROW_HEIGHT) + overscan);
  return [start, Math.max(start, end)];
}

// HerePlace is where "You are here" sits against the rows in view (#570):
// below or above them with the rows between, further down when HEAD is not
// loaded yet and older history remains, or in view while the top is not.
export type HerePlace = { mode: 'below' | 'above' | 'far' | 'top'; n: number } | null;

// herePlace tells the History tab's jump control what to offer. A row
// counts as in view when any part of it shows; null hides the control.
export function herePlace(rows: readonly { head?: boolean; unsaved?: boolean }[], scrollTop: number, viewHeight: number, more: boolean): HerePlace {
  const index = rows.findIndex((r) => r.head);
  if (index < 0) return more && rows.some((r) => !r.unsaved) ? { mode: 'far', n: 0 } : null;
  const top = index * ROW_HEIGHT;
  const viewBottom = scrollTop + viewHeight;
  if (top >= viewBottom) return { mode: 'below', n: index - (Math.ceil(viewBottom / ROW_HEIGHT) - 1) };
  if (top + ROW_HEIGHT <= scrollTop) return { mode: 'above', n: Math.floor(scrollTop / ROW_HEIGHT) - index };
  return scrollTop > 0 ? { mode: 'top', n: 0 } : null;
}

// hereScrollTop is the scroll position that centres row index in a view
// this tall, within the list's scroll range.
export function hereScrollTop(index: number, viewHeight: number, spaceHeight: number): number {
  const centred = index * ROW_HEIGHT + ROW_HEIGHT / 2 - viewHeight / 2;
  return Math.max(0, Math.min(Math.max(0, spaceHeight - viewHeight), Math.round(centred)));
}
