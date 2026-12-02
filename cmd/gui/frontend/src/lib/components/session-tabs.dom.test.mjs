import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The tabs of the main window, its default view (#387, #389): this
// computer and a remote host, each in its own tab. A fresh window shows
// this computer as its one tab. Switching tabs shows each session's own accounts,
// notices, pending counters, repositories, PRs and settings, with
// nothing left from the other; a modal stays with the tab that opened it;
// a closed tab reopens within its lifetime with its status and no new
// load. Go shows a session in its tab (session:focus, #388): one another
// process hands over, one Connect opens, and the ones it holds at start;
// a log request reaches its tab when the tab shows; a host another process
// owns goes there with no tab and no notice; the app's update shows in
// every tab. The tabs sit below the logo bar, and the + after them opens,
// connects and manages the hosts; a host's ✕ ends its session (#474). In
// pill view (#390) the same sessions have no tab bar: the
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

function snapshot({ account, name, source, rows, periodic }) {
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
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: source === 'homesrc' ? 'darwin' : 'linux',
  }
}

const home = snapshot({ account: homeAccount, name: 'Home Account', source: 'homesrc', rows: homeRows, periodic: '15m' })
const work = snapshot({ account: workAccount, name: 'Work Account', source: 'worksrc', rows: workRows, periodic: 'off' })

// remoteSession is a remote session as Go reports it.
const remoteSession = (id) => ({ id, kind: 'remote', alias: id.slice('remote:'.length), state: 'connected', capabilities: { sshLaunch: true } })

// openWindow mounts the window; held are the sessions Go holds beside the
// local one at start, shown the one Go shows (a launch's --open-session
// shows the first held one; the hosts of the last quit leave this computer,
// #523), ownedElsewhere the hosts another process owns, and view Go's view
// mode at start (#390), which setView changes as SetViewMode does.
// remoteExtra adds answers of alpha's session.
async function openWindow(t, { held = [], shown = held.find((s) => !s.closed)?.id ?? 'local', ownedElsewhere = [], view = 'tabs', pendingManage = false, remoteExtra = {} } = {}) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window } = ui
  // The sessions Go holds: the local default one, and alpha once opened.
  const go = [{ id: 'local', kind: 'local', state: 'connected', capabilities: { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false } }, ...held]
  const connected = { state: 'connected', alias, serverOS: 'linux', serverArch: 'amd64', remoteEditors: [] }
  let sequence = 100
  let mode = view
  const emit = (name, payload, session) => native.emit(name, { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload, ...(session ? { session } : {}) })
  const requestManage = () => { pendingManage = true; emit('remote:manage', null) }
  // goOpen is Go's openSession: it opens id, or reopens its closed tab,
  // and shows it.
  let active = shown
  const goOpen = (id) => {
    let s = go.find((x) => x.id === id)
    if (!s) go.push(s = remoteSession(id))
    delete s.closed
    active = id
    return { ...s }
  }
  // The order of the host tabs Go saves at quit (#523).
  const tabOrders = []
  const common = {
    MarkStartup: async () => {},
    // The main window: tabs are its default, as Go reports it (#389).
    GetWindowMode: async () => 'main',
    GetViewMode: async () => ({ mode, saved: mode }),
    ListSessions: async () => go.map((s) => ({ ...s, ...(s.id === active ? { active: true } : {}) })),
    OpenSession: async (id) => goOpen(id),
    SetTabOrder: async (ids) => { tabOrders.push(ids) },
    // Go's Connect in a window with tabs (#388): it opens the host as a tab
    // and tells the window to show it, or hands the request to the process
    // that owns the host, and opens nothing here.
    ConnectRemote: async (a) => {
      if (!ownedElsewhere.includes(a)) emit('session:focus', goOpen(`remote:${a}`))
      return {}
    },
    CloseSession: async (id) => {
      go.find((x) => x.id === id).closed = true
      if (active === id) active = 'local'
    },
    // The ✕ of a host's tab (#474): Go ends the session for good.
    EndSession: async (id) => {
      go.splice(go.findIndex((x) => x.id === id), 1)
      if (active === id) active = 'local'
    },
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
    GetLanguage: async () => 'en',
    GetOS: async () => 'darwin',
    GetRemoteTint: async () => '#8b5cf6',
    RemoteLog: async () => [],
    ListRemotes: async () => ({ remotes: [{ alias, state: 'connected' }, { alias: 'beta', state: 'connected', open: true }], remoteEditors: [] }),
    // The + menu (#474): the Remote hosts page, my SSH configuration, and
    // saving a typed host.
    OpenRemotesWindow: async () => { requestManage(); return {} },
    TakeManageRemotesRequest: async () => {
      const requested = pendingManage
      pendingManage = false
      return requested
    },
    ListSSHHosts: async () => [{ alias: 'gamma', names: ['gamma', 'gamma.example.invalid'] }],
    AddRemote: async () => ({}),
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
      ...remoteExtra,
    },
    // A second host, for the tab order and the tab keys (#460); the rest of
    // its answers are the shared ones.
    'remote:beta': { RemoteInfo: async () => ({ ...connected, alias: 'beta' }), RefreshStatus: async () => { emit('status:updated', homeRows, 'remote:beta') } },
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
  return { ...ui, native, go, emit, tab, tablist, pill, alphaLoads, setView, requestManage, tabOrders }
}

