// capture.mjs — Render the screenshots of manifest.json in headless Chrome.
//
// For each image, language and theme it restores the demo fleet from
// $DEMO_ROOT/pristine.tar, starts gitbox-server on the image's fleet state,
// serves the built frontend (cmd/gui/frontend/dist) with shim.js in front
// of it, runs the image's steps, draws its annotations and saves the PNG.
// It needs only Node and Chrome: the Chrome DevTools protocol goes over
// Node's own WebSocket, and pkg/rpc's framing is a few lines below.
//
// Usage (shots.sh runs it):
//   node capture.mjs --root DEMO_ROOT --server GITBOX_SERVER --out DIR
//                    [--only id,id] [--lang en|es] [--chrome PATH]

import { spawn, execFileSync } from 'node:child_process';
import { createServer } from 'node:http';
import { readFileSync, writeFileSync, mkdirSync, mkdtempSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, extname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';

const here = dirname(fileURLToPath(import.meta.url));
const repo = join(here, '../../..');
const opts = Object.fromEntries(process.argv.slice(2).reduce((acc, arg, i, all) => {
  if (arg.startsWith('--')) acc.push([arg.slice(2), all[i + 1]]);
  return acc;
}, []));
for (const key of ['root', 'server', 'out']) if (!opts[key]) fail(`--${key} is required`);
const chrome = opts.chrome || process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const dist = join(repo, 'cmd/gui/frontend/dist');
if (!existsSync(join(dist, 'index.html'))) fail(`${dist} is not built`);

function fail(message) {
  console.error(`capture: ${message}`);
  process.exit(1);
}

// --- Inputs ------------------------------------------------------------------

const manifest = JSON.parse(readFileSync(join(here, 'manifest.json'), 'utf8'));
const shim = readFileSync(join(here, 'shim.js'), 'utf8');

// The methods gitbox-server answers: servedMethods in cmd/gui/server.go.
const serverGo = readFileSync(join(repo, 'cmd/gui/server.go'), 'utf8');
const servedBlock = serverGo.match(/var servedMethods = \[\]string\{([^}]*)\}/);
if (!servedBlock) fail('servedMethods not found in cmd/gui/server.go');
const served = [...servedBlock[1].matchAll(/"(\w+)"/g)].map(m => m[1]);

// The UI catalogs, so a step names a label by its i18n key ("@key") and one
// manifest serves both languages.
const i18nTs = readFileSync(join(repo, 'cmd/gui/frontend/src/lib/i18n.ts'), 'utf8');
const catalogText = i18nTs.slice(i18nTs.indexOf('{', i18nTs.indexOf('const catalogs')), i18nTs.indexOf('\n};', i18nTs.indexOf('const catalogs')) + 2);
const catalogs = new Function(`return ${catalogText}`)();

function label(text, lang) {
  if (text && typeof text === 'object') return text[lang] ?? fail(`no ${lang} text in ${JSON.stringify(text)}`);
  if (typeof text !== 'string' || !text.startsWith('@')) return text;
  const value = catalogs[lang][text.slice(1)];
  if (value === undefined) fail(`no ${lang} label for ${text}`);
  return value;
}
// resolve turns a manifest target into what the page's finder takes.
function resolve(target, lang) {
  if (typeof target === 'string') return target.startsWith('@') ? { text: label(target, lang) } : { css: target };
  const out = { ...target };
  if (target.text !== undefined) out.text = label(target.text, lang);
  if (target.label !== undefined) out.label = label(target.label, lang);
  if (target.within !== undefined) out.within = resolve(target.within, lang);
  return out;
}

// --- gitbox-server over pkg/rpc ------------------------------------------------

const MAGIC = Buffer.from([0x00, 0xfe, 0x67, 0x62]);
function frame(value) {
  const body = Buffer.from(JSON.stringify(value));
  return Buffer.concat([Buffer.from(`Content-Length: ${body.length}\r\n\r\n`), body]);
}

