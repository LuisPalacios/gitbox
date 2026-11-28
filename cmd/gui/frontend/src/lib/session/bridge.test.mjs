import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import ts from 'typescript'
import { build } from 'vite'

// Calls per session (#382): the default session keeps the process's own
// bindings, any other runs its session methods through SessionCall, the
// shared bridge follows the active session when a call is issued, and each
// session's guard follows its own capabilities. The bridge is bundled with
// vite like the controller tests; each test imports its own copy over a
// fake Wails App object. No host, no account, no token.
const root = fileURLToPath(new URL('../../../', import.meta.url))
const lib = fileURLToPath(new URL('../', import.meta.url))
const scratch = await mkdtemp(join(root, 'node_modules', '.bridge-test-'))
after(() => rm(scratch, { recursive: true, force: true }))
const entry = join(scratch, 'entry.ts')
await writeFile(entry, [
  `export { bridge, bridgeFor } from ${JSON.stringify(join(lib, 'bridge.ts'))}`,
  `export * as shared from ${JSON.stringify(join(lib, 'stores.ts'))}`,
  `export { activeSession, defaultBundle } from ${JSON.stringify(join(lib, 'session/active.ts'))}`,
  `export { createStoreBundle } from ${JSON.stringify(join(lib, 'session/bundle.ts'))}`,
  `export { createSessionController } from ${JSON.stringify(join(lib, 'session/controller.ts'))}`,
  `export { REMOTE_CAPABILITIES, ReadOnlyError, WindowError } from ${JSON.stringify(join(lib, 'readonly.ts'))}`,
  `export { get } from 'svelte/store'`,
].join('\n'))
const bundle = await build({
  configFile: false, root, logLevel: 'error',
  build: { write: false, minify: false, lib: { entry, formats: ['es'] }, rolldownOptions: { output: { codeSplitting: false } } },
})
const { output } = Array.isArray(bundle) ? bundle[0] : bundle
const bundled = join(scratch, 'bridge.mjs')
await writeFile(bundled, output.find(file => file.type === 'chunk').code)
let cases = 0
const load = () => import(`${pathToFileURL(bundled).href}?case=${++cases}`)

// wails stands in for window.go.main.App: every binding records its call
// and answers from answers, SessionCall included.
function wails(t, answers = {}) {
  const calls = []
  const app = new Proxy({}, {
    get(_target, name) {
      return async (...args) => {
        calls.push([name, ...args])
        const answer = answers[name]
        if (!answer) throw new Error(`unexpected Wails call ${String(name)}`)
        return answer(...args)
      }
    },
  })
  const prior = Object.getOwnPropertyDescriptor(globalThis, 'window')
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { go: { main: { App: app } } } })
  t.after(() => {
    if (prior) Object.defineProperty(globalThis, 'window', prior)
    else delete globalThis.window
  })
  return calls
}

function deferred() {
  let resolve
  const promise = new Promise((r) => { resolve = r })
  return { promise, resolve }
}

const config = (label) => ({ version: 5, revision: 1, global: { roots: [`/${label}`] }, accounts: {}, sources: {} })

test('the default session calls its own bindings and another one calls SessionCall', async (t) => {
  const m = await load()
  const calls = wails(t, {
    GetConfig: async () => config('default'),
    GetLanguage: async () => 'es',
    SessionCall: async (_id, method) => (method === 'GetConfig' ? config('B') : undefined),
  })
  const other = m.createStoreBundle('remote:b')

  assert.deepEqual(await m.bridgeFor(m.defaultBundle).getConfig(), config('default'))
  assert.deepEqual(await m.bridgeFor(other).getConfig(), config('B'))
  await m.bridgeFor(other).pullRepo('fixture', 'example/one')
  // A binding of the window's process stays one, whichever session asks.
  assert.equal(await m.bridgeFor(other).getLanguage(), 'es')
  assert.deepEqual(calls, [
    ['GetConfig'],
    ['SessionCall', 'remote:b', 'GetConfig', []],
    ['SessionCall', 'remote:b', 'PullRepo', ['fixture', 'example/one']],
    ['GetLanguage'],
  ])
  assert.equal(m.bridgeFor(other), m.bridgeFor(other), 'one bridge per session')
})

test('the shared bridge runs a call on the session active when it is issued', async (t) => {
  const m = await load()
  const calls = wails(t, { GetConfig: async () => config('default'), SessionCall: async () => config('B') })
  const other = m.createStoreBundle('remote:b')

  m.activeSession.set(other)
  assert.deepEqual(await m.bridge.getConfig(), config('B'))
  m.activeSession.set(m.defaultBundle)
  assert.deepEqual(await m.bridge.getConfig(), config('default'))
  assert.deepEqual(calls, [['SessionCall', 'remote:b', 'GetConfig', []], ['GetConfig']])
})

