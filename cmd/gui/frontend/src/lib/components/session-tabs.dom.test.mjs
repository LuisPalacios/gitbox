import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The tabs of --multi-session (#387): this computer and a remote host, each
// in its own tab. Switching tabs shows each session's own accounts,
// notices, pending counters, repositories, mirrors, PRs and settings, with
// nothing left from the other; a modal stays with the tab that opened it;
// a closed tab reopens within its lifetime with its status and no new
// load. The hosts, accounts and repositories are fixtures: no host, no
// server, no token.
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
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' }, periodic_sync: periodic },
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

async function tabbedWindow(t) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window, screen, fireEvent, within } = ui
  // The sessions Go holds: the local default one, and alpha once opened.
  const go = [{ id: 'local', kind: 'local', state: 'connected', capabilities: { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false } }]
  const connected = { state: 'connected', alias, serverOS: 'linux', serverArch: 'amd64', remoteEditors: [] }
  let sequence = 100
  const emit = (name, payload, session) => native.emit(name, { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 1, payload, ...(session ? { session } : {}) })
  const common = {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'main',
    MultiSessionEnabled: async () => true,
    ListSessions: async () => go.map((s) => ({ ...s })),
    OpenSession: async (id) => {
      let s = go.find((x) => x.id === id)
      if (!s) go.push(s = { id, kind: 'remote', alias: id.slice('remote:'.length), state: 'connected', capabilities: { sshLaunch: true } })
      delete s.closed
      return { ...s }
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
    ListRemotes: async () => ({ remotes: [{ alias, state: 'connected' }], remoteEditors: [] }),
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
  await waitFor(() => assert.ok(screen.getByRole('tablist', { name: 'Open sessions' })))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'Reconcile' && c.session === undefined)))
  const tablist = screen.getByRole('tablist', { name: 'Open sessions' })
  const tab = (id) => tablist.querySelector(`[role="tab"][data-session="${id}"]`)
  assert.equal(tab('local').getAttribute('aria-selected'), 'true')

  // The host switcher opens alpha as a tab.
  await fireEvent.click(screen.getByRole('button', { name: /^This computer\. Click to open/ }))
  const menu = await waitFor(() => screen.getByRole('menu'))
  await fireEvent.click(within(menu).getByRole('menuitem', { name: /alpha/ }))
  await waitFor(() => assert.equal(begun(remoteID).length, 1))
  emit('status:batch', { passID: begun(remoteID)[0].args[0], revision: 1, items: workRows, done: true }, remoteID)
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RefreshStatus' && c.session === remoteID)))
  await waitFor(() => assert.equal(window.document.querySelector('.remote-offline-banner'), null))
  await waitFor(() => assert.equal(tab(remoteID).getAttribute('aria-selected'), 'true'))
  assert.equal(tab('local').getAttribute('aria-selected'), 'false')
  return { ...ui, native, go, emit, tab, tablist }
}

// visible is the text on screen: the dashboard of the active tab, plus the
// modals of hidden tabs, which jsdom keeps in the text, so the checks below
// look for dashboard text only.
const text = (window) => window.document.body.textContent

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
  await fireEvent.click(screen.getByRole('button', { name: /^This computer\. Click to open/ }))
  const menu = await waitFor(() => screen.getByRole('menu'))
  const item = within(menu).getByRole('menuitem', { name: /alpha/ })
  assert.match(item.textContent, /Tab closed, still connected/)
  await fireEvent.click(item)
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
