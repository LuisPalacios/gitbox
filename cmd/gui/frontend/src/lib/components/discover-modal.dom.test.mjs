import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Find projects (#532): a 404 names a user or workspace the server doesn't
// have, so the dialog points at the user name, not at the credential that
// worked. The fixtures are fake: no account, no token.
const accountKey = 'bitbucket-fixture'

async function discover(t, done) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, { Discover: async () => {} })
  const opened = []
  const view = ui.render(ui.DiscoverModal, {
    props: {
      reloadFromDisk: async () => {}, cloneRepos: async () => {},
      openCredChange: (key) => opened.push(key), onNeedsToken: () => {},
    },
  })
  view.component.open(accountKey)
  await ui.waitFor(() => assert.ok(ui.screen.getByRole('dialog')))
  view.component.onDone({ accountKey, ...done })
  return { ...ui, native, opened, view }
}

test('a 404 says the user name or workspace was not found and hides the credential action', async (t) => {
  const { screen, native } = await discover(t, {
    error: 'HTTP 404 from api.bitbucket.org (GET)', problem: { code: 'provider.not_found' },
  })
  assert.ok(await screen.findByText('Discovery failed'))
  assert.ok(screen.getByText('HTTP 404 from api.bitbucket.org (GET)'))
  assert.ok(screen.getByText(/didn’t find this account’s user name or workspace/))
  assert.equal(screen.queryByRole('button', { name: 'Open credential settings' }), null)
  assert.ok(screen.getByRole('button', { name: 'Retry' }))
  assert.deepEqual(native.unexpected, [])
})

test('a rejected credential still offers the credential settings', async (t) => {
  const { screen, fireEvent, opened } = await discover(t, {
    error: 'authentication failed (HTTP 401) — token is invalid or expired', problem: { code: 'provider.unauthorized' },
  })
  assert.ok(await screen.findByText(/rejected by the API/))
  assert.equal(screen.queryByText(/user name or workspace/), null)
  await fireEvent.click(screen.getByRole('button', { name: 'Open credential settings' }))
  assert.deepEqual(opened, [accountKey])
})

// Find projects (#521): two toggles hide forks and archived repositories.
// Both start off on every open, and Select all and an owner's checkbox pick
// only the repositories still shown. Nothing about them is saved.
const repo = (fullName, extra = {}) => ({ fullName, description: '', private: false, fork: false, archived: false, ...extra })
const repos = [
  repo('me/app'),
  repo('me/fork-of-lib', { fork: true }),
  repo('me/old', { archived: true }),
  repo('me/tracked'),
  repo('team/service'),
  repo('team/fork-of-tool', { fork: true }),
  repo('team/legacy', { archived: true, fork: true }),
]

async function open(t) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, { Discover: async () => {} })
  ui.defaultBundle.configStore.set({ accounts: { acct: { provider: 'github' } }, sources: { acct: { account: 'acct', repos: { 'me/tracked': {} } } } })
  const view = ui.render(ui.DiscoverModal, {
    props: { reloadFromDisk: async () => {}, cloneRepos: async () => {}, openCredChange: () => {}, onNeedsToken: () => {} },
  })
  const show = async () => {
    view.component.open('acct')
    await ui.tick()
    view.component.onDone({ accountKey: 'acct', repos: repos.map((r) => ({ ...r })) })
    await ui.waitFor(() => assert.ok(ui.screen.getByText('me/app')))
  }
  await show()
  return { ui, native, view, show }
}

const listed = (ui) => [...ui.window.document.querySelectorAll('.dr:not(.dr-all) .dr-name')].map((el) => el.textContent)
const checked = (ui) => [...ui.window.document.querySelectorAll('.dr:not(.dr-all)')]
  .filter((row) => row.querySelector('input').checked).map((row) => row.querySelector('.dr-name').textContent)
const toggle = (ui, name) => ui.screen.getByRole('checkbox', { name: new RegExp(`^${name}`) })
const ownerBox = (ui, owner) => ui.screen.getByText(owner, { exact: false, selector: '.org-badge-body' }).closest('.org-badge').querySelector('input')
const all = repos.map((r) => r.fullName).sort((a, b) => a.localeCompare(b))

test('Discover opens with every repository shown and both toggles off', async (t) => {
  const { ui } = await open(t)
  assert.deepEqual(listed(ui), all)
  assert.equal(toggle(ui, 'Hide forks \\(3\\)').checked, false)
  assert.equal(toggle(ui, 'Hide archived \\(2\\)').checked, false)
})

test('each toggle hides its repositories, and both together hide either kind', async (t) => {
  const { ui } = await open(t)
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  assert.deepEqual(listed(ui), ['me/app', 'me/old', 'me/tracked', 'team/service'])
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  await ui.fireEvent.click(toggle(ui, 'Hide archived'))
  assert.deepEqual(listed(ui), ['me/app', 'me/fork-of-lib', 'me/tracked', 'team/fork-of-tool', 'team/service'])
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  assert.deepEqual(listed(ui), ['me/app', 'me/tracked', 'team/service'])
  assert.match(ui.screen.getByText(/Found 7 projects/).textContent, /showing 3/)
})

test('Select all and an owner checkbox pick only the shown repositories', async (t) => {
  const { ui } = await open(t)
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  await ui.fireEvent.click(ui.screen.getByRole('checkbox', { name: /Select all/ }))
  assert.deepEqual(checked(ui), ['me/app', 'me/old', 'team/service'])
  assert.ok(ui.screen.getByRole('button', { name: 'Add & Pull (3)' }))

  await ui.fireEvent.click(ui.screen.getByRole('checkbox', { name: /Select all/ }))
  assert.deepEqual(checked(ui), [])
  await ui.fireEvent.click(toggle(ui, 'Hide archived'))
  await ui.fireEvent.click(ownerBox(ui, 'team'))
  assert.deepEqual(checked(ui), ['team/service'])
  assert.ok(ui.screen.getByRole('button', { name: 'Add & Pull (1)' }))
  // Positive control: with the toggles off, the owner picks all of its own.
  await ui.fireEvent.click(ownerBox(ui, 'team'))
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  await ui.fireEvent.click(toggle(ui, 'Hide archived'))
  await ui.fireEvent.click(ownerBox(ui, 'team'))
  assert.deepEqual(checked(ui), ['team/fork-of-tool', 'team/legacy', 'team/service'])
})

test('turning a toggle on drops the selections it hides', async (t) => {
  const { ui } = await open(t)
  await ui.fireEvent.click(ui.screen.getByRole('checkbox', { name: /Select all/ }))
  assert.equal(checked(ui).length, 6)
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  assert.deepEqual(checked(ui), ['me/app', 'me/old', 'team/service'])
  assert.ok(ui.screen.getByRole('button', { name: 'Add & Pull (3)' }))
})

test('the toggles reset on every open and nothing is saved', async (t) => {
  const { ui, native, show } = await open(t)
  await ui.fireEvent.click(toggle(ui, 'Hide forks'))
  await ui.fireEvent.click(toggle(ui, 'Hide archived'))
  await show()
  assert.equal(toggle(ui, 'Hide forks').checked, false)
  assert.equal(toggle(ui, 'Hide archived').checked, false)
  assert.deepEqual(listed(ui), all)
  const names = native.calls.map((c) => c.name).filter((n) => n !== 'SessionCall')
  assert.deepEqual([...new Set(names)].filter((n) => !['ListSessions', 'MultiSessionEnabled', 'GetViewMode', 'GetWindowMode', 'SetWindowAway', 'ReplayLogRequests', 'TakeManageRemotesRequest'].includes(n)), ['Discover'])
})
