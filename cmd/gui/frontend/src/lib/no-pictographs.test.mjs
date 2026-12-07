import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

// Every small picture the app shows (icon, emoji, status mark) is an SVG
// from assets/svg/ui/ drawn through UIIcon (#619): a symbol character
// depends on the fonts the OS has, and a Linux desktop without an emoji font
// draws empty boxes. This guard fails on any character in the frontend's
// sources that is not ASCII, a letter (accents and ñ included) or one of the
// typographic characters below, written literally, as an HTML entity or as
// a JavaScript escape. Comments are skipped.

// Typography that stays text, and why. Each one is in the base fonts of
// Windows, macOS and Linux (WGL4 / Latin-1) or shows only on macOS.
export const ALLOWED = new Map([
  [' ', 'no-break space'],
  [' ', 'thin space'],
  ['…', 'ellipsis in running text'],
  ['·', 'middle dot separator in running text'],
  ['—', 'em dash in running text'],
  ['–', 'en dash in running text'],
  ['‘', 'quotation mark'],
  ['’', 'apostrophe and quotation mark'],
  ['“', 'quotation mark'],
  ['”', 'quotation mark'],
  ['«', 'Spanish quotation mark'],
  ['»', 'Spanish quotation mark'],
  ['¿', 'Spanish question mark'],
  ['¡', 'Spanish exclamation mark'],
  ['°', 'degree sign'],
  ['×', 'multiplication sign in prose and sizes'],
  ['−', 'minus sign in diff counts (+12 −3)'],
  ['→', 'arrow in prose and native tooltips (Settings → Privacy, old → new)'],
  ['›', 'breadcrumb separator (Preferences › Terminals)'],
  ['⌘', 'macOS shortcut label, shown only on macOS'],
  ['⌥', 'macOS shortcut label, shown only on macOS'],
  ['↩', 'macOS shortcut label, shown only on macOS'],
]);

const SRC = fileURLToPath(new URL('../', import.meta.url));
const EXTENSIONS = /\.(svelte|ts|css)$/;

function sources(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return entry.name === 'testing' ? [] : sources(path);
    return EXTENSIONS.test(entry.name) && !entry.name.endsWith('.d.ts') ? [path] : [];
  });
}

// Blanks comments but keeps line breaks, so line numbers still match.
function stripComments(text) {
  const blank = (m) => m.replace(/[^\n]/g, ' ');
  return text
    .replace(/<!--[\s\S]*?-->/g, blank)
    .replace(/\/\*[\s\S]*?\*\//g, blank)
    .replace(/(^|[^:\\'"`])\/\/[^\n]*/g, (m, lead) => lead + blank(m.slice(lead.length)));
}

function allowed(ch) {
  return ch.codePointAt(0) < 0x80 || /^[\p{L}\p{M}]$/u.test(ch) || ALLOWED.has(ch);
}

// Every disallowed character of one source text, literal or encoded.
export function findPictographs(text) {
  const found = [];
  stripComments(text).split('\n').forEach((line, i) => {
    const add = (ch, as) => { if (!allowed(ch)) found.push({ line: i + 1, ch, as }); };
    for (const ch of line) add(ch, ch);
    for (const m of line.matchAll(/&#(x[0-9a-f]+|\d+);/gi)) {
      const code = m[1][0].toLowerCase() === 'x' ? parseInt(m[1].slice(1), 16) : parseInt(m[1], 10);
      add(String.fromCodePoint(code), m[0]);
    }
    for (const m of line.matchAll(/\\u\{([0-9a-f]+)\}|\\u([0-9a-f]{4})/gi)) {
      add(String.fromCodePoint(parseInt(m[1] ?? m[2], 16)), m[0]);
    }
  });
  return found;
}

const hex = (ch) => `U+${ch.codePointAt(0).toString(16).toUpperCase().padStart(4, '0')}`;

test('the scanner flags emoji, dingbats and shapes however they are written, and lets typography through', () => {
  const bad = [
    '<button>✕</button>', '<span>&#10005;</span>', "const x = '\\u2715';", "const y = '\\u{1F441}';",
    '<th>\u{1F441}</th>', "{ clean: '●' }", "'⚠ Looks like'", '.x::before { content: "✓"; }',
  ];
  for (const text of bad) assert.equal(findPictographs(text).length, 1, text);
  const good = [
    'Configuración de la cuenta…', 'main · 3 new', '¿Seguro?', 'System Settings → Privacy',
    'Preferences › Terminals', '⌘B', '+12 −3', "// a comment with ✕ and \u{1F441}", '<!-- ⚡ -->',
    '/* ● */', "const url = 'https://example.com/á';", '&#39;quoted&#39;',
  ];
  for (const text of good) assert.deepEqual(findPictographs(text), [], text);
});

test('no source draws a picture with a character: icons, emoji and status marks are SVGs (#619)', () => {
  const files = sources(SRC);
  assert.ok(files.length > 100, `found ${files.length} sources`);
  const problems = files.flatMap((file) => findPictographs(readFileSync(file, 'utf8'))
    .map(({ line, ch, as }) => `${relative(SRC, file).replaceAll('\\', '/')}:${line} ${as} (${hex(ch)}): use a UI icon (assets/svg/ui/, lib/UIIcon.svelte) or add typography to ALLOWED with a reason`));
  assert.deepEqual(problems, []);
});
