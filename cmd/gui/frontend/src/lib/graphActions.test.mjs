import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The History graph's action registry (#549): Go's states joined with the
// window's presentation, the reason sentences and the switch's outcome.

const sourceCode = await readFile(new URL('./graphActions.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const actions = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

// t answers each key with itself and its values, as the catalogs would.
const t = (key, vars) => (vars ? `${key}${JSON.stringify(vars)}` : key);
const branch = { kind: 'local', name: 'topic', hash: '' };
const state = (fields) => ({ id: 'switch', method: 'SwitchBranch', mutating: true, available: true, ...fields });
const never = () => false;

test('a menu entry joins what Go reports with its presentation, in Go\'s order (#549)', () => {
  const entries = actions.menuEntries([state({ target: 'topic' }), state({ id: 'from-a-newer-server' })], branch, never, t);
  assert.equal(entries.length, 1, 'an id with no presentation is left out');
  const [entry] = entries;
  assert.equal(entry.label, 'history.action.switch');
  assert.equal(entry.gitTerm, 'switch');
  assert.equal(entry.available, true);
  assert.equal(entry.reason, '');
  assert.equal(entry.call, 'switchBranch');

  const remote = actions.menuEntries([state({ creates: true, target: 'feature' })], { kind: 'remote', name: 'origin/feature', hash: '' }, never, t)[0];
  assert.equal(remote.gitTerm, 'switch --track');
  assert.match(remote.note, /history\.action\.switchCreates.*"branch":"feature".*"remote":"origin\/feature"/);

  const commit = actions.menuEntries([state({ available: false, reason: 'notBranch' })], { kind: 'commit', name: '', hash: 'abc' }, never, t)[0];
  assert.equal(commit.label, 'history.action.switchVersion');
  assert.equal(commit.available, false);
  assert.match(commit.reason, /^history\.reason\.notBranch/);
});

test('each unavailable action says why in one sentence (#549)', () => {
  const reason = (fields) => actions.menuEntries([state({ available: false, ...fields })], branch, never, t)[0].reason;
  assert.match(reason({ reason: 'dirty', count: 3 }), /^history\.reason\.dirty.*"n":3/);
  assert.match(reason({ reason: 'worktree', worktree: '/work/other-folder' }), /^history\.reason\.worktree.*"folder":"other-folder".*"path":"\/work\/other-folder"/);
  assert.match(reason({ reason: 'localExists', target: 'lonely' }), /"branch":"lonely"/);
  // A reason this build has no sentence for still explains itself.
  const unknown = (key, vars) => (key === 'history.reason.fromTheFuture' ? key : t(key, vars));
  assert.equal(actions.menuEntries([state({ available: false, reason: 'fromTheFuture' })], branch, never, unknown)[0].reason, 'history.reason.unknown');
});

test('a session that refuses the call locks a mutating entry with the read-only sentence (#549)', () => {
  const blocked = (call) => call === 'switchBranch';
  const [entry] = actions.menuEntries([state({ target: 'topic' })], branch, blocked, t);
  assert.equal(entry.available, false);
  assert.equal(entry.reason, 'remote.readOnlyTip');
  // A read is never locked that way.
  const [read] = actions.menuEntries([state({ mutating: false })], branch, blocked, t);
  assert.equal(read.available, true);
});

test('a test-only action joins the menu with registerGraphAction alone (#549)', async () => {
  const remove = actions.registerGraphAction({
    id: 'test-only', call: 'getRepoGraph',
    label: () => 'Test action', gitTerm: () => 'test',
    run: async () => ({ toast: { text: 'ran' } }),
  });
  try {
    const entries = actions.menuEntries([state({}), { id: 'test-only', method: 'GetRepoGraph', mutating: false, available: true }], branch, never, t);
    assert.deepEqual(entries.map((e) => e.id), ['switch', 'test-only']);
    assert.equal(entries[1].label, 'Test action');
    assert.deepEqual(await actions.graphActionDef('test-only').run({}), { toast: { text: 'ran' } });
  } finally {
    remove();
  }
  assert.equal(actions.graphActionDef('test-only'), undefined);
});

test('a switch reports the files it changed and offers the way back (#549)', async () => {
  const calls = [];
  const answers = [
    { ok: true, branch: 'topic', previous: 'main', files: 12 },
    { ok: true, branch: 'main', previous: 'topic', files: 12 },
  ];
  const bridge = { switchBranch: async (...args) => { calls.push(args); return answers.shift(); } };
  const ctx = { bridge, source: 'account-a', repo: 'team/repo', node: branch, state: state({}), t };
  const outcome = await actions.switchAction.run(ctx);
  assert.deepEqual(calls[0], ['account-a', 'team/repo', 'topic', false]);
  assert.match(outcome.toast.text, /^history\.switched.*"branch":"topic".*"n":12/);
  assert.equal(outcome.toast.undoLabel, 'history.goBack');
  await outcome.toast.undo();
  assert.deepEqual(calls[1], ['account-a', 'team/repo', 'main', false]);

  // From a detached HEAD there is no branch to go back to.
  const detached = { switchBranch: async () => ({ ok: true, branch: 'topic', previousDetached: true, files: 0 }) };
  const none = await actions.switchAction.run({ ...ctx, bridge: detached });
  assert.equal(none.toast.undo, undefined);

  // A remote-only branch is switched with remote set, and made.
  const made = { switchBranch: async (...args) => { calls.push(args); return { ok: true, branch: 'feature', previous: 'main', created: true, files: 1 }; } };
  const created = await actions.switchAction.run({ ...ctx, bridge: made, node: { kind: 'remote', name: 'origin/feature', hash: '' } });
  assert.deepEqual(calls.at(-1), ['account-a', 'team/repo', 'origin/feature', true]);
  assert.match(created.toast.text, /^history\.switchedNew/);

  // A refusal and a failure come back as such.
  const refused = await actions.switchAction.run({ ...ctx, bridge: { switchBranch: async () => ({ ok: false, files: 0, blocked: 'dirty', count: 2 }) } });
  assert.match(refused.refused, /^history\.reason\.dirty.*"n":2/);
  const failed = await actions.switchAction.run({ ...ctx, bridge: { switchBranch: async () => ({ ok: false, files: 0, error: 'git switch: unknown', problem: { code: 'git.unknown' } }) } });
  assert.deepEqual(failed.failure, { problem: { code: 'git.unknown' }, error: 'git switch: unknown' });
});