// chooseHost picks alias in the + menu of the tabs (#474), or in pill view
// in the host switcher, the pill.
async function chooseHost({ screen, fireEvent, waitFor, within }, name) {
  // The switcher loads in a chunk of its own when the dashboard mounts.
  const opener = screen.queryByRole('button', { name: 'Open a remote host' })
    ?? await waitFor(() => screen.getByRole('button', { name: /Click to open/ }))
  await fireEvent.click(opener)
  const menu = await waitFor(() => screen.getByRole('menu'))
  const item = within(menu).getByRole('menuitem', { name })
  await fireEvent.click(item)
  return item
}

async function tabbedWindow(t, options = {}) {
  const ui = await openWindow(t, options)
  assert.equal(ui.tab('local').getAttribute('aria-selected'), 'true')
  // The + menu opens alpha as a tab, through Go's Connect.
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
  const { screen, waitFor, emit, tab, window } = await tabbedWindow(t)
  assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true')
  // Go tells the window's default session; the pill is the app's.
  emit('update:available', { available: true, current: '1.0.0', latest: '9.9.9', url: 'https://example.invalid/release', selfUpdate: true })
  const update = await screen.findByRole('button', { name: '9.9.9 available' })
  const top = window.document.querySelector('header.topbar')
  const below = (a, b) => !!(a.compareDocumentPosition(b) & window.Node.DOCUMENT_POSITION_FOLLOWING)
  assert.ok(top.contains(update), 'the update belongs to the logo bar')
  assert.ok(below(top.querySelector('.brand'), update))
  assert.ok(below(update, top.querySelector('.topbar-actions')))
})

test('switching tabs shows each session alone, and a modal stays with its tab', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, within, window, tab, emit, native, get, activeSession, defaultBundle } = ui
  const shows = (needle) => text(window).includes(needle)
  // The session section of Preferences (#475): This computer, or Host <alias>.
  const settingButton = (label) => within(window.document.querySelector('[data-section="session"]')).getByRole('button', { name: label })
  // What needs me counts on the tab.
  const pendingBadge = () => window.document.querySelector('[role="tablist"] .selected .count')?.textContent
  const accountsShown = () => [...window.document.querySelectorAll('nav.side button.nav[title]')].map((b) => b.title).filter((k) => k === homeAccount || k === workAccount)

  // alpha on screen: its account, repositories and counters, and nothing of this computer's.
  assert.notEqual(get(activeSession), defaultBundle)
  assert.deepEqual(accountsShown(), [workAccount])
  assert.ok(shows('worksrc'))
  assert.ok(shows('work-behind'))
  assert.ok(!shows('homesrc') && !shows('home-dirty'), 'this computer\'s accounts and repositories are gone')
  assert.equal(pendingBadge(), '2', 'alpha counts its own two clones that need me')
  assert.equal(window.document.querySelector('.pr-badge'), null, 'alpha shows no PRs')

  // Back to this computer.
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  assert.equal(get(activeSession), defaultBundle)
  assert.deepEqual(accountsShown(), [homeAccount])
  assert.ok(shows('homesrc') && shows('home-dirty'))
  assert.ok(!shows('worksrc') && !shows('work-behind'), 'alpha\'s accounts and repositories are gone')
  assert.equal(pendingBadge(), '1')

  // This computer's PRs and notice stay on its tab.
  emit('pr:refreshed', { accountKey: homeAccount, byRepo: { 'example/home-dirty': { authored: [{ number: 7, title: 'Fixture change', url: 'https://example.invalid/pr/7', author: homeAccount, updated: '', isDraft: false, repoFull: 'example/home-dirty' }], reviewRequested: [] } } })
  await waitFor(() => assert.ok(window.document.querySelector('.pr-badge')))
  defaultBundle.pushNotice('info', 'Only on this computer')
  assert.ok((await screen.findByText('Only on this computer')).closest('footer.status-footer'))

  // Its session settings: a 15-minute periodic fetch and PR badges on.
  await fireEvent.click(screen.getByTitle('Preferences'))
  await waitFor(() => assert.ok(settingButton('15m')))
  assert.equal(settingButton('15m').getAttribute('aria-pressed'), 'true')
  // Preferences take the place of the clones (#475): close them again.
  await fireEvent.click(screen.getByTitle('Preferences'))

  // alpha again: none of that, its own settings, and a modal of its own.
  await fireEvent.click(tab(remoteID))
  await waitFor(() => assert.ok(shows('worksrc')))
  assert.equal(window.document.querySelector('.pr-badge'), null, 'this computer\'s PRs are gone')
  assert.equal(screen.queryByText('Only on this computer'), null, 'this computer\'s notice is gone')
  assert.equal(window.document.querySelector('[data-section="session"]'), null, 'alpha keeps its own Preferences closed')
  await fireEvent.click(screen.getByTitle('Preferences'))
  await waitFor(() => assert.ok(settingButton('15m')))
  assert.equal(settingButton('15m').getAttribute('aria-pressed'), 'false', 'alpha fetches on its own schedule')
  await fireEvent.click(screen.getByTitle('Preferences'))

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

