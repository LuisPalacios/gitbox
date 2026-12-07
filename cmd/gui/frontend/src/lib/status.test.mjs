import assert from 'node:assert/strict';
import { test } from 'node:test';
import { existsSync } from 'node:fs';
import { loadTs } from './testing/tsmodule.mjs';

const s = await loadTs(new URL('./status.ts', import.meta.url));

const STATUSES = ['clean', 'dirty', 'behind', 'ahead', 'diverged', 'conflict', 'not cloned', 'no upstream', 'upstream gone', 'root offline', 'error', 'syncing', 'cloning', 'fetching', 'unknown'];

// Every shape is a UI icon in assets/svg/ui/, never a symbol character (#619).
const hasIcon = (name) => existsSync(new URL(`../../../../../assets/svg/ui/${name}.svg`, import.meta.url));

test('I map every status to its shape', () => {
  assert.deepEqual(STATUSES.map(s.statusIcon), ['status-dot', 'status-diamond', 'status-half', 'status-triangle', 'warning', 'bolt', 'status-ring', 'status-tilde', 'status-gone', 'status-dashed', 'x', 'status-pending', 'status-pending', 'status-pending', 'status-dot']);
  assert.equal(s.statusIcon('bogus'), 'status-unknown');
  for (const name of [...STATUSES.map(s.statusIcon), s.statusIcon('bogus'), 'fetch']) assert.ok(hasIcon(name), name);
});

test('I colour every status per theme, with a muted fallback', () => {
  assert.deepEqual(STATUSES.map((x) => s.statusColor(x, 'dark')), ['#3fb950', '#db6d28', '#ab7df8', '#4493f8', '#f85149', '#f85149', '#9198a1', '#9198a1', '#f85149', '#9198a1', '#f85149', '#4493f8', '#4493f8', '#4493f8', '#9198a1']);
  assert.deepEqual(STATUSES.map((x) => s.statusColor(x, 'light')), ['#1a7f37', '#bc4c00', '#8250df', '#0969da', '#d1242f', '#d1242f', '#59636e', '#59636e', '#d1242f', '#59636e', '#d1242f', '#0969da', '#0969da', '#0969da', '#59636e']);
});

test('I show a spinning icon while a row is unscanned or fetching', () => {
  assert.equal(s.rowIcon('unknown', false), 'fetch');
  assert.equal(s.rowIcon('dirty', true), 'fetch');
  assert.equal(s.rowIcon('dirty', false), 'status-diamond');
  assert.equal(s.rowBusy('clean', false), false);
  assert.equal(s.rowBusy('unknown', false), true);
});

test('I describe count badges in a fixed order', () => {
  assert.deepEqual(s.COUNT_BADGES.map((b) => `${b.icon ?? b.mark} ${b.field}:${b.color}:${b.word}`), ['arrow-down behind:behind:count.behind', 'arrow-up ahead:ahead:count.ahead', 'pencil modified:dirty:count.changed', '? untracked:not cloned:count.untracked']);
  for (const b of s.COUNT_BADGES) assert.ok(b.icon ? hasIcon(b.icon) : /^[ -~]$/.test(b.mark), b.field);
  assert.equal(s.countBadge('behind').icon, 'arrow-down');
  assert.equal(s.countBadge('modified').color, 'dirty');
});

test('I open the detail panel only for statuses that need attention', () => {
  assert.deepEqual(STATUSES.filter(s.opensDetail), ['clean', 'dirty', 'behind', 'ahead', 'diverged', 'conflict', 'no upstream', 'upstream gone', 'error', 'fetching']);
  assert.deepEqual(STATUSES.filter(s.detailLocked), ['not cloned', 'root offline', 'syncing', 'cloning']);
  assert.equal(s.detailLocked('unknown'), false);
});

test('I keep an open detail panel through a pull and fold it when the clone is gone', () => {
  assert.deepEqual([...STATUSES, 'pending'].filter(s.detailFolds), ['not cloned', 'root offline', 'cloning']);
  assert.equal(s.detailLocked('pending'), true);
});

test('I read the open clone again once its pull settles', () => {
  assert.equal(s.pullSettled('syncing', 'pending'), false);
  assert.equal(s.pullSettled('syncing', 'syncing'), false);
  assert.equal(s.pullSettled('pending', 'clean'), true);
  assert.equal(s.pullSettled('syncing', 'error'), true);
  assert.equal(s.pullSettled('syncing', 'behind'), true);
  assert.equal(s.pullSettled('pending', 'root offline'), false);
  assert.equal(s.pullSettled('behind', 'clean'), false);
  assert.equal(s.pullSettled(undefined, 'clean'), false);
  assert.equal(s.pullSettled('syncing', undefined), false);
});

test('I apply the credential rules for cards and kebabs', () => {
  const creds = ['ok', 'warning', 'offline', 'error', 'none', 'unknown', 'checking', undefined];
  assert.deepEqual(creds.map(s.canDiscoverWith), [true, true, false, false, false, false, true, false]);
  assert.deepEqual(creds.map(s.canCreateWith), [true, false, false, false, false, false, false, false]);
  assert.deepEqual(['ok', 'error', 'warning', 'offline', 'none', 'unknown', 'checking'].map(s.credBadgeClass), ['ok', 'err', 'warn', 'offline', 'none', 'pending', '']);
  assert.deepEqual(['unknown', 'none', 'offline', 'ok', 'error'].map((x) => s.credBadgeLabel(x, 'ssh')), ['···', 'config', 'offline', 'ssh', 'ssh']);
  assert.equal(s.credBadgeLabel('ok', ''), 'gcm');
});

