import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Tidy up (#635): Account check says where the clones live, a clone outside
// the account folder offers the move in its menu, and the window
// lists each clone with its paths and lets me choose. After Move it lists
// what moved, then what did not and why, with Close alone.
const repoKey = 'src/me/app'
const config = (outsideFolder) => ({
  accounts: { 'github-me': { provider: 'github' }, 'github-other': { provider: 'github' } },
  sources: {
    src: { account: 'github-me', repos: { 'me/app': {}, 'me/lib': {}, 'me/home': {} } },
    other: { account: 'github-other', repos: { 'you/x': {} } },
  },
  outsideFolder,
})
const called = (native, name) => native.calls.filter((c) => c.name === name).map((c) => c.args)

function rowProps(extra = {}) {
  return {
    deleteMode: false, folderDeleteFailures: {}, fetchingRepos: {}, collapsedRepos: new Set(), workspaceChoices: new Set(),
    revealLabel: 'Reveal in Finder', configEditors: [], configProfiles: [], configAIHarnesses: [],
    actionMenuRepo: null, openPRPopover: null, expandedRepo: null, repoDetail: null, detailLoading: false,
    repoActions: () => ({}), credentialStatuses: {}, fixProofCredential: () => {}, activateRepoRow: () => {}, askDelete: () => {},
    syncRepo: () => {}, cloneRepo: () => {}, fetchRepo: () => {}, toggleActionMenu: () => {}, closeActionMenu: () => {},
    togglePRPopover: () => {}, sweepBranches: () => {}, toggleContainer: async () => {}, rescanContainer: async () => {},
    chooseWorkspace: async () => {}, findWorkspaceFolder: async () => {}, toggleRepoCollapsed: () => {}, isContainerRepo: () => false,
    showAccountView: () => {}, openTidy: () => {},
    ...extra,
  }
}

async function card(t, outsideFolder) {
  const ui = await mount(t)
  ui.fakeBridge(ui.window, {})
  ui.defaultBundle.configStore.set(config(outsideFolder))
  const opened = []
  const noop = () => {}
  ui.render(ui.AccountHeader, {
    props: {
      accountKey: 'github-me', credStatuses: { 'github-me': { status: 'ok' } }, total: 3, needYou: 0, checking: false,
      actionMenuAccount: null, rowProps: rowProps({ openTidy: (...args) => opened.push(args) }),
      toggleAccountMenu: noop, closeAccountMenu: noop, askDeleteAccount: async () => {}, openEditAccount: noop, openCredChange: noop,
      openDiscover: noop, openCreateRepo: async () => {}, fixCredential: noop, pullable: false, pullBusy: false, pullAccount: noop,
    },
  })
  return { ui, opened }
}

test('the account card does not nag about clones outside the folder', async (t) => {
  const { ui } = await card(t, ['src/me/app', 'src/me/lib'])
  assert.equal(ui.window.document.querySelector('[data-tidy-hint]'), null)
  assert.equal(ui.screen.queryByText(/outside the account folder/), null)
})

// Account check (#635): the account menu opens it, it lists the account's
// health and where its clones live, and Tidy up opens from it.
const check = (extra = {}) => ({
  folders: [{ path: '~/git/github-me', exists: true }, { path: '~/other/github-me', exists: false }],
  inside: 1, outside: 2, stay: 1, missing: 0, ...extra,
})

async function checkWindow(t, data, creds = { 'github-me': { status: 'ok' } }) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, { AccountCheck: async () => data, CredentialVerify: async () => ({ status: 'ok' }) })
  ui.defaultBundle.configStore.set({ ...config(['src/me/app', 'src/me/lib']), accounts: { 'github-me': { provider: 'github', name: 'Me', email: 'me@example.com', default_credential_type: 'token' } } })
  ui.repoStates.set({ 'src/me/home': { status: 'gone', progress: 0, behind: 0, ahead: 0, modified: 0, untracked: 0 } })
  const tidied = []
  const retried = []
  ui.render(ui.AccountCheckModal, {
    props: {
      credStatuses: creds, rankOf: (key) => key === 'src/me/home' ? 0 : 1000,
      openTidy: (...args) => tidied.push(args), retryCredential: (key) => retried.push(key),
    },
  })
  return { ui, native, tidied, retried }
}