test('a host\'s ✕ disconnects its tab, and opening the host again connects anew', async (t) => {
  const ui = await tabbedWindow(t)
  const { fireEvent, waitFor, within, window, tab, tablist, native, go } = ui
  const shows = (needle) => text(window).includes(needle)
  const tabs = () => window.document.querySelector('[role="tablist"]')

  assert.equal(within(tablist).queryByRole('button', { name: /^Disconnect and close This computer/ }), null, 'the window\'s own tab has no ✕')
  await fireEvent.click(within(tabs()).getByRole('button', { name: 'Disconnect and close alpha' }))
  await waitFor(() => assert.equal(tab(remoteID), null))
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.ok(native.calls.some((c) => c.name === 'EndSession' && c.args[0] === remoteID))
  assert.ok(!native.calls.some((c) => c.name === 'CloseSession'), 'no closed-tab lifetime')
  assert.equal(go.find((s) => s.id === remoteID), undefined, 'Go ended the session')
  assert.ok(shows('homesrc'))
  assert.equal(within(tabs()).queryAllByRole('button', { name: /^Disconnect and close/ }).length, 0)

  // alpha is a saved host again: choosing it connects and loads it anew.
  const before = native.calls.length
  const item = await chooseHost(ui, /alpha/)
  assert.match(item.textContent, /Not open/)
  await waitFor(() => assert.equal(tab(remoteID)?.getAttribute('aria-selected'), 'true'))
  await waitFor(() => assert.ok(native.calls.slice(before).some((c) => c.name === 'GetStartupSnapshot' && c.session === remoteID)))
  // The new session loads to the end, as the first one did.
  const begun = () => native.calls.slice(before).filter((c) => c.name === 'BeginStatus' && c.session === remoteID)
  await waitFor(() => assert.equal(begun().length, 1))
  ui.emit('status:batch', { passID: begun()[0].args[0], revision: 1, items: workRows, done: true }, remoteID)
  await waitFor(() => assert.ok(native.calls.slice(before).some((c) => c.name === 'RefreshStatus' && c.session === remoteID)))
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

// The hosts of the last quit reopen in the background (#523): each gets its
// tab in Go's order while This computer stays on screen, a host Go holds
// later gets its tab on session:held, Go learns the tab order, and
// session:focus shows the host that was on screen once it connects.
test('the hosts of the last quit get their tabs while This computer stays on screen', async (t) => {
  const ui = await openWindow(t, { held: [remoteSession('remote:beta')], shown: 'local' })
  const { waitFor, tab, native, go, emit, tabOrders, window } = ui
  const hostTabs = () => [...window.document.querySelectorAll('[role="tablist"] [role="tab"]')].map((el) => el.dataset.session)
  await waitFor(() => assert.deepEqual(hostTabs(), ['local', 'remote:beta']))
  assert.equal(tab('local').getAttribute('aria-selected'), 'true', 'This computer stays on screen')
  await waitFor(() => assert.deepEqual(tabOrders.at(-1), ['remote:beta']))

  go.push(remoteSession(remoteID))
  emit('session:held', null)
  await waitFor(() => assert.deepEqual(hostTabs(), ['local', 'remote:beta', remoteID]))
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.ok(!native.calls.some((c) => c.name === 'OpenSession'), 'reopening shows no host')
  await waitFor(() => assert.deepEqual(tabOrders.at(-1), ['remote:beta', remoteID]))

  emit('session:focus', { ...go.find((s) => s.id === remoteID) })
  await ui.alphaLoads()
  assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true')
  assert.deepEqual(native.unexpected, [])
})

// pillWindow opens a window in pill view and alpha through the pill.
async function pillWindow(t) {
  const ui = await openWindow(t, { view: 'pill' })
  const { window, pill } = ui
  assert.equal(ui.tablist, null, 'pill view has no tab bar')
  assert.ok(!window.document.querySelector('.window').classList.contains('tabbed'), 'nothing offsets the window for a tab bar')
  assert.match(pill().getAttribute('aria-label'), /^This computer/)
  assert.equal(ui.screen.queryByRole('button', { name: 'Open a remote host' }), null, 'pill view has no +')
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

// landing is where a click on el lands (#465). jsdom has no layout, so it
// asks the stylesheets: an open dialog's backdrop that stacks over the
// window frame catches a click meant for the pill, the tabs or the logo
// bar, as it does in the app.
function landing(window, el) {
  const overlay = window.document.querySelector('.app:not(.inactive) .overlay')
  const frame = el.closest('.frame-head')
  if (!overlay || !frame) return el
  const z = (node) => Number(window.getComputedStyle(node).zIndex) || 0
  return z(overlay) >= z(frame) ? overlay : el
}

test('in pill view a dialog stays with its session when the pill switches', async (t) => {
  const ui = await pillWindow(t)
  const { screen, fireEvent, waitFor, within, window, pill } = ui
  const shows = (needle) => text(window).includes(needle)
  const blocked = (el) => window.getComputedStyle(el).pointerEvents === 'none'
  // click clicks el where the pointer would land.
  const click = (el) => fireEvent.click(landing(window, el))

  // A dialog on alpha, with something typed in it.
  await fireEvent.click(screen.getAllByRole('button', { name: /Add account/ })[0])
  const dialog = await waitFor(() => screen.getByRole('dialog'))
  await fireEvent.input(within(dialog).getAllByRole('textbox')[0], { target: { value: 'typed-on-alpha' } })

  // Above its backdrop only the pill stays live: the bar's buttons wait.
  assert.ok(!blocked(pill()), 'the pill stays live over the dialog')
  for (const title of ['Pull all', 'Fetch all', 'Preferences']) assert.ok(blocked(screen.getByTitle(title)), `${title} waits for the dialog`)
  assert.ok(blocked(window.document.querySelector('.topbar .logo-btn')), 'the sidebar button waits for the dialog')

  // The pill switches to this computer and leaves alpha's dialog open, out of sight.
  await click(pill())
  const menu = await waitFor(() => screen.getByRole('menu'))
  assert.ok(screen.queryByRole('dialog'), 'opening the pill keeps the dialog')
  await click(within(menu).getByRole('menuitem', { name: /This computer/ }))
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^This computer/))
  await waitFor(() => assert.ok(shows('homesrc')))
  assert.equal(screen.queryByRole('dialog'), null, 'alpha\'s dialog does not follow the switch')
  assert.ok(!blocked(screen.getByTitle('Preferences')), 'this computer has no dialog: its bar is live')

  // Escape here belongs to this computer: alpha's hidden dialog waits.
  await fireEvent.keyDown(window, { key: 'Escape' })

  // Back to alpha through the pill: the dialog as I left it.
  await click(pill())
  const back = await waitFor(() => screen.getByRole('menu'))
  await click(within(back).getByRole('menuitem', { name: /alpha/ }))
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^alpha /))
  const again = await waitFor(() => screen.getByRole('dialog'))
  assert.equal(within(again).getAllByRole('textbox')[0].value, 'typed-on-alpha')
  assert.deepEqual(ui.native.unexpected, [])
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

  // The switch reloaded nothing.
  const reloaded = native.calls.slice(before).map((c) => c.name)
  for (const name of ['RemoteInfo', 'GetStartupSnapshot', 'BeginStatus', 'GetAllStatus', 'Reconcile', 'OpenSession']) {
    assert.ok(!reloaded.includes(name), `switching the view called ${name}`)
  }
  assert.deepEqual(native.unexpected, [])
})

