import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// Just-in-time compaction of the clone list (#569): the stage stepping and
// the list's minimum width, without a browser.
const sourceCode = await readFile(new URL('./compact.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(sourceCode, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const c = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

// A fake list: each stage frees some room in the right block; a row is
// pressed while the room left for its name is under the name's text.
function fakeList(listWidth, { text = 160, fixed = 60, end = [300, 280, 250, 150, 130, 110] } = {}) {
  const applied = [];
  const check = (stage) => { applied.push(stage); return listWidth - fixed - end[stage] < text; };
  return { applied, check };
}

test('the list takes the first stage at which no name is cut', () => {
  const wide = fakeList(1000);
  assert.equal(c.pickStage(wide.check), 0);
  assert.deepEqual(wide.applied, [0]);
  // 470 - 60 - 250 = 160: stage 2 is the first that leaves room.
  const mid = fakeList(470);
  assert.equal(c.pickStage(mid.check), 2);
  assert.deepEqual(mid.applied, [0, 1, 2], 'one step, one check, ending on the stage returned');
});

test('when even the squeeze is not enough, the list stays at stage 5, applied last', () => {
  const narrow = fakeList(200);
  assert.equal(c.pickStage(narrow.check), c.MAX_STAGE);
  assert.deepEqual(narrow.applied, [0, 1, 2, 3, 4, 5]);
});

test('the same width and rows always give the same stage, narrowing or widening', () => {
  const at = (w) => c.pickStage(fakeList(w).check);
  const down = [800, 520, 470, 360, 300, 250].map(at);
  const up = [250, 300, 360, 470, 520, 800].map(at).reverse();
  assert.deepEqual(down, up);
  assert.deepEqual(down, [0, 0, 2, 4, 5, 5]);
});

const row = (r) => ({ listWidth: 500, nameClient: 200, filler: 0, nameText: 180, nameMin: 64, endOver: 0, allowance: 13, ...r });

test('a row needs what the list holds besides its name, plus the name less the allowance', () => {
  // 500 - 200 = 300 around the name; the name may lose 13 of its 180.
  assert.equal(c.rowNeed(row()), 300 + 167);
  // A cut name measures the same: only its text counts, not its box.
  assert.equal(c.rowNeed(row({ listWidth: 400, nameClient: 100 })), 300 + 167);
  // A worktree's path is free room, not something the row needs.
  assert.equal(c.rowNeed(row({ filler: 50 })), 250 + 167);
  // A short name keeps its min-width; an end block that overflows adds.
  assert.equal(c.rowNeed(row({ nameText: 40 })), 300 + 64);
  assert.equal(c.rowNeed(row({ nameText: 40, endOver: 12 })), 300 + 64 + 12);
});

test('the list minimum is the widest need, rounded up and kept within its limits', () => {
  assert.equal(c.listMin([row(), row({ nameText: 120 })]), 467);
  assert.equal(c.listMin([row({ nameText: 180.4 })]), 468);
  assert.equal(c.listMin([row({ nameText: 40, listWidth: 320 })]), c.LIST_MIN_FLOOR);
  assert.equal(c.listMin([row({ nameText: 400 })]), c.LIST_MIN_CEIL);
  assert.equal(c.listMin([]), c.LIST_MIN_FLOOR);
  assert.deepEqual([c.LIST_MIN_FLOOR, c.LIST_MIN_CEIL], [300, 560]);
});
