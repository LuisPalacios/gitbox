import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// A log request for a remote session the main window shows (#388, #461):
// Go asks for the connection log of a host it opens in the window, from a
// hand-off that reaches a running window or from the window's own launch.
// The request reaches the window before the host's tab is on screen, so
// the window keeps it until a view that can show the log takes it. The
// host is either connected, and its dashboard replaces the connection
// card, or still connecting, with the card on screen, in tabs view or in
// pill view (#390), where the bar over the card has no switcher. Every
// case ends with the host's connection log open, once. The hosts and accounts are
// fixtures: no host, no server, no token.
const alias = 'alpha'
const remoteID = `remote:${alias}`

const LOCAL = { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false }

function snapshot(account, source) {
  return {
    eventWatermark: 10,
    config: {
      version: 5, revision: 1,
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' } },
      freshness: {
        choices: { periodicSync: 'off', maxFetchAge: '24h', idleSweep: 'on' }, off: true,
        periodicSyncChoices: ['off', '1m', '5m', '15m', '30m'], maxFetchAgeChoices: ['1h', '6h', '12h', '24h'], idleSweepChoices: ['on', 'off'],
      },
      accounts: { [account]: {
        provider: 'github', url: 'https://example.invalid', username: account,
        name: account, email: `${account}@example.invalid`, default_credential_type: 'token',
      } },
      sources: { [source]: { account, repos: {}, repoOrder: [] } },
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: 'linux',
  }
}

// openWindow mounts the main window in view (tabs or pill). held are the
// sessions Go holds at start, beside the local one: a launch opened them
// and asked for their log before the window listened, so Go sends those
// requests again when the window asks (ReplayLogRequests). connecting
// keeps alpha connecting, with its connection card on screen.
async function openWindow(t, { view = 'tabs', held = false, connecting = false } = {}) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window } = ui
  const state = connecting ? 'connecting' : 'connected'
  const alpha = { id: remoteID, kind: 'remote', alias, state, capabilities: { sshLaunch: true } }
  const go = [{ id: 'local', kind: 'local', state: 'connected', capabilities: { ...LOCAL } }, ...(held ? [alpha] : [])]
  let shown = held ? remoteID : 'local'
  let sequence = 100
  const emit = (name, payload, session) => native.emit(name, { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload, ...(session ? { session } : {}) })
  const connectedInfo = { state: 'connected', alias, serverOS: 'linux', serverArch: 'amd64', remoteEditors: [] }
  let remoteInfo = connecting ? { state, alias } : connectedInfo
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'main',
    GetViewMode: async () => ({ mode: view, saved: view }),
    // A launch shows the host it held; OpenSession shows the one it opens.
    ListSessions: async () => go.map((s) => ({ ...s, ...(s.id === shown ? { active: true } : {}) })),
    OpenSession: async (id) => {
      if (!go.some((s) => s.id === id)) go.push({ ...alpha })
      shown = id
      return { ...go.find((s) => s.id === id) }
    },
    SetTabOrder: async () => {},
    // Go's replay of the log requests made before the window listened.
    ReplayLogRequests: async () => { if (held) emit('remote:show-log', null, remoteID) },
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    BeginStatus: async () => {},
    RunTask: async () => 'finished',
    CheckGlobalIdentity: async () => ({ hasName: true, hasEmail: true }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetAutostart: async () => false,
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    GetLanguage: async () => 'en',
    GetOS: async () => 'darwin',
    GetRemoteTint: async () => '#8b5cf6',
    RemoteLog: async () => ['fixture: dialing alpha'],
    ListRemotes: async () => ({ remotes: [{ alias, state }], remoteEditors: [] }),
    GetStartupSnapshot: async () => snapshot('home', 'homesrc'),
    GetAllStatus: async () => [],
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
  }, {}, {
    [remoteID]: {
      RemoteInfo: async () => remoteInfo,
      GetStartupSnapshot: async () => snapshot('work', 'worksrc'),
      GetAllStatus: async () => [],
      RefreshStatus: async () => { emit('status:updated', [], remoteID) },
      GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    },
  })
  render(Window)
  // This computer's session loads as the window always does.
  const begun = (session) => native.calls.filter((c) => c.name === 'BeginStatus' && c.session === session)
  await waitFor(() => assert.equal(begun(undefined).length, 1))
  emit('status:batch', { passID: begun(undefined)[0].args[0], revision: 1, items: [], done: true })
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'Reconcile' && c.session === undefined)))

  const logs = () => ui.screen.queryAllByRole('region', { name: 'Connection log' })
  // alphaShows waits for alpha on screen: its dashboard once its first
  // load ends, or its connection card while it connects.
  const alphaShows = async () => {
    if (remoteInfo.state === 'connecting') {
      await waitFor(() => assert.match(ui.screen.getByRole('heading', { level: 1 }).textContent, /Connecting to alpha/))
      return
    }
    await waitFor(() => assert.equal(begun(remoteID).length, 1))
    emit('status:batch', { passID: begun(remoteID)[0].args[0], revision: 1, items: [], done: true }, remoteID)
    await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RefreshStatus' && c.session === remoteID)))
    await waitFor(() => assert.equal(window.document.querySelector('.remote-offline-banner'), null))
  }
  // connect is Go's remote:state when alpha's connection comes up: an
  // event of this computer's client, as the connection's events are.
  const connect = () => {
    remoteInfo = connectedInfo
    native.emit('remote:state', { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload: connectedInfo, session: remoteID, client: true })
  }
  return { ...ui, native, emit, logs, alphaShows, connect }
}