class Server {
  constructor(state) {
    const home = join(opts.root, 'states', state);
    this.proc = spawn(opts.server, ['serve', '--stdio'], {
      stdio: ['pipe', 'pipe', 'pipe'],
      env: {
        PATH: process.env.PATH, HOME: join(home, 'home'), XDG_CONFIG_HOME: join(home, 'config'),
        GIT_CONFIG_GLOBAL: join(opts.root, 'gitconfig'), GIT_CONFIG_NOSYSTEM: '1',
        TZ: 'UTC', LC_ALL: 'C', LANG: 'C',
        // A version saved while capturing gets the page clock's date.
        GIT_AUTHOR_DATE: `@${manifest.clock} +0000`, GIT_COMMITTER_DATE: `@${manifest.clock} +0000`,
      },
    });
    this.log = [];
    this.proc.stderr.on('data', chunk => this.log.push(String(chunk)));
    this.buffer = Buffer.alloc(0);
    this.greeted = false;
    this.frames = 0;
    this.next = 1;
    this.pending = new Map();
    this.listeners = new Set();
    this.ready = new Promise((resolve, reject) => {
      this.onReady = resolve;
      this.proc.on('exit', code => reject(new Error(`gitbox-server exited (${code}): ${this.log.join('')}`)));
    });
    this.proc.stdout.on('data', chunk => this.read(chunk));
  }

  read(chunk) {
    this.buffer = Buffer.concat([this.buffer, chunk]);
    if (!this.greeted) {
      const at = this.buffer.indexOf(MAGIC);
      if (at < 0) return;
      this.buffer = this.buffer.subarray(at + MAGIC.length);
      this.greeted = true;
    }
    for (;;) {
      const end = this.buffer.indexOf('\r\n\r\n');
      if (end < 0) return;
      const length = Number(/Content-Length:\s*(\d+)/i.exec(this.buffer.subarray(0, end).toString())?.[1]);
      if (this.buffer.length < end + 4 + length) return;
      const body = JSON.parse(this.buffer.subarray(end + 4, end + 4 + length).toString());
      this.buffer = this.buffer.subarray(end + 4 + length);
      this.message(body);
    }
  }

  message(body) {
    this.frames++;
    if (this.frames === 1) { // the server's Hello: answer with its own build
      this.proc.stdin.write(frame({ version: body.version, commit: body.commit }));
      return;
    }
    if (this.frames === 2) { // the verdict
      if (!body.ok) throw new Error(`handshake refused: ${body.error}`);
      this.onReady();
      return;
    }
    if (body.method === 'event') {
      for (const listener of this.listeners) listener(body.params);
    } else if (body.id !== undefined && this.pending.has(body.id)) {
      this.pending.get(body.id)(body);
      this.pending.delete(body.id);
    }
  }

  call(method, args) {
    const id = this.next++;
    return new Promise(resolve => {
      this.pending.set(id, resolve);
      this.proc.stdin.write(frame({ jsonrpc: '2.0', id, method, params: args, meta: { requestId: `shots-${id}` } }));
    });
  }

  async stop() {
    this.proc.stdin.end();
    await Promise.race([new Promise(resolve => this.proc.on('exit', resolve)), sleep(5000)]);
    this.proc.kill();
  }
}

// --- Static files and the bridge ---------------------------------------------------

let current = null; // the Server of the image being captured
let inFlight = 0;
const streams = new Set();
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.woff2': 'font/woff2' };

