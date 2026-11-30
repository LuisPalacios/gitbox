import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile, readdir } from 'node:fs/promises';
import ts from 'typescript';

const source = await readFile(new URL('./tint.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
const tint = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

const themes = ['dark', 'light'];

test('the presets are the ones Go and the schema accept, blue first', async () => {
  const prefs = await readFile(new URL('../../../../../pkg/config/prefs.go', import.meta.url), 'utf8');
  const goList = prefs.match(/RemoteTintPresets = \[\]string\{([^}]*)\}/)[1].match(/#[0-9a-f]{6}/g);
  const schema = JSON.parse(await readFile(new URL('../../../../../json/gitbox.schema.json', import.meta.url), 'utf8'));
  const schemaList = schema.properties.global.properties.remote_tint.enum;
  const ours = tint.TINT_PRESETS.map((p) => p.color);
  assert.deepEqual(ours, goList);
  assert.deepEqual(ours, schemaList);
  assert.equal(tint.DEFAULT_TINT, '#3b82f6');
});

test('the theme tokens the tint starts from match style.css', async () => {
  const css = await readFile(new URL('../style.css', import.meta.url), 'utf8');
  const names = { base: '--bg-base', card: '--bg-card', border: '--border', primary: '--text-primary', secondary: '--text-secondary', muted: '--text-muted', dim: '--text-dim' };
  for (const theme of themes) {
    const block = css.match(new RegExp(`\\[data-theme="${theme}"\\] \\{([^}]*)\\}`))[1];
    for (const [key, varName] of Object.entries(names)) {
      const value = block.match(new RegExp(`${varName}: (#[0-9a-fA-F]{6})`))[1].toLowerCase();
      assert.equal(tint.THEME_TOKENS[theme][key], value, `${theme} ${varName}`);
    }
  }
});

test('every preset tints the sidebar and keeps its text readable in both themes', () => {
  for (const theme of themes) {
    const tk = tint.THEME_TOKENS[theme];
    for (const { color } of tint.TINT_PRESETS) {
      const s = tint.tintSurfaces(color, theme);
      const where = `${color} in ${theme}`;
      assert.notEqual(s.side, tk.card, `${where}: the sidebar shows the tint`);
      assert.notEqual(s.border, tk.border, `${where}: the sidebar's border shows the tint`);
      // Text and icons: primary, secondary (nav labels) and muted (icons,
      // counts and the second lines) keep 4.5:1.
      for (const fg of ['primary', 'secondary', 'muted']) {
        const c = tint.contrast(s[fg], s.side);
        assert.ok(c >= 4.5, `${where}: ${fg} ${s[fg]} on ${s.side} is ${c.toFixed(2)}:1`);
      }
      // The section labels were under 4.5:1 untinted; they never get worse.
      const before = Math.min(tint.contrast(tk.dim, tk.base), tint.contrast(tk.dim, tk.card));
      assert.ok(tint.contrast(s.dim, s.side) >= before - 1e-9, `${where}: dim lost contrast`);
      // The tint stays subtle: the sidebar moves little.
      assert.ok(tint.contrast(s.side, tk.card) < 1.25, `${where}: sidebar tint too strong`);
    }
  }
});

// The band over the content, the selected tab and the alias badge make a
// remote window stand out (#338, #474): a solid shade of the color whose
// text reads at 4.5:1.
const SOLID = {
  light: {
    '#3b82f6': ['#3472d8', '#ffffff'], '#14b8a6': ['#0e8478', '#ffffff'], '#8b5cf6': ['#8558ec', '#ffffff'],
    '#f59e0b': ['#f59e0b', '#0b0b0f'], '#f43f5e': ['#d73753', '#ffffff'], '#22c55e': ['#22c55e', '#0b0b0f'],
  },
  dark: {
    '#3b82f6': ['#3573da', '#ffffff'], '#14b8a6': ['#118579', '#ffffff'], '#8b5cf6': ['#8659ed', '#ffffff'],
    '#f59e0b': ['#a26a0b', '#ffffff'], '#f43f5e': ['#d83954', '#ffffff'], '#22c55e': ['#1a8743', '#ffffff'],
  },
};

test('every preset gets a readable solid band, selected tab and badge in both themes', () => {
  for (const theme of themes) {
    for (const { color } of tint.TINT_PRESETS) {
      const s = tint.tintSurfaces(color, theme);
      const where = `${color} in ${theme}`;
      assert.deepEqual([s.chipBg, s.chipFg], SOLID[theme][color], `${where}: badge shade`);
      for (const fg of ['chipFg', 'chipFg2']) {
        const c = tint.contrast(s[fg], s.chipBg);
        assert.ok(c >= 4.5, `${where}: ${fg} ${s[fg]} on ${s.chipBg} is ${c.toFixed(2)}:1`);
      }
      // The second text (system, chevron) is never louder than the alias; on
      // a badge already near 4.5:1 it can only equal it.
      assert.ok(tint.contrast(s.chipFg2, s.chipBg) <= tint.contrast(s.chipFg, s.chipBg) + 1e-9, `${where}: second text louder`);
      assert.notEqual(s.chipHover, s.chipBg, `${where}: the badge shows its hover`);
      assert.deepEqual(tint.solid(color, theme), { bg: s.chipBg, fg: s.chipFg, fg2: s.chipFg2 });
    }
  }
});

test('the tint is published as kebab-case CSS variables', () => {
  assert.equal(tint.tintVar('side'), '--tint-side');
  assert.equal(tint.tintVar('chipBg'), '--tint-chip-bg');
  assert.equal(tint.tintVar('chipFg2'), '--tint-chip-fg2');
});

test('the mix and the contrast follow their definitions', () => {
  assert.equal(tint.mix('#000000', '#ffffff', 0.5), '#808080');
  assert.equal(tint.mix('#18181b', '#3b82f6', 0), '#18181b');
  assert.equal(tint.contrast('#000000', '#ffffff').toFixed(1), '21.0');
  assert.equal(tint.contrast('#ffffff', '#ffffff'), 1);
});

test('a saved value reads as its preset, anything else as blue', () => {
  assert.equal(tint.tintOf(' #8B5CF6 '), '#8b5cf6');
  for (const v of ['', null, undefined, '#123456', 'red']) assert.equal(tint.tintOf(v), '#3b82f6');
});

// The window draws the band and the selected tab with --session-band, the
// sidebar with --tint-side and --tint-border (style.css), and the Remote
// hosts window previews the same surfaces (#487).
test('the band, the selected tab and the sidebar take the surfaces the preview draws', async () => {
  const css = await readFile(new URL('../style.css', import.meta.url), 'utf8');
  assert.match(css, /html\[data-remote-tint\] \{ --session-band: var\(--tint-chip-bg\); --session-band-fg: var\(--tint-chip-fg\); \}/);
  assert.match(css, /html\[data-remote-tint\] \.side \{ background: var\(--tint-side\); border-right-color: var\(--tint-border\); \}/);
  const win = await readFile(new URL('./components/RemoteHostsWindow.svelte', import.meta.url), 'utf8');
  assert.match(win, /--pv-band: \{preview\.chipBg\}; --pv-band-fg: \{preview\.chipFg\}; --pv-side: \{preview\.side\}; --pv-border: \{preview\.border\}/);
});

// Every --tint-* color applyTint publishes is drawn somewhere, and every
// one the window draws is published, so a dead color (the old top bar and
// stripe) cannot come back and a drawn one cannot go missing.
async function sources(dir) {
  const out = [];
  for (const e of await readdir(dir, { withFileTypes: true })) {
    if (e.isDirectory()) {
      if (e.name !== 'node_modules' && e.name !== 'dist') out.push(...(await sources(new URL(`${e.name}/`, dir))));
    } else if (/\.(svelte|css|ts)$/.test(e.name) && !/\.test\./.test(e.name)) {
      out.push(new URL(e.name, dir));
    }
  }
  return out;
}

test('applyTint publishes exactly the --tint-* colors the window draws', async () => {
  const drawn = new Set();
  for (const file of await sources(new URL('../', import.meta.url))) {
    for (const m of (await readFile(file, 'utf8')).matchAll(/var\((--tint-[a-z0-9-]+)\)/g)) drawn.add(m[1]);
  }
  const published = new Set();
  const root = { dataset: {}, style: { setProperty: (k) => published.add(k), removeProperty: () => {} } };
  tint.applyTint(root, '#8b5cf6', 'dark');
  assert.ok(drawn.size > 0, 'the scan finds the drawn colors');
  for (const v of published) assert.ok(drawn.has(v), `${v} is published but nothing draws it`);
  for (const v of drawn) assert.ok(published.has(v), `${v} is drawn but applyTint never publishes it`);
});
