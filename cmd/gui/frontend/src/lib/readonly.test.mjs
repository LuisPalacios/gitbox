import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

const sourceCode = await readFile(new URL('./readonly.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const ro = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

const bridgeSource = await readFile(new URL('./bridge.ts', import.meta.url), 'utf8');
const bridgeCalls = new Set([...bridgeSource.slice(0, bridgeSource.indexOf('\n});\n')).matchAll(/^ {2}(\w+): \(/gm)].map((m) => m[1]));
const classification = await readFile(new URL('../../../classification.go', import.meta.url), 'utf8');
const lower = (name) => name[0].toLowerCase() + name.slice(1);
const mutating = [...classification.matchAll(/^\t"(\w+)":\s+\{class\w+, "\w+", true\},/gm)].map((m) => lower(m[1]));
const server = await readFile(new URL('../../../server.go', import.meta.url), 'utf8');
const servedBlock = server.slice(server.indexOf('var servedMethods = []string{'));
const served = new Set([...servedBlock.slice(0, servedBlock.indexOf('\n}\n')).matchAll(/^\t"(\w+)",$/gm)].map((m) => lower(m[1])));
const UNAVAILABLE = ['openInExplorer', 'openAccountFolder', 'openFileInEditor', 'openRepoConfigInEditor'];
const REMOTE_OFF = ['setAutostart'];
// Terminal profiles belong to this computer: a remote session neither saves
// nor re-detects them (#598), and it never saves the AI tool list (#608) nor re-detects it (#610),
// nor starts an AI desktop app (#612).
const LOCAL_ONLY = ['saveTerminalProfiles', 'redetectProfiles', 'saveAIHarnesses', 'redetectAIHarnesses', 'openInAIDesktopApp'];

test('I block a blocked call in a remote session and let it through otherwise', async () => {
  const seen = [];
  let capabilities = ro.REMOTE_CAPABILITIES;
  const calls = ro.guardCalls({
    setAutostart: (a) => { seen.push(['setAutostart', a]); return Promise.resolve(); },
    getAllStatus: () => { seen.push(['getAllStatus']); return Promise.resolve([]); },
  }, () => capabilities, () => 'read-only');
  await assert.rejects(calls.setAutostart(true), (e) => e instanceof ro.ReadOnlyError && e.message === 'read-only');
  await calls.getAllStatus();
  assert.deepEqual(seen, [['getAllStatus']]);
  capabilities = ro.LOCAL_CAPABILITIES;
  await calls.setAutostart(true);
  assert.deepEqual(seen, [['getAllStatus'], ['setAutostart', true]]);
});

test('I block exactly the mutations the server does not serve', () => {
  assert.ok(bridgeCalls.size > 100, `only ${bridgeCalls.size} bridge calls found`);
  assert.ok(mutating.length > 30, `only ${mutating.length} mutating methods found`);
  assert.ok(served.size > 70 && served.has('addRoot') && served.has('getConfig'), `servedMethods not parsed: ${served.size}`);
  let servedMutations = 0;
  for (const name of mutating) {
    if (!bridgeCalls.has(name)) continue;
    if (served.has(name)) {
      servedMutations++;
      assert.ok(!ro.READ_ONLY_BLOCKED.has(name), `${name} is served but still blocked`);
    } else {
      assert.ok(ro.READ_ONLY_BLOCKED.has(name), `${name} changes the host and is not served, but is not blocked`);
    }
  }
  assert.ok(servedMutations >= 39, `only ${servedMutations} served mutations found`);
  const expected = new Set([...mutating.filter((name) => bridgeCalls.has(name) && !served.has(name)), ...UNAVAILABLE, ...REMOTE_OFF, ...LOCAL_ONLY]);
  assert.deepEqual([...ro.READ_ONLY_BLOCKED].sort(), [...expected].sort());
  for (const name of ro.READ_ONLY_BLOCKED) assert.ok(bridgeCalls.has(name), `${name} is blocked but is not a bridge call`);
});

test('I block a call only in a remote session', () => {
  for (const name of ['setAutostart', 'openInExplorer', ...LOCAL_ONLY]) {
    assert.equal(ro.isBlocked(name, ro.REMOTE_CAPABILITIES), true, name);
    assert.equal(ro.isBlocked(name, ro.LOCAL_CAPABILITIES), false, name);
  }
  for (const name of ['addRoot', 'setNestedScanDepth', 'updateAccount', 'getConfig', 'setTheme', 'cloneRepo', 'pullAll', 'pullRepo', 'reconcile', 'credentialStoreToken', 'changeCredentialType', 'credentialDelete', 'credentialSetupGCM', 'credentialSetupSSH', 'credentialRegenerateSSH']) {
    assert.equal(ro.isBlocked(name, ro.REMOTE_CAPABILITIES), false, name);
  }
  assert.equal(ro.anyBlocked(['addAccount', 'openInExplorer'], ro.REMOTE_CAPABILITIES), true);
  assert.equal(ro.anyBlocked(['addAccount', 'openInExplorer'], ro.LOCAL_CAPABILITIES), false);
  assert.equal(ro.anyBlocked(['changeCredentialType', 'credentialSetupSSH'], ro.REMOTE_CAPABILITIES), false);
  assert.equal(ro.anyBlocked(['changeCredentialType', 'credentialSetupGCM'], ro.REMOTE_CAPABILITIES), false);
  assert.equal(ro.anyBlocked(['updateAccount', 'renameAccount'], ro.REMOTE_CAPABILITIES), false);
  assert.equal(ro.anyBlocked('pullRepo', ro.REMOTE_CAPABILITIES), false);
  assert.equal(ro.anyBlocked([], ro.REMOTE_CAPABILITIES), false);
});

test('I let the remote launches through and keep the ones with no remote equivalent blocked', () => {
  for (const name of ['openInApp', 'openProfile', 'openInAIHarness', 'openAccountInApp', 'openAccountProfile', 'openAccountInAIHarness']) {
    assert.ok(!ro.READ_ONLY_BLOCKED.has(name), `${name} opens the host's folder over ssh`);
  }
  for (const name of UNAVAILABLE) assert.ok(ro.READ_ONLY_BLOCKED.has(name), `${name} has no remote equivalent`);
  for (const name of REMOTE_OFF) assert.ok(ro.READ_ONLY_BLOCKED.has(name), `${name} stays off in a remote window`);
});

const tr = (key) => ({ 'error.remote.not_connected': 'No hay conexión con el host.' })[key] ?? key;
const notConnected = new Error(JSON.stringify({ message: 'not connected to the remote', code: 'remote.not_connected', hint: 'error.remote.not_connected' }));

test('I translate a remote window failure and keep its code', () => {
  const e = ro.decodeWindowError(notConnected, tr);
  assert.ok(e instanceof ro.WindowError);
  assert.equal(e.message, 'No hay conexión con el host.');
  assert.equal(e.code, 'remote.not_connected');
  // No catalog entry: the backend's text, never the key.
  const other = ro.decodeWindowError(new Error(JSON.stringify({ message: 'it broke', code: 'remote.x', hint: 'error.remote.x' })), tr);
  assert.equal(other.message, 'it broke');
  // A hostile code or hint is dropped; a local window's plain text passes.
  const hostile = ro.decodeWindowError(new Error(JSON.stringify({ message: 'm', code: '"><script>', hint: 'a b' })), tr);
  assert.equal(hostile.code, '');
  assert.equal(hostile.message, 'm');
  const plain = new Error('open gitbox.json: no such file');
  assert.equal(ro.decodeWindowError(plain, tr), plain);
  assert.equal(ro.decodeWindowError('{not json', tr), '{not json');
});

test('I pass every failure of the bridge through the decoder', async () => {
  const calls = ro.guardCalls({ reloadConfig: () => Promise.reject(notConnected) }, () => false, () => 'read-only', (e) => ro.decodeWindowError(e, tr));
  await assert.rejects(calls.reloadConfig(), (e) => ro.isDisconnectError(e) && e.message === 'No hay conexión con el host.');
});

test('I raise no config error for a disconnection, and a reconnect clears it', () => {
  const failure = ro.decodeWindowError(notConnected, tr);
  // The bug: the remote was killed, a reload failed with not_connected and
  // raised the config banner, which outlived the reconnect.
  assert.equal(ro.backgroundAllowed(true, 'failed'), false);
  assert.equal(ro.backgroundAllowed(true, 'connecting'), false);
  assert.equal(ro.backgroundAllowed(true, 'connected'), true);
  assert.equal(ro.backgroundAllowed(false, undefined), true);
  assert.equal(ro.reloadErrorShown(failure, true, 'connected'), false, 'a not_connected failure that raced the state');
  assert.equal(ro.reloadErrorShown(new Error('dangling account'), true, 'failed'), false, 'any failure while disconnected');
  assert.equal(ro.reloadErrorShown(new Error('dangling account'), true, 'connected'), true);
  assert.equal(ro.reloadErrorShown(new Error('dangling account'), false, undefined), true);
  assert.equal(ro.clearsOnReconnect('failed', 'connected'), true);
  assert.equal(ro.clearsOnReconnect('connecting', 'connected'), true);
  assert.equal(ro.clearsOnReconnect('connected', 'connected'), false);
  assert.equal(ro.clearsOnReconnect('connected', 'failed'), false);
});

// The capability sets mirror cmd/gui/session_capabilities.go: the same
// fields, every one offered locally but the ssh launches, and only those
// remotely.
test('I mirror the Go capabilities of each session kind', async () => {
  const go = await readFile(new URL('../../../session_capabilities.go', import.meta.url), 'utf8');
  const tags = new Map([...go.matchAll(/^\t(\w+) bool `json:"(\w+)"`$/gm)].map((m) => [m[1], m[2]]));
  assert.ok(tags.size >= 12, `only ${tags.size} capability fields parsed`);
  const set = (name) => {
    const block = go.slice(go.indexOf(`${name} = SessionCapabilities{`));
    const fields = block.slice(block.indexOf('{') + 1, block.indexOf('}'));
    return new Set([...fields.matchAll(/(\w+): true/g)].map((m) => tags.get(m[1])));
  };
  const expected = (on) => Object.fromEntries([...tags.values()].map((tag) => [tag, on.has(tag)]));
  assert.deepEqual({ ...ro.LOCAL_CAPABILITIES }, expected(set('localCapabilities')));
  assert.deepEqual({ ...ro.REMOTE_CAPABILITIES }, expected(set('remoteCapabilities')));
  assert.equal(ro.REMOTE_CAPABILITIES.sshLaunch, true, 'positive control: the remote set was parsed');
  for (const needs of Object.values(ro.BLOCKED_WITHOUT)) assert.ok([...tags.values()].includes(needs), `${needs} is not a capability`);
});
