import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The divider of the split clone layout (#570): the list's share, its
// bounds in pixels and its keyboard steps.
const source = await readFile(new URL('./split.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const split = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('the default, range and step match Go and the schema', async () => {
  const prefs = await readFile(new URL('../../../../../pkg/config/prefs.go', import.meta.url), 'utf8');
  const goValue = (name) => Number(prefs.match(new RegExp(`${name}\\s*=\\s*([0-9.]+)`))[1]);
  assert.equal(split.SPLIT_DEFAULT, goValue('DefaultCloneSplit'));
  assert.equal(split.SPLIT_MIN, goValue('CloneSplitMin'));
  assert.equal(split.SPLIT_MAX, goValue('CloneSplitMax'));
  const schema = JSON.parse(await readFile(new URL('../../../../../json/gitbox.schema.json', import.meta.url), 'utf8'));
  const key = schema.properties.global.properties.clone_split;
  assert.equal(key.minimum, split.SPLIT_MIN);
  assert.equal(key.maximum, split.SPLIT_MAX);
  assert.equal(split.SPLIT_STEP, 0.02);
});

test('a saved share out of range reads as 42 %', () => {
  for (const saved of [undefined, null, 0, -0.3, 0.1, 0.9, 1.5, Number.NaN, Number.POSITIVE_INFINITY]) {
    assert.equal(split.cloneSplitOf(saved), 0.42, String(saved));
  }
  for (const saved of [0.15, 0.3, 0.42, 0.85]) assert.equal(split.cloneSplitOf(saved), saved);
});

test('the list keeps its minimum width and the clone 380 px', () => {
  const { LIST_MIN_PX: list, CLONE_MIN_PX: clone } = split;
  const round = (ratio) => Math.round(ratio * 1000) / 1000;
  // Positive control: the minimums leave room for the default share in a
  // 2000 px window, so the cases below test the bounds, not the defaults.
  assert.ok(list >= 300 && list / 2000 < 0.42 && clone === 380, `list ${list} px, clone ${clone} px`);
  for (const width of [1000, 1400, 2000]) {
    const [lo, hi] = split.splitBounds(width);
    assert.equal(lo, Math.max(split.SPLIT_MIN, list / width), `narrowest list at ${width} px`);
    assert.equal(hi, Math.min(split.SPLIT_MAX, 1 - clone / width), `widest list at ${width} px`);
    assert.equal(split.clampSplit(0.01, width), round(lo));
    assert.equal(split.clampSplit(0.99, width), round(hi));
    // Within the rounding Go saves with, the list's pixels never fall under
    // its minimum, nor the clone's; the CSS clamp holds them exactly.
    const slack = width * 0.0005;
    assert.ok(split.clampSplit(0.01, width) * width >= list - slack);
    assert.ok((1 - split.clampSplit(0.99, width)) * width >= clone - slack);
  }
  assert.equal(split.clampSplit(0.4567, 2000), 0.457, 'rounded as Go saves it');
  // A wide window: the allowed range limits first.
  assert.deepEqual(split.splitBounds(10000), [0.15, 0.85]);
  // An unknown width leaves only the allowed range.
  assert.deepEqual(split.splitBounds(0), [0.15, 0.85]);
  assert.equal(split.clampSplit(Number.NaN, 2000), 0.42);
});

test('a container too narrow for both minimums lets the clone cover the list', () => {
  const fit = split.LIST_MIN_PX + split.DIVIDER_PX + split.CLONE_MIN_PX;
  assert.equal(split.LIST_MIN_PX, 300, 'the fallback until the rows publish --list-min');
  assert.equal(split.splitTooNarrow(fit - 1), true);
  assert.equal(split.splitTooNarrow(600), true);
  assert.equal(split.splitTooNarrow(1), true);
  assert.equal(split.splitTooNarrow(fit), false);
  assert.equal(split.splitTooNarrow(1400), false);
  // No measure yet: the saved layout stands.
  assert.equal(split.splitTooNarrow(0), false);
  // At the edge the split fits: both minimums hold together.
  const [lo, hi] = split.splitBounds(fit);
  assert.ok(lo <= hi);
  // A live minimum moves the edge with it.
  assert.equal(split.splitTooNarrow(860, 480), true);
  assert.equal(split.splitTooNarrow(861, 480), false);
  assert.equal(split.splitTooNarrow(860), false, 'positive control: the fallback fits 860 px');
});

test('the live list minimum comes from --list-min, with the fallback when unreadable', () => {
  assert.equal(split.listMinOf('480px'), 480);
  assert.equal(split.listMinOf(' 512.5px '), 512.5);
  for (const value of ['', '   ', 'auto', '0px', '-20px', null, undefined]) {
    assert.equal(split.listMinOf(value), split.LIST_MIN_PX, JSON.stringify(value));
  }
  // The bounds, the clamp and the steps follow a live minimum.
  assert.deepEqual(split.splitBounds(1000, 480), [0.48, 0.62]);
  assert.equal(split.clampSplit(0.3, 1000, 480), 0.48);
  assert.equal(split.clampSplit(0.3, 1000), 0.3, 'positive control: the fallback allows 30 %');
  assert.equal(split.stepSplit(0.42, -1, 1000, 480), 0.48);
  assert.equal(split.stepSplit(0.5, 1, 1000, 480), 0.52);
});

test('the arrow keys move the share by 2 % and stop at the bounds', () => {
  const [lo, hi] = split.splitBounds(2000);
  const round = (ratio) => Math.round(ratio * 1000) / 1000;
  assert.equal(split.stepSplit(0.42, 1, 2000), 0.44);
  assert.equal(split.stepSplit(0.42, -1, 2000), 0.4);
  assert.equal(split.stepSplit(hi - 0.01, 1, 2000), round(hi));
  assert.equal(split.stepSplit(lo + 0.01, -1, 2000), round(lo));
  // A share wider than the window allows steps from where it shows.
  assert.equal(split.stepSplit(0.95, -1, 2000), round(round(hi) - 0.02));
});
