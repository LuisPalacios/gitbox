import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// The tabs of the main window (#386, #387, #389): the registry opens each
// session on its own store bundle, keeps Go's active session on the tab on
// screen, keeps a closed tab's bundle while Go keeps its session, and
// forgets one Go closed for good. The registry and the real bridge and
// controller are bundled with vite, as in bridge.test.mjs, over a fake
// Wails App object. No host, no account, no token.
const root = fileURLToPath(new URL('../../../', import.meta.url))
const lib = fileURLToPath(new URL('../', import.meta.url))
const scratch = await mkdtemp(join(root, 'node_modules', '.registry-test-'))
after(() => rm(scratch, { recursive: true, force: true }))
const entry = join(scratch, 'entry.ts')
await writeFile(entry, [
  `export { bridgeFor } from ${JSON.stringify(join(lib, 'bridge.ts'))}`,
  `export { createSessionSubscriptions } from ${JSON.stringify(join(lib, 'events.ts'))}`,
  `export { activeSession, defaultBundle } from ${JSON.stringify(join(lib, 'session/active.ts'))}`,
  `export { createSessionController } from ${JSON.stringify(join(lib, 'session/controller.ts'))}`,
  `export { createSessionRegistry } from ${JSON.stringify(join(lib, 'session/registry.ts'))}`,
  `export { REMOTE_CAPABILITIES } from ${JSON.stringify(join(lib, 'readonly.ts'))}`,
  `export { get } from 'svelte/store'`,
].join('\n'))
const bundle = await build({
  configFile: false, root, logLevel: 'error',
  build: { write: false, minify: false, lib: { entry, formats: ['es'] }, rolldownOptions: { output: { codeSplitting: false } } },
})
const { output } = Array.isArray(bundle) ? bundle[0] : bundle
const bundled = join(scratch, 'registry.mjs')
await writeFile(bundled, output.find(file => file.type === 'chunk').code)
let cases = 0
const load = () => import(`${pathToFileURL(bundled).href}?case=${++cases}`)

// goSessions stands in for the session bindings of the main window: the
// local default session, the remotes it opens, their
// closed tabs, and the session Go treats as active.
function goSessions(m) {
  const list = [{ id: 'local', kind: 'local', state: 'connected', capabilities: {} }]
  const calls = []
  let active = 'local'
  const go = {
    async listSessions() { calls.push(['ListSessions']); return list.map((s) => ({ ...s })) },
    async openSession(id) {
      calls.push(['OpenSession', id])
      let s = list.find((x) => x.id === id)
      if (!s) {
        s = { id, kind: 'remote', alias: id.slice('remote:'.length), state: 'connecting', capabilities: m.REMOTE_CAPABILITIES }
        list.push(s)
      }
      delete s.closed
      active = id
      return { ...s }
    },
    async closeSession(id) {
      calls.push(['CloseSession', id])
      const s = list.find((x) => x.id === id)
      if (s) s.closed = true
      if (active === id) active = 'local'
    },
    async endSession(id) {
      calls.push(['EndSession', id])
      const at = list.findIndex((x) => x.id === id)
      if (at > 0) list.splice(at, 1)
      if (active === id) active = 'local'
    },
  }
  // end closes the session id for good, as an expired tab or an eviction does.
  const end = (id) => list.splice(list.findIndex((s) => s.id === id), 1)
  // hold opens the session id in Go without showing it, as the reopening
  // of the last quit's hosts does (#523).
  const hold = (id, extra = {}) => list.push({ id, kind: 'remote', alias: id.slice('remote:'.length), state: 'connecting', capabilities: m.REMOTE_CAPABILITIES, ...extra })
  return { go, calls, end, hold, active: () => active }
}

const local = { id: 'local', kind: 'local', state: 'connected', capabilities: {} }

