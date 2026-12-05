// The History's version detail (#574): where it shows and how big, as
// global.history_detail saves it (mirror pkg/config HistoryDetailOf and
// cmd/gui SetHistoryDetail), and the words its blocks pick. No runtime
// imports, so the Node tests load it; the store lives in historydetail.ts.
import type { CommitDetail, GraphRow } from './types';

// 'full' is under both the list and the History, in the split layout
// (#580); elsewhere it shows below the graph.
export type DetailPlace = 'right' | 'below' | 'full';
export interface HistoryDetailPref { place: DetailPlace; width: number; height: number; dock: number }

export const DETAIL_WIDTH_DEFAULT = 380;
export const DETAIL_WIDTH_MIN = 300;
export const DETAIL_WIDTH_MAX = 4000;
export const GRAPH_HEIGHT_DEFAULT = 232;
export const GRAPH_HEIGHT_MIN = 120;
export const GRAPH_HEIGHT_MAX = 4000;
// The detail's height under the list and the History (#580).
export const DOCK_HEIGHT_DEFAULT = 320;
export const DOCK_HEIGHT_MIN = 200;
export const DOCK_HEIGHT_MAX = 4000;
// Beside the detail, the History keeps this much; under the graph, the
// detail keeps this much.
export const HISTORY_MIN_PX = 300;
export const DETAIL_HEIGHT_MIN = 200;
// Over the full-width detail, the list and the History keep this much.
export const DOCK_ABOVE_MIN_PX = 300;
// One arrow key moves a divider this far.
export const DIVIDER_STEP_PX = 16;

export const DETAIL_DEFAULTS: HistoryDetailPref = { place: 'right', width: DETAIL_WIDTH_DEFAULT, height: GRAPH_HEIGHT_DEFAULT, dock: DOCK_HEIGHT_DEFAULT };

const inRange = (value: unknown, lo: number, hi: number): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= lo && value <= hi;

// historyDetailOf is the detail a saved global.history_detail stands for,
// every value filled in: absent, unknown or out of range reads as default.
export function historyDetailOf(saved: { place?: string; width?: number; height?: number; dock?: number } | null | undefined): HistoryDetailPref {
  const place = saved?.place?.trim().toLowerCase();
  return {
    place: place === 'below' || place === 'full' ? place : 'right',
    width: inRange(saved?.width, DETAIL_WIDTH_MIN, DETAIL_WIDTH_MAX) ? saved.width : DETAIL_WIDTH_DEFAULT,
    height: inRange(saved?.height, GRAPH_HEIGHT_MIN, GRAPH_HEIGHT_MAX) ? saved.height : GRAPH_HEIGHT_DEFAULT,
    dock: inRange(saved?.dock, DOCK_HEIGHT_MIN, DOCK_HEIGHT_MAX) ? saved.dock : DOCK_HEIGHT_DEFAULT,
  };
}

// placeIn is where the detail shows in a History this wide: to the right
// only when the History keeps its minimum beside the detail. An unknown
// width (0) keeps the preference. Under the list and the History only
// where the window offers that place (stage: the height the list, the
// History and the detail share, 0 when unknown; null when the layout has
// no such place) and both keep their minimums; else below the graph.
export function placeIn(pref: HistoryDetailPref, width: number, stage: number | null = null): DetailPlace {
  if (pref.place === 'full') return canDock(stage) ? 'full' : 'below';
  if (pref.place === 'right' && width > 0 && width < HISTORY_MIN_PX + 1 + DETAIL_WIDTH_MIN) return 'below';
  return pref.place;
}

// canDock reports whether a stage this tall (0: unknown; null: none) holds
// the list and the History over the full-width detail.
export function canDock(stage: number | null): boolean {
  return stage !== null && !(stage > 0 && stage < DOCK_ABOVE_MIN_PX + 1 + DOCK_HEIGHT_MIN);
}

// clampDock keeps the full-width detail's height in range and leaves the
// list and the History their minimum over it in a stage this tall (0:
// unknown).
export function clampDock(height: number, stage: number): number {
  const room = stage > 0 ? stage - 1 - DOCK_ABOVE_MIN_PX : DOCK_HEIGHT_MAX;
  const hi = Math.max(DOCK_HEIGHT_MIN, Math.min(DOCK_HEIGHT_MAX, room));
  const value = Number.isFinite(height) ? Math.round(height) : DOCK_HEIGHT_DEFAULT;
  return Math.min(hi, Math.max(DOCK_HEIGHT_MIN, value));
}

// clampWidth keeps the detail's width in range and leaves the History its
// minimum in a container this wide (0: unknown).
export function clampWidth(width: number, container: number): number {
  const room = container > 0 ? container - 1 - HISTORY_MIN_PX : DETAIL_WIDTH_MAX;
  const hi = Math.max(DETAIL_WIDTH_MIN, Math.min(DETAIL_WIDTH_MAX, room));
  const value = Number.isFinite(width) ? Math.round(width) : DETAIL_WIDTH_DEFAULT;
  return Math.min(hi, Math.max(DETAIL_WIDTH_MIN, value));
}

