import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The tabs of the main window, its default view (#387, #389): this
// computer and a remote host, each in its own tab. A fresh window shows
// this computer as its one tab. Switching tabs shows each session's own accounts,
// notices, pending counters, repositories, mirrors, PRs and settings, with
// nothing left from the other; a modal stays with the tab that opened it;
// a closed tab reopens within its lifetime with its status and no new
// load. Go shows a session in its tab (session:focus, #388): one another
// process hands over, one Connect opens, and the ones it holds at start;
// a log request reaches its tab when the tab shows; a host another process
// owns goes there with no tab and no notice; the app's update shows in
// every tab. In pill view (#390) the same sessions have no tab bar: the
// host switcher, the pill, switches the window in place with the same
// isolation, closes the session on screen, and the window follows Go's
// view mode at once. The hosts, accounts and repositories are fixtures: no
// host, no server, no token.
const homeAccount = 'home'
const workAccount = 'work'
const alias = 'alpha'
const remoteID = `remote:${alias}`

function status(source, account, repo, state) {
  return {
    source, repo, state, account, path: `/fixture/${source}/${repo}`, ahead: state === 'ahead' ? 1 : 0,
    behind: state === 'behind' ? 2 : 0, modified: state === 'dirty' ? 1 : 0, untracked: 0, conflicts: 0,
  }
}

const homeRows = [status('homesrc', homeAccount, 'example/home-dirty', 'dirty'), status('homesrc', homeAccount, 'example/home-clean', 'clean')]
const workRows = [status('worksrc', workAccount, 'example/work-behind', 'behind'), status('worksrc', workAccount, 'example/work-ahead', 'ahead'), status('worksrc', workAccount, 'example/work-clean', 'clean')]

function snapshot({ account, name, source, rows, mirrors, periodic }) {
  return {
    eventWatermark: 10,
    config: {
      version: 5, revision: 1,
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' } },
      // The session's freshness as Go resolves it (#436).
      freshness: {
        choices: { periodicSync: periodic, maxFetchAge: '24h', idleSweep: 'on' }, off: periodic === 'off',
        periodicSyncChoices: ['off', '1m', '5m', '15m', '30m'], maxFetchAgeChoices: ['1h', '6h', '12h', '24h'], idleSweepChoices: ['on', 'off'],
      },
      accounts: { [account]: {
        provider: 'github', url: 'https://example.invalid', username: account,
        name, email: `${account}@example.invalid`, default_credential_type: 'token',
      } },
      sources: { [source]: { account, repos: Object.fromEntries(rows.map(({ repo }) => [repo, {}])), repoOrder: rows.map(({ repo }) => repo) } },
      mirrors,
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: source === 'homesrc' ? 'darwin' : 'linux',
  }
}

const home = snapshot({
  account: homeAccount, name: 'Home Account', source: 'homesrc', rows: homeRows, periodic: '15m',
  mirrors: { backup: { account_src: homeAccount, account_dst: homeAccount, repos: { 'example/home-clean': { direction: 'push', origin: 'src' } }, repoOrder: ['example/home-clean'] } },
})
const work = snapshot({ account: workAccount, name: 'Work Account', source: 'worksrc', rows: workRows, periodic: 'off', mirrors: {} })

// remoteSession is a remote session as Go reports it.
const remoteSession = (id) => ({ id, kind: 'remote', alias: id.slice('remote:'.length), state: 'connected', capabilities: { sshLaunch: true } })

// openWindow mounts the window; held are the sessions Go holds beside the
// local one at start, ownedElsewhere the hosts another process owns, and
// view Go's view mode at start (#390), which setView changes as
// SetViewMode does.
async function openWindow(t, { held = [], ownedElsewhere = [], view = 'tabs' } = {}) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window } = ui
  // The sessions Go holds: the local default one, and alpha once opened.
  const go = [{ id: 'local', kind: 'local', state: 'connected', capabilities: { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false } }, ...held]
  const connected = { state: 'connected', alias, serverOS: 'linux', serverArch: 'amd64', remoteEditors: [] }
  let sequence = 100
  let mode = view
  const emit = (name, payload, session) => native.emit(name, { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload, ...(session ? { session } : {}) })
  // goOpen is Go's openSession: it opens id, or reopens its closed tab.
  const goOpen = (id) => {
    let s = go.find((x) => x.id === id)
    if (!s) go.push(s = remoteSession(id))
    delete s.closed
    return { ...s }
  }
  const common = {
    MarkStartup: async () => {},
    // The main window: tabs are its default, as Go reports it (#389).
    GetWindowMode: async () => 'main',
    GetViewMode: async () => ({ mode, saved: mode }),
    ListSessions: async () => go.map((s) => ({ ...s })),
    OpenSession: async (id) => goOpen(id),
    // Go's Connect in a window with tabs (#388): it opens the host as a tab
    // and tells the window to show it, or hands the request to the process
    // that owns the host, and opens nothing here.
    ConnectRemote: async (a) => {
      if (!ownedElsewhere.includes(a)) emit('session:focus', goOpen(`remote:${a}`))
      return {}
    },
    CloseSession: async (id) => { go.find((x) => x.id === id).closed = true },
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    BeginStatus: async () => {},
    RunTask: async () => 'finished',
    CheckGlobalIdentity: async () => ({ hasName: false, hasEmail: false }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetAutostart: async () => false,
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    CredentialVerify: async () => ({ primary: 'ok', pat: 'none', status: 'ok' }),
    GetMirrorStatus: async () => {},
    CheckAllMirrorStatus: async () => {},
    GetLanguage: async () => 'en',
    GetUIMode: async () => 'advanced',
    GetOS: async () => 'darwin',
    GetRemoteTint: async () => '#8b5cf6',
    RemoteLog: async () => [],
    ListRemotes: async () => ({ remotes: [{ alias, state: 'connected' }, { alias: 'beta', state: 'connected', open: true }], remoteEditors: [] }),
    // This computer's own answers.
    GetStartupSnapshot: async () => home,
    GetAllStatus: async () => homeRows,
    GetPRSettings: async () => ({ enabled: true, includeDrafts: false }),
  }
  const native = fakeBridge(window, common, {}, {
    // The remote host's answers, through SessionCall.
    [remoteID]: {
      RemoteInfo: async () => connected,
      GetStartupSnapshot: async () => work,
      GetAllStatus: async () => workRows,
      RefreshStatus: async () => { emit('status:updated', workRows, remoteID) },
      GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    },
  })
  const begun = (session) => native.calls.filter((c) => c.name === 'BeginStatus' && c.session === session)
  render(Window)

  // This computer's tab loads as the window always did.
  await waitFor(() => assert.equal(begun(undefined).length, 1))
  emit('status:batch', { passID: begun(undefined)[0].args[0], revision: 1, items: homeRows, done: true })
  if (view === 'tabs') await waitFor(() => assert.ok(ui.screen.getByRole('tablist', { name: 'Open sessions' })))
  else await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'GetViewMode')))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'Reconcile' && c.session === undefined)))
  const tablist = ui.screen.queryByRole('tablist', { name: 'Open sessions' })
  // tab looks the tab up each time: the tab bar comes and goes with the view.
  const tab = (id) => window.document.querySelector(`[role="tablist"] [role="tab"][data-session="${id}"]`)
  // pill is the host switcher's trigger: the one of the session on screen.
  const pill = () => ui.screen.getByRole('button', { name: /Click to (open|switch)/ })
  // alphaLoads finishes the first load of alpha's session, on screen.
  const alphaLoads = async () => {
    await waitFor(() => assert.equal(begun(remoteID).length, 1))
    emit('status:batch', { passID: begun(remoteID)[0].args[0], revision: 1, items: workRows, done: true }, remoteID)
    await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RefreshStatus' && c.session === remoteID)))
    await waitFor(() => assert.equal(window.document.querySelector('.remote-offline-banner'), null))
    if (mode !== 'tabs') {
      await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^alpha /))
      return
    }
    await waitFor(() => assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true'))
    assert.equal(tab('local').getAttribute('aria-selected'), 'false')
  }
  // setView is SetViewMode: Go records the mode and tells the window.
  const setView = (next) => { mode = next; emit('session:view', next) }
  return { ...ui, native, go, emit, tab, tablist, pill, alphaLoads, setView }
}

