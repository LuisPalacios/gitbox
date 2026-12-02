import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The save and publish panels' pure helpers (#550).
const sourceCode = await readFile(new URL('./save.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const save = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

const files = [
  { path: 'a.go', kind: 'modified' },
  { path: 'new.txt', kind: 'untracked', untracked: true },
  { path: 'b.md', origPath: 'old.md', kind: 'renamed' },
];
const plan = (extra = {}) => ({ branch: 'main', head: 'h', upstream: 'origin/main', ahead: 0, behind: 0, name: 'n', email: 'e', verified: true, files, checks: [], ...extra });

test('the strip offers Save, Publish or Bring in updates only for their steps', () => {
  assert.deepEqual(
    ['unsaved', 'unpublished', 'noUpstream', 'incoming', 'diverged', 'detached', 'conflict', 'upToDate', 'upstreamGone'].map(save.stripAction),
    ['save', 'publish', 'publish', 'bringIn', '', '', '', '', ''],
  );
});

test('new files start unpicked and my picks survive a fresh plan', () => {
  assert.deepEqual([...save.defaultSelection(files)], ['a.go', 'b.md']);
  const known = new Set(files.map((f) => f.path));
  const mine = new Set(['new.txt']);
  const next = [...files, { path: 'later.go', kind: 'modified' }, { path: 'later.txt', kind: 'untracked', untracked: true }];
  assert.deepEqual([...save.keepSelection(next, mine, known)], ['new.txt', 'later.go']);
  assert.deepEqual(save.planFiles({ ...plan(), files: null }), []);
});

test('a save sends each picked change by its current path, in the plan order', () => {
  assert.deepEqual(save.selectedPaths(files, new Set(['b.md', 'a.go'])), ['a.go', 'b.md']);
  assert.deepEqual(save.selectedPaths(files, new Set()), []);
});

test('Save version waits for the plan refusal, a pick and a message, in that order', () => {
  assert.equal(save.saveBlock(null, 1, 'x'), '');
  assert.equal(save.saveBlock(plan({ blocked: 'readOnly' }), 0, ''), 'readOnly');
  assert.equal(save.saveBlock(plan(), 0, ''), 'nothingSelected');
  assert.equal(save.saveBlock(plan(), 1, '  \n'), 'emptyMessage');
  assert.equal(save.saveBlock(plan(), 1, 'Fix'), '');
});

test('Publish pushes, asks first, brings in updates or explains', () => {
  assert.equal(save.publishMode(null), 'blocked');
  assert.equal(save.publishMode(plan({ publishBlocked: '' })), 'push');
  assert.equal(save.publishMode(plan({ publishBlocked: 'needsUpstream' })), 'confirm');
  assert.equal(save.publishMode(plan({ publishBlocked: 'nothingToPublish', behind: 2 })), 'bringIn');
  assert.equal(save.publishMode(plan({ publishBlocked: 'nothingToPublish' })), 'blocked');
  assert.equal(save.publishMode(plan({ publishBlocked: 'diverged', behind: 1, ahead: 1 })), 'blocked');
  assert.equal(save.upstreamName(plan({ upstream: '' })), 'origin/main');
  assert.equal(save.upstreamName(plan()), 'origin/main');
});

test('Cmd or Ctrl with Enter saves, plain Enter and composition do not', () => {
  const key = (extra) => ({ key: 'Enter', metaKey: false, ctrlKey: false, isComposing: false, ...extra });
  assert.equal(save.isSaveShortcut(key({ metaKey: true })), true);
  assert.equal(save.isSaveShortcut(key({ ctrlKey: true })), true);
  assert.equal(save.isSaveShortcut(key({})), false);
  assert.equal(save.isSaveShortcut(key({ ctrlKey: true, isComposing: true })), false);
  assert.equal(save.shortHash('abcdef0123'), 'abcdef0');
});
