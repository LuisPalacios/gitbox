import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Tidy up (#635): the account card counts the clones outside the account
// folder, a clone outside it offers the move in its menu, and the window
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

test('the account card counts only its own clones outside the folder and opens Tidy up', async (t) => {
  const { ui, opened } = await card(t, ['src/me/app', 'src/me/lib', 'other/you/x'])
  const hint = ui.window.document.querySelector('[data-tidy-hint]')
  assert.ok(hint, 'the hint shows')
  assert.match(hint.textContent, /2 clones outside the account folder/)
  await ui.fireEvent.click(ui.within(hint).getByRole('button', { name: 'Tidy up…' }))
  assert.deepEqual(opened, [['github-me']])
})

test('one clone outside reads in the singular', async (t) => {
  const { ui } = await card(t, ['src/me/app'])
  assert.match(ui.window.document.querySelector('[data-tidy-hint]').textContent, /1 clone outside the account folder/)
})

test('an account with every clone inside its folder shows no hint', async (t) => {
  const { ui } = await card(t, ['other/you/x'])
  assert.equal(ui.window.document.querySelector('[data-tidy-hint]'), null)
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
