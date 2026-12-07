import type { RepairDTO, RepoState, StatusResult } from './types';
import { tone, type StateTone } from './palette';

// Adoption can report a clone before its first status arrives. Later status
// scans describe the working tree; only another repair can settle its warning.
export function applyRepairReports(states: Record<string, RepoState>, reports: RepairDTO[]): Record<string, RepoState> {
  const next = { ...states };
  for (const report of reports) {
    const key = `${report.source}/${report.repo}`;
    if (!next[key]?.repairWarnings && !report.warnings?.length) continue;
    const row = next[key] ?? { status: 'unknown', progress: 0, ahead: 0, behind: 0, modified: 0, untracked: 0 };
    next[key] = { ...row, repairWarnings: report.warnings?.length ? report.warnings : undefined };
  }
  return next;
}

// Shared palette, glyphs, count badges, account health and formatting.

// ── Colours (lib/palette.ts) ──

const statusTones: Record<string, StateTone> = {
  clean: 'success', behind: 'done', dirty: 'severe',
  ahead: 'accent', syncing: 'accent', cloning: 'accent', fetching: 'accent',
  'not cloned': 'muted', 'no upstream': 'muted', 'root offline': 'muted',
  diverged: 'danger', conflict: 'danger', error: 'danger',
  'upstream gone': 'danger',
};

export function statusColor(status: string, theme: string): string {
  return tone(statusTones[status] ?? 'muted', theme);
}

// ── Shape ──

// The UI icon (assets/svg/ui/) of a status shape. Every mark is an SVG, never
// a symbol character, so it looks the same whatever fonts the OS has (#619).
export function statusIcon(status: string): string {
  const map: Record<string, string> = {
    clean: 'status-dot', behind: 'status-half', dirty: 'status-diamond', ahead: 'status-triangle',
    syncing: 'status-pending', cloning: 'status-pending', fetching: 'status-pending', 'not cloned': 'status-ring',
    'no upstream': 'status-tilde', diverged: 'warning', conflict: 'bolt', error: 'x',
    'upstream gone': 'status-gone',
    // Its clone root is missing (#149): an unmounted drive, not a problem.
    'root offline': 'status-dashed',
    // 'unknown' = first scan hasn't completed yet. Render the same shape as
    // 'clean' but in the muted grey returned by statusColor() so the row
    // says "I don't know yet" instead of lying with a red ✕.
    unknown: 'status-dot',
  };
  // Hasownproperty test rather than `||` so a deliberately-empty mapping
  // value would be respected (none today, but defensive against future use).
  return Object.prototype.hasOwnProperty.call(map, status) ? map[status] : 'status-unknown';
}

// A row still waiting for its first scan, or fetching right now, shows a
// spinning fetch icon instead of its status shape.
export function rowBusy(status: string, fetching: boolean): boolean {
  return status === 'unknown' || status === 'pending' || fetching;
}

export function rowIcon(status: string, fetching: boolean): string {
  return rowBusy(status, fetching) ? 'fetch' : statusIcon(status);
}

// ── Counts ──
// A count badge: the RepoState field it reads, its UI icon (or the plain
// ASCII mark it keeps), the palette entry
// that colours it and the i18n key of the word that follows the number
// ("3 behind").
export interface CountBadge { field: 'behind' | 'ahead' | 'modified' | 'untracked'; icon?: string; mark?: string; color: string; word: string }

export const COUNT_BADGES: CountBadge[] = [
  { field: 'behind', icon: 'arrow-down', color: 'behind', word: 'count.behind' },
  { field: 'ahead', icon: 'arrow-up', color: 'ahead', word: 'count.ahead' },
  { field: 'modified', icon: 'pencil', color: 'dirty', word: 'count.changed' },
  { field: 'untracked', mark: '?', color: 'not cloned', word: 'count.untracked' },
];

export function countBadge(field: CountBadge['field']): CountBadge {
  return COUNT_BADGES.find((b) => b.field === field) as CountBadge;
}

// ── Detail panel ──
// Statuses with no available clone: clicking such a row does nothing.
const noDetailStatuses = new Set(['not cloned', 'root offline', 'cloning', 'syncing', 'pending']);

export function detailLocked(status: string): boolean {
  return noDetailStatuses.has(status);
}

// A pull keeps an open detail panel (#566): its row passes through these
// on its way back, and the panel reads the clone again once it settles.
const pullStatuses = new Set(['syncing', 'pending']);

// Whether an open detail panel folds when its row reaches the status.
export function detailFolds(status: string): boolean {
  return detailLocked(status) && !pullStatuses.has(status);
}

// Whether the open clone's row just left a pull for a status with details.
export function pullSettled(before: string | undefined, now: string | undefined): boolean {
  return !!before && pullStatuses.has(before) && !!now && !detailLocked(now);
}