// clampHeight keeps the graph's height in range and leaves the detail its
// minimum below it in a container this tall (0: unknown).
export function clampHeight(height: number, container: number): number {
  const room = container > 0 ? container - 1 - DETAIL_HEIGHT_MIN : GRAPH_HEIGHT_MAX;
  const hi = Math.max(GRAPH_HEIGHT_MIN, Math.min(GRAPH_HEIGHT_MAX, room));
  const value = Number.isFinite(height) ? Math.round(height) : GRAPH_HEIGHT_DEFAULT;
  return Math.min(hi, Math.max(GRAPH_HEIGHT_MIN, value));
}

// The version's state, in the History's own words.
export type VersionState = 'here' | 'unpublished' | 'provider' | 'published';
export function versionState(row: Pick<GraphRow, 'head' | 'unpublished'> | undefined, d: Pick<CommitDetail, 'onHead' | 'distance' | 'local' | 'remote'>): VersionState {
  if (row?.head || (d.onHead && d.distance === 0)) return 'here';
  if (row?.unpublished || !d.remote) return 'unpublished';
  if (!d.local) return 'provider';
  return 'published';
}

// Where the version lives.
export type VersionLocation = 'local' | 'provider' | 'both';
export function versionLocation(d: Pick<CommitDetail, 'local' | 'remote'>): VersionLocation {
  if (!d.remote) return 'local';
  return d.local ? 'both' : 'provider';
}

// How far the version is from You are here: the key of its sentence and
// the count.
export function distanceKey(d: Pick<CommitDetail, 'onHead' | 'distance'>): { key: 'here' | 'before' | 'off'; n: number } {
  if (!d.onHead || d.distance < 0) return { key: 'off', n: 0 };
  return d.distance === 0 ? { key: 'here', n: 0 } : { key: 'before', n: d.distance };
}

// sawByOther reports that someone else saved (committed) the version, as
// the provider's web interface does.
export function savedByOther(d: Pick<CommitDetail, 'author' | 'committer'>): boolean {
  const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();
  return !same(d.author.email, d.committer.email) || !same(d.author.name, d.committer.name);
}

// fileBar is the share of a file's added and removed lines against the
// version's largest change, for its proportion bar.
export function fileBar(file: { added: number; removed: number }, largest: number): { added: number; removed: number } {
  if (!(largest > 0)) return { added: 0, removed: 0 };
  return { added: file.added / largest, removed: file.removed / largest };
}

// neighbour is the hash of the loaded version above (-1, newer) or below
// (+1, older) the one open, skipping the unsaved row; '' at an end.
export function neighbour(rows: readonly Pick<GraphRow, 'hash' | 'unsaved'>[], hash: string, step: -1 | 1): string {
  let i = rows.findIndex((r) => r.hash === hash);
  if (i < 0) return '';
  for (i += step; i >= 0 && i < rows.length; i += step) {
    if (!rows[i].unsaved && rows[i].hash) return rows[i].hash;
  }
  return '';
}

// Each block's Git term, shown while Git terms is on.
export const DETAIL_TERMS = {
  commit: 'commit',
  author: 'author',
  committer: 'committer',
  contains: 'branch --contains',
  files: 'diff --stat',
  parent: 'parent',
} as const;

// providerName is the provider's display name for "View on <provider>".
// fileAnchor is the fragment that opens one file of a version on the
// provider's commit page, built from the file's path the way each provider
// names its diffs: GitHub "diff-" and the path's SHA-256, GitLab the path's
// SHA-1, Gitea and Forgejo "diff-" and the SHA-1, Bitbucket "chg-" and the
// path. Another provider gets no fragment, so the page opens at its top.
export async function fileAnchor(provider: string | undefined, path: string): Promise<string> {
  switch (provider) {
    case 'github': return `#diff-${await hexDigest('SHA-256', path)}`;
    case 'gitlab': return `#${await hexDigest('SHA-1', path)}`;
    case 'gitea':
    case 'forgejo': return `#diff-${await hexDigest('SHA-1', path)}`;
    case 'bitbucket': return `#chg-${encodeURI(path)}`;
    default: return '';
  }
}

async function hexDigest(algorithm: 'SHA-1' | 'SHA-256', text: string): Promise<string> {
  const digest = await crypto.subtle.digest(algorithm, new TextEncoder().encode(text));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

export function providerName(provider: string | undefined): string {
  switch (provider) {
    case 'github': return 'GitHub';
    case 'gitlab': return 'GitLab';
    case 'gitea': return 'Gitea';
    case 'forgejo': return 'Forgejo';
    case 'bitbucket': return 'Bitbucket';
    default: return provider ?? '';
  }
}
