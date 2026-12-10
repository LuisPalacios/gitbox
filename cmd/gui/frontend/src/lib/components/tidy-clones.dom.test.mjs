import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Tidy up (#635): the Check section of an account's page says where the
// clones live and opens Tidy up as a panel under that row; a clone outside
// the account folder offers the move in its menu. The panel lists each
// clone with its paths and lets me choose. After Move it lists what moved,
// then what did not and why, with Close alone.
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
    showAccountView: () => {}, openTidy: () => {}, openAccountCheck: () => {},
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

// The Check section (#635): the account menu opens it, it lists what works
// and what needs me with problems first, and Tidy up opens under its row.
const check = (extra = {}) => ({
  folders: [{ path: '~/git/github-me', exists: true }, { path: '~/other/github-me', exists: false }],
  inside: 1, outside: 2, blocked: 0, stay: 1, missing: 0, ...extra,
})

async function checkPage(t, data, extra = {}) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    AccountCheck: async () => data,
    CloneTidyPlan: async () => plan,
    TidyClones: async () => [],
  })
  ui.defaultBundle.configStore.set({ ...config(['src/me/app', 'src/me/lib']), accounts: { 'github-me': { provider: 'github', name: 'Me', email: 'me@example.com', default_credential_type: 'token' } } })
  ui.repoStates.set({ 'src/me/home': { status: 'gone', progress: 0, behind: 0, ahead: 0, modified: 0, untracked: 0 } })
  const closed = []
  const retried = []
  ui.render(ui.AccountPage, {
    props: {
      accountKey: 'github-me', section: 'check', credStatuses: { 'github-me': { status: 'ok' } },
      rankOf: (key) => key === 'src/me/home' ? 0 : 1000, retryCredential: (key) => retried.push(key), fixCredential: () => {},
      reloadFromDisk: async () => {}, onRenamed: () => {}, onClose: (key) => closed.push(key), ...extra,
    },
  })
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-check-row="inside"]')))
  return { ui, native, closed, retried }
}

const rowIds = (doc) => [...doc.querySelectorAll('[data-check-row]')].map((li) => `${li.dataset.checkRow}:${li.dataset.level}`)

test('the account menu offers Account check', async (t) => {
  const ui = await mount(t)
  ui.fakeBridge(ui.window, {})
  ui.defaultBundle.configStore.set(config([]))
  const opened = []
  ui.render(ui.AccountMenu, {
    props: {
      accountKey: 'github-me', credStatus: 'ok', actionMenuAccount: 'github-me', rowProps: rowProps({ openAccountCheck: (key) => opened.push(key) }),
      toggleAccountMenu: () => {}, closeAccountMenu: () => {}, askDeleteAccount: async () => {}, openDiscover: () => {},
      openCreateRepo: async () => {}, openEditAccount: () => {}, openCredChange: () => {},
    },
  })
  await ui.fireEvent.click(ui.screen.getByRole('menuitem', { name: /Account check/ }))
  assert.deepEqual(opened, ['github-me'])
})

test('Check lists the problems first, each with its action, then what works', async (t) => {
  const { ui, native, closed, retried } = await checkPage(t, check())
  const doc = ui.window.document
  assert.deepEqual(called(native, 'AccountCheck'), [['github-me']])
  assert.deepEqual(rowIds(doc), [
    'clones:warn', 'outside:warn',
    'credential:ok', 'api:ok', 'identity:ok', 'folder:ok', 'inside:ok',
    'folder:info', 'stay:info',
  ])
  const row = (name) => doc.querySelector(`[data-check-row="${name}"]`).textContent
  assert.match(row('credential'), /Credential \(token\)/)
  assert.match(row('api'), /Find and New work/)
  assert.match(row('identity'), /Me <me@example.com>/)
  const folders = [...doc.querySelectorAll('[data-check-row="folder"]')].map((li) => li.textContent)
  assert.match(folders[0], /~\/git\/github-me/)
  assert.match(folders[1], /~\/other\/github-me · not created yet/)
  assert.match(row('clones'), /1 clone needs you/)
  assert.match(row('inside'), /1 clone in the account folder/)
  assert.match(row('outside'), /2 clones outside the account folder, which can move in/)
  assert.match(row('stay'), /1 container or clone nested in one stays where it is/)
  await ui.fireEvent.click(doc.querySelector('[data-check-action="clones"]'))
  assert.deepEqual(closed, ['github-me'], 'Show goes to the account\'s clones')
  await ui.fireEvent.click(doc.querySelector('[data-check-again]'))
  assert.deepEqual(retried, ['github-me'])
  await ui.waitFor(() => assert.equal(called(native, 'AccountCheck').length, 2))
})

