import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The cold start of the local session (#360). Go hands the window the
// status of the last launch when it is fresh (statusResume): the rows show
// it at once, before the status pass reports, and the view is marked as
// refreshing until that pass and the first fetch run end. That run fetches
// only the clones Go names (fetch:allstart partial); a fresh snapshot names
// none, so no clone fetches. Without a fresh snapshot (too old, or another
// config revision) the rows wait for the pass and the run fetches every
// clone, marked as refreshing too. The accounts and repositories are
// fixtures: no host, no token.
const source = 'fixture'
const account = 'demo'
const behindRepo = 'example/behind'
const cleanRepo = 'example/clean'

function status(repo, state) {
  return {
    source, repo, state, account, path: `/fixture/${repo}`, ahead: 0,
    behind: state === 'behind' ? 2 : 0, modified: 0, untracked: 0, conflicts: 0,
  }
}

const lastLaunch = [status(behindRepo, 'behind'), status(cleanRepo, 'clean')]

// settle lets every pending promise and render run before a check that
// something did not happen.
const settle = () => new Promise((resolve) => setTimeout(resolve, 50))

// launch mounts this computer's shell (App), or with windowed the main
// window (Window), whose default tab it is now that tabs are on (#389).
async function launch(t, { resume, start, windowed = false }) {
  const ui = await mount(t)
  const { App, Window, render, fakeBridge, waitFor, window } = ui
  const snapshot = {
    eventWatermark: 10,
    config: {
      version: 5, revision: 1,
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' }, periodic_sync: '5m' },
      accounts: { [account]: {
        provider: 'github', url: 'https://example.invalid', username: 'demo',
        name: 'Demo User', email: 'demo@example.invalid', default_credential_type: 'token',
      } },
      sources: { [source]: {
        account, repos: Object.fromEntries(lastLaunch.map(({ repo }) => [repo, {}])),
        repoOrder: lastLaunch.map(({ repo }) => repo),
      } },
      mirrors: {},
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: 'darwin',
    ...(resume ? { statusResume: { savedAt: '2026-01-01T10:00:00Z', rows: resume } } : {}),
  }
  const fetchRun = Promise.withResolvers()
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'main',
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    GetStartupSnapshot: async () => snapshot,
    BeginStatus: async () => {},
    RunTask: async (task) => {
      assert.equal(task, 'fetch-all')
      emit('fetch:allstart', 20, '9', start)
      await fetchRun.promise
      emit('fetch:alldone', 21, '9', {})
      return 'finished'
    },
    CheckGlobalIdentity: async () => ({ hasName: false, hasEmail: false }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetAutostart: async () => false,
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    ListRemotes: async () => ({ remotes: [], remoteEditors: [] }),
    GetAllStatus: async () => lastLaunch,
    CredentialVerify: async () => ({ primary: 'ok', pat: 'none', status: 'ok' }),
  })
  function emit(name, sequence, operationID, payload) {
    native.emit(name, { schema: 1, sequence, operationID, configRevision: 1, payload })
  }
  const app = render(windowed ? Window : App)
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'BeginStatus')))
  const shows = (needle) => window.document.body.textContent.includes(needle)
  const pending = () => window.document.querySelectorAll('.status-pending').length
  // The status pass of the current load reads every working tree again
  // and reports them; revision 2 says the config changed meanwhile.
  async function readTrees(rows, { revision = 1, sequence = 11, runs = true } = {}) {
    const [passID] = native.calls.findLast((c) => c.name === 'BeginStatus').args
    emit('status:batch', sequence, '7', { passID, revision, items: rows, done: true })
    if (runs) await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RunTask')))
  }
  const finish = async () => {
    await app.unmount()
    assert.deepEqual(native.unexpected, [])
  }
  return { ...ui, native, emit, shows, pending, readTrees, endFetch: () => fetchRun.resolve(), finish }
}