// chooseHost picks alias in the host switcher.
async function chooseHost({ screen, fireEvent, waitFor, within }, name) {
  // The switcher loads in a chunk of its own when the dashboard mounts.
  await fireEvent.click(await waitFor(() => screen.getByRole('button', { name: /Click to open/ })))
  const menu = await waitFor(() => screen.getByRole('menu'))
  const item = within(menu).getByRole('menuitem', { name })
  await fireEvent.click(item)
  return item
}

async function tabbedWindow(t) {
  const ui = await openWindow(t)
  assert.equal(ui.tab('local').getAttribute('aria-selected'), 'true')
  // The host switcher opens alpha as a tab, through Go's Connect.
  await chooseHost(ui, /alpha/)
  assert.deepEqual(ui.native.calls.filter((c) => c.name === 'ConnectRemote').map((c) => c.args[0]), [alias])
  await ui.alphaLoads()
  return ui
}

// visible is the text on screen: the dashboard of the active tab, plus the
// modals of hidden tabs, which jsdom keeps in the text, so the checks below
// look for dashboard text only.
const text = (window) => window.document.body.textContent

test('a fresh window shows this computer as its one tab', async (t) => {
  const { tablist, tab, native } = await openWindow(t)
  assert.equal(tablist.querySelectorAll('[role="tab"]').length, 1)
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.match(tab('local').textContent, /This computer/)
  assert.ok(native.calls.some((c) => c.name === 'MultiSessionEnabled'))
  assert.deepEqual(native.unexpected, [])
})

