import assert from 'node:assert/strict'
import { readFile, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// The controller imports the translator and Svelte, so it is bundled with
// vite like the DOM tests, and each test imports its own copy: a fresh
// router and a store bundle of its own per case, notices included, which
// is not the active one. The fixtures are fake: no host, no account, no
// token.
const root = fileURLToPath(new URL('../../../', import.meta.url))
const lib = fileURLToPath(new URL('../', import.meta.url))
const scratch = await mkdtemp(join(root, 'node_modules', '.session-test-'))
after(() => rm(scratch, { recursive: true, force: true }))
const entry = join(scratch, 'entry.ts')
await writeFile(entry, [
  `export { createSessionController } from ${JSON.stringify(join(lib, 'session/controller.ts'))}`,
  `export { createSessionSubscriptions } from ${JSON.stringify(join(lib, 'events.ts'))}`,
  `export { createStoreBundle } from ${JSON.stringify(join(lib, 'session/bundle.ts'))}`,
  `export { activeSession } from ${JSON.stringify(join(lib, 'session/active.ts'))}`,
  `export { statusPaintQueue } from ${JSON.stringify(join(lib, 'status.ts'))}`,
  `export { get } from 'svelte/store'`,
].join('\n'))
const bundle = await build({
  configFile: false, root, logLevel: 'error',
  build: { write: false, minify: false, lib: { entry, formats: ['es'] }, rolldownOptions: { output: { codeSplitting: false } } },
})
const { output } = Array.isArray(bundle) ? bundle[0] : bundle
const bundled = join(scratch, 'session.mjs')
await writeFile(bundled, output.find(file => file.type === 'chunk').code)
let cases = 0

const source = 'fixture'
const one = 'example/one'
const two = 'example/two'
const keyOne = `${source}/${one}`
const keyTwo = `${source}/${two}`
const account = { provider: 'github', url: 'https://example.invalid', username: 'demo', default_credential_type: 'token' }

function status(repo, state = 'clean', extra = {}) {
  return { source, repo, state, account: 'demo', path: `/fixture/${repo}`, ahead: 0, behind: 0, modified: 0, untracked: 0, conflicts: 0, ...extra }
}

const load = () => import(`${pathToFileURL(bundled).href}?case=${++cases}`)

// runtime stands in for the Wails event runtime: listeners holds its
// subscriptions per event name.
function runtime() {
  const listeners = new Map()
  const subscribe = (name, handler) => {
    const group = listeners.get(name) ?? new Set()
    listeners.set(name, group)
    group.add(handler)
    return () => {
      group.delete(handler)
      if (!group.size) listeners.delete(name)
    }
  }
  const deliver = (name, envelope) => { for (const handler of [...(listeners.get(name) ?? [])]) handler(envelope) }
  return { listeners, subscribe, deliver }
}

// controllerFor builds a session over subscribe and its store bundle, with
// a fake bridge and host that record what the session asks of them.
function controllerFor(m, subscribe, stores, { bridge = {}, host = {} } = {}) {
  const calls = []
  const seen = []
  const record = name => (...args) => { seen.push([name, ...args]) }
  const answers = { markStartup: async stage => { seen.push(['markStartup', stage]) }, ...bridge }
  const fake = new Proxy({}, {
    get(_target, name) {
      return async (...args) => {
        calls.push({ name, args })
        if (!answers[name]) throw new Error(`unexpected bridge call ${String(name)}`)
        return answers[name](...args)
      }
    },
  })
  const hostCalls = {
    applySnapshot: record('applySnapshot'),
    applyReload: record('applyReload'),
    startupChecks: async () => { seen.push(['startupChecks']) },
    askWorkspaceChoices: record('askWorkspaceChoices'),
    markRemote: record('markRemote'),
    refreshDetail: record('refreshDetail'),
    discoverDone: record('discoverDone'),
    showSession: record('showSession'),
    quit: record('quit'),
    ...host,
  }
  const controller = m.createSessionController({ bridge: fake, subscribe, host: hostCalls, stores })
  return { controller, calls, seen }
}

async function session(t, { bridge = {}, host = {} } = {}) {
  const m = await load()
  const { listeners, subscribe, deliver } = runtime()
  const stores = m.createStoreBundle()
  const { controller, calls, seen } = controllerFor(m, subscribe, stores, { bridge, host })
  stores.configStore.set(fixtureConfig())
  const row = { status: 'clean', progress: 0, behind: 0, modified: 0, untracked: 0, ahead: 0, path: '/fixture/x' }
  stores.repoStates.set({ [keyOne]: { ...row }, [keyTwo]: { ...row } })
  controller.events.snapshot(10, () => m.get(stores.configStore)?.revision ?? 0)
  let sequence = 10
  function emit(name, operationID, payload, extra = {}) {
    deliver(name, { schema: 1, sequence: ++sequence, operationID: String(operationID), configRevision: 1, payload, ...extra })
  }
  t.after(() => {
    controller.stop()
    for (const notice of m.get(stores.notices)) stores.dismissNotice(notice.id)
  })
  return { ...m, ...stores, stores, controller, emit, calls, seen, listeners, value: store => m.get(store) }
}

const settle = () => new Promise(resolve => setTimeout(resolve, 0))

async function until(ready, what) {
  for (let i = 0; i < 200; i++) {
    if (ready()) return
    await settle()
  }
  assert.fail(`timed out waiting for ${what}`)
}

function fixtureConfig(revision = 1) {
  return {
    version: 5, revision,
    global: { roots: ['/fixture'], editors: [] },
    accounts: { demo: account },
    sources: { [source]: { account: 'demo', repos: { [one]: {}, [two]: {} } } },
  }
}

function snapshot(extra = {}) {
  return {
    eventWatermark: 10, credentialFindings: [], nesting: {}, configPath: '/fixture/gitbox.json',
    appVersion: 'v0.0.0', os: 'darwin', serverOS: 'linux', config: fixtureConfig(), ...extra,
  }
}

function reconcileResult(extra = {}) {
  return {
    adopted: 0, relinked: 0, workspacesChanged: false, ignored: [], placeholders: [], workspaceMembers: [],
    unmatched: [{ path: '/fixture/stray', nested: false }], skipped: [{ path: '/fixture/odd', reason: 'fixture' }], skippedFolders: 2,
    workspaceChoices: [{ source, repo: one, files: ['a.code-workspace', 'b.code-workspace'] }],
    ...extra,
  }
}

// The bridge calls of a session that loads its dashboard; passes collects
// the status pass ids it begins.
function startBridge(passes, extra = {}) {
  return {
    getConfigLoadError: async () => '',
    isFirstRun: async () => false,
    getStartupSnapshot: async () => snapshot(),
    beginStatus: async id => { passes.push(id) },
    runTask: async () => 'finished',
    reconcile: async () => reconcileResult(),
    repoNesting: async () => ({ [keyTwo]: keyOne }),
    ...extra,
  }
}

const stages = s => s.seen.filter(([name]) => name === 'markStartup').map(([, stage]) => stage)

test('listen subscribes the session events and destroy leaves none', async t => {
  const s = await session(t)
  assert.equal(s.listeners.size, 0, 'nothing is subscribed before listen')
  s.controller.listen()
  s.controller.watchProfiles(() => {})
  const names = [...s.listeners.keys()].sort()
  assert.equal(names.length, 30)
  for (const name of ['status:batch', 'status:action', 'fetch:alldone', 'pull:done', 'update:quit', 'pr:refreshed', 'profiles:reloaded', 'session:focus']) {
    assert.ok(names.includes(name), name)
  }
  assert.ok(!names.includes('remote:state'), 'only a remote session follows the connection')
  s.controller.stop()
  assert.deepEqual([...s.listeners.keys()], [])
})

test('App.svelte leaves every event subscription and the lifecycle to the session', async () => {
  const app = await readFile(new URL('../../App.svelte', import.meta.url), 'utf8')
  assert.ok(app.includes('session.listen()'), 'positive control: the window starts the session listeners')
  assert.ok(app.includes('session.start(false)') && app.includes('session.start(true)'), 'positive control: the window starts the session')
  assert.doesNotMatch(app, /\bonEvent\(|\bevents\.on\(/)
  assert.doesNotMatch(app, /\b(startMain|initDashboard|onRemoteState|statusPass|currentStream|retireStream)\b/)
})

test('two sessions over one runtime each apply only their own events, with their own watermark, queue and reset', async t => {
  const m = await load()
  const wails = runtime()
  const sessions = m.createSessionSubscriptions(wails.subscribe)
  const local = controllerFor(m, sessions.forSession('local'), m.createStoreBundle()).controller
  const remote = controllerFor(m, sessions.forSession('remote:r1'), m.createStoreBundle()).controller
  t.after(() => { local.stop(); remote.stop() })
  for (const c of [local, remote]) c.stores.configStore.set(fixtureConfig())
  local.listen()
  remote.listen()
  assert.equal(wails.listeners.get('fetch:start')?.size, 1, 'both sessions share one runtime subscription per name')
  const send = (name, session, sequence, repo, operationID = sequence) =>
    wails.deliver(name, { schema: 1, sequence, operationID: String(operationID), configRevision: 1, session, payload: { source, repo } })
  const fetching = c => Object.keys(m.get(c.fetchingRepos)).sort()

  // Each startup queue holds its own session's events until that session's snapshot.
  send('fetch:start', 'remote:r1', 12, one)
  local.events.snapshot(10, () => 1)
  assert.deepEqual(fetching(local), [], 'the remote event does not reach the local session')
  assert.deepEqual(fetching(remote), [], 'the remote session still queues it')

  // Interleaved events with overlapping sequences: each session applies its own.
  send('fetch:start', 'local', 12, two)
  send('fetch:start', 'remote:r1', 11, two)
  send('fetch:start', 'local', 11, one)
  assert.deepEqual(fetching(local), [keyOne, keyTwo])
  assert.deepEqual(fetching(remote), [])
  remote.events.snapshot(11, () => 1)
  assert.deepEqual(fetching(remote), [keyOne], 'the remote queue replays above its own watermark only')
  send('fetch:done', 'remote:r1', 13, one)
  send('fetch:start', 'remote:r1', 13, two)
  assert.deepEqual(fetching(remote), [keyTwo])
  assert.deepEqual(fetching(local), [keyOne, keyTwo], 'the remote fetch:done leaves the local fetch going')
  send('fetch:done', 'local', 13, two)
  assert.deepEqual(fetching(local), [keyOne])
  assert.deepEqual(fetching(remote), [keyTwo])

  // A reset, as on a reconnect that cannot resume, stays in its session.
  remote.events.reset()
  send('fetch:done', 'local', 10, one)
  assert.deepEqual(fetching(local), [keyOne], 'the local session keeps its watermark')
  send('fetch:done', 'local', 14, one)
  assert.deepEqual(fetching(local), [], 'and delivers at once, with no startup queue to refill')
  send('fetch:done', 'remote:r1', 1, two, 20)
  assert.deepEqual(fetching(remote), [keyTwo], 'the reset remote session queues again')
  remote.events.snapshot(0, () => 1)
  assert.deepEqual(fetching(remote), [])
})

test('Fetch all tracks its repos, ignores older work and leaves a result card', async t => {
  const s = await session(t, { bridge: { runTask: async () => 'started' } })
  s.controller.listen()
  assert.equal(await s.controller.runFetchAll(true), true)
  assert.equal(s.value(s.controller.fetchingAll), true)
  assert.equal(await s.controller.runFetchAll(true), false, 'a second manual run joins the one going')
  s.emit('fetch:allstart', 8, null)
  assert.deepEqual([...s.value(s.controller.fetchRun).keys].sort(), [keyOne, keyTwo])
  s.emit('fetch:start', 9, { source, repo: one })
  assert.deepEqual(s.value(s.controller.fetchingRepos), { [keyOne]: true })
  s.emit('fetch:done', 7, { source, repo: one })
  assert.deepEqual(s.value(s.controller.fetchingRepos), { [keyOne]: true }, 'an older fetch does not end the newer one')
  s.emit('fetch:done', 9, { source, repo: one })
  s.emit('fetch:done', 12, { source, repo: two, error: 'refused', code: 'git.offline' })
  assert.deepEqual(s.value(s.controller.fetchingRepos), {})
  assert.equal(s.value(s.repoStates)[keyTwo].failedOperation, 'fetch')
  s.emit('fetch:alldone', 99, {})
  assert.equal(s.value(s.controller.fetchingAll), true, 'another run’s end is ignored')
  s.emit('fetch:alldone', 8, {})
  assert.equal(s.value(s.controller.fetchingAll), false)
  assert.equal(s.value(s.controller.fetchRun), null)
  assert.match(s.value(s.controller.lastFetchTime), /\d/)
  const [card] = s.value(s.notices)
  assert.equal(card.kind, 'error')
  assert.equal(card.title, 'Fetch finished')
  assert.deepEqual(card.lines, ['1 clone fetched', "1 couldn't reach the server"])
})

test('a partial Fetch all tracks only the clones it names (#360)', async t => {
  const s = await session(t, { bridge: { runTask: async () => 'started' } })
  s.controller.listen()
  await s.controller.runFetchAll()
  s.emit('fetch:allstart', 8, { partial: true, repos: [keyTwo, 'elsewhere/unknown'] })
  assert.deepEqual([...s.value(s.controller.fetchRun).keys], [keyTwo], 'a run names a clone the window does not show')
  s.emit('fetch:done', 9, { source, repo: two })
  s.emit('fetch:alldone', 8, {})
  assert.match(s.value(s.controller.lastFetchTime), /\d/)

  // A run that fetches no clone, after a fresh snapshot, leaves no fetch time.
  const t2 = await session(t, { bridge: { runTask: async () => 'started' } })
  t2.controller.listen()
  await t2.controller.runFetchAll()
  t2.emit('fetch:allstart', 8, { partial: true, repos: [] })
  assert.deepEqual([...t2.value(t2.controller.fetchRun).keys], [])
  t2.emit('fetch:alldone', 8, {})
  assert.equal(t2.value(t2.controller.fetchingAll), false)
  assert.equal(t2.value(t2.controller.lastFetchTime), '', 'a run that fetched nothing reports a fetch time')
  assert.deepEqual(t2.value(t2.notices), [])
})

test('a Fetch all that crossed a reconnect ends when its call answers', async t => {
  let answer
  const s = await session(t, { bridge: { runTask: () => new Promise(resolve => { answer = resolve }) } })
  s.controller.listen()
  const run = s.controller.runFetchAll()
  s.controller.noteDisconnect()
  answer('finished')
  assert.equal(await run, true)
  assert.equal(s.value(s.controller.fetchingAll), false)
  assert.notEqual(s.value(s.controller.lastFetchTime), '')
})

test('Pull all follows its own run and sums it up', async t => {
  const s = await session(t, { bridge: { pullAll: async () => {} } })
  s.controller.listen()
  await s.controller.executePullAll('')
  assert.equal(s.value(s.controller.syncing), true)
  const [run] = s.calls.find(call => call.name === 'pullAll').args
  s.emit('pull:allstart', 20, { run: 'other', pulls: [{ source, repo: one }], clones: [] })
  assert.equal(s.value(s.controller.pullRun), null, 'another window’s run is ignored')
  s.emit('pull:allstart', 21, { run, pulls: [{ source, repo: one }], clones: [] })
  assert.deepEqual(s.value(s.controller.pullRun).keys, [keyOne])
  s.emit('pull:start', 22, { source, repo: one })
  assert.equal(s.value(s.repoStates)[keyOne].status, 'syncing')
  s.emit('pull:done', 22, { run, source, repo: one, behindBefore: 1 })
  assert.equal(s.value(s.repoStates)[keyOne].status, 'pending')
  assert.ok(s.value(s.controller.pullRun).done.has(keyOne))
  s.emit('pull:alldone', 21, { run })
  assert.equal(s.value(s.controller.syncing), false)
  assert.equal(s.value(s.controller.pullRun), null)
  const [card] = s.value(s.notices)
  assert.equal(card.title, 'Pull all finished')
  assert.equal(card.kind, 'success')
})

test('a pull of one clone that is skipped says why in a notice', async t => {
  const s = await session(t)
  s.controller.listen()
  s.emit('pull:start', 30, { source, repo: one })
  s.emit('pull:done', 30, { source, repo: one, behindBefore: 8, skipped: 'inProgress', state: 'behind', behind: 8 })
  assert.equal(s.value(s.repoStates)[keyOne].status, 'behind')
  const [card, ...rest] = s.value(s.notices)
  assert.equal(rest.length, 0)
  assert.equal(card.kind, 'warning')
  assert.equal(card.title, `Pull skipped: ${one}`)
  assert.deepEqual(card.lines, ['Update skipped because another operation is in progress'])
  s.emit('pull:start', 31, { source, repo: one })
  s.emit('pull:done', 31, { run: 'r1', source, repo: one, skipped: 'dirty', state: 'dirty' })
  assert.equal(s.value(s.notices).length, 1, 'a run reports its skips in its own result')
})

test('an expired pull plan ends the run with its error', async t => {
  const s = await session(t, { bridge: { pullAll: async () => {} } })
  s.controller.listen()
  await s.controller.executePullAll('plan-1')
  const [run] = s.calls.find(call => call.name === 'pullAll').args
  s.emit('pull:alldone', 30, { run, planID: 'plan-1', planExpired: true })
  assert.equal(s.value(s.controller.syncing), false)
  const [card] = s.value(s.notices)
  assert.equal(card.kind, 'error')
  assert.equal(card.lines.length, 1)
})

test('a clone the backend did not attempt goes back to its earlier status', async t => {
  const s = await session(t)
  s.controller.listen()
  s.repoStates.update(states => ({ ...states, [keyOne]: { ...states[keyOne], status: 'not cloned' } }))
  s.controller.markCloneStart(keyOne)
  assert.equal(s.value(s.repoStates)[keyOne].status, 'cloning')
  s.emit('clone:progress', 40, { source, repo: one, percent: 50 })
  assert.equal(s.value(s.repoStates)[keyOne].progress, 50)
  s.emit('clone:done', 40, { source, repo: one, skipped: true, code: 'git.offline', error: 'no server' })
  const row = s.value(s.repoStates)[keyOne]
  assert.equal(row.status, 'not cloned')
  assert.equal(row.failedOperation, 'clone')
  assert.deepEqual(row.problem, { code: 'git.offline', detail: 'no server' })
})

test('a completion check waits for its clone and an older one is dropped', async t => {
  const s = await session(t)
  s.controller.listen()
  s.emit('clone:start', 50, { source, repo: one })
  s.emit('status:one', 50, status(one, 'behind', { behind: 3 }))
  assert.equal(s.value(s.repoStates)[keyOne].status, 'cloning', 'the check waits for the clone to end')
  const generation = s.controller.statusGeneration
  s.emit('clone:done', 50, { source, repo: one, path: '/fixture/example/one' })
  assert.equal(s.value(s.repoStates)[keyOne].status, 'behind')
  assert.equal(s.value(s.repoStates)[keyOne].behind, 3)
  assert.equal(s.controller.statusGeneration, generation + 1)
  s.emit('status:one', 49, status(one, 'dirty'))
  assert.equal(s.value(s.repoStates)[keyOne].status, 'behind', 'an older operation cannot replace the newer result')
})

test('a save, publish or switch check applies at once and reloads the open clone', async t => {
  const s = await session(t)
  s.controller.listen()
  const generation = s.controller.statusGeneration
  const other = s.value(s.repoStates)[keyTwo]
  s.emit('status:action', 70, status(one, 'ahead', { ahead: 1 }))
  assert.equal(s.value(s.repoStates)[keyOne].status, 'ahead')
  assert.equal(s.value(s.repoStates)[keyOne].ahead, 1)
  assert.equal(s.controller.statusGeneration, generation + 1)
  assert.deepEqual(s.value(s.repoStates)[keyTwo], other, 'the other rows stay as they were')
  assert.deepEqual(s.seen.filter(([name]) => name === 'refreshDetail'), [['refreshDetail']])
  s.emit('status:action', 71, { ...status('example/gone'), repo: 'example/gone' })
  assert.equal(s.value(s.repoStates)[`${source}/example/gone`], undefined, 'an unknown clone is ignored')
})

test('status:updated applies configured repos, wakes waiters and refreshes the detail', async t => {
  const s = await session(t)
  s.controller.listen()
  const waited = s.controller.nextStatus(30_000)
  s.emit('status:updated', 60, [status(one, 'dirty', { modified: 2 }), { ...status('example/gone'), repo: 'example/gone' }])
  await waited
  assert.equal(s.value(s.repoStates)[keyOne].status, 'dirty')
  assert.equal(s.value(s.repoStates)[`${source}/example/gone`], undefined)
  assert.deepEqual(s.seen.filter(([name]) => name === 'refreshDetail'), [['refreshDetail']])
})

test('start loads the dashboard, paints its status pass and reconciles after the first sweep', async t => {
  const passes = []
  const s = await session(t, { bridge: startBridge(passes) })
  s.controller.listen()
  s.repoStates.set({})
  const started = s.controller.start(false)
  await until(() => passes.length === 1, 'the status pass')
  assert.deepEqual(s.seen.find(([name]) => name === 'applySnapshot').slice(2), [false], 'a local window takes its view from the config')
  assert.equal(s.value(s.controller.configPath), '/fixture/gitbox.json')
  assert.equal(s.value(s.controller.serverOS), 'linux')
  assert.deepEqual(Object.values(s.value(s.repoStates)).map(row => row.status), ['unknown', 'unknown'])
  s.emit('status:batch', 1, { passID: 9, revision: 1, items: [status(one, 'dirty')], done: false })
  await settle()
  assert.equal(s.value(s.repoStates)[keyOne].status, 'unknown', 'another pass is ignored')
  s.emit('status:batch', 1, { passID: 1, revision: 1, items: [status(one), status(two, 'behind')], done: true })
  await started
  assert.equal(s.value(s.repoStates)[keyTwo].status, 'behind')
  assert.ok(s.seen.some(([name]) => name === 'startupChecks'))
  assert.deepEqual(s.calls.filter(call => call.name === 'runTask').map(call => call.args[0]), ['fetch-all'])
  assert.equal(s.controller.statusComplete(), true)
  await until(() => s.value(s.controller.orphanCount) === 2, 'the reconcile pass')
  assert.deepEqual(s.value(s.controller.orphanList).map(o => o.path), ['/fixture/stray'])
  assert.equal(s.value(s.controller.skippedFolders), 2)
  assert.deepEqual([...s.value(s.controller.workspaceChoices)], [keyOne])
  assert.deepEqual(s.value(s.controller.repoNesting), { [keyTwo]: keyOne })
  await until(() => s.seen.some(([name]) => name === 'askWorkspaceChoices'), 'the workspace question')
  await until(() => stages(s).includes('finished'), 'the startup timing')
  assert.deepEqual(stages(s), ['firstStatus', 'firstRemote', 'fullStatus', 'finished'], 'the first rows unblock the startup work')
})

test('with the quick check off the launch runs no Fetch all and still settles (#436)', async t => {
  const passes = []
  const off = { ...fixtureConfig(), freshness: { off: true } } // as Go resolves the session's quick check
  const s = await session(t, { bridge: startBridge(passes, { getStartupSnapshot: async () => snapshot({ config: off }) }) })
  s.controller.listen()
  const started = s.controller.start(false)
  await until(() => passes.length === 1, 'the status pass')
  s.emit('status:batch', 1, { passID: 1, revision: 1, items: [status(one), status(two)], done: true })
  await started
  assert.deepEqual(s.calls.filter(call => call.name === 'runTask').map(call => call.args[0]), [], 'no fetch-all at launch')
  assert.equal(s.value(s.controller.refreshing), false, 'the cold start does not wait for a run that never comes')
  assert.equal(await s.controller.runFetchAll(true), true, 'the top bar still fetches')
})

test('a fetch of the idle sweep shows no spinner and no run entry, and still updates the row (#436)', async t => {
  const s = await session(t, { bridge: { runTask: async () => 'started' } })
  s.controller.listen()
  await s.controller.runFetchAll()
  s.emit('fetch:allstart', 8, null)
  s.emit('fetch:start', 9, { source, repo: one, background: true })
  assert.deepEqual(s.value(s.controller.fetchingRepos), {}, 'no spinner')
  s.emit('fetch:done', 9, { source, repo: one, background: true, error: 'refused', code: 'git.offline' })
  assert.equal(s.value(s.repoStates)[keyOne].failedOperation, 'fetch', 'the failure shows as the clone state')
  s.emit('fetch:done', 10, { source, repo: one, background: true })
  assert.equal(s.value(s.repoStates)[keyOne].failedOperation, undefined, 'and a success clears it')
  s.emit('fetch:alldone', 8, {})
  assert.deepEqual(s.value(s.notices), [], 'the run counted no background fetch, so nothing to report')
})

test('a status pass of an older config starts the dashboard over', async t => {
  const passes = []
  const s = await session(t, { bridge: startBridge(passes) })
  s.controller.listen()
  const started = s.controller.start(false)
  await until(() => passes.length === 1, 'the status pass')
  s.emit('status:batch', 1, { passID: 1, revision: 0, items: [], done: true })
  await until(() => passes.length === 2, 'the next status pass')
  await started
  assert.ok(!s.seen.some(([name]) => name === 'startupChecks'), 'the retired pass starts no startup work')
})

test('a config that fails to parse shows the recovery screen until a repair works', async t => {
  let repairs = 0
  const s = await session(t, { bridge: {
    getConfigLoadError: async () => 'fixture parse error',
    getConfigPath: async () => '/fixture/gitbox.json',
    listConfigBackups: async () => [{ path: '/fixture/gitbox.json.bak', time: 'today' }],
    repairConfig: async () => (++repairs === 1 ? { success: false, error: 'still broken' } : { success: true }),
    isFirstRun: async () => true,
    acknowledgeConfigError: async () => {},
  } })
  await s.controller.start(false)
  assert.equal(s.value(s.controller.cfgLoadErrorModal), true)
  assert.equal(s.value(s.controller.cfgLoadErrorMsg), 'fixture parse error')
  assert.equal(s.value(s.controller.configPath), '/fixture/gitbox.json')
  assert.equal(s.value(s.controller.cfgBackups).length, 1)
  await until(() => stages(s).includes('finished'), 'the startup timing')
  await s.controller.reloadFromDisk()
  assert.ok(!s.calls.some(call => call.name === 'reloadConfig'), 'no reload while the recovery screen is up')
  await s.controller.repairConfig()
  assert.equal(s.value(s.controller.cfgRepairFailure), 'still broken')
  assert.equal(s.value(s.controller.cfgLoadErrorModal), true)
  await s.controller.repairConfig()
  assert.equal(s.value(s.controller.cfgLoadErrorModal), false)
  assert.equal(s.value(s.controller.cfgLoadErrorBusy), false)
  assert.equal(s.value(s.controller.firstRun), true, 'a repaired config without a folder goes to onboarding')
})

test('first run waits for onboarding and reset loads the dashboard', async t => {
  const passes = []
  const s = await session(t, { bridge: startBridge(passes, { isFirstRun: async () => true }) })
  s.controller.listen()
  await s.controller.start(false)
  assert.equal(s.value(s.controller.firstRun), true)
  assert.deepEqual(passes, [])
  const reset = s.controller.reset()
  assert.equal(s.value(s.controller.firstRun), false)
  await until(() => passes.length === 1, 'the status pass')
  s.emit('status:batch', 1, { passID: 1, revision: 1, items: [status(one), status(two)], done: true })
  await reset
  assert.ok(s.seen.some(([name]) => name === 'startupChecks'))
})

test('reloadFromDisk shows its failure in the banner and clears it on the next success', async t => {
  let fail = true
  const s = await session(t, { bridge: {
    reloadConfig: async () => { if (fail) throw new Error('fixture dangling reference'); return fixtureConfig() },
    getStartupSnapshot: async () => snapshot({ configPath: '/fixture/other.json' }),
    getAllStatus: async () => [status(one, 'dirty')],
    credentialVerify: async () => ({ status: 'ok' }),
  } })
  await assert.rejects(s.controller.reloadFromDisk(), /dangling/)
  assert.equal(s.value(s.controller.reloadError), 'fixture dangling reference')
  fail = false
  await s.controller.reloadFromDisk()
  assert.equal(s.value(s.controller.reloadError), '')
  assert.equal(s.value(s.controller.configPath), '/fixture/other.json')
  assert.ok(s.seen.some(([name]) => name === 'applyReload'))
  assert.equal(s.value(s.repoStates)[keyOne].status, 'dirty')
})

test('a remote session loads on connect, keeps its rows on a resumed reconnect and reloads on one that cannot resume', async t => {
  const passes = []
  let s
  s = await session(t, { bridge: startBridge(passes, {
    remoteInfo: async () => ({ state: 'connected', alias: 'fixture-host', remoteEditors: ['code'], editor: 'code' }),
    refreshStatus: async () => { s.emit('status:updated', 1, [status(one), status(two, 'behind')]) },
    reloadConfig: async () => fixtureConfig(),
    getAllStatus: async () => [status(one), status(two, 'behind')],
    credentialVerify: async () => ({ status: 'ok' }),
  }) })
  s.controller.listen()
  const started = s.controller.start(true)
  await until(() => passes.length === 1, 'the first status pass')
  assert.deepEqual(s.seen.find(([name]) => name === 'markRemote'), ['markRemote', 'fixture-host'])
  // The session marks its own bundle as remote (#381); its texts name the host.
  assert.equal(s.value(s.stores.remoteWindow), true)
  assert.equal(s.value(s.stores.remoteTextHost), 'fixture-host')
  assert.deepEqual(s.value(s.stores.remoteHost), { editors: ['code'], editor: 'code' })
  const active = s.value(s.activeSession)
  assert.notEqual(active, s.stores, 'positive control: the case bundle is not the active one')
  assert.equal(s.value(active.remoteWindow), false, 'the active session stays local')
  assert.equal(s.value(s.controller.remoteLoading), true)
  s.emit('status:batch', 1, { passID: 1, revision: 1, items: [status(one), status(two, 'behind')], done: true })
  await started
  assert.equal(s.value(s.controller.remoteLoaded), true)
  assert.equal(s.value(s.controller.remoteLoading), false)
  assert.equal(s.calls.filter(call => call.name === 'reconcile').length, 1, 'the connection flow runs the reconcile')

  const disconnected = { state: 'disconnected', alias: 'fixture-host' }
  s.emit('remote:state', 2, disconnected)
  assert.deepEqual(s.value(s.controller.remoteState), disconnected)
  s.emit('remote:state', 3, { state: 'connected', alias: 'fixture-host', resumed: true })
  await until(() => !s.value(s.controller.remoteLoading) && s.seen.some(([name]) => name === 'applyReload'), 'the resumed reload')
  assert.equal(s.value(s.repoStates)[keyTwo].status, 'behind', 'a resumed connection keeps the rows')
  assert.deepEqual(passes, [1], 'and starts no status pass')
  assert.equal(s.calls.filter(call => call.name === 'reconcile').length, 1, 'nor a reconcile')

  s.emit('remote:state', 4, disconnected)
  s.emit('remote:state', 5, { state: 'connected', alias: 'fixture-host' })
  await until(() => passes.length === 2, 'the reloaded status pass')
  assert.equal(s.value(s.repoStates)[keyTwo].status, 'unknown', 'a reconnect that cannot resume reloads the rows')
  assert.deepEqual(s.seen.filter(([name]) => name === 'applySnapshot').map(([, , keepView]) => keepView), [false, true], 'and keeps the view')
  s.emit('status:batch', 1, { passID: passes[1], revision: 1, items: [status(one), status(two)], done: true })
  await until(() => s.calls.filter(call => call.name === 'reconcile').length === 2 && !s.value(s.controller.remoteLoading), 'the reconnect flow')
})

test('credentials:updated keeps known accounts and outdates a running check', async t => {
  let verified
  const s = await session(t, { bridge: { credentialVerify: () => new Promise(resolve => { verified = resolve }) } })
  s.controller.listen()
  s.controller.verifyAllCredentials()
  s.emit('credentials:updated', 70, { demo: { status: 'offline' }, removed: { status: 'ok' } })
  assert.deepEqual(Object.keys(s.value(s.controller.credStatuses)), ['demo'])
  verified({ status: 'ok' })
  await settle()
  assert.equal(s.value(s.controller.credStatuses).demo.status, 'offline', 'the older check is dropped')
})

test('a repo of an offline account that fetches fine rechecks the account', async t => {
  const s = await session(t, { bridge: { credentialVerify: async () => ({ status: 'ok' }) } })
  s.controller.listen()
  s.emit('credentials:updated', 71, { demo: { status: 'offline' } })
  s.emit('fetch:done', 72, { source, repo: one })
  await settle()
  assert.equal(s.value(s.controller.credStatuses).demo.status, 'ok')
})

test('update events respect a dismissed version and quit after the message', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const s = await session(t)
  s.controller.listen()
  s.controller.updateDismissed.set('2.0.0')
  s.emit('update:available', 90, { latest: '2.0.0' })
  assert.equal(s.value(s.controller.updateInfo), null)
  s.emit('update:available', 91, { latest: '2.1.0' })
  assert.equal(s.value(s.controller.updateInfo).latest, '2.1.0')
  s.controller.rollbackVersion.set('2.0.0')
  s.emit('update:recoveryExpired', 92, null)
  assert.equal(s.value(s.controller.rollbackVersion), '')
  s.controller.updateApplying.set(true)
  s.emit('update:done', 93, '')
  assert.equal(s.value(s.controller.updateApplying), false)
  assert.equal(s.value(s.controller.updateDone), true)
  s.emit('update:quit', 94, '2.1.0')
  assert.match(s.value(s.controller.updateProgress), /2\.1\.0/)
  t.mock.timers.tick(1499)
  assert.ok(!s.seen.some(([name]) => name === 'quit'))
  t.mock.timers.tick(1)
  assert.ok(s.seen.some(([name]) => name === 'quit'))
})

test('config, reconcile, discovery, network and PR events reach their stores and the window', async t => {
  const s = await session(t, { bridge: {
    getConfig: async () => ({ global: { editors: [{ name: 'fixture' }], terminal_apps: [], shells: [], terminal_profiles: [] } }),
    repoNesting: async () => ({}),
  } })
  s.controller.listen()
  s.emit('harnesses:updated', 100, [{ name: 'fixture-harness' }])
  assert.deepEqual(s.value(s.configStore).global.ai_harnesses, [{ name: 'fixture-harness' }])
  s.emit('tools:updated', 101, null)
  await settle()
  assert.deepEqual(s.value(s.configStore).global.editors, [{ name: 'fixture' }])
  s.emit('reconcile:done', 102, { workspaceUnknown: [keyOne] })
  assert.deepEqual([...s.value(s.workspaceUnknown)], [keyOne])
  s.emit('reconcile:done', 103, reconcileResult({ background: true }))
  await until(() => s.value(s.controller.orphanCount) === 2, 'the background reconcile')
  s.emit('discover:done', 104, { accountKey: 'demo' })
  assert.deepEqual(s.seen.find(([name]) => name === 'discoverDone')[1], { accountKey: 'demo' })
  s.emit('network:state', 105, { offline: true, hosts: ['example.invalid'] })
  assert.deepEqual(s.value(s.controller.networkDown), ['example.invalid'])
  s.emit('pr:refreshed', 106, { accountKey: 'unknown', prs: {} })
  assert.deepEqual(s.value(s.prsByAccount), {}, 'an account outside the config is ignored')
  // A session Go shows, handed over by another process (#388), goes to the shell.
  s.emit('session:focus', 107, { id: 'remote:box', kind: 'remote', state: 'connecting' })
  assert.deepEqual(s.seen.filter(([name]) => name === 'showSession'), [['showSession', 'remote:box']])
})

test('the window watchers follow the tint and the profiles', async t => {
  let read
  const s = await session(t, { bridge: { getRemoteTint: () => new Promise(resolve => { read = resolve }) } })
  const loading = s.controller.loadRemoteTint()
  s.emit('remote:tint', 110, '#22c55e')
  read('#8b5cf6')
  await loading
  assert.equal(s.value(s.controller.remoteTint), '#22c55e', 'a change during the read wins over it')
  let reloads = 0
  s.controller.watchProfiles(() => { reloads++ })
  s.emit('profiles:reloaded', 111, null)
  assert.equal(reloads, 1)
})

test('each host tab of the main window follows the tint Go sends on its own session (#466)', async t => {
  const m = await load()
  const wails = runtime()
  const sessions = m.createSessionSubscriptions(wails.subscribe)
  const tab = id => controllerFor(m, sessions.forSession(id), m.createStoreBundle(), { bridge: { getRemoteTint: async () => '#8b5cf6' } }).controller
  const r1 = tab('remote:r1')
  const r2 = tab('remote:r2')
  t.after(() => { r1.stop(); r2.stop() })
  await r1.loadRemoteTint()
  await r2.loadRemoteTint()
  const tint = c => m.get(c.remoteTint)
  assert.equal(tint(r1), '#8b5cf6', 'positive control: each tab starts with the saved color')
  assert.equal(tint(r2), '#8b5cf6')
  // Go emits a LOCAL event, stamped client, on the stream of each host's session.
  const send = (session, sequence, color) =>
    wails.deliver('remote:tint', { schema: 1, sequence, operationID: String(sequence), configRevision: 0, client: true, session, payload: color })
  send('remote:r1', 1, '#22c55e')
  assert.equal(tint(r1), '#22c55e', 'the tab of its session repaints')
  assert.equal(tint(r2), '#8b5cf6', 'a tint for another session leaves this tab alone')
  send('remote:r2', 1, '#f59e0b')
  assert.equal(tint(r2), '#f59e0b')
  assert.equal(tint(r1), '#22c55e')
  send('', 5, '#f43f5e')
  assert.deepEqual([tint(r1), tint(r2)], ['#22c55e', '#f59e0b'], 'the default session\'s event reaches no host tab')
})

test('forgetRuns and forgetOperations drop what a lost connection leaves unknown', async t => {
  const s = await session(t, { bridge: { pullAll: async () => {} } })
  s.controller.listen()
  await s.controller.executePullAll('')
  s.emit('fetch:start', 120, { source, repo: one })
  s.controller.forgetRuns()
  assert.equal(s.value(s.controller.syncing), false)
  assert.deepEqual(s.value(s.controller.fetchingRepos), {})
  s.emit('fetch:done', 119, { source, repo: one, error: 'late' })
  assert.equal(s.value(s.repoStates)[keyOne].failedOperation, undefined, 'positive control: the newer fetch still blocks the older one')
  s.controller.forgetOperations()
  s.emit('fetch:done', 119, { source, repo: one, error: 'late' })
  assert.equal(s.value(s.repoStates)[keyOne].failedOperation, 'fetch')
})
