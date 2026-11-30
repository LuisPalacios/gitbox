import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// I pin the row words, ring membership, ranks, and colours independently
// of the classifier.
const rows = [
  // status, kind, rank, key, colour, action
  ['clean', 'saved', 4, 'status.upToDate', 'clean', 'open'],
  ['dirty', 'wip', 1, 'status.localChanges', 'dirty', 'open'],
  ['behind', 'update', 2, 'status.behind', 'behind', 'update'],
  ['ahead', 'unpushed', 1, 'status.ahead', 'ahead', 'open'],
  ['diverged', 'help', 0, 'status.diverged', 'diverged', 'fix'],
  ['conflict', 'help', 0, 'status.conflict', 'conflict', 'fix'],
  ['not cloned', 'online', 3, 'status.notCloned', 'not cloned', 'clone'],
  ['no upstream', 'unpushed', 1, 'repo.noUpstream', 'no upstream', 'open'],
  ['upstream gone', 'help', 0, 'status.upstreamGone', 'upstream gone', 'fix'],
  ['root offline', 'offline', 4, 'status.rootOffline', 'root offline', 'none'],
  ['error', 'help', 0, 'status.error', 'error', 'fix'],
  ['syncing', 'busy', 2, 'status.checking', 'not cloned', 'none'],
  ['cloning', 'busy', 3, 'status.checking', 'not cloned', 'none'],
  ['fetching', 'busy', 4, 'status.checking', 'not cloned', 'none'],
  ['unknown', 'checking', 4, 'status.checking', 'not cloned', 'none'],
];

const source = await readFile(new URL('./presentation.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const { derivePresentation } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('I classify every status for each branch identity', () => {
  for (const [status, kind, rank, key, colour, action] of rows) {
    assert.equal(derivePresentation({ status, repairWarnings: ['identity'] }).attention, 0);
    for (const isDefault of [true, false, undefined]) {
      const context = JSON.stringify({ status, isDefault });
      const p = derivePresentation({ status, isDefault, modified: 2, untracked: 1 });
      if (status === 'no upstream' && isDefault !== true) {
        // A known feature branch is local and calm. While its identity
        // is missing, the row counts only towards the total.
        const local = isDefault === false;
        assert.deepEqual(p, {
          kind: local ? 'saved' : 'checking', attention: 4, primaryAction: local ? 'open' : 'none',
          labelKey: local ? 'repo.localBranch' : 'status.checking', colour: local ? 'clean' : 'not cloned',
          badges: false, stale: !local,
        }, context);
        continue;
      }
      assert.equal(p.kind, kind, context);
      assert.equal(p.attention, rank, context);
      assert.equal(p.primaryAction, action, context);
      assert.equal(p.labelKey, key, context);
      assert.equal(p.colour, colour, context);
      assert.equal(p.stale, status === 'unknown', context);
      assert.equal(p.badges, ['diverged', 'conflict'].includes(status), context);
    }
  }
});

test('I keep counts and singular forms', () => {
  for (const n of [0, 1, 3]) {
    const state = { status: 'dirty', modified: Math.min(1, n), untracked: Math.max(0, n - 1) };
    const p = derivePresentation(state);
    assert.equal(p.labelKey, n === 1 ? 'status.localChange' : 'status.localChanges');
    assert.equal(p.note, n === 1 ? 'status.protectedOne' : 'status.protected');
    assert.deepEqual(p.vars, { n });
  }
  for (const status of ['ahead', 'behind']) {
    assert.deepEqual(derivePresentation({ status, [status]: 5 }).vars, { n: 5 });
  }
});