test('Tidy up opens as a panel under its row and closes back', async (t) => {
  const { ui, native } = await checkPage(t, check())
  const doc = ui.window.document
  await ui.fireEvent.click(doc.querySelector('[data-check-action="outside"]'))
  await ui.waitFor(() => assert.ok(doc.querySelector('[data-tidy-row="src/me/app"]')))
  assert.deepEqual(called(native, 'CloneTidyPlan'), [['github-me', []]])
  assert.equal(doc.querySelector('[data-check-row="outside"]').nextElementSibling.querySelector('[data-tidy]') !== null, true, 'the panel sits under its row')
  assert.equal(doc.querySelector('[data-check-action="outside"]'), null, 'the open panel replaces the button')
  assert.equal(ui.screen.queryByRole('dialog'), null, 'no window opens')
  await ui.fireEvent.click(doc.querySelector('[data-tidy-close]'))
  await ui.waitFor(() => assert.equal(doc.querySelector('[data-tidy]'), null))
  assert.ok(doc.querySelector('[data-check-action="outside"]'))
})

test("a clone's move request opens Check with the panel narrowed to it", async (t) => {
  const { ui, native } = await checkPage(t, check(), { tidyRequest: { repos: ['src/me/app'], n: 1 } })
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-tidy]')))
  assert.deepEqual(called(native, 'CloneTidyPlan'), [['github-me', ['src/me/app']]])
})

test('clones that cannot move now say so, and Tidy up still opens to say why', async (t) => {
  const { ui } = await checkPage(t, check({ outside: 0, blocked: 1 }))
  const doc = ui.window.document
  assert.match(doc.querySelector('[data-check-row="outside"]').textContent, /1 clone outside the account folder can’t move now/)
  assert.doesNotMatch(doc.querySelector('[data-check-row="outside"]').textContent, /which can move in/)
  assert.ok(doc.querySelector('[data-check-action="outside"]'))
})

test('a mix of clones that can and cannot move names both', async (t) => {
  const { ui } = await checkPage(t, check({ outside: 2, blocked: 1 }))
  assert.match(ui.window.document.querySelector('[data-check-row="outside"]').textContent, /2 clones outside the account folder, which can move in · 1 more can’t move now/)
})

test('Check with every clone in its place offers no Tidy up', async (t) => {
  const { ui } = await checkPage(t, check({ outside: 0, stay: 0, missing: 2 }))
  const doc = ui.window.document
  assert.equal(doc.querySelector('[data-check-row="outside"]'), null)
  assert.equal(doc.querySelector('[data-check-action="outside"]'), null)
  assert.match(doc.querySelector('[data-check-row="missing"]').textContent, /2 clones not on disk/)
})

test('a broken credential leads the list with its fix and hides the API line', async (t) => {
  const { ui } = await checkPage(t, check({ outside: 0 }), { credStatuses: { 'github-me': { status: 'error' } } })
  const doc = ui.window.document
  assert.equal(rowIds(doc)[0], 'credential:bad')
  assert.ok(doc.querySelector('[data-check-action="credential"]'))
  assert.equal(doc.querySelector('[data-check-row="api"]'), null)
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
  ui.render(ui.TidyPanel, { props: { accountKey: 'github-me', reloadFromDisk: async () => { reloads++ }, onClose: () => {} } })
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-tidy-row="src/me/app"]')))
  return { ui, native, reloads: () => reloads }
}

const rowEl = (ui, key) => ui.window.document.querySelector(`[data-tidy-row="${key}"]`)

test('the panel lists each clone with its paths and why one cannot move', async (t) => {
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

test('after Move the panel lists the moved clones, then the rest with why, and only Close', async (t) => {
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
  assert.equal(doc.querySelector('.tidy-foot').textContent.trim(), 'Close')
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
  assert.equal(doc.querySelector('.tidy-foot').textContent.trim(), 'Close')
})
