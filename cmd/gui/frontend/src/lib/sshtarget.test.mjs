import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The + menu of the tabs (#474) adds a typed host as a remote by its
// ssh_config alias, host name or user@host (#485), so it accepts what Go
// accepts and hints otherwise.
const sourceCode = await readFile(new URL('./sshtarget.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const st = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('I connect to a typed alias or host name, trimmed', () => {
  assert.deepEqual(st.sshTarget('  build-box '), { alias: 'build-box' });
  assert.deepEqual(st.sshTarget('host.example.invalid'), { alias: 'host.example.invalid' });
  assert.deepEqual(st.sshTarget('a'.repeat(64)), { alias: 'a'.repeat(64) });
});

test('I connect to a typed user@host as it is', () => {
  assert.deepEqual(st.sshTarget(' me@build-box '), { alias: 'me@build-box' });
  assert.deepEqual(st.sshTarget('first.last@host.example.invalid'), { alias: 'first.last@host.example.invalid' });
  assert.deepEqual(st.sshTarget('me@' + 'h'.repeat(61)), { alias: 'me@' + 'h'.repeat(61) });
});

test('I hint instead of connecting to what Go would refuse', () => {
  for (const text of ['', '   ', '-oProxyCommand=x', 'two words', 'a'.repeat(65), 'host:22',
    'a@b@host', '@host', 'me@', '@', '-me@host', 'me@-oProxyCommand=x', 'me @host', 'me@host;id', 'me@' + 'h'.repeat(62)]) {
    assert.deepEqual(st.sshTarget(text), { hint: 'hostMenu.aliasHint' }, text);
  }
});

test('my rule is the alias rule of pkg/config', async () => {
  const goSource = await readFile(new URL('../../../../../pkg/config/prefs.go', import.meta.url), 'utf8');
  const goRule = goSource.match(/remoteAliasRE = regexp\.MustCompile\(`([^`]+)`\)/)[1];
  assert.ok(sourceCode.includes(`/${goRule}/`), `sshtarget.ts does not use ${goRule}`);
  const goMax = goSource.match(/const MaxRemoteAlias = (\d+)/)[1];
  assert.ok(sourceCode.includes(`const MAX_ALIAS = ${goMax};`), `sshtarget.ts does not cap at ${goMax}`);
});
