import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The + menu of the tabs (#474) adds a typed host as a remote by its
// ssh_config alias, so it accepts what Go accepts and hints otherwise.
const sourceCode = await readFile(new URL('./sshtarget.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const st = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('I connect to a typed alias or host name, trimmed', () => {
  assert.deepEqual(st.sshTarget('  build-box '), { alias: 'build-box' });
  assert.deepEqual(st.sshTarget('host.example.invalid'), { alias: 'host.example.invalid' });
  assert.deepEqual(st.sshTarget('a'.repeat(64)), { alias: 'a'.repeat(64) });
});

test('I hint instead of connecting to what Go would refuse', () => {
  for (const text of ['me@host', '', '   ', '-oProxyCommand=x', 'two words', 'a'.repeat(65), 'host:22']) {
    assert.deepEqual(st.sshTarget(text), { hint: 'hostMenu.aliasHint' }, text);
  }
});

test('my rule is the alias rule of pkg/remote', async () => {
  const goSource = await readFile(new URL('../../../../../pkg/remote/ssh.go', import.meta.url), 'utf8');
  const goRule = goSource.match(/aliasRE = regexp\.MustCompile\(`([^`]+)`\)/)[1];
  assert.ok(sourceCode.includes(`/${goRule}/`), `sshtarget.ts does not use ${goRule}`);
});