test('the registry opens each session in its own tab and keeps Go on the tab on screen', async () => {
  const m = await load()
  const g = goSessions(m)
  const registry = m.createSessionRegistry({ calls: g.go, defaultInfo: local })
  assert.equal(m.get(registry.active), 'local')

  const a = await registry.open('remote:a')
  assert.equal(a.id, 'remote:a')
  assert.deepEqual(g.calls.slice(0, 2), [['OpenSession', 'remote:a'], ['ListSessions']], 'no step back to another session')
  assert.equal(g.active(), 'remote:a', 'Go shows the tab on screen')
  assert.equal(m.get(registry.active), 'remote:a')
  const [entryA] = m.get(registry.sessions)
  assert.equal(entryA.stores.id, 'remote:a')
  assert.notEqual(entryA.stores, m.defaultBundle)
  assert.deepEqual(m.get(entryA.stores.capabilities), m.REMOTE_CAPABILITIES)
  const [b, again] = await Promise.all([registry.open('remote:b'), registry.open('remote:b')])
  assert.equal(b, again, 'two opens at once share one session')
  assert.equal(g.calls.filter((c) => c[0] === 'OpenSession' && c[1] === 'remote:b').length, 1)
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:a', 'remote:b'])
  assert.notEqual(m.get(registry.sessions)[1].stores, entryA.stores)

  // Choosing a tab that is open switches Go too, and builds nothing.
  await registry.open('local')
  assert.equal(g.active(), 'local')
  assert.equal(m.get(registry.active), 'local')
  await registry.open('remote:a')
  assert.equal(m.get(registry.sessions)[0].stores, entryA.stores, 'the tab keeps its bundle')

  // A closed tab keeps its bundle while Go keeps its session; the window
  // shows the default session again.
  await registry.close('remote:a')
  assert.equal(m.get(registry.sessions)[0].info.closed, true)
  assert.equal(m.get(registry.active), 'local')
  assert.equal(g.active(), 'local')
  const reopened = await registry.open('remote:a')
  assert.equal(reopened.closed, undefined)
  assert.equal(m.get(registry.sessions)[0].stores, entryA.stores, 'reopening reuses its bundle')
  assert.equal(m.get(registry.active), 'remote:a')
  await registry.close('local')
  assert.ok(!g.calls.some((c) => c[0] === 'CloseSession' && c[1] === 'local'), 'the default tab never closes')

  // A session Go closed for good leaves at the next sync, and a window on
  // it shows the default session.
  g.end('remote:a')
  await registry.sync()
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:b'])
  assert.equal(m.get(registry.active), 'local')

  // A closed tab that ended in Go before any sync reopens as a new session.
  await registry.close('remote:b')
  const entryB = m.get(registry.sessions)[0]
  g.end('remote:b')
  await registry.open('remote:b')
  const [fresh] = m.get(registry.sessions)
  assert.equal(fresh.info.id, 'remote:b')
  assert.notEqual(fresh.stores, entryB.stores, 'an ended session leaves nothing to reuse')
  registry.stopAll()
  assert.deepEqual(m.get(registry.sessions), [])
})

// The hosts Go reopens from the last quit get their tabs in Go's order,
// with their own bundles, and the window stays on this computer (#523).
test('adopt gives a tab to each session Go holds without showing it', async () => {
  const m = await load()
  const g = goSessions(m)
  const registry = m.createSessionRegistry({ calls: g.go, defaultInfo: local })
  g.hold('remote:c')
  g.hold('remote:old', { closed: true })
  g.hold('remote:a')

  const live = await registry.adopt()
  assert.deepEqual(live.map((s) => s.id), ['local', 'remote:c', 'remote:old', 'remote:a'], 'adopt returns Go\'s list')
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:c', 'remote:a'], 'closed tabs aside, in Go\'s order')
  assert.ok(!g.calls.some((c) => c[0] === 'OpenSession'), 'adopting shows nothing')
  assert.equal(m.get(registry.active), 'local')
  assert.equal(g.active(), 'local')
  const [c] = m.get(registry.sessions)
  assert.equal(c.stores.id, 'remote:c')
  assert.deepEqual(m.get(c.stores.capabilities), m.REMOTE_CAPABILITIES)

  g.hold('remote:b')
  await registry.adopt()
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:c', 'remote:a', 'remote:b'], 'a later host comes last')
  assert.equal(m.get(registry.sessions)[0].stores, c.stores, 'an adopted tab keeps its bundle')

  await registry.open('remote:a')
  assert.equal(m.get(registry.sessions).length, 3, 'showing an adopted tab builds nothing')
  assert.equal(m.get(registry.active), 'remote:a')
  registry.stopAll()
})

// The ✕ of a host's tab ends its session (#474): Go keeps nothing, the
// bundle leaves at once, the window shows the default session, and the
// default session never ends.
test('disconnect ends a session and forgets its bundle', async () => {
  const m = await load()
  const g = goSessions(m)
  const registry = m.createSessionRegistry({ calls: g.go, defaultInfo: local })
  await registry.open('remote:a')
  const [entryA] = m.get(registry.sessions)
  await registry.disconnect('remote:a')
  assert.ok(g.calls.some((c) => c[0] === 'EndSession' && c[1] === 'remote:a'))
  assert.ok(!g.calls.some((c) => c[0] === 'CloseSession'), 'no closed-tab lifetime')
  assert.deepEqual(m.get(registry.sessions), [])
  assert.equal(m.get(registry.active), 'local')
  await registry.open('remote:a')
  assert.notEqual(m.get(registry.sessions)[0].stores, entryA.stores, 'reopening starts a fresh session')
  await registry.disconnect('local')
  assert.ok(!g.calls.some((c) => c[0] === 'EndSession' && c[1] === 'local'), 'the default session never ends')
})