test('the tabs sit below the logo bar and each session ends in a two-line status footer', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, window, tab } = ui
  const doc = window.document
  const card = () => doc.querySelector('.app:not(.inactive)')
  const footer = () => card().querySelector(':scope > footer.status-footer')
  const summary = () => footer().querySelector('[data-status-summary]')
  const below = (a, b) => !!(a.compareDocumentPosition(b) & window.Node.DOCUMENT_POSITION_FOLLOWING)

  // The frame: the logo bar, then the tabs, then the card with the content.
  const topbar = doc.querySelector('header.topbar')
  const tablist = screen.getByRole('tablist', { name: 'Open sessions' })
  assert.ok(below(topbar, tablist), 'the tabs come after the logo bar')
  assert.ok(below(tablist, card()), 'the card comes after the tabs')
  assert.ok(footer(), 'the footer is inside the card')
  assert.ok(below(card().querySelector('.body'), footer()), 'the status footer follows the view')
  assert.equal(footer().querySelectorAll(':scope > .status-line').length, 2)
  assert.ok('frame' in doc.documentElement.dataset)
  // No rings and no host pill in tabs view.
  assert.equal(doc.querySelector('.health-ring'), null)
  assert.equal(screen.queryByRole('button', { name: /Click to (open|switch)/ }), null)
  assert.match(summary().textContent, /up to date/)
  assert.match(summary().textContent, /1 behind/)
  assert.doesNotMatch(summary().textContent, /local changes/)

  // alpha's band, tinted, and this computer's, grey, have the same thickness.
  assert.ok('remoteTint' in doc.documentElement.dataset, 'alpha paints its tint')
  const alphaBand = window.getComputedStyle(card()).borderTopWidth
  const alphaTop = window.getComputedStyle(topbar).paddingTop
  assert.equal(alphaBand, '4px')
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  assert.ok(!('remoteTint' in doc.documentElement.dataset), 'this computer is not tinted')
  assert.equal(window.getComputedStyle(card()).borderTopWidth, alphaBand)
  assert.equal(window.getComputedStyle(doc.querySelector('header.topbar')).paddingTop, alphaTop, 'the logo bar keeps its height')
  assert.equal(footer().querySelectorAll(':scope > .status-line').length, 2)
  assert.match(summary().textContent, /1 with local changes/)
  assert.doesNotMatch(summary().textContent, /behind/)
  assert.ok(below(doc.querySelector('header.topbar'), screen.getByRole('tablist', { name: 'Open sessions' })))
  assert.deepEqual(ui.native.unexpected, [])
})

// openMenu opens the + after the tabs and returns its menu.
async function openMenu({ screen, fireEvent, waitFor }) {
  await fireEvent.click(screen.getByRole('button', { name: 'Open a remote host' }))
  return waitFor(() => screen.getByRole('menu'))
}