test('the app\'s update shows in a remote tab too', async (t) => {
  const { screen, waitFor, emit, tab } = await tabbedWindow(t)
  assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true')
  // Go tells the window's default session; the pill is the app's.
  emit('update:available', { available: true, current: '1.0.0', latest: '9.9.9', url: 'https://example.invalid/release', selfUpdate: true })
  await waitFor(() => assert.ok(screen.getByRole('button', { name: '9.9.9 available' })))
})

test('switching tabs shows each session alone, and a modal stays with its tab', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, within, window, tab, emit, native, get, activeSession, defaultBundle } = ui
  const shows = (needle) => text(window).includes(needle)
  const settingButton = (label) => within(screen.getByRole('region', { name: /^Session/ })).getByRole('button', { name: label })
  const healthRings = () => window.document.querySelectorAll('.topbar .health-ring').length
  const pendingBadge = () => window.document.querySelector('.topbar .health-badge')?.textContent
  const accountsShown = () => [...window.document.querySelectorAll('nav.side button.nav[title]')].map((b) => b.title).filter((k) => k === homeAccount || k === workAccount)

  // alpha on screen: its account, repositories and counters, and nothing of this computer's.
  assert.notEqual(get(activeSession), defaultBundle)
  assert.deepEqual(accountsShown(), [workAccount])
  assert.ok(shows('worksrc'))
  assert.ok(shows('work-behind'))
  assert.ok(!shows('homesrc') && !shows('home-dirty'), 'this computer\'s accounts and repositories are gone')
  assert.equal(pendingBadge(), '2', 'alpha counts its own two clones that need me')
  assert.equal(healthRings(), 1, 'alpha has no mirrors')
  assert.equal(window.document.querySelector('.pr-badge'), null, 'alpha shows no PRs')

  // Back to this computer.
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  assert.equal(get(activeSession), defaultBundle)
  assert.deepEqual(accountsShown(), [homeAccount])
  assert.ok(shows('homesrc') && shows('home-dirty'))
  assert.ok(!shows('worksrc') && !shows('work-behind'), 'alpha\'s accounts and repositories are gone')
  assert.equal(pendingBadge(), '1')
  assert.equal(healthRings(), 2, 'this computer has its mirror ring')

  // This computer's PRs and notice stay on its tab.
  emit('pr:refreshed', { accountKey: homeAccount, byRepo: { 'example/home-dirty': { authored: [{ number: 7, title: 'Fixture change', url: 'https://example.invalid/pr/7', author: homeAccount, updated: '', isDraft: false, repoFull: 'example/home-dirty' }], reviewRequested: [] } } })
  await waitFor(() => assert.ok(window.document.querySelector('.pr-badge')))
  defaultBundle.pushNotice('info', 'Only on this computer')
  await waitFor(() => assert.ok(screen.getByText('Only on this computer')))

  // Its session settings: a 15-minute periodic fetch and PR badges on.
  await fireEvent.click(screen.getByTitle('Settings'))
  await waitFor(() => assert.ok(settingButton('15m')))
  assert.ok(settingButton('15m').classList.contains('theme-active'))

  // alpha again: none of that, its own settings, and a modal of its own.
  await fireEvent.click(tab(remoteID))
  await waitFor(() => assert.ok(shows('worksrc')))
  assert.equal(window.document.querySelector('.pr-badge'), null, 'this computer\'s PRs are gone')
  assert.equal(screen.queryByText('Only on this computer'), null, 'this computer\'s notice is gone')
  assert.equal(screen.queryByRole('region', { name: /^Session/ }), null, 'alpha keeps its own settings panel closed')
  await fireEvent.click(screen.getByTitle('Settings'))
  await waitFor(() => assert.ok(settingButton('15m')))
  assert.ok(!settingButton('15m').classList.contains('theme-active'), 'alpha fetches on its own schedule')
  await fireEvent.click(screen.getByTitle('Settings'))

  await fireEvent.click(screen.getAllByRole('button', { name: /Add account/ })[0])
  const dialog = await waitFor(() => screen.getByRole('dialog'))
  const field = within(dialog).getAllByRole('textbox')[0]
  await fireEvent.input(field, { target: { value: 'typed-on-alpha' } })

  // The modal stays with alpha: hidden on this computer's tab, back as it was on alpha's.
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.ok(shows('homesrc')))
  assert.equal(screen.queryByRole('dialog'), null, 'alpha\'s modal does not follow the switch')
  assert.ok(screen.getByText('Only on this computer'), 'this computer kept its notice')
  await fireEvent.click(tab(remoteID))
  const back = await waitFor(() => screen.getByRole('dialog'))
  assert.equal(within(back).getAllByRole('textbox')[0].value, 'typed-on-alpha')

  // Go follows the tab on screen, for the bindings that act on Go's active session.
  const switches = native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0])
  assert.deepEqual(switches, [remoteID, 'local', remoteID, 'local', remoteID])
  assert.deepEqual(native.unexpected, [])
})

