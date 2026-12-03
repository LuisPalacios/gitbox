import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

const sourceCode = await readFile(new URL('./graph.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const graph = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

const row = (fields) => graph.normalizeRow({ col: 0, in: null, through: null, out: null, hash: 'h', parents: null, subject: '', author: '', time: 0, ...fields });

test('a row draws straight lanes and curves where lanes meet or leave the node (#548)', () => {
  const merge = row({ col: 0, in: [{ lane: 0, main: true }], through: [{ lane: 2 }], out: [{ lane: 0, main: true }, { lane: 1 }] });
  const paths = graph.rowPaths(merge, 14, 44);
  assert.deepEqual(paths.map((p) => p.d), [
    'M35 0V44',
    'M7 0V22',
    'M7 22V44',
    'M7 22C7 33 21 33 21 44',
  ]);
  assert.deepEqual(paths.map((p) => p.main), [false, true, true, false]);
  const joined = row({ col: 0, in: [{ lane: 0 }, { lane: 1, dashed: true }] });
  assert.equal(graph.rowPaths(joined, 14, 44)[1].d, 'M21 0C21 11 7 11 7 22');
  assert.equal(graph.rowPaths(joined, 14, 44)[1].dashed, true);
});

test('lanes count every lane a row touches, and many lanes narrow the gutter', () => {
  assert.equal(graph.lanes([row({ col: 1, out: [{ lane: 3 }] }), row({ col: 0 })]), 4);
  assert.equal(graph.lanes([]), 1);
  assert.equal(graph.laneWidth(2), 14);
  assert.equal(graph.laneWidth(20), 8);
  assert.equal(graph.laneWidth(100), 7);
});

test('the gutter fits the lanes of the rows in view, not the widest row loaded (#549)', () => {
  // Ten narrow rows, then one that spreads to six lanes.
  const rows = [...Array.from({ length: 10 }, () => row({ col: 0 })), row({ col: 0, through: [{ lane: 5 }] })];
  assert.equal(graph.lanes(rows), 6, 'positive control: the widest row has six lanes');
  assert.equal(graph.lanesInView(rows, 0, 44 * 4), 1);
  assert.equal(graph.lanesInView(rows, 44 * 8, 44 * 4), 6);
  // A row cut by the edge of the view still counts.
  assert.equal(graph.lanesInView(rows, 44 * 7 + 10, 44 * 3), 6);
  assert.equal(graph.lanesInView([], 0, 440), 1);
});

test("the current branch's upstream on the same commit becomes its cloud mark", () => {
  const folded = graph.pills([
    { name: 'origin/main', remote: true, upstream: true },
    { name: 'topic' },
    { name: 'main', current: true, default: true },
    { name: 'origin/topic', remote: true },
  ]);
  assert.deepEqual(folded, [
    { name: 'main', remote: false, current: true, default: true, cloud: true },
    { name: 'topic', remote: false, current: false, default: false, cloud: false },
    { name: 'origin/topic', remote: true, current: false, default: false, cloud: false },
  ]);
  // Elsewhere, the upstream keeps its own pill with the cloud.
  assert.deepEqual(graph.pills([{ name: 'origin/main', remote: true, upstream: true }]), [
    { name: 'origin/main', remote: true, current: false, default: false, cloud: true },
  ]);
  assert.deepEqual(graph.pills(null), []);
});

test('the next step follows the clone state in priority order', () => {
  const s = (fields) => ({ status: 'clean', ahead: 0, behind: 0, modified: 0, untracked: 0, ...fields });
  const on = { branch: 'main', upstream: 'origin/main' };
  assert.deepEqual(graph.nextStep(s({}), on), { key: 'upToDate', count: 0 });
  assert.deepEqual(graph.nextStep(s({ status: 'dirty', modified: 2, untracked: 1, ahead: 3 }), on), { key: 'unsaved', count: 3 });
  assert.deepEqual(graph.nextStep(s({ status: 'conflict', modified: 2 }), on), { key: 'conflict', count: 0 });
  assert.deepEqual(graph.nextStep(s({ status: 'ahead', ahead: 2 }), on), { key: 'unpublished', count: 2 });
  assert.deepEqual(graph.nextStep(s({ status: 'behind', behind: 4 }), on), { key: 'incoming', count: 4 });
  assert.deepEqual(graph.nextStep(s({ status: 'diverged', ahead: 1, behind: 1 }), on), { key: 'diverged', count: 0 });
  assert.deepEqual(graph.nextStep(s({}), { detached: true }), { key: 'detached', count: 0 });
  assert.deepEqual(graph.nextStep(s({}), { branch: 'topic' }), { key: 'noUpstream', count: 0 });
  assert.deepEqual(graph.nextStep(s({ status: 'upstream gone' }), on), { key: 'upstreamGone', count: 0 });
});

test('the virtual list renders the rows in view plus a margin', () => {
  assert.deepEqual(graph.visibleRange(0, 440, 5000, 8), [0, 18]);
  assert.deepEqual(graph.visibleRange(44 * 1000, 440, 5000, 8), [992, 1018]);
  assert.deepEqual(graph.visibleRange(44 * 4990, 440, 5000, 8), [4982, 5000]);
  assert.deepEqual(graph.visibleRange(0, 440, 0, 8), [0, 0]);
});

test('the next page skips only commits, never the unsaved changes row', () => {
  assert.equal(graph.commitCount([row({ unsaved: true, hash: '' }), row({}), row({})]), 2);
  assert.equal(graph.shortHash('0123456789abcdef'), '0123456');
});

test('the author tone flips at each change of person, with only two tones', () => {
  const rows = [{ unsaved: true }, { author: 'A' }, { author: 'A' }, { author: 'B' }, { author: 'C' }, { author: 'C' }, { author: 'A' }];
  assert.deepEqual(graph.authorTones(rows), [0, 0, 0, 1, 0, 0, 1]);
  assert.deepEqual(graph.authorTones([]), []);
});

test('a run of commits starts at the first commit and at each change of person', () => {
  const rows = [{ unsaved: true }, { author: 'A' }, { author: 'A' }, { author: 'B' }, { author: 'C' }, { author: 'C' }, { author: 'A' }];
  assert.deepEqual(graph.authorStarts(rows), [false, true, false, true, true, false, true]);
  assert.deepEqual(graph.authorStarts([]), []);
});
