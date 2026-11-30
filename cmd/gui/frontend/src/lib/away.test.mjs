import assert from 'node:assert/strict';
import { test, mock } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The away signal of the window (#436), with fake event targets and the
// test runner's timers: every condition that makes the window away, and
// every one that brings it back.
const sourceCode = await readFile(new URL('./away.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const away = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

function target() {
  const listeners = new Map();
  return {
    hidden: false,
    addEventListener(type, listener, { signal } = {}) {
      const group = listeners.get(type) ?? new Set();
      listeners.set(type, group);
      group.add(listener);
      signal?.addEventListener('abort', () => group.delete(listener));
    },
    fire(type) { for (const listener of [...(listeners.get(type) ?? [])]) listener(); },
    count() { return [...listeners.values()].reduce((n, g) => n + g.size, 0); },
  };
}

function watch(t) {
  mock.timers.enable({ apis: ['setTimeout'] });
  t.after(() => mock.timers.reset());
  const win = target();
  const doc = target();
  const reports = [];
  const stamps = [];
  const stop = away.watchAway(win, doc, (v, at) => { reports.push(v); stamps.push(at); });
  t.after(stop);
  assert.deepEqual(reports, [false], 'the window reports itself active as it starts');
  reports.length = 0;
  stamps.length = 0;
  return { win, doc, reports, stamps, stop };
}

test('after reporting itself active, the window reports nothing until something changes', (t) => {
  const { reports } = watch(t);
  mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS - 1);
  assert.deepEqual(reports, []);
});

test('blur makes the window away and focus brings it back', (t) => {
  const { win, reports } = watch(t);
  win.fire('blur');
  win.fire('blur');
  win.fire('focus');
  assert.deepEqual(reports, [true, false], 'one report per change');
});

test('a hidden or minimized document is away until it is visible again', (t) => {
  const { doc, reports } = watch(t);
  doc.hidden = true;
  doc.fire('visibilitychange');
  doc.hidden = false;
  doc.fire('visibilitychange');
  assert.deepEqual(reports, [true, false]);
});

test('five minutes without input make the window away, and any input brings it back', (t) => {
  const { win, reports } = watch(t);
  assert.equal(away.AWAY_AFTER_NO_INPUT_MS, 5 * 60_000);
  mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS - 1000);
  win.fire('pointermove'); // input restarts the delay
  mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS - 1);
  assert.deepEqual(reports, []);
  mock.timers.tick(1);
  assert.deepEqual(reports, [true]);
  for (const name of away.INPUT_EVENTS) {
    mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS);
    win.fire(name);
  }
  assert.deepEqual(reports, [true, false, true, false, true, false, true, false]);
});

test('a pointer crossing a blurred window does not bring it back; focusing it does', (t) => {
  const { win, reports } = watch(t);
  win.fire('blur');
  win.fire('pointermove');
  win.fire('wheel');
  assert.deepEqual(reports, [true]);
  win.fire('focus');
  assert.deepEqual(reports, [true, false]);
});

test('stop removes every listener and the timer', (t) => {
  const { win, doc, reports, stop } = watch(t);
  stop();
  assert.equal(win.count() + doc.count(), 0);
  mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS);
  assert.deepEqual(reports, []);
});

test('every report carries a strictly later time, also within one millisecond', (t) => {
  const { win, stamps } = watch(t);
  for (let i = 0; i < 5; i++) { win.fire('blur'); win.fire('focus'); }
  assert.equal(stamps.length, 10);
  for (let i = 1; i < stamps.length; i++) assert.ok(stamps[i] > stamps[i - 1], `report ${i} is not later`);
  const clock = away.awayClock(() => 1000);
  const a = clock(), b = clock();
  assert.ok(b > a, 'a frozen clock still moves forward');
});