test('a closed tab reopens with its status at once and starts no load', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, within, window, tab, tablist, native, go } = ui
  const shows = (needle) => text(window).includes(needle)

  await fireEvent.click(within(tablist).getByRole('button', { name: 'Close the tab of alpha' }))
  await waitFor(() => assert.equal(tab(remoteID), null))
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.ok(native.calls.some((c) => c.name === 'CloseSession' && c.args[0] === remoteID))
  assert.equal(go.find((s) => s.id === remoteID).closed, true, 'Go keeps the session for the closed-tab lifetime')
  assert.ok(shows('homesrc'))
  assert.equal(within(tablist).queryByRole('button', { name: 'Close the tab of This computer' }), null, 'the window\'s own tab never closes')

  const before = native.calls.length
  const item = await chooseHost(ui, /alpha/)
  assert.match(item.textContent, /Tab closed, still connected/)
  await waitFor(() => assert.equal(tab(remoteID)?.getAttribute('aria-selected'), 'true'))
  // Its status is there at once.
  assert.ok(shows('worksrc') && shows('work-behind'))
  assert.equal(window.document.querySelector('.remote-offline-banner'), null)
  const since = native.calls.slice(before).filter((c) => c.session === remoteID).map((c) => c.name)
  for (const name of ['RemoteInfo', 'GetStartupSnapshot', 'BeginStatus', 'GetAllStatus', 'RunTask', 'Reconcile']) {
    assert.ok(!since.includes(name), `reopening the tab called ${name}`)
  }
  assert.deepEqual(native.unexpected, [])
})

test('Go shows a handed-over session in its tab, with the log it asked for', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, within, tab, emit, native } = ui
  const log = () => screen.queryByRole('region', { name: 'Connection log' })
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  assert.equal(log(), null)

  // Another process hands alpha over with its log (#388): Go shows alpha's
  // session, then asks alpha for its log, while alpha's tab is still hidden.
  emit('session:focus', { ...remoteSession(remoteID) })
  emit('remote:show-log', null, remoteID)
  await waitFor(() => assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true'))
  await waitFor(() => assert.ok(log(), 'the log request waited for alpha\'s tab'))

  // The request was for that one showing: alpha's next return shows no log.
  await fireEvent.click(within(log()).getByRole('button', { name: 'Close' }))
  await waitFor(() => assert.equal(log(), null))
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  await fireEvent.click(tab(remoteID))
  await waitFor(() => assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true'))
  assert.equal(log(), null)
  assert.deepEqual(native.unexpected, [])
})