test('the + lists the open and saved hosts, opens or focuses them, and manages them', async (t) => {
  const ui = await tabbedWindow(t)
  const { screen, fireEvent, waitFor, within, tab, native } = ui
  const names = (menu) => within(menu).queryAllByRole('menuitem').map((i) => i.textContent.trim())

  let menu = await openMenu(ui)
  assert.equal(within(menu).getByRole('textbox').getAttribute('placeholder'), 'Search or type user@host')
  assert.ok(within(menu).getByText('Open hosts') && within(menu).getByText('Saved hosts'))
  const items = names(menu)
  assert.match(items[0], /alpha.*This tab/, 'alpha is open, on screen')
  assert.match(items[1], /beta.*Open in another window/)
  assert.deepEqual(items.slice(2), ['Connect to an SSH host…', 'Show connection log', 'Manage remote hosts…'])

  // The field searches the hosts.
  await fireEvent.input(within(menu).getByRole('textbox'), { target: { value: 'bet' } })
  assert.deepEqual([...menu.querySelectorAll('[data-host]')].map((i) => i.dataset.host), ['beta'])

  // Manage remote hosts switches from alpha to the page on This computer.
  await fireEvent.click(within(menu).getByRole('menuitem', { name: 'Manage remote hosts…' }))
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  assert.ok(native.calls.some((c) => c.name === 'OpenRemotesWindow'))

  const manager = await screen.findByRole('heading', { name: 'Remote hosts' })
  assert.ok(manager.closest('main.content'))
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.equal(ui.get(ui.activeSession), ui.defaultBundle)
  await fireEvent.click(within(manager.closest('main')).getByRole('button', { name: /Back/ }))
  await waitFor(() => assert.match(text(ui.window), /homesrc/))

  // On this computer the log is not offered; an open host shows its tab.
  menu = await openMenu(ui)
  assert.ok(!names(menu).includes('Show connection log'))
  const connects = native.calls.filter((c) => c.name === 'ConnectRemote').length
  await fireEvent.click(within(menu).getByRole('menuitem', { name: /alpha/ }))
  await waitFor(() => assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true'))
  assert.equal(native.calls.filter((c) => c.name === 'ConnectRemote').length, connects, 'an open host is focused, not connected again')
  assert.deepEqual(native.unexpected, [])
})

test('Manage remote hosts in the pill opens the local page and preserves the remote session', async (t) => {
  const ui = await pillWindow(t)
  const { screen, within, waitFor, fireEvent, window, native, pill, requestManage } = ui
  const heading = () => screen.queryByRole('heading', { name: 'Remote hosts' })
  await fireEvent.click(await menuItem(ui, 'Manage remote hosts…'))
  await waitFor(() => assert.ok(heading()?.closest('main.content')))
  assert.match(pill().getAttribute('aria-label'), /^This computer/)
  assert.equal(ui.get(ui.activeSession), ui.defaultBundle)
  assert.ok(ui.go.some((s) => s.id === remoteID && !s.closed))

  const menu = await menuItem(ui, /alpha/)
  await fireEvent.keyDown(menu, { key: 'Escape' })
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  assert.ok(heading(), 'Escape in the pill closes only its menu')

  await fireEvent.click(screen.getByTitle('Preferences'))
  await screen.findByRole('heading', { name: 'Preferences' })
  assert.equal(heading(), null)
  requestManage()
  await waitFor(() => assert.ok(heading()))
  assert.equal(screen.queryByRole('heading', { name: 'Preferences' }), null)
  await fireEvent.click(within(window.document.querySelector('nav.side')).getByRole('button', { name: /All repos/ }))
  await waitFor(() => assert.match(text(window), /homesrc/))
  assert.equal(heading(), null)

  assert.equal(native.calls.filter((c) => c.name === 'ConnectRemote').length, 1, 'managing hosts kept the connection')
  await fireEvent.click(await menuItem(ui, /alpha/))
  await waitFor(() => assert.match(text(window), /worksrc/))
  assert.equal(heading(), null)
  assert.equal(native.calls.filter((c) => c.name === 'GetStartupSnapshot' && c.session === remoteID).length, 1)
  assert.deepEqual(native.unexpected, [])
})

test('a pending launch opens Remote hosts on This computer after held sessions are restored', async (t) => {
  const ui = await openWindow(t, { held: [remoteSession(remoteID)], pendingManage: true })
  const { screen, fireEvent, tab, waitFor, native, emit, window } = ui
  const scan = await waitFor(() => {
    const call = native.calls.find((c) => c.name === 'BeginStatus' && c.session === remoteID)
    assert.ok(call)
    return call
  })
  emit('status:batch', { passID: scan.args[0], revision: 1, items: workRows, done: true }, remoteID)
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RefreshStatus' && c.session === remoteID)))
  await screen.findByRole('heading', { name: 'Remote hosts' })
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.equal(tab(remoteID).getAttribute('aria-selected'), 'false')
  assert.deepEqual(native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0]), [remoteID, 'local'])
  await fireEvent.keyDown(window, { key: 'Escape' })
  await waitFor(() => assert.match(text(window), /homesrc/))
  // A repeated notification has no pending request; a remote event cannot route this window.
  emit('remote:manage', null, remoteID)
  emit('remote:manage', null)
  await waitFor(() => assert.equal(native.calls.filter((c) => c.name === 'TakeManageRemotesRequest').length, 2))
  assert.equal(screen.queryByRole('heading', { name: 'Remote hosts' }), null)
  assert.deepEqual(native.unexpected, [])
})

test('the + connects to an SSH host by its alias and hints at what is no alias', async (t) => {
  const ui = await openWindow(t, { ownedElsewhere: ['gamma', 'delta'] })
  const { screen, fireEvent, waitFor, within, native } = ui
  const added = () => native.calls.filter((c) => c.name === 'AddRemote').map((c) => c.args)
  const connected = () => native.calls.filter((c) => c.name === 'ConnectRemote').map((c) => c.args[0])

  // A host of my SSH configuration: saved by its alias, then connected.
  let menu = await openMenu(ui)
  await fireEvent.click(within(menu).getByRole('menuitem', { name: 'Connect to an SSH host…' }))
  await waitFor(() => assert.ok(within(menu).getByText('Hosts in my SSH configuration')))
  assert.equal(within(menu).getByRole('textbox').getAttribute('placeholder'), 'SSH alias, host name or user@host')
  // A long SSH list scrolls on its own: the hosts sit in the menu's list,
  // while the field and Back stay outside it, always in reach.
  const list = menu.querySelector('.list')
  assert.ok(list?.contains(within(menu).getByRole('menuitem', { name: /gamma/ })))
  assert.ok(!list.contains(within(menu).getByRole('textbox')))
  assert.ok(!list.contains(within(menu).getByRole('menuitem', { name: /Back/ })))
  await fireEvent.click(within(menu).getByRole('menuitem', { name: /gamma/ }))
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  assert.deepEqual(added(), [['gamma', '']])
  assert.deepEqual(connected(), ['gamma'])

  // Two users are no alias (#485): a hint, and nothing saved.
  menu = await openMenu(ui)
  const field = within(menu).getByRole('textbox')
  await fireEvent.input(field, { target: { value: 'a@b@host.example.invalid' } })
  await fireEvent.click(within(menu).getByRole('menuitem', { name: 'Connect to a@b@host.example.invalid' }))
  await waitFor(() => assert.match(within(menu).getByRole('alert').textContent, /SSH alias/))
  assert.equal(added().length, 1)

  // A typed alias connects with Enter; a saved one is not saved again.
  await fireEvent.input(field, { target: { value: 'delta' } })
  await fireEvent.keyDown(field, { key: 'Enter' })
  await waitFor(() => assert.deepEqual(connected(), ['gamma', 'delta']))
  assert.deepEqual(added(), [['gamma', ''], ['delta', '']])
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  menu = await openMenu(ui)
  await fireEvent.input(within(menu).getByRole('textbox'), { target: { value: alias } })
  assert.equal(within(menu).queryByRole('menuitem', { name: `Connect to ${alias}` }), null, 'a saved host is chosen, not added')
  assert.deepEqual(native.unexpected, [])
})

