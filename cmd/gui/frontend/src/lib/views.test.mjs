import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

async function loadModule(name) {
  const source = await readFile(new URL(name, import.meta.url), 'utf8');
  const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
}

const v = await loadModule('./views.ts');
const { derivePresentation, CALM_RANK: CALM } = await loadModule('./presentation.ts');

test('I resolve the saved view, falling back to Needs attention', () => {
  const accounts = ['account-A', 'account-B'];
  assert.equal(v.resolveView('all', accounts), 'all');
  assert.equal(v.resolveView('attention', accounts), 'attention');
  assert.equal(v.resolveView('account:account-B', accounts), 'account:account-B');
  assert.equal(v.resolveView('account:gone', accounts), 'attention');
  assert.equal(v.resolveView('account:', accounts), 'attention');
  assert.equal(v.resolveView('workspaces', accounts), 'attention');
  for (const bad of ['', undefined, null, 'bogus', 'account-A']) assert.equal(v.resolveView(bad, accounts), 'attention');
});

test('I show Needs attention for a saved Mirrors view, which no longer exists', () => {
  assert.equal(v.resolveView('mirrors', ['account-A']), 'attention');
  assert.equal(v.resolveView('mirrors', []), 'attention');
});

test('I build and read account views', () => {
  assert.equal(v.accountView('account-A'), 'account:account-A');
  assert.equal(v.viewAccount('account:account-A'), 'account-A');
  assert.equal(v.viewAccount('all'), '');
});

test('I list attention rows worst group first, keeping order inside a group', () => {
  const ranks = { a: 4, b: 2, c: 0, d: 1, e: 2, f: 3 };
  const items = v.attentionItems(['a', 'b', 'c', 'd', 'e', 'f'], (k) => ranks[k], CALM);
  assert.deepEqual(items.map((i) => [i.key, i.rank]), [['c', 0], ['d', 1], ['b', 2], ['e', 2], ['f', 3]]);
});

test('I drop a row as soon as it turns fine and move one whose state changes', () => {
  const ranks = { a: 3, b: 1 };
  const keys = ['a', 'b'];
  assert.deepEqual(v.attentionItems(keys, (k) => ranks[k], CALM).map((i) => [i.key, i.rank]), [['b', 1], ['a', 3]]);
  ranks.a = 4; // cloned: now up to date
  ranks.b = 0; // got worse: moves to the worse group at once
  assert.deepEqual(v.attentionItems(keys, (k) => ranks[k], CALM).map((i) => [i.key, i.rank]), [['b', 0]]);
});

test('I count attention per account and in total, with broken accounts on top', () => {
  const ranks = { 'a/1': 0, 'a/2': 4, 'b/1': 2, 'b/2': 3 };
  const counts = v.attentionCounts({ A: ['a/1', 'a/2'], B: ['b/1', 'b/2', 'a/1'], C: [] }, (k) => ranks[k], CALM, ['C', 'C']);
  assert.deepEqual(counts, { total: 4, byAccount: { A: 1, B: 2, C: 0 } });
  assert.deepEqual(v.attentionCounts({}, () => 0, CALM), { total: 0, byAccount: {} });
});

test('I count only the default branch without an upstream in Needs attention', () => {
  const keys = ['main', 'feature', 'unidentified'];
  const states = { main: true, feature: false, unidentified: undefined };
  const rankOf = key => derivePresentation({ status: 'no upstream', isDefault: states[key] }).attention;
  assert.deepEqual(v.attentionItems(keys, rankOf, CALM), [{ key: 'main', rank: 1 }]);
  assert.deepEqual(v.attentionCounts({ account: keys }, rankOf, CALM), { total: 1, byAccount: { account: 1 } });
});
