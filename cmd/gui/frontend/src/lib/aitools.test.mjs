import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadTs } from './testing/tsmodule.mjs';

const { launchableAITools, quickAITool } = await loadTs(new URL('./aitools.ts', import.meta.url));

const claude = { name: 'Claude Code', command: 'claude', source: 'detected' };
const codex = { name: 'Codex CLI', command: 'codex', source: 'detected' };
const aider = { name: 'Aider', command: 'aider', source: 'user' };
const names = (list) => list.map((h) => h.name);

test('I use the default AI tool as the quick tool and list it first', () => {
  const list = [claude, { ...codex, default: true }, aider];
  assert.equal(quickAITool(list).name, 'Codex CLI');
  assert.deepEqual(names(launchableAITools(list)), ['Codex CLI', 'Claude Code', 'Aider']);
});

test('Without a default the quick tool is the first installed one, as before', () => {
  const list = [{ ...claude, missing: true }, codex, aider];
  assert.equal(quickAITool(list).name, 'Codex CLI');
  assert.deepEqual(names(launchableAITools(list)), ['Codex CLI', 'Aider']);
  assert.equal(quickAITool([]), null);
  assert.equal(quickAITool(undefined), null);
  assert.equal(quickAITool([{ ...claude, missing: true }]), null);
});

test('A hidden or missing default falls back and comes back when shown or reinstalled', () => {
  const hidden = [claude, { ...codex, default: true, hidden: true }, aider];
  assert.equal(quickAITool(hidden).name, 'Claude Code');
  assert.deepEqual(names(launchableAITools(hidden)), ['Claude Code', 'Aider']);
  const missing = [claude, { ...codex, default: true, missing: true }, aider];
  assert.equal(quickAITool(missing).name, 'Claude Code');
  assert.equal(quickAITool([claude, { ...codex, default: true }, aider]).name, 'Codex CLI');
});

test('Hidden tools leave the rows and menus', () => {
  assert.deepEqual(names(launchableAITools([{ ...claude, hidden: true }, codex])), ['Codex CLI']);
});

test('With two defaults the first one wins', () => {
  const list = [claude, { ...aider, default: true }, { ...codex, default: true }];
  assert.equal(quickAITool(list).name, 'Aider');
  assert.deepEqual(names(launchableAITools(list)), ['Aider', 'Claude Code', 'Codex CLI']);
});

test('Desktop apps reach rows and menus in a local window, and a desktop default is the quick tool', () => {
  const desktop = { name: 'Claude Desktop', command: 'Claude_pzs8sxrjxfjjc', source: 'detected', kind: 'desktop' };
  assert.deepEqual(names(launchableAITools([claude, desktop, aider])), ['Claude Code', 'Claude Desktop', 'Aider']);
  assert.equal(quickAITool([codex, { ...desktop, default: true }]).name, 'Claude Desktop');
  // A missing or hidden desktop default falls back as a CLI default does.
  assert.equal(quickAITool([codex, { ...desktop, default: true, missing: true }]).name, 'Codex CLI');
  assert.equal(quickAITool([codex, { ...desktop, default: true, hidden: true }]).name, 'Codex CLI');
});

test('A remote window never offers a desktop app', () => {
  const desktop = { name: 'Claude Desktop', command: 'Claude_pzs8sxrjxfjjc', source: 'detected', kind: 'desktop' };
  assert.deepEqual(names(launchableAITools([claude, desktop, aider], true)), ['Claude Code', 'Aider']);
  assert.equal(quickAITool([{ ...desktop, default: true }, codex], true).name, 'Codex CLI');
  assert.equal(quickAITool([desktop], true), null);
});