// The keys of the sessions (#460), with ⌘ as on the fixture's macOS: the
// sidebar key in every session, and in tabs view the tab keys. key presses
// one on target, the page by default.
const key = ({ fireEvent, window }, init, target = window.document.body) => fireEvent.keyDown(target, { metaKey: true, ...init })
const digit = (n) => ({ key: String(n), code: `Digit${n}` })
const selected = (ui, id) => ui.waitFor(() => assert.equal(ui.tab(id)?.getAttribute('aria-selected'), 'true'))

// threeTabs opens alpha, then beta, which shows: this computer, alpha, beta.
async function threeTabs(t) {
  const ui = await tabbedWindow(t)
  await chooseHost(ui, /beta/)
  await selected(ui, 'remote:beta')
  // beta loads to the end, as alpha did.
  const begun = () => ui.native.calls.filter((c) => c.name === 'BeginStatus' && c.session === 'remote:beta')
  await ui.waitFor(() => assert.equal(begun().length, 1))
  ui.emit('status:batch', { passID: begun()[0].args[0], revision: 1, items: homeRows, done: true }, 'remote:beta')
  await ui.waitFor(() => assert.ok(ui.native.calls.some((c) => c.name === 'RefreshStatus' && c.session === 'remote:beta')))
  await ui.waitFor(() => assert.equal(ui.window.document.querySelector('.remote-offline-banner'), null))
  return ui
}

test('⌘B folds the sidebar of a host\'s tab, which keeps its own state, and not while typing', async (t) => {
  const ui = await tabbedWindow(t)
  const { window, fireEvent, tab, native, within } = ui
  const logo = () => window.document.querySelector('.logo-btn')
  const expanded = (want) => ui.waitFor(() => assert.equal(logo().getAttribute('aria-expanded'), want))
  const localFolds = () => native.calls.filter((c) => c.name === 'SetCollapsed' && c.session === undefined).length

  await expanded('true')
  await key(ui, { key: 'b', code: 'KeyB' })
  await expanded('false')
  // Ctrl+B is not the key on macOS.
  await fireEvent.keyDown(window.document.body, { key: 'b', code: 'KeyB', ctrlKey: true })
  await expanded('false')

  // This computer keeps its sidebar open; alpha keeps its own folded.
  await fireEvent.click(tab('local'))
  await selected(ui, 'local')
  await expanded('true')
  assert.equal(localFolds(), 0, 'this computer saved no fold')
  await fireEvent.click(tab(remoteID))
  await selected(ui, remoteID)
  await expanded('false')
  await key(ui, { key: 'b', code: 'KeyB' })
  await expanded('true')

  // Inside a text field the key types.
  const menu = await openMenu(ui)
  await key(ui, { key: 'b', code: 'KeyB' }, within(menu).getByRole('textbox'))
  await expanded('true')
  assert.deepEqual(native.unexpected, [])
})

test('in tabs view ⌘1…⌘9 choose a tab, ⌘T opens the + and ⌘W disconnects the host on screen', async (t) => {
  const ui = await threeTabs(t)
  const { screen, window, fireEvent, waitFor, within, tab, native } = ui
  const ended = () => native.calls.filter((c) => c.name === 'EndSession').map((c) => c.args[0])

  await key(ui, digit(1))
  await selected(ui, 'local')
  await key(ui, digit(2))
  await selected(ui, remoteID)
  await key(ui, digit(9))
  await selected(ui, 'remote:beta')
  // No fifth tab, and Ctrl is not the key on macOS.
  await key(ui, digit(5))
  await fireEvent.keyDown(window.document.body, { ...digit(1), ctrlKey: true })
  await selected(ui, 'remote:beta')

  // ⌘T opens the + with its search field focused; there the keys type.
  await key(ui, { key: 't', code: 'KeyT' })
  const menu = await waitFor(() => screen.getByRole('menu'))
  const field = within(menu).getByRole('textbox')
  await waitFor(() => assert.equal(window.document.activeElement, field))
  await key(ui, digit(1), field)
  await key(ui, { key: 'w', code: 'KeyW' }, field)
  await selected(ui, 'remote:beta')
  assert.deepEqual(ended(), [])
  await fireEvent.keyDown(field, { key: 'Escape' })
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))

  // With a dialog open the keys wait.
  await key(ui, digit(2))
  await selected(ui, remoteID)
  await fireEvent.click(screen.getAllByRole('button', { name: /Add account/ })[0])
  const dialog = await waitFor(() => screen.getByRole('dialog'))
  await key(ui, digit(1))
  await key(ui, { key: 'w', code: 'KeyW' })
  await key(ui, { key: 't', code: 'KeyT' })
  await selected(ui, remoteID)
  assert.equal(screen.queryByRole('menu'), null)
  assert.deepEqual(ended(), [])
  await fireEvent.keyDown(dialog, { key: 'Escape' })
  await waitFor(() => assert.equal(screen.queryByRole('dialog'), null))

  // A held ⌘W ends one host, not one after another.
  await key(ui, { key: 'w', code: 'KeyW', repeat: true })
  assert.deepEqual(ended(), [])
  await key(ui, { key: 'w', code: 'KeyW' })
  await waitFor(() => assert.equal(tab(remoteID), null))
  assert.deepEqual(ended(), [remoteID])
  await selected(ui, 'local')
  assert.ok(tab('remote:beta'), 'beta stays')

  // On this computer ⌘W does nothing, and the window stays.
  await key(ui, { key: 'w', code: 'KeyW' })
  assert.deepEqual(ended(), [remoteID])
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')
  assert.ok(!native.calls.some((c) => c.name === 'CloseSession'))
})

