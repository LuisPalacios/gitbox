import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

const transpile = async (name) => ts.transpileModule(await readFile(new URL(name, import.meta.url), 'utf8'),
  { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText;
const dataURL = (text) => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`;
const source = (await transpile('./status-messages.ts'))
  .replace("'./activity'", `'${dataURL(await transpile('./activity.ts'))}'`)
  .replace("'./explain'", `'${dataURL(await transpile('./explain.ts'))}'`);
const { sessionStatus, problemTitle } = await import(dataURL(source));

const t = (key, vars) => (vars ? `${key} ${JSON.stringify(vars)}` : key);
const quiet = {
  remoteOffline: false, remote: false, remoteState: null, reloadError: '', networkDown: false, fetching: false,
  deleteMode: false, credentialFindings: [], runs: [], identity: null, gcm: null, fixingGCM: false, gitignore: null,
  installingGitignore: false, gitignoreInstalled: null, gitignoreError: '', notices: [], repoProblems: [], hint: '',
};
const noop = () => {};
const actions = (opened) => new Proxy({}, { get: (_, name) => (name === 'openRepoProblem' ? (key) => opened.push(key) : noop) });
const checkout = { code: 'git.checkout_failed', detail: 'git checkout: checkout_failed' };

test('a clone in error shows its name and cause in the status area, highlighted, with a way to open it (#629)', () => {
  const opened = [];
  const messages = sessionStatus({ ...quiet, repoProblems: [{ key: 'forgejo-a/docs', name: 'docs', problem: checkout }] }, t, actions(opened));
  const message = messages.find((m) => m.id === 'repo-problems');
  assert.ok(message);
  assert.equal(message.tone, 'error');
  assert.equal(message.priority, 'error');
  assert.equal(message.text, 'status.repoProblem {"name":"docs","problem":"error.git.checkout_failed.title"}');
  assert.deepEqual(message.details, ['docs: error.git.checkout_failed.title. error.git.checkout_failed.body']);
  message.actions[0].run();
  assert.deepEqual(opened, ['forgejo-a/docs']);
});

test('several clones in error count in the status text and each one keeps its cause in the details (#629)', () => {
  const problems = [
    { key: 'a/one', name: 'one', problem: checkout },
    { key: 'b/two', name: 'two', problem: { detail: 'git status: exit 128' } },
  ];
  const message = sessionStatus({ ...quiet, repoProblems: problems }, t, actions([])).find((m) => m.id === 'repo-problems');
  assert.equal(message.text, 'status.repoProblems {"n":2}');
  assert.deepEqual(message.details, [
    'one: error.git.checkout_failed.title. error.git.checkout_failed.body',
    'two: git status: exit 128. git status: exit 128',
  ]);
  assert.deepEqual(message.actions, []);
});

test('no clone in error adds no status message', () => {
  assert.equal(sessionStatus(quiet, t, actions([])).some((m) => m.id === 'repo-problems'), false);
});

test('a problem without a known code falls back to its own text', () => {
  assert.equal(problemTitle(checkout, t), 'error.git.checkout_failed.title');
  assert.equal(problemTitle({ detail: 'boom' }, t), 'boom');
  assert.equal(problemTitle(undefined, t), 'error.unknown.title');
});
