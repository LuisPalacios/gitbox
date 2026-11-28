import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// Sessions beside the default one (#386): the registry opens each on its
// own store bundle and controller, keeps Go's active session on the one the
// shell shows, keeps a closed tab's controller while Go keeps its session,
// and stops one Go closed for good. The registry and the real bridge and
// controller are bundled with vite, as in bridge.test.mjs, over a fake Wails
// App object. No host, no account, no token.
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

// goSessions stands in for the session bindings of a window launched with
// --multi-session: the local default session, the remotes it opens, their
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
  }
  // end closes the session id for good, as an expired tab or an eviction does.
  const end = (id) => list.splice(list.findIndex((s) => s.id === id), 1)
  return { go, calls, end, active: () => active }
}

// stub is a controller that records its lifecycle.
function stub(info) {
  const life = []
  return { info, life, listen: () => life.push('listen'), start: async (remote) => { life.push(`start:${remote}`) }, stop: () => life.push('stop') }
}

test('the registry opens each session on its own bundle and controller and keeps Go on the shown session', async () => {
  const m = await load()
  const g = goSessions(m)
  const built = []
  const registry = m.createSessionRegistry({ calls: g.go, controllerFor: (info, stores) => { const c = stub(info); built.push({ c, stores }); return c } })

  const a = await registry.open('remote:a')
  assert.deepEqual(g.calls.slice(0, 3), [['ListSessions'], ['OpenSession', 'remote:a'], ['OpenSession', 'local']], 'Go goes back to the shown session')
  assert.equal(g.active(), 'local')
  assert.equal(a.stores.id, 'remote:a')
  assert.deepEqual(m.get(a.stores.capabilities), m.REMOTE_CAPABILITIES)
  assert.deepEqual(a.controller.life, ['listen', 'start:true'])
  const [b, again] = await Promise.all([registry.open('remote:b'), registry.open('remote:b')])
  assert.equal(b, again, 'two opens at once share one session')
  assert.equal(built.length, 2)
  assert.notEqual(a.stores, b.stores)
  assert.notEqual(a.stores, m.defaultBundle)
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:a', 'remote:b'])

  // A closed tab keeps its controller while Go keeps its session.
  await registry.close('remote:a')
  assert.equal(m.get(registry.sessions)[0].info.closed, true)
  assert.deepEqual(a.controller.life, ['listen', 'start:true'], 'closing the tab stops nothing')
  const reopened = await registry.open('remote:a')
  assert.equal(reopened.controller, a.controller, 'reopening reuses its controller')
  assert.equal(reopened.info.closed, undefined)
  assert.equal(built.length, 2)
  assert.equal(g.active(), 'local')

  // A session Go closed for good stops here at the next sync.
  g.end('remote:a')
  await registry.sync()
  assert.deepEqual(a.controller.life, ['listen', 'start:true', 'stop'])
  assert.deepEqual(m.get(registry.sessions).map((s) => s.info.id), ['remote:b'])
  registry.stopAll()
  assert.deepEqual(b.controller.life, ['listen', 'start:true', 'stop'])
  assert.deepEqual(m.get(registry.sessions), [])
})

test('a refused open builds nothing and leaves Go on the shown session', async () => {
  const m = await load()
  const g = goSessions(m)
  g.go.openSession = async (id) => { g.calls.push(['OpenSession', id]); throw new Error('session.limit') }
  let built = 0
  const registry = m.createSessionRegistry({ calls: g.go, controllerFor: (info) => { built++; return stub(info) } })
  await assert.rejects(registry.open('remote:c'), /session.limit/)
  assert.equal(built, 0)
  assert.deepEqual(g.calls, [['ListSessions'], ['OpenSession', 'remote:c']])
  assert.deepEqual(m.get(registry.sessions), [])
})

// The acceptance case with real controllers: a fetch in one session runs
// on that session alone, and a session in the background keeps applying
// its own events while the shell shows another.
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
  const host = { simple: () => false, applySnapshot() {}, applyReload() {}, async startupChecks() {}, askWorkspaceChoices() {}, markRemote() {}, refreshDetail() {}, discoverDone() {}, quit() {} }
  const g = goSessions(m)
  const registry = m.createSessionRegistry({
    calls: g.go,
    controllerFor: (info, stores) => m.createSessionController({ bridge: m.bridgeFor(stores), subscribe: sessions.forSession(info.id), stores, host }),
  })
  t.after(() => registry.stopAll())
  const config = { version: 5, revision: 1, global: { roots: ['/fixture'] }, accounts: { demo: {} }, sources: { fixture: { account: 'demo', repos: { 'example/one': {} } } } }
  const a = await registry.open('remote:a')
  const b = await registry.open('remote:b')
  for (const s of [a, b]) {
    s.stores.configStore.set(config)
    s.controller.events.snapshot(0, () => 1)
  }
  assert.equal(m.get(m.activeSession), m.defaultBundle, 'the shell shows the default session')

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