test('a refused open builds nothing and keeps the tab on screen', async () => {
  const m = await load()
  const g = goSessions(m)
  g.go.openSession = async (id) => { g.calls.push(['OpenSession', id]); throw new Error('session.limit') }
  const registry = m.createSessionRegistry({ calls: g.go, defaultInfo: local })
  await assert.rejects(registry.open('remote:c'), /session.limit/)
  assert.deepEqual(g.calls, [['OpenSession', 'remote:c']])
  assert.deepEqual(m.get(registry.sessions), [])
  assert.equal(m.get(registry.active), 'local')
})

// The acceptance case with real controllers: a fetch in one session runs
// on that session alone, and a session in the background keeps applying
// its own events while another tab is on screen.
test('a fetch in one session affects only that one and a background session keeps its events', async (t) => {
  const m = await load()
  const wailsCalls = []
  const prior = Object.getOwnPropertyDescriptor(globalThis, 'window')
  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: { go: { main: { App: new Proxy({}, { get: (_t, name) => async (...args) => {
      wailsCalls.push([name, ...args])
      if (name !== 'SessionCall') throw new Error(`unexpected Wails call ${String(name)}`)
      const [id, method] = args
      if (method === 'RemoteInfo') return { state: 'connecting', alias: id.slice('remote:'.length) }
      if (method === 'RunTask') return 'finished'
      throw new Error(`unexpected session call ${method}`)
    } }) } } },
  })
  t.after(() => { if (prior) Object.defineProperty(globalThis, 'window', prior); else delete globalThis.window })

  const listeners = new Map()
  const subscribe = (name, handler) => {
    const group = listeners.get(name) ?? new Set()
    listeners.set(name, group)
    group.add(handler)
    return () => group.delete(handler)
  }
  const sessions = m.createSessionSubscriptions(subscribe)
  let sequence = 0
  const deliver = (name, session, payload) => {
    const envelope = { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, session, payload }
    for (const handler of [...(listeners.get(name) ?? [])]) handler(envelope)
  }
  const host = { applySnapshot() {}, applyReload() {}, async startupChecks() {}, askWorkspaceChoices() {}, markRemote() {}, refreshDetail() {}, discoverDone() {}, quit() {} }
  const g = goSessions(m)
  const registry = m.createSessionRegistry({ calls: g.go, defaultInfo: local })
  // Each tab's shell builds its controller over the tab's bundle.
  const controllers = []
  const controllerOf = (entry) => {
    const controller = m.createSessionController({ bridge: m.bridgeFor(entry.stores), subscribe: sessions.forSession(entry.info.id), stores: entry.stores, host })
    controllers.push(controller)
    controller.listen()
    return { stores: entry.stores, controller }
  }
  t.after(() => { registry.stopAll(); for (const c of controllers) c.stop() })
  const config = { version: 5, revision: 1, global: { roots: ['/fixture'] }, accounts: { demo: {} }, sources: { fixture: { account: 'demo', repos: { 'example/one': {} } } } }
  await registry.open('remote:a')
  await registry.open('remote:b')
  const [a, b] = m.get(registry.sessions).map(controllerOf)
  for (const s of [a, b]) {
    s.stores.configStore.set(config)
    s.controller.events.snapshot(0, () => 1)
  }
  assert.equal(m.get(m.activeSession), m.defaultBundle, 'the registry leaves the shared stores to the shells')

  // Fetch all in B runs on B.
  await b.controller.runFetchAll(true)
  const runs = wailsCalls.filter(([name, , method]) => name === 'SessionCall' && method === 'RunTask')
  assert.deepEqual(runs, [['SessionCall', 'remote:b', 'RunTask', ['fetch-all']]])
  assert.equal(m.get(b.controller.fetchingAll), true)
  assert.equal(m.get(a.controller.fetchingAll), false, 'A runs no fetch')

  // Each session applies only its own events, the hidden ones included.
  deliver('fetch:start', 'remote:b', { source: 'fixture', repo: 'example/one' })
  deliver('fetch:start', 'remote:a', { source: 'fixture', repo: 'example/one' })
  assert.deepEqual(m.get(b.controller.fetchingRepos), { 'fixture/example/one': true })
  assert.deepEqual(m.get(a.controller.fetchingRepos), { 'fixture/example/one': true }, 'A, in the background, keeps receiving its events')
  deliver('fetch:done', 'remote:a', { source: 'fixture', repo: 'example/one' })
  assert.deepEqual(m.get(a.controller.fetchingRepos), {})
  assert.deepEqual(m.get(b.controller.fetchingRepos), { 'fixture/example/one': true }, 'A\'s event leaves B\'s fetch going')
  deliver('fetch:alldone', 'remote:b', {})
  assert.equal(m.get(b.controller.fetchingAll), false)
  assert.notEqual(m.get(b.controller.lastFetchTime), '', 'B\'s run ended in B')
  assert.equal(m.get(a.controller.lastFetchTime), '', 'and not in A')
  assert.deepEqual(m.get(m.defaultBundle.repoStates), {}, 'the default session saw none of it')
})