test('the sessions Go holds at start get their tabs, and a host owned elsewhere opens none', async (t) => {
  // A launch with --open-session (#388): Go opened alpha before the window
  // listened, and keeps another host's closed tab.
  const ui = await openWindow(t, { held: [remoteSession(remoteID), { ...remoteSession('remote:old'), closed: true }], ownedElsewhere: ['beta'] })
  const { screen, waitFor, tab, native, window } = ui
  await ui.alphaLoads()
  assert.equal(tab('remote:old'), null, 'a closed tab stays closed')
  assert.deepEqual(native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0]), [remoteID])

  // beta is open in another process: Connect hands it over there, and this
  // window opens no tab and shows no failure.
  await ui.fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  native.calls.length = 0
  await chooseHost(ui, /beta/)
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  assert.deepEqual(native.calls.filter((c) => c.name === 'ConnectRemote').map((c) => c.args[0]), ['beta'])
  assert.equal(tab('remote:beta'), null)
  assert.ok(!native.calls.some((c) => c.name === 'OpenSession'))
  assert.equal(window.document.querySelector('.notice'), null, 'no "tab did not open" notice')
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.deepEqual(native.unexpected, [])
})

// pillWindow opens a window in pill view and alpha through the pill.
async function pillWindow(t) {
  const ui = await openWindow(t, { view: 'pill' })
  const { window, pill } = ui
  assert.equal(ui.tablist, null, 'pill view has no tab bar')
  assert.ok(!window.document.querySelector('.window').classList.contains('tabbed'), 'nothing offsets the window for a tab bar')
  assert.match(pill().getAttribute('aria-label'), /^This computer/)
  const item = await chooseHost(ui, /alpha/)
  assert.match(item.textContent, /Not open/)
  assert.deepEqual(ui.native.calls.filter((c) => c.name === 'ConnectRemote').map((c) => c.args[0]), [alias])
  await ui.alphaLoads()
  return ui
}

// menuItem opens the pill's menu and returns its item named name.
async function menuItem({ screen, fireEvent, waitFor, within, pill }, name) {
  await fireEvent.click(pill())
  const menu = await waitFor(() => screen.getByRole('menu'))
  return within(menu).queryByRole('menuitem', { name })
}

test('in pill view the pill switches the window in place, one session at a time', async (t) => {
  const ui = await pillWindow(t)
  const { screen, fireEvent, waitFor, window, native, pill, tab, get, activeSession, defaultBundle } = ui
  const shows = (needle) => text(window).includes(needle)
  const accountsShown = () => [...window.document.querySelectorAll('nav.side button.nav[title]')].map((b) => b.title).filter((k) => k === homeAccount || k === workAccount)
  // Only the session on screen renders its dashboard: a hidden one shows nothing.
  const dashboards = () => window.document.querySelectorAll('.topbar').length

  // alpha on screen, in place: no tab bar, its own accounts and repositories.
  assert.equal(tab(remoteID), null)
  assert.equal(screen.queryByRole('tablist'), null)
  assert.notEqual(get(activeSession), defaultBundle)
  assert.equal(dashboards(), 1)
  assert.deepEqual(accountsShown(), [workAccount])
  assert.ok(shows('worksrc') && shows('work-behind'))
  assert.ok(!shows('homesrc') && !shows('home-dirty'), 'this computer\'s accounts and repositories are gone')
  // The pill counts this computer, still open behind it.
  assert.equal(pill().querySelector('.others')?.textContent, '+1')
  assert.match(pill().getAttribute('aria-label'), /Other sessions open in this window: 1/)

  // Back to this computer through the pill.
  const local = await menuItem(ui, /This computer/)
  await fireEvent.click(local)
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^This computer/))
  assert.equal(get(activeSession), defaultBundle)
  assert.equal(dashboards(), 1)
  assert.deepEqual(accountsShown(), [homeAccount])
  assert.ok(shows('homesrc') && shows('home-dirty'))
  assert.ok(!shows('worksrc') && !shows('work-behind'), 'alpha\'s accounts and repositories are gone')
  defaultBundle.pushNotice('info', 'Only on this computer')
  await waitFor(() => assert.ok(screen.getByText('Only on this computer')))

  // alpha keeps running behind the pill: the menu says it is connected.
  const alpha = await menuItem(ui, /alpha/)
  assert.match(alpha.textContent, /connected/)
  assert.match((await waitFor(() => screen.getByRole('menuitem', { name: /This computer/ }))).textContent, /On screen/)
  await fireEvent.click(alpha)
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^alpha /))
  assert.ok(shows('worksrc'))
  assert.equal(screen.queryByText('Only on this computer'), null, 'this computer\'s notice stays with it')
  assert.equal(dashboards(), 1)

  // Go follows the session on screen, and nothing loaded twice.
  assert.deepEqual(native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0]), [remoteID, 'local', remoteID])
  assert.equal(native.calls.filter((c) => c.name === 'GetStartupSnapshot' && c.session === remoteID).length, 1)
  assert.deepEqual(native.unexpected, [])
})

