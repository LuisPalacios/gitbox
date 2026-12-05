import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// The History's version detail (#574): its saved place and sizes, the
// narrow fallback, the divider bounds and the words its blocks pick.
const source = await readFile(new URL('./versiondetail.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const vd = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('the defaults and ranges match Go and the schema', async () => {
  const prefs = await readFile(new URL('../../../../../pkg/config/prefs.go', import.meta.url), 'utf8');
  const goValue = (name) => Number(prefs.match(new RegExp(`${name}\\s*=\\s*([0-9]+)`))[1]);
  assert.equal(vd.DETAIL_WIDTH_DEFAULT, goValue('DefaultHistoryDetailWidth'));
  assert.equal(vd.DETAIL_WIDTH_MIN, goValue('HistoryDetailWidthMin'));
  assert.equal(vd.DETAIL_WIDTH_MAX, goValue('HistoryDetailWidthMax'));
  assert.equal(vd.GRAPH_HEIGHT_DEFAULT, goValue('DefaultHistoryDetailHeight'));
  assert.equal(vd.GRAPH_HEIGHT_MIN, goValue('HistoryDetailHeightMin'));
  assert.equal(vd.GRAPH_HEIGHT_MAX, goValue('HistoryDetailHeightMax'));
  assert.equal(vd.DOCK_HEIGHT_DEFAULT, goValue('DefaultHistoryDetailDock'));
  assert.equal(vd.DOCK_HEIGHT_MIN, goValue('HistoryDetailDockMin'));
  assert.equal(vd.DOCK_HEIGHT_MAX, goValue('HistoryDetailDockMax'));
  const schema = JSON.parse(await readFile(new URL('../../../../../json/gitbox.schema.json', import.meta.url), 'utf8'));
  const key = schema.properties.global.properties.history_detail.properties;
  assert.deepEqual(key.place.enum, ['right', 'below', 'full']);
  assert.equal(key.width.minimum, vd.DETAIL_WIDTH_MIN);
  assert.equal(key.width.maximum, vd.DETAIL_WIDTH_MAX);
  assert.equal(key.height.minimum, vd.GRAPH_HEIGHT_MIN);
  assert.equal(key.height.maximum, vd.GRAPH_HEIGHT_MAX);
  assert.equal(key.dock.minimum, vd.DOCK_HEIGHT_MIN);
  assert.equal(key.dock.maximum, vd.DOCK_HEIGHT_MAX);
});

test('a saved detail reads its defaults when absent or out of range', () => {
  const def = { place: 'right', width: 380, height: 232, dock: 320 };
  for (const saved of [undefined, null, {}, { place: 'left', width: 299, height: 119, dock: 199 }, { width: 4001, height: 4001, dock: 4001 }, { width: 400.5 }]) {
    assert.deepEqual(vd.historyDetailOf(saved), def, JSON.stringify(saved));
  }
  assert.deepEqual(vd.historyDetailOf({ place: ' Below', width: 300, height: 120 }), { place: 'below', width: 300, height: 120, dock: 320 });
  assert.deepEqual(vd.historyDetailOf({ place: 'right', width: 4000, height: 4000, dock: 4000 }), { place: 'right', width: 4000, height: 4000, dock: 4000 });
  assert.deepEqual(vd.historyDetailOf({ place: 'FULL ', dock: 200 }), { place: 'full', width: 380, height: 232, dock: 200 });
});

test('a History too narrow for the detail beside it shows it below', () => {
  const right = { place: 'right', width: 380, height: 232 };
  // Positive control: wide enough keeps the preference.
  assert.equal(vd.placeIn(right, 1200), 'right');
  assert.equal(vd.placeIn(right, 601), 'right');
  assert.equal(vd.placeIn(right, 600), 'below');
  assert.equal(vd.placeIn(right, 0), 'right');
  assert.equal(vd.placeIn({ ...right, place: 'below' }, 1200), 'below');
});

test('the full-width detail needs the dock and room for both sides (#580)', () => {
  const full = { place: 'full', width: 380, height: 232, dock: 320 };
  // Positive control: a tall split layout keeps the preference.
  assert.equal(vd.placeIn(full, 800, 900), 'full');
  assert.equal(vd.placeIn(full, 800, 501), 'full');
  assert.equal(vd.placeIn(full, 800, 0), 'full', 'an unknown height keeps it');
  // Too short for the list and the History over the detail: below the graph.
  assert.equal(vd.placeIn(full, 800, 500), 'below');
  // No dock (the page and inline layouts): below the graph.
  assert.equal(vd.placeIn(full, 800, null), 'below');
  assert.equal(vd.placeIn(full, 800), 'below');
  // The other places ignore the dock.
  assert.equal(vd.placeIn({ ...full, place: 'right' }, 1200, 900), 'right');
  assert.equal(vd.placeIn({ ...full, place: 'below' }, 1200, 900), 'below');
});