// The acceptance case: a call starts on session A, the window switches to B
// before it ends, and its result lands in A's bundle only.
test('a call on session A that ends after the switch to B lands in A', async (t) => {
  const m = await load()
  const snapshot = deferred()
  const calls = wails(t, {
    SessionCall: async (id, method) => {
      if (method === 'ReloadConfig') return config(id)
      if (method === 'GetStartupSnapshot') return snapshot.promise
      throw new Error(`unexpected ${method}`)
    },
  })
  const a = m.createStoreBundle('remote:a')
  const b = m.createStoreBundle('remote:b')
  const host = { simple: () => false, applySnapshot() {}, applyReload() {}, async startupChecks() {}, askWorkspaceChoices() {}, markRemote() {}, refreshDetail() {}, discoverDone() {}, quit() {} }
  const controller = m.createSessionController({ bridge: m.bridgeFor(a), subscribe: () => () => {}, host, stores: a })
  m.activeSession.set(a)

  const reload = controller.reloadConfigFromDisk()
  // A shell action captures the bridge of its session before it awaits.
  const api = m.bridgeFor(m.get(m.activeSession))
  const own = api.getConfig === m.bridgeFor(a).getConfig
  await new Promise((resolve) => setTimeout(resolve, 0))
  m.activeSession.set(b)
  snapshot.resolve({ config: config('A'), nesting: {}, credentialFindings: [], configPath: '/A/gitbox.json', eventWatermark: 0 })
  await reload

  assert.ok(own, 'the captured bridge is session A\'s')
  assert.deepEqual(m.get(a.configStore), config('A'), 'the result is in A\'s bundle')
  assert.equal(m.get(b.configStore), null, 'B never sees it')
  assert.equal(m.get(m.shared.configStore), null, 'the window shows B')
  assert.deepEqual(calls.map(([, id, method]) => [id, method]), [['remote:a', 'ReloadConfig'], ['remote:a', 'GetStartupSnapshot']])
})

test('each session refuses what its own capabilities do not offer', async (t) => {
  const m = await load()
  const calls = wails(t, { OpenInExplorer: async () => {}, SetAutostart: async () => {} })
  const remote = m.createStoreBundle('remote:b')
  remote.capabilities.set(m.REMOTE_CAPABILITIES)

  await assert.rejects(m.bridgeFor(remote).openInExplorer('/fixture'), m.ReadOnlyError)
  await m.bridgeFor(m.defaultBundle).openInExplorer('/fixture')
  m.activeSession.set(remote)
  await assert.rejects(m.bridge.setAutostart(true), m.ReadOnlyError)
  assert.equal(m.get(m.shared.blocked)('setAutostart'), true, 'controls of the remote session show dimmed')
  m.activeSession.set(m.defaultBundle)
  await m.bridge.setAutostart(true)
  assert.equal(m.get(m.shared.blocked)('setAutostart'), false)
  assert.deepEqual(calls, [['OpenInExplorer', '/fixture'], ['SetAutostart', true]])
})

test('a session failure is decoded for that session and noticed there', async (t) => {
  const m = await load()
  const changed = JSON.stringify({ message: 'the config changed on the host', code: 'config.changed', hint: 'error.config.changed' })
  wails(t, { SessionCall: async () => { throw new Error(changed) } })
  const remote = m.createStoreBundle('remote:b')

  await assert.rejects(m.bridgeFor(remote).addRoot('/fixture'), (e) => e instanceof m.WindowError && e.code === 'config.changed')
  assert.equal(m.get(remote.notices).length, 1, 'the notice is the session\'s')
  assert.equal(m.get(m.defaultBundle.notices).length, 0, 'the active session has none')
})

// SESSION_METHODS are exactly the REMOTE and MIXED rows of methodClass
// that are Wails bindings, the methods SessionCall accepts.
test('the session methods are the dispatched bindings', async () => {
  const source = await readFile(new URL('./methods.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } })
  const { SESSION_METHODS } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  const classification = await readFile(new URL('../../../../classification.go', import.meta.url), 'utf8')
  const bindings = await readFile(new URL('../../../wailsjs/go/main/App.d.ts', import.meta.url), 'utf8')
  const exported = new Set([...bindings.matchAll(/^export function (\w+)\(/gm)].map((match) => match[1]))
  const dispatched = [...classification.matchAll(/^\t"(\w+)":\s+\{class(Remote|Mixed),/gm)].map((match) => match[1])
  assert.ok(dispatched.length > 100 && exported.size > 150, `classification or bindings not parsed: ${dispatched.length}, ${exported.size}`)
  assert.ok(!SESSION_METHODS.includes('SessionCall') && !SESSION_METHODS.includes('GetLanguage'), 'a LOCAL binding is not dispatched')
  assert.deepEqual([...SESSION_METHODS].sort(), dispatched.filter((name) => exported.has(name)).sort())
})

// SESSION_WINDOW_METHODS are the LOCAL bindings Go's SessionCall also runs
// on a session (sessionWindowMethods, #386), and no session method.
test('the session window methods are the LOCAL bindings Go dispatches per session', async () => {
  const source = await readFile(new URL('./methods.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } })
  const { SESSION_METHODS, SESSION_WINDOW_METHODS } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  const dispatch = await readFile(new URL('../../../../session_dispatch.go', import.meta.url), 'utf8')
  const classification = await readFile(new URL('../../../../classification.go', import.meta.url), 'utf8')
  const row = dispatch.match(/^var sessionWindowMethods = map\[string\]bool\{(.*)\}$/m)
  assert.ok(row, 'sessionWindowMethods not found in session_dispatch.go')
  const goNames = [...row[1].matchAll(/"(\w+)": true/g)].map((match) => match[1])
  assert.deepEqual([...SESSION_WINDOW_METHODS].sort(), goNames.sort())
  for (const name of SESSION_WINDOW_METHODS) {
    assert.match(classification, new RegExp(`^\\t"${name}":\\s+\\{classLocal,`, 'm'), `${name} is a LOCAL binding`)
    assert.ok(!SESSION_METHODS.includes(name), `${name} is not a session method`)
  }
})