test('I describe account health with its words and fix action', () => {
  const pick = (h) => [h.level, h.icon, h.color, h.key, h.fix, h.fixKey, h.attention];
  assert.deepEqual(pick(s.accountHealth('ok')), ['ok', 'status-dot', 'clean', 'health.ok', null, '', false]);
  assert.deepEqual(pick(s.accountHealth('warning')), ['warn', 'status-diamond', 'dirty', 'health.warning', 'change', 'health.fix.change', false]);
  assert.deepEqual(pick(s.accountHealth('offline')), ['bad', 'x', 'error', 'health.offline', 'retry', 'health.fix.retry', true]);
  assert.deepEqual(pick(s.accountHealth('error')), ['bad', 'x', 'error', 'health.error', 'change', 'health.fix.change', true]);
  assert.deepEqual(pick(s.accountHealth('none')), ['none', 'status-ring', 'ahead', 'health.none', 'setup', 'health.fix.setup', true]);
  for (const x of ['unknown', 'checking', undefined]) assert.deepEqual(pick(s.accountHealth(x)), ['pending', 'status-pending', 'not cloned', 'health.checking', null, '', false]);
});

test('I warn about a working token within 14 days of its expiry', () => {
  const now = Date.parse('2026-10-16T12:00:00Z');
  const inDays = (d) => new Date(now + d * 24 * 60 * 60 * 1000 + 60 * 1000).toISOString();
  const pick = (h) => [h.level, h.icon, h.color, h.key, h.vars, h.fix, h.fixKey, h.attention];
  for (const expiresAt of [undefined, '', 'garbage', inDays(15), inDays(400)]) {
    assert.deepEqual(s.accountHealth('ok', expiresAt, now), s.accountHealth('ok'), String(expiresAt));
  }
  assert.deepEqual(pick(s.accountHealth('ok', inDays(14), now)), ['warn', 'status-diamond', 'dirty', 'health.expiresIn', { n: 14 }, 'replace', 'health.fix.replace', false]);
  assert.deepEqual(pick(s.accountHealth('ok', inDays(6), now)), ['warn', 'status-diamond', 'dirty', 'health.expiresIn', { n: 6 }, 'replace', 'health.fix.replace', false]);
  assert.equal(s.accountHealth('ok', inDays(1), now).key, 'health.expiresInOne');
  assert.equal(s.accountHealth('ok', inDays(0), now).key, 'health.expiresToday');
  assert.equal(s.accountHealth('ok', inDays(-1), now).key, 'health.expiresToday');
  // A failing check keeps its own words: the expiry only refines a working token.
  for (const x of ['warning', 'offline', 'error', 'none', 'unknown']) {
    assert.deepEqual(s.accountHealth(x, inDays(3), now), s.accountHealth(x), x);
  }
});


test('a status batch belongs to exactly one snapshot and startup pass', (t) => {
  const batch = { passID: 3, revision: 8, items: [], done: true };
  assert.equal(s.acceptStatusBatch(batch, 3, 8), true);
  for (const [passID, revision] of [[3, 7], [3, 9], [3, undefined], [4, 8], [2, 8]]) {
    assert.equal(s.acceptStatusBatch(batch, passID, revision), false);
  }

  t.mock.timers.enable({ apis: ['setTimeout'] });
  const paints = [];
  const queue = s.statusPaintQueue(rows => paints.push(rows));
  queue.push([1]);
  queue.push([2, 3]);
  queue.push([4]);
  assert.deepEqual(paints, [[1]]);
  t.mock.timers.tick(125);
  assert.deepEqual(paints, [[1], [2, 3, 4]]);
  queue.push([5]);
  queue.flush(); // completion applies the remaining rows immediately
  queue.push([6]);
  queue.discard(); // superseded pass
  t.mock.timers.tick(250);
  assert.deepEqual(paints, [[1], [2, 3, 4], [5]]);
});

test('I retain adoption warnings until the same clone reports another repair', () => {
  const clone = { source: 'account', repo: 'team/project' };
  const key = 'account/team/project';
  const states = s.applyRepairReports({}, [{ ...clone, warnings: ['identity', 'origin'] }]);
  assert.equal(states[key].status, 'unknown');
  assert.deepEqual(states[key].repairWarnings, ['identity', 'origin']);
  const unrelated = s.applyRepairReports(states, [{ source: 'other', repo: clone.repo, fixed: ['origin'] }]);
  assert.deepEqual(unrelated, states);
  assert.deepEqual(s.applyRepairReports(states, []), states);
  assert.deepEqual(s.applyRepairReports(states, [{ ...clone, warnings: ['identity'] }])[key].repairWarnings, ['identity']);
  assert.equal(s.applyRepairReports(states, [{ ...clone, warnings: [] }])[key].repairWarnings, undefined);
});
