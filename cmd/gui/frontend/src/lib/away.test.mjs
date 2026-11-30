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
    focused: true,
    hasFocus() { return this.focused; },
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
  mock.timers.enable({ apis: ['setTimeout', 'setInterval'] });
  t.after(() => mock.timers.reset());
  const win = target();
  const doc = target();
  const reports = [];
  const stamps = [];
  const activation = { listeners: new Set(), fire() { for (const back of [...this.listeners]) back(); } };
  const stop = away.watchAway(win, doc, (v, at) => { reports.push(v); stamps.push(at); },
    (back) => { activation.listeners.add(back); return () => activation.listeners.delete(back); });
  t.after(stop);
  assert.deepEqual(reports, [false], 'the window reports itself active as it starts');
  reports.length = 0;
  stamps.length = 0;
  return { win, doc, reports, stamps, stop, activation };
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
  const { win, doc, reports } = watch(t);
  doc.focused = false;
  win.fire('blur');
  win.fire('pointermove');
  win.fire('wheel');
  assert.deepEqual(reports, [true]);
  win.fire('focus');
  assert.deepEqual(reports, [true, false]);
});

test('stop removes every listener and the timer', (t) => {
  const { win, doc, reports, stop, activation } = watch(t);
  stop();
  assert.equal(win.count() + doc.count() + activation.listeners.size, 0);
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

// The smoke on macOS (#436): clicking back into the window brought no
// focus event, so the window stayed away while in use.
test('blur, then a click with no focus event, is back', (t) => {
  const { win, doc, reports } = watch(t);
  doc.focused = false;
  win.fire('blur');
  win.fire('pointerdown');
  assert.deepEqual(reports, [true, false]);
});

test('blur, then a key with no focus event, is back', (t) => {
  const { win, doc, reports } = watch(t);
  doc.focused = false;
  win.fire('blur');
  win.fire('keydown');
  assert.deepEqual(reports, [true, false]);
});

test('blur, then only the pointer moving over the unfocused window, stays away', (t) => {
  const { win, doc, reports } = watch(t);
  doc.focused = false;
  win.fire('blur');
  for (let i = 0; i < 10; i++) { win.fire('pointermove'); win.fire('wheel'); mock.timers.tick(1000); }
  assert.deepEqual(reports, [true]);
});

test('an away window whose document has the focus again comes back without an event', (t) => {
  const { win, doc, reports } = watch(t);
  doc.focused = false;
  win.fire('blur');
  mock.timers.tick(away.FOCUS_CHECK_MS * 3);
  assert.deepEqual(reports, [true], 'no check finds the focus while the window is elsewhere');
  doc.focused = true;
  win.fire('pointermove');
  assert.deepEqual(reports, [true, false], 'a pointer over the focused document is back');
  win.fire('blur');
  mock.timers.tick(away.FOCUS_CHECK_MS);
  assert.deepEqual(reports, [true, false, true, false], 'the check finds the focus with no event at all');
});

// The second smoke on macOS (#436): the click that activates the app
// reaches neither the page nor document.hasFocus(); the app's activation
// event is the one signal.
test('blur, then the app activation with no focus, pointer or document focus, is back', (t) => {
  const { win, doc, reports, activation } = watch(t);
  doc.focused = false;
  win.fire('blur');
  mock.timers.tick(away.FOCUS_CHECK_MS * 2);
  assert.deepEqual(reports, [true]);
  activation.fire();
  assert.deepEqual(reports, [true, false]);
  mock.timers.tick(away.AWAY_AFTER_NO_INPUT_MS - 1);
  assert.deepEqual(reports, [true, false], 'the activation also restarts the input delay');
});
