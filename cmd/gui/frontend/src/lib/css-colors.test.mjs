// Older WebKitGTK builds lack CSS color-mix() and drop any declaration that
// uses it, so the styles use colors computed ahead of time (#340). This
// keeps color-mix() out of the frontend and checks every computed color
// against the mix it stands for.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile, readdir } from 'node:fs/promises';
import ts from 'typescript';
import { loadTs } from './testing/tsmodule.mjs';

const src = new URL('../', import.meta.url);
const tintSource = await readFile(new URL('./tint.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(tintSource, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const { mix } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
const { PALETTE, FILLS } = await loadTs(new URL('./palette.ts', import.meta.url));

// stripComments drops CSS, JS and HTML comments, so a comment that names
// color-mix() does not count as a use.
const stripComments = (text) => text
  .replace(/\/\*[\s\S]*?\*\//g, '')
  .replace(/<!--[\s\S]*?-->/g, '')
  .replace(/(^|[^:])\/\/.*$/gm, '$1');

async function sources(dir) {
  const out = [];
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const url = new URL(entry.name + (entry.isDirectory() ? '/' : ''), dir);
    if (entry.isDirectory()) out.push(...(await sources(url)));
    else if (/\.(css|svelte|ts|js|mjs|html)$/.test(entry.name) && !entry.name.endsWith('.test.mjs')) out.push(url);
  }
  return out;
}

test('no frontend source uses color-mix()', async () => {
  const files = await sources(src);
  assert.ok(files.some((f) => f.pathname.endsWith('/style.css')), 'the walk reaches style.css');
  assert.ok(stripComments('a { b: color-mix(in srgb, red 5%, blue); }').includes('color-mix('), 'a use is found');
  assert.ok(!stripComments('/* color-mix() */ // color-mix(\n<!-- color-mix( -->').includes('color-mix('), 'a comment is not');
  const uses = [];
  for (const f of files) {
    if (stripComments(await readFile(f, 'utf8')).includes('color-mix(')) uses.push(f.pathname.slice(src.pathname.length));
  }
  assert.deepEqual(uses, [], 'replace color-mix() with a per-theme token in style.css');
});

// Each computed color is base mixed with weight w of color, as
// color-mix(in srgb, color w, base) would give.
const RECIPES = {
  '--acct-bad-bg': ['--bg-card', '--alert', 0.09],
  '--acct-warn-bg': ['--bg-card', '--state-severe', 0.08],
  '--activity-bg': ['--bg-base', '--state-accent', 0.08],
  '--notice-error-border': ['--border-hover', '--alert', 0.55],
  '--pr-review-bg': ['--bg-hover', '--state-danger', 0.12],
  '--pr-review-bg-hover': ['--bg-hover', '--state-danger', 0.22],
  '--chrome-bg': ['--bg-base', '--text-primary', 0.05],
  '--frame-border': ['--border', '--bg-base', 0.4],
};

const channels = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

test('the computed colors match the mixes they replace in both themes', async () => {
  const css = await readFile(new URL('../style.css', import.meta.url), 'utf8');
  for (const theme of ['dark', 'light']) {
    const block = stripComments(css.match(new RegExp(`\\[data-theme="${theme}"\\] \\{([^}]*)\\}`))[1]);
    const tokens = Object.fromEntries([...block.matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim().toLowerCase()]));
    const value = (v) => (v.startsWith('--') ? tokens[v] : v);
    for (const [name, [base, color, w]] of Object.entries(RECIPES)) {
      const want = channels(mix(value(base), value(color), w));
      const got = channels(tokens[name] || '#zzzzzz');
      for (let i = 0; i < 3; i++) {
        assert.ok(Math.abs(got[i] - want[i]) <= 1, `${theme} ${name}: ${tokens[name]} is not ${mix(value(base), value(color), w)}`);
      }
    }
    assert.equal(tokens['--alert-rgb'], channels(tokens['--alert']).join(', '), `${theme} --alert-rgb`);
    // The state tokens are lib/palette.ts, and --alert and --ring-accent
    // are its danger and success.
    for (const [name, hex] of Object.entries(PALETTE[theme])) {
      assert.equal(tokens[`--state-${name}`], hex, `${theme} --state-${name}`);
      assert.equal(tokens[`--state-${name}-rgb`], channels(hex).join(', '), `${theme} --state-${name}-rgb`);
    }
    for (const [name, hex] of Object.entries(FILLS[theme])) {
      assert.equal(tokens[`--fill-${name}`], hex, `${theme} --fill-${name}`);
    }
    assert.equal(tokens['--alert'], PALETTE[theme].danger, `${theme} --alert`);
    assert.equal(tokens['--ring-accent'], PALETTE[theme].success, `${theme} --ring-accent`);
  }
});

// The state colours before the Primer palette, and the Tailwind copies
// that stood in for them. Code takes a state colour from lib/palette.ts
// or a --state-* / --fill-* token; only the host tints (lib/tint.ts) keep
// their own swatches.
const RETIRED = ['#d81e5b', '#61fd5f', '#4b95e9', '#f07623', '#d91c9a', '#be123c', '#166534', '#2563eb', '#c2410c',
  '#a21caf', '#22c55e', '#16a34a', '#3b82f6', '#1d4ed8', '#f59e0b', '#d97706', '#b45309', '#dc2626', '#ef4444'];

test('no source keeps a retired state colour', async () => {
  const pattern = new RegExp(`(${RETIRED.join('|')})(?![0-9a-f])`, 'i');
  assert.ok(pattern.test('a { color: #D81E5B; }') && !pattern.test('a { color: #d81e5bc; }'), 'the pattern finds a use');
  const uses = [];
  for (const f of await sources(src)) {
    if (f.pathname.endsWith('/lib/tint.ts')) continue;
    // Comments go, but their line breaks stay, so the numbers point home.
    const blank = (m) => m.replace(/[^\n]/g, '');
    const text = (await readFile(f, 'utf8')).replace(/\/\*[\s\S]*?\*\//g, blank).replace(/<!--[\s\S]*?-->/g, blank);
    const lines = stripComments(text).split('\n');
    lines.forEach((line, i) => { if (pattern.test(line)) uses.push(`${f.pathname.slice(src.pathname.length)}:${i + 1}`); });
  }
  assert.deepEqual(uses, [], 'use a --state-* or --fill-* token, or lib/palette.ts');
});