test('the pill closes the session on screen, and the session reopens at once', async (t) => {
  const ui = await pillWindow(t)
  const { screen, fireEvent, waitFor, window, native, go, pill } = ui
  const shows = (needle) => text(window).includes(needle)

  await fireEvent.click(await menuItem(ui, 'Close this session'))
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^This computer/))
  assert.ok(native.calls.some((c) => c.name === 'CloseSession' && c.args[0] === remoteID))
  assert.equal(go.find((s) => s.id === remoteID).closed, true, 'Go keeps the session for the closed-tab lifetime')
  assert.ok(shows('homesrc'))
  assert.equal(pill().querySelector('.others'), null, 'a closed session is not counted')
  assert.equal(await menuItem(ui, 'Close this session'), null, 'this computer closes only with the window')

  const before = native.calls.length
  const alpha = await waitFor(() => screen.getByRole('menuitem', { name: /alpha/ }))
  assert.match(alpha.textContent, /Closed, still connected/)
  await fireEvent.click(alpha)
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^alpha /))
  assert.ok(shows('worksrc') && shows('work-behind'))
  const since = native.calls.slice(before).filter((c) => c.session === remoteID).map((c) => c.name)
  for (const name of ['RemoteInfo', 'GetStartupSnapshot', 'BeginStatus', 'GetAllStatus', 'RunTask', 'Reconcile']) {
    assert.ok(!since.includes(name), `reopening the session called ${name}`)
  }
  assert.deepEqual(native.unexpected, [])
})

test('the window follows Go\'s view mode at once, between tabs and the pill', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, waitFor, window, native, tab, pill, setView } = ui
  const shows = (needle) => text(window).includes(needle)
  const before = native.calls.length

  // Tabs to pill: the tab bar goes, alpha stays on screen as it was.
  setView('pill')
  await waitFor(() => assert.equal(screen.queryByRole('tablist'), null))
  assert.ok(!window.document.querySelector('.window').classList.contains('tabbed'))
  assert.match(pill().getAttribute('aria-label'), /^alpha /)
  assert.ok(shows('worksrc') && !shows('homesrc'))

  // And back: both tabs return, alpha's selected.
  setView('tabs')
  await waitFor(() => assert.equal(tab(remoteID)?.getAttribute('aria-selected'), 'true'))
  assert.equal(tab('local').getAttribute('aria-selected'), 'false')
  assert.ok(window.document.querySelector('.window').classList.contains('tabbed'))
  assert.ok(shows('worksrc'))

  // Separate windows apply at the next launch (#391): the tabs stay.
  setView('windows')
  await waitFor(() => assert.equal(native.calls.filter((c) => c.name === 'GetViewMode').length, 4))
  assert.ok(tab(remoteID))

  // The switch reloaded nothing.
  const reloaded = native.calls.slice(before).map((c) => c.name)
  for (const name of ['RemoteInfo', 'GetStartupSnapshot', 'BeginStatus', 'GetAllStatus', 'Reconcile', 'OpenSession']) {
    assert.ok(!reloaded.includes(name), `switching the view called ${name}`)
  }
  assert.deepEqual(native.unexpected, [])
})