for (const view of ['tabs', 'pill']) {
  for (const connecting of [false, true]) {
    const host = `${connecting ? 'a connecting host' : 'a connected host'} in ${view} view`

    test(`a hand-off with its log opens the log of ${host}`, async (t) => {
      const ui = await openWindow(t, { view, connecting })
      // Another process hands alpha over with its log (#388): Go opens it,
      // tells the window to show it, then asks for its log, all before
      // alpha's shell exists.
      ui.emit('session:focus', { id: remoteID, kind: 'remote', alias, state: connecting ? 'connecting' : 'connected', capabilities: { sshLaunch: true } })
      ui.emit('remote:show-log', null, remoteID)
      await ui.alphaShows()
      await ui.waitFor(() => assert.equal(ui.logs().length, 1, 'alpha\'s connection log is open'))
      assert.deepEqual(ui.native.unexpected, [])
    })

    test(`a launch's log request opens the log of ${host} the window holds at start`, async (t) => {
      // The window's own launch (#461): Go opened alpha and asked for its
      // log before the window listened, and sends the request again when
      // asked.
      const ui = await openWindow(t, { view, held: true, connecting })
      await ui.alphaShows()
      await ui.waitFor(() => assert.equal(ui.logs().length, 1, 'alpha\'s connection log is open'))
      assert.ok(ui.native.calls.some((c) => c.name === 'ReplayLogRequests'))
      assert.deepEqual(ui.native.unexpected, [])
    })
  }
}

test('in pill view a host that connects after its log opened shows no second log', async (t) => {
  // The drawer over the card took the request; once alpha connects, its
  // dashboard and switcher replace the card, and nothing opens the log
  // again.
  const ui = await openWindow(t, { view: 'pill', held: true, connecting: true })
  await ui.alphaShows()
  await ui.waitFor(() => assert.equal(ui.logs().length, 1, 'alpha\'s connection log is open'))
  ui.connect()
  await ui.alphaShows()
  await ui.waitFor(() => assert.ok(ui.screen.getByRole('button', { name: /Click to (open|switch)/ })))
  assert.ok(ui.logs().length <= 1, `${ui.logs().length} connection logs are open`)
  assert.deepEqual(ui.native.unexpected, [])
})

// remoteWindow mounts the window from an explicit --remote launch.
// Alpha is still connecting, so its connection card
// is on screen. showLog is a launch with --show-log, whose request Go
// keeps until the card asks (ReplayLogRequests): the request of the
// window's own session, untagged, from this computer's client.
async function remoteWindow(t, { showLog }) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window } = ui
  let sequence = 100
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'remote',
    GetLanguage: async () => 'en',
    GetOS: async () => 'darwin',
    GetRemoteTint: async () => '#8b5cf6',
    RemoteInfo: async () => ({ state: 'connecting', alias }),
    RemoteLog: async () => ['fixture: dialing alpha'],
    ReplayLogRequests: async () => {
      if (showLog) native.emit('remote:show-log', { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload: null, client: true })
    },
  })
  render(Window)
  await waitFor(() => assert.match(ui.screen.getByRole('heading', { level: 1 }).textContent, /Connecting to alpha/))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'ReplayLogRequests')))
  const logs = () => ui.screen.queryAllByRole('region', { name: 'Connection log' })
  return { ...ui, native, logs }
}

test('a remote window launched with --show-log opens its log over the connection card', async (t) => {
  const ui = await remoteWindow(t, { showLog: true })
  await ui.waitFor(() => assert.equal(ui.logs().length, 1, 'alpha\'s connection log is open'))
  assert.deepEqual(ui.native.unexpected, [])
})

test('a remote window launched without --show-log keeps its log closed', async (t) => {
  const ui = await remoteWindow(t, { showLog: false })
  await new Promise((resolve) => setTimeout(resolve, 200))
  assert.equal(ui.logs().length, 0)
  assert.deepEqual(ui.native.unexpected, [])
})