test('the account menu offers Account check and opens it', async (t) => {
  const { ui, native } = await checkWindow(t, check())
  ui.render(ui.AccountMenu, {
    props: {
      accountKey: 'github-me', credStatus: 'ok', actionMenuAccount: 'github-me', rowProps: rowProps(),
      toggleAccountMenu: () => {}, closeAccountMenu: () => {}, askDeleteAccount: async () => {}, openDiscover: () => {},
      openCreateRepo: async () => {}, openEditAccount: () => {}, openCredChange: () => {},
    },
  })
  await ui.fireEvent.click(ui.screen.getByRole('menuitem', { name: /Account check/ }))
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-account-check]')))
  assert.deepEqual(called(native, 'AccountCheck'), [['github-me']])
  assert.ok(ui.screen.getByText('Account check · github-me'))
})

test('Account check lists the health and where the clones live, and opens Tidy up', async (t) => {
  const { ui, tidied, retried, native } = await checkWindow(t, check())
  ui.openAccountCheck('github-me')
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-check-locations]')))
  const doc = ui.window.document
  const row = (name) => doc.querySelector(`[data-check-row="${name}"]`).textContent
  assert.match(row('credential'), /Credential \(token\)/)
  assert.match(row('api'), /Find and New work/)
  assert.match(row('identity'), /Me <me@example.com>/)
  const folders = [...doc.querySelectorAll('[data-check-row="folder"]')].map((li) => li.textContent)
  assert.match(folders[0], /~\/git\/github-me/)
  assert.match(folders[1], /~\/other\/github-me · not created yet/)
  assert.match(row("clones"), /1 needs you/)
  assert.match(doc.querySelector('[data-check-needing]').textContent, /me\/home/)
  assert.match(row('inside'), /1 clone in the account folder/)
  assert.match(row('outside'), /2 clones outside it, which can move in/)
  assert.match(row('stay'), /1 container or clone nested in one outside it/)
  assert.equal(doc.querySelector('[data-check-row="missing"]'), null)
  await ui.fireEvent.click(doc.querySelector('[data-check-tidy]'))
  assert.deepEqual(tidied, [['github-me']])
  await ui.fireEvent.click(doc.querySelector('[data-check-again]'))
  assert.deepEqual(retried, ['github-me'])
  await ui.waitFor(() => assert.equal(called(native, 'AccountCheck').length, 2))
})

test('Account check with every clone in its place offers no Tidy up', async (t) => {
  const { ui } = await checkWindow(t, check({ outside: 0, stay: 0, missing: 2 }))
  ui.openAccountCheck('github-me')
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-check-locations]')))
  const doc = ui.window.document
  assert.equal(doc.querySelector('[data-check-tidy]'), null)
  assert.match(doc.querySelector('[data-check-tile="locations"]').textContent, /Every clone in its place/)
  assert.match(doc.querySelector('[data-check-row="missing"]').textContent, /2 clones not on disk/)
})

async function menu(t, outsideFolder) {
  const ui = await mount(t)
  ui.fakeBridge(ui.window, {})
  ui.defaultBundle.configStore.set(config(outsideFolder))
  ui.repoStates.set({ [repoKey]: { status: 'clean', path: '/elsewhere/app', progress: 0, behind: 0, ahead: 0, modified: 0, untracked: 0 } })
  const opened = []
  ui.render(ui.RepoTree, {
    props: {
      rows: [{ key: repoKey, sourceKey: 'src', repoName: 'me/app', depth: 0, childCount: 0, descendants: [], placeholders: 0 }],
      groupSource: 'src', rowProps: rowProps({ actionMenuRepo: repoKey, openTidy: (...args) => opened.push(args) }),
    },
  })
  return { ui, opened, menu: ui.within(ui.window.document.querySelector('.repo-row .launcher-menu')) }
}

test("a clone outside its account's folder offers the move in its menu", async (t) => {
  const { ui, opened, menu: items } = await menu(t, [repoKey])
  await ui.fireEvent.click(items.getByRole('menuitem', { name: /Move to the account folder/ }))
  assert.deepEqual(opened, [['github-me', [repoKey]]])
})

test('a clone inside its folder has no move entry', async (t) => {
  const { menu: items } = await menu(t, ['src/me/lib'])
  assert.equal(items.queryByRole('menuitem', { name: /Move to the account folder/ }), null)
})