const http = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  if (url.pathname === '/__rpc') {
    let body = '';
    for await (const chunk of req) body += chunk;
    const { method, args } = JSON.parse(body);
    inFlight++;
    const started = Date.now();
    try {
      const answer = await current.call(method, args);
      if (process.env.SHOTS_DEBUG) console.error(`    rpc ${method}(${JSON.stringify(args).slice(0, 120)}) ${Date.now() - started}ms${answer.error ? ' error ' + JSON.stringify(answer.error) : ''}`);
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(answer.error ? { error: answer.error } : { result: answer.result ?? null }));
    } finally {
      inFlight--;
    }
    return;
  }
  if (url.pathname === '/__events') {
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' });
    res.write(':\n\n');
    streams.add(res);
    req.on('close', () => streams.delete(res));
    return;
  }
  const file = join(dist, url.pathname === '/' ? 'index.html' : url.pathname);
  if (!file.startsWith(dist) || !existsSync(file)) {
    res.writeHead(404).end();
    return;
  }
  res.writeHead(200, { 'Content-Type': types[extname(file)] || 'application/octet-stream' });
  res.end(readFileSync(file));
});
await new Promise(resolve => http.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${http.address().port}`;

function relay(params) {
  if (process.env.SHOTS_DEBUG) console.error(`    event ${params.name}`);
  const data = `data: ${JSON.stringify({ name: params.name, payload: params.payload ?? [] })}\n\n`;
  for (const stream of streams) stream.write(data);
}

// --- Chrome over the DevTools protocol --------------------------------------------

const profile = mkdtempSync(join(tmpdir(), 'gitbox-shots-'));
const browser = spawn(chrome, [
  '--headless', '--disable-gpu', '--hide-scrollbars', '--force-color-profile=srgb',
  '--font-render-hinting=none', '--disable-lcd-text', '--remote-debugging-port=0',
  `--user-data-dir=${profile}`, '--no-first-run', '--no-default-browser-check',
  '--disable-extensions', '--disable-background-networking', '--disable-component-update',
  '--disable-sync', '--disable-features=Translate,OptimizationHints,MediaRouter',
  '--mute-audio', 'about:blank',
], { stdio: 'ignore' });
let devtools = '';
for (let i = 0; i < 100 && !devtools; i++) {
  await sleep(100);
  const file = join(profile, 'DevToolsActivePort');
  if (existsSync(file)) {
    const [port, path] = readFileSync(file, 'utf8').trim().split('\n');
    devtools = `ws://127.0.0.1:${port}${path}`;
  }
}
if (!devtools) fail(`Chrome did not start: ${chrome}`);
const socket = new WebSocket(devtools);
await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
let cdpId = 0;
const cdpPending = new Map();
socket.onmessage = message => {
  const data = JSON.parse(message.data);
  if (data.id && cdpPending.has(data.id)) {
    const { resolve, reject } = cdpPending.get(data.id);
    cdpPending.delete(data.id);
    if (data.error) reject(new Error(`${data.error.message} ${data.error.data ?? ''}`));
    else resolve(data.result);
  }
};
function cdp(method, params = {}, sessionId) {
  const id = ++cdpId;
  socket.send(JSON.stringify({ id, method, params, sessionId }));
  return new Promise((resolve, reject) => cdpPending.set(id, { resolve, reject }));
}

async function shutdown() {
  try { socket.close(); } catch { /* already closed */ }
  browser.kill();
  http.close();
  await sleep(300);
  rmSync(profile, { recursive: true, force: true });
}

// --- One image --------------------------------------------------------------

// The page side of the steps and annotations, injected once per page.
const pageTools = `
window.__findAll = (t) => {
  const scope = t.within ? window.__find(t.within) : document;
  if (!scope) return [];
  const norm = s => s.replace(/\\s+/g, ' ').trim();
  let list = [...scope.querySelectorAll(t.css || '*')];
  if (t.label !== undefined) list = list.filter(el => el.getAttribute('aria-label') === t.label || el.getAttribute('title') === t.label);
  if (t.text !== undefined) {
    const parts = t.text.split(/\\{\\w+\\}/).map(p => p.replace(/[.*+?^$()|[\\]\\\\]/g, '\\\\$&'));
    const body = parts.join('.*?');
    const re = new RegExp(t.match === 'contains' ? body : t.match === 'prefix' ? '^' + body : '^' + body + '$');
    list = list.filter(el => re.test(norm(el.textContent)) && el.getClientRects().length);
    list = list.filter(el => !list.some(other => other !== el && el.contains(other)));
  } else {
    list = list.filter(el => el.getClientRects().length);
  }
  return t.closest ? list.map(el => el.closest(t.closest)).filter(Boolean) : list;
};
window.__find = (t) => window.__findAll(t)[t.nth || 0] || null;
// all: true boxes every match together.
window.__box = (t) => {
  const els = t.all ? window.__findAll(t) : [window.__find(t)].filter(Boolean);
  if (!els.length) return null;
  const rs = els.map(el => el.getBoundingClientRect());
  const x = Math.min(...rs.map(r => r.left)), y = Math.min(...rs.map(r => r.top));
  return { x, y, w: Math.max(...rs.map(r => r.right)) - x, h: Math.max(...rs.map(r => r.bottom)) - y };
};
`;