test('the tab keys do nothing in pill view', async (t) => {
  const ui = await pillWindow(t)
  const { screen, native, pill, waitFor } = ui
  await key(ui, digit(1))
  await key(ui, { key: 'w', code: 'KeyW' })
  await key(ui, { key: 't', code: 'KeyT' })
  await waitFor(() => assert.match(pill().getAttribute('aria-label'), /^alpha /))
  assert.equal(screen.queryByRole('menu'), null)
  assert.ok(!native.calls.some((c) => c.name === 'EndSession' || c.name === 'CloseSession'))
  assert.deepEqual(native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0]), [remoteID])
})

test('dragging a host tab moves it, this computer stays first, and the + follows the order', async (t) => {
  const ui = await threeTabs(t)
  const { window, fireEvent, waitFor, within, tab, native } = ui
  const tablist = () => window.document.querySelector('[role="tablist"]')
  const order = () => [...window.document.querySelectorAll('[role="tablist"] [role="tab"]')].map((b) => b.dataset.session)
  // jsdom lays nothing out: each tab gets a box 100 px wide, in the bar's order.
  const layout = () => window.document.querySelectorAll('[role="tablist"] .tab').forEach((el, i) => {
    el.getBoundingClientRect = () => ({ left: i * 100, right: i * 100 + 100, width: 100, top: 0, bottom: 30, height: 30, x: i * 100, y: 0 })
  })
  const pointer = (type, target, clientX) => target.dispatchEvent(new window.PointerEvent(type, { bubbles: true, cancelable: true, clientX, button: 0, pointerId: 1 }))
  const box = (id) => tab(id).closest('.tab')

  assert.deepEqual(order(), ['local', remoteID, 'remote:beta'])
  // alpha, at 100–200, goes past the middle of beta: a mark after beta.
  layout()
  pointer('pointerdown', tab(remoteID), 150)
  pointer('pointermove', window, 153)
  await waitFor(() => assert.ok(!box(remoteID).classList.contains('dragging'), 'a few pixels are no drag'))
  pointer('pointermove', window, 280)
  await waitFor(() => assert.ok(box(remoteID).classList.contains('dragging')))
  assert.ok(box('remote:beta').querySelector('.drop-mark.after'))
  // The click that ends the drag chooses nothing.
  pointer('pointerup', window, 280)
  tab(remoteID).click()
  await waitFor(() => assert.deepEqual(order(), ['local', 'remote:beta', remoteID]))
  assert.equal(tab('remote:beta').getAttribute('aria-selected'), 'true')
  assert.ok(!box(remoteID).classList.contains('dragging'))
  assert.equal(window.document.querySelector('.drop-mark'), null)

  // The + lists the open hosts in tab order.
  let menu = await openMenu(ui)
  assert.deepEqual([...menu.querySelectorAll('[data-host]')].map((i) => i.dataset.host), ['beta', alias])
  await fireEvent.keyDown(within(menu).getByRole('textbox'), { key: 'Escape' })

  // This computer does not move, nor does a drag start on a ✕; Escape puts a dragged tab back.
  layout()
  pointer('pointerdown', tab('local'), 50)
  pointer('pointermove', window, 290)
  pointer('pointerup', window, 290)
  pointer('pointerdown', within(tablist()).getByRole('button', { name: 'Disconnect and close alpha' }), 290)
  pointer('pointermove', window, 20)
  pointer('pointerup', window, 20)
  pointer('pointerdown', tab('remote:beta'), 150)
  pointer('pointermove', window, 290)
  await waitFor(() => assert.ok(box('remote:beta').classList.contains('dragging')))
  await fireEvent.keyDown(window.document.body, { key: 'Escape' })
  pointer('pointerup', window, 290)
  await waitFor(() => assert.ok(!box('remote:beta').classList.contains('dragging')))
  assert.deepEqual(order(), ['local', 'remote:beta', remoteID])
  assert.ok(!native.calls.some((c) => c.name === 'EndSession'))

  // Shift+← and Shift+→ move the focused host tab, never before this computer.
  tab(remoteID).focus()
  await fireEvent.keyDown(tab(remoteID), { key: 'ArrowLeft', shiftKey: true })
  await waitFor(() => assert.deepEqual(order(), ['local', remoteID, 'remote:beta']))
  await waitFor(() => assert.equal(window.document.activeElement, tab(remoteID)))
  await fireEvent.keyDown(tab(remoteID), { key: 'ArrowLeft', shiftKey: true })
  await fireEvent.keyDown(tab('local'), { key: 'ArrowRight', shiftKey: true })
  assert.deepEqual(order(), ['local', remoteID, 'remote:beta'])
  menu = await openMenu(ui)
  assert.deepEqual([...menu.querySelectorAll('[data-host]')].map((i) => i.dataset.host), [alias, 'beta'])
})

