import assert from 'node:assert/strict';
import { test } from 'node:test';
import { existsSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The clone row's status segment (#569): what the pill holds and its one
// colour, read like a shell prompt.
const sourceCode = await readFile(new URL('./segment.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const s = { ...(await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)) };
// The pill's content as text, its icons written as the prompt symbols they
// draw: "main ↑1 ↓2 ~3 ?4", "main ≡".
s.segmentText = (seg, detachedWord) => {
  const parts = [seg.label || detachedWord];
  if (seg.ahead > 0) parts.push(`↑${seg.ahead}`);
  if (seg.behind > 0) parts.push(`↓${seg.behind}`);
  if (seg.sync) parts.push('≡');
  if (seg.modified > 0) parts.push(`~${seg.modified}`);
  if (seg.untracked > 0) parts.push(`?${seg.untracked}`);
  return parts.join(' ');
};

const zero = { ahead: 0, behind: 0, modified: 0, untracked: 0 };
const seg = (state) => s.segmentOf({ branch: 'main', isDefault: true, ...zero, ...state });
const text = (state) => s.segmentText(seg(state), 'detached');

test('the segment names the branch and what differs from origin', () => {
  assert.equal(text({ status: 'clean' }), 'main ≡');
  assert.equal(text({ status: 'behind', behind: 3 }), 'main ↓3');
  assert.equal(text({ status: 'ahead', ahead: 2 }), 'main ↑2');
  assert.equal(text({ status: 'diverged', ahead: 1, behind: 2 }), 'main ↑1 ↓2');
  assert.equal(text({ status: 'dirty', modified: 2, untracked: 1 }), 'main ≡ ~2 ?1');
  assert.equal(text({ status: 'dirty', untracked: 4, behind: 1 }), 'main ↓1 ?4');
  // The default branch shows too, and so does any other branch.
  assert.equal(text({ status: 'clean', branch: 'feature/x', isDefault: false }), 'feature/x ≡');
});

test('a clone that follows origin carries the upstream mark; one without it does not', () => {
  assert.equal(seg({ status: 'clean' }).upstream, true);
  const local = seg({ status: 'no upstream', branch: 'spike', isDefault: false });
  assert.equal(local.upstream, false);
  assert.equal(s.segmentText(local, 'detached'), 'spike', 'no ≡ without something to compare with');
  assert.equal(seg({ status: 'no upstream', isDefault: true }).upstream, false);
});

test('a dirty branch without upstream has no mark and no ≡, and stays orange', () => {
  const dirty = seg({ status: 'dirty', branch: 'spike', isDefault: false, noUpstream: true, modified: 2, untracked: 1 });
  assert.deepEqual([dirty.upstream, dirty.sync, dirty.colour], [false, false, 'dirty']);
  assert.equal(s.segmentText(dirty, 'detached'), 'spike ~2 ?1');
  assert.deepEqual(dirty.symbols, ['changed', 'untracked']);
  // Positive control: the same clone following origin is in sync.
  const tracked = seg({ status: 'dirty', branch: 'spike', isDefault: false, modified: 2, untracked: 1 });
  assert.equal(s.segmentText(tracked, 'detached'), 'spike ≡ ~2 ?1');
  // An absent field keeps today's meaning; a clean one marked so turns grey.
  assert.equal(seg({ status: 'clean', noUpstream: false }).upstream, true);
  assert.equal(seg({ status: 'clean', noUpstream: true }).colour, 'no upstream');
});

test('a detached HEAD shows its short commit id, or the word when it is unknown', () => {
  const known = seg({ status: 'no upstream', branch: '(detached)', head: 'abc1234', isDefault: undefined });
  assert.deepEqual([known.label, known.detached, known.upstream, known.sync], ['abc1234', true, false, false]);
  assert.equal(s.segmentText(known, 'detached'), 'abc1234');
  const unknown = seg({ status: 'no upstream', branch: '(detached)', isDefault: undefined });
  assert.equal(s.segmentText(unknown, 'detached'), 'detached');
  // A detached clone with changes reports them, without the upstream mark.
  const dirty = seg({ status: 'dirty', branch: '(detached)', head: 'abc1234', modified: 1 });
  assert.deepEqual([s.segmentText(dirty, 'detached'), dirty.upstream, dirty.colour], ['abc1234 ~1', false, 'dirty']);
});

test('branch names over 25 characters end in an ellipsis, 25 characters in all', () => {
  const exact = 'a'.repeat(25);
  assert.equal(s.shortBranch(exact), exact);
  const long = 'feature/' + 'b'.repeat(30);
  const short = s.shortBranch(long);
  assert.equal([...short].length, 25);
  assert.ok(short.endsWith('…') && long.startsWith(short.slice(0, -1)));
  const got = seg({ status: 'clean', branch: long });
  assert.equal(got.label, short);
  assert.equal(got.name, long, 'the hover help keeps the full name');
  // Characters, not UTF-16 units: an emoji is never cut in half.
  assert.equal([...s.shortBranch('🚀'.repeat(30))].length, 25);
});

test('one colour per segment: local changes, then diverged, behind, ahead, up to date', () => {
  const colour = (state) => seg(state).colour;
  assert.equal(colour({ status: 'dirty', ahead: 1, behind: 1, modified: 1 }), 'dirty', 'diverged with changes is coloured as changes');
  assert.equal(colour({ status: 'dirty', untracked: 1 }), 'dirty');
  assert.equal(colour({ status: 'diverged', ahead: 1, behind: 1 }), 'diverged');
  assert.equal(colour({ status: 'behind', behind: 1 }), 'behind');
  assert.equal(colour({ status: 'ahead', ahead: 1 }), 'ahead');
  assert.equal(colour({ status: 'clean' }), 'clean');
  assert.equal(colour({ status: 'no upstream', isDefault: false }), 'no upstream');
  assert.equal(colour({ status: 'no upstream', branch: '(detached)', isDefault: undefined }), 'no upstream');
  // Positive control: a change of counts alone changes the colour.
  assert.notEqual(colour({ status: 'behind', behind: 1 }), colour({ status: 'ahead', ahead: 1 }));
});

test('conflict, error and upstream gone show the segment in their colour, before their word', () => {
  for (const status of ['conflict', 'error', 'upstream gone']) {
    const got = seg({ status, ahead: 1, modified: 2 });
    assert.deepEqual([got.colour, got.word, got.upstream, got.sync], [status, true, false, false], status);
    assert.equal(s.segmentText(got, 'detached'), 'main ↑1 ~2');
  }
  assert.equal(s.segmentOf({ status: 'error', ...zero }), null, 'an error before any status shows the words only');
});

test('rows without a branch to show keep their words, progress or Checking…', () => {
  for (const status of ['not cloned', 'root offline', 'syncing', 'cloning', 'pending', 'unknown']) {
    assert.equal(seg({ status }), null, status);
  }
  assert.equal(seg({ status: 'no upstream', isDefault: undefined }), null, 'a branch waiting for its default answer is still checking');
  assert.equal(s.segmentOf(undefined), null);
});

test('the key lists only the symbols the segment shows, in its order', () => {
  assert.deepEqual(seg({ status: 'clean' }).symbols, ['sync']);
  assert.deepEqual(seg({ status: 'behind', behind: 3 }).symbols, ['behind']);
  assert.deepEqual(seg({ status: 'dirty', ahead: 1, behind: 2, modified: 3, untracked: 4 }).symbols, ['ahead', 'behind', 'changed', 'untracked']);
  assert.deepEqual(seg({ status: 'no upstream', isDefault: false }).symbols, []);
});

test('the narrowest list keeps one icon per state colour, and every colour has one', () => {
  assert.equal(seg({ status: 'clean' }).icon, 'equals');
  assert.equal(seg({ status: 'behind', behind: 3 }).icon, 'arrow-down');
  assert.equal(seg({ status: 'ahead', ahead: 2 }).icon, 'arrow-up');
  assert.equal(seg({ status: 'diverged', ahead: 1, behind: 2 }).icon, 'warning');
  assert.equal(seg({ status: 'dirty', modified: 1 }).icon, 'pencil');
  assert.equal(seg({ status: 'no upstream', isDefault: false }).icon, 'status-tilde');
  assert.equal(seg({ status: 'conflict' }).icon, 'bolt');
  assert.equal(seg({ status: 'error' }).icon, 'x');
  assert.equal(seg({ status: 'upstream gone' }).icon, 'status-gone');
  const states = [
    { status: 'clean' }, { status: 'behind', behind: 1 }, { status: 'ahead', ahead: 1 },
    { status: 'diverged', ahead: 1, behind: 1 }, { status: 'dirty', modified: 1 }, { status: 'clean', noUpstream: true },
    { status: 'no upstream', isDefault: false }, { status: 'conflict' }, { status: 'error' }, { status: 'upstream gone' },
  ];
  for (const state of states) assert.ok(existsSync(new URL(`../../../../../assets/svg/ui/${seg(state).icon}.svg`, import.meta.url)), JSON.stringify(state));
  assert.equal(new Set(Object.values(s.STATE_ICON)).size, Object.keys(s.STATE_ICON).length, 'each icon names one state');
});