// Whether clicking the row opens its detail panel ('unknown' waits for
// the first scan).
export function opensDetail(status: string): boolean {
  return status !== 'unknown' && !detailLocked(status);
}

// ── Credential status rules ──
// Shared by the account card, the account kebab and the cards panel alert.
export function canDiscoverWith(status: string | undefined): boolean {
  return !!status && status !== 'none' && status !== 'error' && status !== 'offline' && status !== 'unknown';
}
export function canCreateWith(status: string | undefined): boolean {
  return status === 'ok';
}
// i18n keys of why Find and + New are disabled.
export const DISCOVER_DISABLED = 'account.findDisabled';
export const CREATE_DISABLED = 'account.createDisabled';

// ── Account health ──
// What the account card and the sidebar say about a credential: a mark and
// its palette entry, the words, the fix action and its label, and whether
// the account belongs in Needs attention.
//   retry     re-check the connection (offline)
//   change    the credential modal (warning or failure)
//   setup     the credential modal when there is none
//   replace   the credential modal for a token about to expire
export type HealthFix = 'retry' | 'change' | 'setup' | 'replace' | null;
export interface AccountHealth { level: 'ok' | 'warn' | 'bad' | 'none' | 'pending'; icon: string; color: string; key: string; vars: Record<string, number>; fix: HealthFix; fixKey: string; attention: boolean }

const DAY = 24 * 60 * 60 * 1000;

// A working token this close to its expiry turns the health line into a warning.
export const EXPIRY_WARN_DAYS = 14;

// Whole days until expiresAt (RFC 3339); null when unknown or unparsable.
export function daysToExpiry(expiresAt: string | undefined, now: number = Date.now()): number | null {
  const at = expiresAt ? Date.parse(expiresAt) : NaN;
  return Number.isNaN(at) ? null : Math.max(0, Math.floor((at - now) / DAY));
}

export function accountHealth(status: string | undefined, expiresAt?: string, now: number = Date.now()): AccountHealth {
  const h = (level: AccountHealth['level'], icon: string, color: string, word: string, fix: HealthFix): AccountHealth => ({
    level, icon, color, fix, vars: {},
    key: `health.${word}`,
    fixKey: fix ? `health.fix.${fix}` : '',
    attention: level === 'bad' || level === 'none',
  });
  const days = status === 'ok' ? daysToExpiry(expiresAt, now) : null;
  if (days !== null && days <= EXPIRY_WARN_DAYS) {
    const fix = 'replace';
    const key = days === 0 ? 'health.expiresToday' : days === 1 ? 'health.expiresInOne' : 'health.expiresIn';
    return { level: 'warn', icon: 'status-diamond', color: 'dirty', key, vars: { n: days }, fix, fixKey: `health.fix.${fix}`, attention: false };
  }
  switch (status) {
    case 'ok': return h('ok', 'status-dot', 'clean', 'ok', null);
    case 'warning': return h('warn', 'status-diamond', 'dirty', 'warning', 'change');
    case 'offline': return h('bad', 'x', 'error', 'offline', 'retry');
    case 'error': return h('bad', 'x', 'error', 'error', 'change');
    case 'none': return h('none', 'status-ring', 'ahead', 'none', 'setup');
    default: return h('pending', 'status-pending', 'not cloned', 'checking', null);
  }
}

// Suffix of the account card's cred-badge-* class for a credential status.
export function credBadgeClass(status: string): string {
  return status === 'ok' ? 'ok' : status === 'error' ? 'err' : status === 'warning' ? 'warn' : status === 'offline' ? 'offline' : status === 'none' ? 'none' : status === 'unknown' ? 'pending' : '';
}

// Text of the account card's credential badge.
export function credBadgeLabel(status: string, credentialType: string | undefined): string {
  return status === 'unknown' ? '···' : status === 'none' ? 'config' : status === 'offline' ? 'offline' : credentialType || 'gcm';
}

export interface StatusBatch {
  passID: number;
  revision: number;
  items: StatusResult[] | null;
  done: boolean;
}

export function acceptStatusBatch(batch: StatusBatch, passID: number, revision: number | undefined): boolean {
  return batch.passID === passID && batch.revision === revision;
}


// Paint the first results immediately. Later backend events share a render
// while local git processes, fleet checks and the webview compete for CPU.
export function statusPaintQueue(apply: (rows: StatusResult[]) => void) {
  let rows: StatusResult[] = [];
  let timer: ReturnType<typeof setTimeout> | undefined;
  let first = true;
  const discard = () => {
    clearTimeout(timer);
    timer = undefined;
    rows = [];
  };
  const flush = () => {
    const ready = rows;
    discard();
    if (ready.length) apply(ready);
  };
  return {
    push(batch: StatusResult[]) {
      if (first) {
        first = false;
        apply(batch);
      } else {
        rows.push(...batch);
        timer ??= setTimeout(flush, 125);
      }
    },
    flush,
    discard,
  };
}