test('the + saves a typed user@host as it is and connects to it', async (t) => {
  // Another process owns the host, so the connection opens no tab here.
  const ui = await openWindow(t, { ownedElsewhere: ['me@host.example.invalid'] })
  const { screen, fireEvent, waitFor, within, native } = ui
  const menu = await openMenu(ui)
  const field = within(menu).getByRole('textbox')
  await fireEvent.input(field, { target: { value: ' me@host.example.invalid ' } })
  await fireEvent.click(within(menu).getByRole('menuitem', { name: 'Connect to me@host.example.invalid' }))
  await waitFor(() => assert.equal(screen.queryByRole('menu'), null))
  assert.deepEqual(native.calls.filter((c) => c.name === 'AddRemote').map((c) => c.args), [['me@host.example.invalid', '']])
  assert.deepEqual(native.calls.filter((c) => c.name === 'ConnectRemote').map((c) => c.args[0]), ['me@host.example.invalid'])
  assert.deepEqual(native.unexpected, [])
})

// #547: a clone page opened in a host's tab reads that host, and a read
// still running when I switch tabs lands in the host's tab only.
test('a clone page in a host\'s tab shows the host\'s data and keeps a slow read in that tab', async (t) => {
  const detail = Promise.withResolvers()
  const ui = await tabbedWindow(t, { remoteExtra: { GetRepoDetail: () => detail.promise } })
  const { native, tab, fireEvent, waitFor, within, window } = ui
  const doc = window.document
  const row = await waitFor(() => doc.querySelector('.repo-row[data-repo-key="worksrc/example/work-behind"]'))
  await fireEvent.click(row)
  const page = await waitFor(() => doc.querySelector('.clone-page'))
  assert.equal(within(page).getByRole('heading', { level: 2 }).textContent, 'example/work-behind')
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'GetRepoDetail')))
  assert.deepEqual(native.calls.filter((c) => c.name === 'GetRepoDetail').map((c) => [c.session, ...c.args]),
    [[remoteID, 'worksrc', 'example/work-behind']])

  // This computer's tab shows its own list, and the read ends meanwhile.
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  await waitFor(() => assert.ok(doc.querySelector('.repo-row[data-repo-key="homesrc/example/home-dirty"]')))
  detail.resolve({ branch: 'work-branch', ahead: 0, behind: 2, changed: [], untracked: [], incoming: [] })
  await ui.tick()
  assert.equal(doc.querySelector('.clone-page'), null)
  assert.doesNotMatch(doc.querySelector('main').textContent, /work-branch/)

  // Back on the host's tab, its page shows what the host answered.
  await fireEvent.click(tab(remoteID))
  const back = await waitFor(() => doc.querySelector('.clone-page'))
  await fireEvent.click(within(back).getByRole('button', { name: 'Changes' }))
  await waitFor(() => assert.match(within(back).getByText(/Branch:/).textContent, /work-branch/))
  assert.equal(native.calls.filter((c) => c.name === 'GetRepoDetail').length, 1)
})

test("a host's History tab reads the host's graph and keeps a slow read in that tab (#548)", async (t) => {
  const graph = Promise.withResolvers()
  const ui = await tabbedWindow(t, { remoteExtra: { GetRepoGraph: () => graph.promise } })
  const { native, tab, fireEvent, waitFor, within, window } = ui
  const doc = window.document
  const row = await waitFor(() => doc.querySelector('.repo-row[data-repo-key="worksrc/example/work-behind"]'))
  await fireEvent.click(row)
  const page = await waitFor(() => doc.querySelector('.clone-page'))
  await fireEvent.click(within(page).getByRole('button', { name: 'History' }))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'GetRepoGraph')))
  const call = native.calls.find((c) => c.name === 'GetRepoGraph')
  assert.deepEqual([call.session, ...call.args.slice(0, 3)], [remoteID, 'worksrc', 'example/work-behind', 0])

  // The answer arrives while this computer's tab shows: it stays out of it.
  await fireEvent.click(tab('local'))
  await waitFor(() => assert.equal(tab('local').getAttribute('aria-selected'), 'true'))
  graph.resolve({ branch: 'work-branch', more: false, rows: [{ col: 0, in: null, through: null, out: null, hash: 'f'.repeat(40), parents: null, subject: 'Host version', author: 'Host Person', time: 1700000000, head: true }] })
  await ui.tick()
  assert.doesNotMatch(doc.querySelector('main').textContent, /Host version/)

  // Back on the host's tab, its History shows the host's graph.
  await fireEvent.click(tab(remoteID))
  const back = await waitFor(() => doc.querySelector('.clone-page'))
  await fireEvent.click(within(back).getByRole('button', { name: 'History' }))
  await waitFor(() => assert.match(within(back).getByRole('list', { name: 'Versions of this clone' }).textContent, /Host version/))
  assert.ok(native.calls.filter((c) => c.name === 'GetRepoGraph').every((c) => c.session === remoteID))
})