test('the dividers keep each side its minimum', () => {
  assert.equal(vd.clampWidth(380, 1200), 380);
  // The detail grows as far as the History keeps its 300 px.
  assert.equal(vd.clampWidth(900, 1200), 899);
  assert.equal(vd.clampWidth(1400, 2000), 1400);
  assert.equal(vd.clampWidth(100, 1200), 300);
  // The History keeps 300 px beside the detail.
  assert.equal(vd.clampWidth(500, 700), 399);
  assert.equal(vd.clampWidth(Number.NaN, 1200), 380);
  assert.equal(vd.clampHeight(232, 800), 232);
  assert.equal(vd.clampHeight(50, 800), 120);
  // The detail keeps 200 px under the graph.
  assert.equal(vd.clampHeight(700, 800), 599);
  assert.equal(vd.clampHeight(5000, 0), 4000);
  // The full-width detail leaves the list and the History 300 px (#580).
  assert.equal(vd.clampDock(320, 900), 320);
  assert.equal(vd.clampDock(100, 900), 200);
  assert.equal(vd.clampDock(800, 900), 599);
  assert.equal(vd.clampDock(5000, 0), 4000);
  assert.equal(vd.clampDock(Number.NaN, 900), 320);
});

test('the state, place and distance words', () => {
  const d = (over) => ({ onHead: false, distance: -1, local: true, remote: true, ...over });
  assert.equal(vd.versionState({ head: true }, d({})), 'here');
  assert.equal(vd.versionState({ unpublished: true }, d({ remote: false })), 'unpublished');
  assert.equal(vd.versionState({}, d({ local: false })), 'provider');
  assert.equal(vd.versionState({}, d({})), 'published');
  assert.equal(vd.versionLocation(d({ remote: false })), 'local');
  assert.equal(vd.versionLocation(d({ local: false })), 'provider');
  assert.equal(vd.versionLocation(d({})), 'both');
  assert.deepEqual(vd.distanceKey(d({ onHead: true, distance: 0 })), { key: 'here', n: 0 });
  assert.deepEqual(vd.distanceKey(d({ onHead: true, distance: 3 })), { key: 'before', n: 3 });
  assert.deepEqual(vd.distanceKey(d({})), { key: 'off', n: 0 });
});

test('who saved it, the bars and the neighbours', () => {
  const p = (name, email) => ({ name, email, time: 0 });
  assert.equal(vd.savedByOther({ author: p('Ana', 'a@x'), committer: p('ana', 'A@X') }), false);
  assert.equal(vd.savedByOther({ author: p('Ana', 'a@x'), committer: p('GitHub', 'noreply@x') }), true);
  assert.deepEqual(vd.fileBar({ added: 5, removed: 5 }, 10), { added: 0.5, removed: 0.5 });
  assert.deepEqual(vd.fileBar({ added: 0, removed: 0 }, 0), { added: 0, removed: 0 });
  const rows = [{ hash: '', unsaved: true }, { hash: 'a' }, { hash: 'b' }, { hash: 'c' }];
  assert.equal(vd.neighbour(rows, 'b', -1), 'a');
  assert.equal(vd.neighbour(rows, 'a', -1), '');
  assert.equal(vd.neighbour(rows, 'b', 1), 'c');
  assert.equal(vd.neighbour(rows, 'c', 1), '');
  assert.equal(vd.neighbour(rows, 'z', 1), '');
  assert.equal(vd.providerName('gitlab'), 'GitLab');
});

test('a file opens at its own diff on each provider', async () => {
  // GitHub's anchor for this path, read from a real commit page of the repo.
  assert.equal(await vd.fileAnchor('github', 'docs/release-notes.md'), '#diff-335380bcba1c52cf710d58b3799901d23af56212720c334ab4ef42786efc9a4f');
  assert.equal(await vd.fileAnchor('gitlab', 'docs/release-notes.md'), '#5bcc1835c6683c398c160fcdd93358bfed8ff43d');
  assert.equal(await vd.fileAnchor('gitea', 'docs/release-notes.md'), '#diff-5bcc1835c6683c398c160fcdd93358bfed8ff43d');
  assert.equal(await vd.fileAnchor('forgejo', 'docs/release-notes.md'), '#diff-5bcc1835c6683c398c160fcdd93358bfed8ff43d');
  assert.equal(await vd.fileAnchor('bitbucket', 'docs/a b.md'), '#chg-docs/a%20b.md');
  assert.equal(await vd.fileAnchor('other', 'docs/release-notes.md'), '');
  assert.equal(await vd.fileAnchor(undefined, 'x'), '');
});
