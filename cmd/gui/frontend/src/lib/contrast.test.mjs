// Text reads crisp in both themes (#580): the primary text tokens reach
// 7:1 against the window's base, card and hover backgrounds, and the
// secondary and muted ones 4.5:1 (WCAG 2 contrast). Dim is for lines,
// glyphs and disabled controls, so it is not held to a text ratio.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFile } from 'node:fs/promises';

const css = await readFile(new URL('../style.css', import.meta.url), 'utf8');

// tokens reads the custom properties of one theme block of style.css.
function tokens(theme) {
  const block = css.match(new RegExp(`\\[data-theme="${theme}"\\]\\s*\\{([\\s\\S]*?)\\n\\}`));
  assert.ok(block, `style.css has the ${theme} theme block`);
  const out = {};
  for (const [, name, value] of block[1].matchAll(/(--[\w-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) out[name] = value;
  return out;
}

const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

test('the contrast formula matches the WCAG reference values', () => {
  assert.equal(Math.round(ratio('#000000', '#ffffff') * 10) / 10, 21);
  assert.equal(ratio('#777777', '#777777'), 1);
  assert.ok(Math.abs(ratio('#767676', '#ffffff') - 4.54) < 0.01, 'the classic AA grey on white');
});

const BACKGROUNDS = ['--bg-base', '--bg-card', '--bg-hover'];
const NEEDS = { '--text-primary': 7, '--text-repo': 7, '--text-secondary': 4.5, '--text-muted': 4.5 };

for (const theme of ['dark', 'light']) {
  test(`text tokens keep their contrast in the ${theme} theme`, () => {
    const t = tokens(theme);
    const short = [];
    for (const [text, need] of Object.entries(NEEDS)) {
      for (const bg of BACKGROUNDS) {
        assert.ok(t[text] && t[bg], `${theme} defines ${text} and ${bg}`);
        const r = ratio(t[text], t[bg]);
        if (r < need) short.push(`${text} on ${bg}: ${r.toFixed(2)} < ${need}`);
      }
    }
    assert.deepEqual(short, []);
  });
}

// The faded look came from forced grayscale smoothing, which thins every
// glyph on macOS; the platform's own rendering stays.
test('no stylesheet forces grayscale font smoothing', () => {
  assert.ok(/-webkit-font-smoothing:\s*antialiased/.test('a { -webkit-font-smoothing: antialiased; }'), 'the pattern finds a use');
  assert.doesNotMatch(css.replace(/\/\*[\s\S]*?\*\//g, ''), /-webkit-font-smoothing:\s*antialiased/);
});