const plan = [
  { source: 'src', repo: 'me/app', from: '~/elsewhere/app', to: '~/git/github-me/me/app' },
  { source: 'src', repo: 'me/lib', from: '~/elsewhere/lib', to: '~/git/github-me/me/lib', reason: 'exists' },
]

async function windowFor(t, moves, rows = plan) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    CloneTidyPlan: async () => rows,
    TidyClones: async (_account, repos) => moves.shift()(repos),
  })
  ui.defaultBundle.configStore.set(config(['src/me/app', 'src/me/lib']))
  let reloads = 0
  const view = ui.render(ui.TidyClonesModal, { props: { reloadFromDisk: async () => { reloads++ } } })
  view.component.openTidy('github-me')
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-tidy-row="src/me/app"]')))
  return { ui, native, reloads: () => reloads }
}

const rowEl = (ui, key) => ui.window.document.querySelector(`[data-tidy-row="${key}"]`)

test('the window lists each clone with its paths and why one cannot move', async (t) => {
  const { ui, native } = await windowFor(t, [])
  assert.deepEqual(called(native, 'CloneTidyPlan'), [['github-me', []]])
  const app = ui.within(rowEl(ui, 'src/me/app'))
  assert.ok(app.getByText('~/elsewhere/app'))
  assert.ok(app.getByText('~/git/github-me/me/app'))
  assert.equal(app.getByRole('checkbox').checked, true, 'a movable clone is chosen by default')
  const lib = ui.within(rowEl(ui, 'src/me/lib'))
  assert.equal(lib.getByRole('checkbox').disabled, true, 'a clone whose destination exists cannot be chosen')
  assert.ok(lib.getByText('Something already exists at the destination'))
  assert.match(ui.window.document.querySelector('[data-tidy-note]').textContent, /keep the old path/)
})

const plan3 = [
  ...plan,
  { source: 'src', repo: 'me/home', from: '~/elsewhere/home', to: '~/git/github-me/me/home' },
]

test('after Move the window lists the moved clones, then the rest with why, and only Close', async (t) => {
  const { ui, native, reloads } = await windowFor(t, [
    (repos) => repos.map((r) => ({ source: 'src', repo: r.slice(4) })),
  ], plan3)
  await ui.fireEvent.click(ui.within(rowEl(ui, 'src/me/home')).getByRole('checkbox'))
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Move' }))
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-tidy-moved]')))
  assert.deepEqual(called(native, 'TidyClones'), [['github-me', ['src/me/app']]])
  assert.equal(reloads(), 1)
  const doc = ui.window.document
  assert.equal(doc.querySelector('[data-tidy-title]').textContent, 'Selected clones were moved into the account folder')
  assert.match(doc.querySelector('[data-tidy-note]').textContent, /Remember: .* still use the old path/)
  assert.equal(doc.querySelectorAll('input[type="checkbox"]').length, 0, 'no tick boxes after the move')
  assert.equal(doc.querySelectorAll('[data-tidy-moved] [data-tidy-row]').length, 1)
  assert.ok(ui.within(doc.querySelector('[data-tidy-moved]')).getByText('~/git/github-me/me/app'))
  assert.equal(doc.querySelector('[data-tidy-stayed]').textContent, 'Not moved')
  assert.ok(ui.within(rowEl(ui, 'src/me/lib')).getByText('Something already exists at the destination'))
  assert.ok(ui.within(rowEl(ui, 'src/me/home')).getByText('Not selected'))
  assert.equal(ui.screen.queryByRole('button', { name: 'Move' }), null)
  assert.equal(doc.querySelector('.modal-foot').textContent.trim(), 'Close')
})

test('a Move where nothing moved says so and lists why', async (t) => {
  const { ui } = await windowFor(t, [
    (repos) => repos.map((r) => ({ source: 'src', repo: r.slice(4), code: 'inUse' })),
  ])
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Move' }))
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-tidy-stayed]')))
  const doc = ui.window.document
  assert.equal(doc.querySelector('[data-tidy-title]').textContent, 'No clone was moved')
  assert.equal(doc.querySelector('[data-tidy-moved]'), null)
  assert.equal(doc.querySelector('[data-tidy-note]'), null)
  assert.ok(ui.within(rowEl(ui, 'src/me/app')).getByText('A Git operation of Gitbox is using this clone'))
  assert.equal(doc.querySelector('.modal-foot').textContent.trim(), 'Close')
})
