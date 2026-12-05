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

test('the list keeps 300 px and the clone 380 px', () => {
  // 1000 px: the list between 30 % and 62 %.
  assert.deepEqual(split.splitBounds(1000), [0.3, 0.62]);
  assert.equal(split.clampSplit(0.2, 1000), 0.3);
  assert.equal(split.clampSplit(0.8, 1000), 0.62);
  assert.equal(split.clampSplit(0.4567, 1000), 0.457, 'rounded as Go saves it');
  // A wide window: the allowed range limits first.
  assert.deepEqual(split.splitBounds(4000), [0.15, 0.85]);
  // Too narrow for both: the list keeps its minimum.
  const [lo, hi] = split.splitBounds(600);
  assert.equal(lo, 0.5);
  assert.equal(hi, lo);
  // An unknown width leaves only the allowed range.
  assert.deepEqual(split.splitBounds(0), [0.15, 0.85]);
  assert.equal(split.clampSplit(Number.NaN, 1000), 0.42);
});

test('the arrow keys move the share by 2 % and stop at the bounds', () => {
  assert.equal(split.stepSplit(0.42, 1, 1000), 0.44);
  assert.equal(split.stepSplit(0.42, -1, 1000), 0.4);
  assert.equal(split.stepSplit(0.61, 1, 1000), 0.62);
  assert.equal(split.stepSplit(0.31, -1, 1000), 0.3);
  // A share wider than the window allows steps from where it shows.
  assert.equal(split.stepSplit(0.8, -1, 1000), 0.6);
});