test('a fresh snapshot shows at once, marked as refreshing, and fetches no clone', async (t) => {
  const { native, shows, pending, readTrees, endFetch, waitFor, get, repoStates, window, finish } = await launch(t, {
    resume: lastLaunch, start: { partial: true, repos: [] },
  })
  // Before the status pass reports anything, the rows show the last launch.
  assert.equal(pending(), 0, 'a row waits for the status pass')
  assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'behind')
  assert.equal(get(repoStates)[`${source}/${behindRepo}`].behind, 2)
  assert.ok(shows('Refreshing…'))

  // The working trees are read again: what they say now wins.
  await readTrees([status(behindRepo, 'clean'), status(cleanRepo, 'clean')])
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'clean'))
  assert.ok(shows('Refreshing…'), 'the mark stays until the fetch run ends')
  assert.equal(window.document.querySelectorAll('.dot.spinning').length, 0, 'a trusted clone shows as fetching')

  endFetch()
  await waitFor(() => assert.ok(!shows('Refreshing…')))
  const names = native.calls.map((c) => c.name)
  assert.equal(names.filter((n) => n === 'RunTask').length, 1)
  for (const name of ['FetchRepo', 'RefreshStatus']) {
    assert.ok(!names.includes(name), `a fresh snapshot called ${name}`)
  }
  await finish()
})

test('a stale snapshot is not shown: the rows wait, every clone fetches, marked as refreshing', async (t) => {
  // Go found the snapshot too old, or from another config revision: no
  // statusResume, and a run of every clone (no payload).
  const { native, shows, pending, readTrees, endFetch, waitFor, get, repoStates, finish } = await launch(t, { resume: null, start: null })
  assert.equal(pending(), 2, 'a row shows a status before the status pass')
  assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'unknown')
  assert.ok(shows('Refreshing…'))

  await readTrees(lastLaunch)
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'behind'))
  assert.ok(shows('Refreshing…'))
  endFetch()
  await waitFor(() => assert.ok(!shows('Refreshing…')))
  assert.equal(native.calls.filter((c) => c.name === 'RunTask').length, 1)
  await finish()
})

test('the main window\'s default tab shows a fresh snapshot at once (#389)', async (t) => {
  const { native, shows, pending, readTrees, endFetch, waitFor, get, repoStates, window, finish } = await launch(t, {
    resume: lastLaunch, start: { partial: true, repos: [] }, windowed: true,
  })
  await waitFor(() => assert.ok(window.document.querySelector('[role="tab"][aria-selected="true"]')))
  assert.match(window.document.querySelector('[role="tab"][aria-selected="true"]').textContent, /This computer/)
  assert.equal(pending(), 0, 'a row of the default tab waits for the status pass')
  assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'behind')
  assert.ok(shows('Refreshing…'))
  await readTrees(lastLaunch)
  endFetch()
  await waitFor(() => assert.ok(!shows('Refreshing…')))
  assert.ok(!native.calls.some((c) => c.name === 'FetchRepo'))
  await finish()
})

test('a stale snapshot stays marked while a fetch run another caller started goes on', async (t) => {
  // A server came back during the status pass, and the network watcher
  // started a run of every clone before the startup one: the startup call
  // joins it, and the mark waits for that run to end.
  const { native, emit, shows, readTrees, waitFor, get, repoStates, finish } = await launch(t, { resume: null, start: null })
  emit('fetch:allstart', 12, '8', null)
  await readTrees(lastLaunch, { sequence: 13, runs: false })
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'behind'))
  await settle()
  assert.ok(shows('Refreshing…'), 'the mark went away while the fetch run goes on')
  assert.ok(!native.calls.some((c) => c.name === 'RunTask'), 'the startup started a second run')
  emit('fetch:alldone', 14, '8', {})
  await waitFor(() => assert.ok(!shows('Refreshing…')))
  await finish()
})

test('a stale snapshot stays marked when a later load replaces the first one', async (t) => {
  // The config changed during the first status pass: a second load takes
  // over, which is no cold start, and the mark carries on until its pass
  // and its fetch run end.
  const { native, shows, readTrees, endFetch, waitFor, get, repoStates, finish } = await launch(t, { resume: null, start: null })
  await readTrees([], { revision: 2, runs: false })
  await waitFor(() => assert.equal(native.calls.filter((c) => c.name === 'BeginStatus').length, 2))
  await settle()
  assert.ok(shows('Refreshing…'), 'the replaced load took the mark away')
  await readTrees(lastLaunch, { sequence: 15 })
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${behindRepo}`].status, 'behind'))
  assert.ok(shows('Refreshing…'), 'the mark went away before the fetch run ended')
  endFetch()
  await waitFor(() => assert.ok(!shows('Refreshing…')))
  await finish()
})