async function capture(image, lang, theme) {
  const name = (image.out[lang] ?? image.out.en).replace('{theme}', theme === 'dark' ? '-dark' : '');
  execFileSync('tar', ['-xf', join(opts.root, 'pristine.tar'), '-C', opts.root]);
  const server = new Server(image.state);
  current = server;
  server.listeners.add(relay);
  await server.ready;

  const { browserContextId } = await cdp('Target.createBrowserContext', { disposeOnDetach: true });
  const { targetId } = await cdp('Target.createTarget', { url: 'about:blank', browserContextId });
  const { sessionId } = await cdp('Target.attachToTarget', { targetId, flatten: true });
  const page = (method, params) => cdp(method, params, sessionId);
  const evaluate = async (expression) => {
    const out = await page('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (out.exceptionDetails) throw new Error(`${image.id}: ${out.exceptionDetails.exception?.description ?? out.exceptionDetails.text}`);
    return out.result.value;
  };
  try {
    const [width, height] = image.size;
    await page('Page.enable');
    await page('Runtime.enable');
    await page('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 2, mobile: false });
    await page('Emulation.setTimezoneOverride', { timezoneId: 'UTC' });
    await page('Emulation.setLocaleOverride', { locale: lang === 'es' ? 'es-ES' : 'en-US' });
    await page('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }, { name: 'prefers-color-scheme', value: theme }] });
    const config = { lang, theme, layout: image.layout || 'split', clock: manifest.clock * 1000, served };
    await page('Page.addScriptToEvaluateOnNewDocument', { source: `window.__SHOTS__ = ${JSON.stringify(config)};\n${shim}\n${pageTools}` });
    await page('Page.navigate', { url: `${origin}/` });
    await idle(evaluate, image.id);
    // The launch fetch leaves a "Fetch finished" notice for a while; the
    // window as I find it a moment later has none.
    if (!image.keepNotices) {
      await evaluate(`document.querySelectorAll('.status-footer .status-btn').forEach(b => { if (b.textContent.trim() === '×') b.click(); })`);
      await idle(evaluate, image.id);
    }
    for (const step of image.steps || []) {
      await run(step, lang, page, evaluate, image.id);
      await idle(evaluate, image.id);
    }
    const state = await evaluate('window.__shots.state()');
    if (state.unexpected.length) throw new Error(`${image.id}: unexpected bindings ${state.unexpected.join(', ')}`);
    if (image.annotations) await annotate(image.annotations, lang, evaluate, image.id);
    const clip = image.clip ? await clipOf(image.clip, lang, evaluate, image.id, width, height) : undefined;
    const shot = await page('Page.captureScreenshot', { format: 'png', fromSurface: true, ...(clip ? { clip } : {}) });
    const file = join(opts.out, name);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, Buffer.from(shot.data, 'base64'));
    console.log(`  ${name}`);
  } catch (err) {
    // Keep what the page showed, to see why.
    const shot = await page('Page.captureScreenshot', { format: 'png' }).catch(() => null);
    if (shot) writeFileSync(join(opts.out, `FAILED-${name.replaceAll('/', '-')}`), Buffer.from(shot.data, 'base64'));
    throw err;
  } finally {
    await cdp('Target.closeTarget', { targetId }).catch(() => {});
    await cdp('Target.disposeBrowserContext', { browserContextId }).catch(() => {});
    for (const stream of streams) stream.end();
    streams.clear();
    await server.stop();
  }
}

// idle waits until no call is pending and the page has stayed the same for
// a while, twice in a row.
async function idle(evaluate, id) {
  let calm = 0;
  for (let i = 0; i < 300; i++) {
    await sleep(100);
    const state = await evaluate('window.__shots ? window.__shots.state() : { pending: 1, quiet: 0, unexpected: [] }');
    if (state.unexpected.length) throw new Error(`${id}: unexpected bindings ${state.unexpected.join(', ')}`);
    calm = state.pending === 0 && inFlight === 0 && state.quiet >= 800 ? calm + 1 : 0;
    if (calm >= 2) return;
  }
  throw new Error(`${id}: the page never settled`);
}

async function waitFor(target, evaluate, id) {
  for (let i = 0; i < 100; i++) {
    const box = await evaluate(`window.__box(${JSON.stringify(target)})`);
    if (box) return box;
    await sleep(100);
  }
  throw new Error(`${id}: nothing matches ${JSON.stringify(target)}`);
}

const keys = { Escape: 27, Enter: 13, Tab: 9, ArrowDown: 40, ArrowUp: 38 };
async function run(step, lang, page, evaluate, id) {
  if (step.click || step.contextmenu || step.dblclick) {
    const target = resolve(step.click ?? step.contextmenu ?? step.dblclick, lang);
    await waitFor(target, evaluate, id);
    await evaluate(`window.__find(${JSON.stringify(target)}).scrollIntoView({ block: 'nearest' })`);
    const box = await waitFor(target, evaluate, id);
    const x = box.x + box.w / 2, y = box.y + box.h / 2;
    const button = step.contextmenu ? 'right' : 'left';
    const clickCount = step.dblclick ? 2 : 1;
    await page('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
    await page('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button, clickCount });
    await page('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button, clickCount });
    // Park the pointer where nothing reacts to it.
    await page('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 1 });
  } else if (step.type !== undefined) {
    const target = resolve(step.into, lang);
    await waitFor(target, evaluate, id);
    await evaluate(`window.__find(${JSON.stringify(target)}).focus()`);
    await page('Input.insertText', { text: label(step.type, lang) });
  } else if (step.check) {
    const target = resolve(step.check, lang);
    await waitFor(target, evaluate, id);
    await evaluate(`(() => { const el = window.__find(${JSON.stringify(target)}); if (!el.checked) el.click(); })()`);
  } else if (step.select) {
    const target = resolve(step.select, lang);
    await waitFor(target, evaluate, id);
    await evaluate(`(() => { const el = window.__find(${JSON.stringify(target)}); el.value = ${JSON.stringify(step.value)}; el.dispatchEvent(new Event('change', { bubbles: true })); })()`);
  } else if (step.key) {
    const code = keys[step.key];
    await page('Input.dispatchKeyEvent', { type: 'keyDown', key: step.key, code: step.key, windowsVirtualKeyCode: code });
    await page('Input.dispatchKeyEvent', { type: 'keyUp', key: step.key, code: step.key, windowsVirtualKeyCode: code });
  } else if (step.wait) {
    await waitFor(resolve(step.wait, lang), evaluate, id);
  } else if (step.scroll) {
    const target = resolve(step.scroll, lang);
    await waitFor(target, evaluate, id);
    await evaluate(`window.__find(${JSON.stringify(target)}).scrollIntoView({ block: ${JSON.stringify(step.block || 'start')} })`);
  } else if (step.eval) {
    await evaluate(step.eval);
  } else {
    throw new Error(`${id}: unknown step ${JSON.stringify(step)}`);
  }
}

async function clipOf(clip, lang, evaluate, id, width, height) {
  const box = await waitFor(resolve(clip.target, lang), evaluate, id);
  const pad = clip.pad ?? 0;
  const x = Math.max(0, Math.floor(box.x - pad)), y = Math.max(0, Math.floor(box.y - pad));
  const right = Math.min(width, Math.ceil(box.x + box.w + pad)), bottom = Math.min(height, Math.ceil(box.y + box.h + pad));
  return { x, y, width: right - x, height: bottom - y, scale: 1 };
}

// annotate draws, over the page, an orange box around each target and a
// numbered badge beside it, in the style of the existing annotated images.
async function annotate(list, lang, evaluate, id) {
  const marks = [];
  for (const [i, mark] of list.entries()) {
    const box = await waitFor(resolve(mark.target, lang), evaluate, id);
    marks.push({ ...box, n: mark.n ?? i + 1, text: mark.label === undefined ? null : label(mark.label, lang), side: mark.side || 'left', pad: mark.pad ?? 4, box: mark.box !== false });
  }
  await evaluate(`(() => {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('width', innerWidth); svg.setAttribute('height', innerHeight);
    svg.style.cssText = 'position:fixed;inset:0;z-index:2147483647;pointer-events:none';
    const add = (tag, attrs, parent = svg) => { const el = document.createElementNS(ns, tag); for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v); parent.append(el); return el; };
    document.body.append(svg);
    for (const m of ${JSON.stringify(marks)}) {
      const x = m.x - m.pad, y = m.y - m.pad, w = m.w + 2 * m.pad, h = m.h + 2 * m.pad;
      if (m.box) {
        add('rect', { x, y, width: w, height: h, rx: 7, fill: 'none', stroke: 'rgba(245,158,11,0.28)', 'stroke-width': 7 });
        add('rect', { x, y, width: w, height: h, rx: 7, fill: 'none', stroke: '#f59e0b', 'stroke-width': 2.5 });
      }
      // A badge is a numbered circle, or a pill when the mark has a label.
      const t = add('text', { 'text-anchor': 'middle', fill: '#ffffff', 'font-size': 14, 'font-weight': 700, 'font-family': 'BlinkMacSystemFont, -apple-system, sans-serif' });
      t.textContent = m.text ?? String(m.n);
      const r = 13, half = m.text ? t.getComputedTextLength() / 2 + 12 : r, gap = half + 6, vgap = r + 6;
      const at = { left: [x - gap, y + h / 2], right: [x + w + gap, y + h / 2], top: [x + w / 2, y - vgap], bottom: [x + w / 2, y + h + vgap],
                   'top-left': [x - 4, y - 4], 'top-right': [x + w + 4, y - 4], 'bottom-left': [x - 4, y + h + 4], 'bottom-right': [x + w + 4, y + h + 4] }[m.side];
      const cx = Math.min(innerWidth - half - 3, Math.max(half + 3, at[0])), cy = Math.min(innerHeight - r - 3, Math.max(r + 3, at[1]));
      add('rect', { x: cx - half - 3, y: cy - r - 3, width: 2 * half + 6, height: 2 * r + 6, rx: r + 3, fill: 'rgba(245,158,11,0.28)' });
      add('rect', { x: cx - half, y: cy - r, width: 2 * half, height: 2 * r, rx: r, fill: '#1e293b', stroke: '#f59e0b', 'stroke-width': 2.5 });
      t.setAttribute('x', cx); t.setAttribute('y', cy + 5);
      svg.append(t);
    }
  })()`);
}

// --- Main ---------------------------------------------------------------------

const only = opts.only ? new Set(opts.only.split(',')) : null;
const langs = opts.lang ? [opts.lang] : ['en', 'es'];
const failures = [];
try {
  for (const image of manifest.images) {
    if (only && !only.has(image.id)) continue;
    for (const lang of langs) {
      if (!(image.languages || ['en', 'es']).includes(lang)) continue;
      for (const theme of image.themes || ['light']) {
        try {
          await capture(image, lang, theme);
        } catch (err) {
          failures.push(`${image.id} ${lang} ${theme}: ${err.message}`);
          console.error(`  FAILED ${image.id} ${lang} ${theme}: ${err.message}`);
        }
      }
    }
  }
} finally {
  await shutdown();
}
if (failures.length) console.error(`capture: ${failures.length} image(s) failed`);
process.exit(failures.length ? 1 : 0);
