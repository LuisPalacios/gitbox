import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// An account's Settings, once the Edit account window, show the account
// folder, and a new account key opens a short warning before anything
// changes (#634). They live on the account's page beside Check (#635).
const account = { provider: 'github', url: 'https://github.com', username: 'alice', name: 'Alice', email: 'alice@example.com' }
const plan = (extra = {}) => ({ follows: true, moves: [], target: '~/git/github-alice', clones: 0, conflict: '', ...extra })
const called = (native, name) => native.calls.filter((c) => c.name === name).map((c) => c.args)

// page renders the account's page on Settings; closed records where Back,
// Cancel or Save went.
function page(ui, extra = {}) {
  const closed = []
  ui.render(ui.AccountPage, {
    props: {
      accountKey: 'github-alice', section: 'settings', credStatuses: {}, rankOf: () => 1000,
      retryCredential: () => {}, fixCredential: () => {}, reloadFromDisk: async () => {},
      onRenamed: () => {}, onClose: (key) => closed.push(key), ...extra,
    },
  })
  return closed
}

async function open(t, renamePlan) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    AccountRenamePlan: async (oldKey, newKey) => oldKey === newKey ? plan() : renamePlan,
    RenameAccount: async () => ({ ok: true, steps: [] }),
    UpdateAccount: async () => {},
    HarnessProfileTargets: async () => [],
    AccountCheck: async () => ({ folders: [], inside: 0, outside: 0, blocked: 0, stay: 0, missing: 0 }),
  })
  ui.configStore.set({ accounts: { 'github-alice': account }, sources: {} })
  const closed = page(ui)
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-account-settings]')))
  await ui.waitFor(() => assert.ok(ui.screen.getByText('~/git/github-alice')))
  return { ui, native, closed }
}

async function rename(ui, key) {
  const input = ui.screen.getByLabelText('Account key')
  await ui.fireEvent.input(input, { target: { value: key } })
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Save' }))
}

test('the form shows the account folder and that it follows the key', async (t) => {
  const { ui } = await open(t, plan())
  assert.ok(ui.screen.getByText('Account folder'))
  assert.match(ui.screen.getByText(/New clones of this account go here/).textContent, /changes with it/)
})

test('typing a new key shows where the folder goes, and only for a folder that follows the key', async (t) => {
  const { ui, native } = await open(t, plan())
  await ui.fireEvent.input(ui.screen.getByLabelText('Account key'), { target: { value: 'github-work' } })
  await ui.waitFor(() => assert.ok(ui.screen.getByText('~/git/github-work')))
  assert.ok(ui.screen.getByText('→'))
  assert.ok(ui.screen.getByText('~/git/github-alice'))
  assert.equal(ui.screen.getByText('~/git/github-work').closest('code').title, '~/git/github-work', 'the whole path shows on hover')
  assert.match(ui.screen.getByText(/Saving renames the folder/).textContent, /before it does/)
  assert.deepEqual(called(native, 'RenameAccount'), [])

  // A key the host refuses, such as one with a dot, says so at once.
  await ui.fireEvent.input(ui.screen.getByLabelText('Account key'), { target: { value: 'github-work.old' } })
  await ui.waitFor(() => assert.ok(ui.screen.getByText('Key: letters, numbers, hyphens only')))
  assert.equal(ui.screen.queryByText(/→/), null)
  assert.equal(ui.screen.queryByText(/Saving renames the folder/), null)
  await ui.fireEvent.input(ui.screen.getByLabelText('Account key'), { target: { value: 'github-alice' } })
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/so it changes with it/)))
})

test('a folder the configuration names shows no new place while I type', async (t) => {
  const ui = await mount(t)
  ui.fakeBridge(ui.window, {
    AccountRenamePlan: async () => plan({ follows: false, target: '~/git/shared' }),
    HarnessProfileTargets: async () => [],
  })
  ui.configStore.set({ accounts: { 'github-alice': account }, sources: {} })
  page(ui)
  await ui.waitFor(() => assert.ok(ui.screen.getByText('~/git/shared')))
  await ui.fireEvent.input(ui.screen.getByLabelText('Account key'), { target: { value: 'github-work' } })
  assert.ok(ui.screen.getByText('~/git/shared'))
  assert.ok(ui.screen.getByText(/keeps its name when the account key changes/))
})

test('a new key warns what moves and what does not, and Cancel changes nothing', async (t) => {
  const moves = [{ from: '~/git/github-alice', to: '~/git/github-work' }]
  const { ui, native } = await open(t, plan({ moves, target: '~/git/github-work', clones: 3 }))
  await rename(ui, 'github-work')
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/The folder ~\/git\/github-alice → ~\/git\/github-work, with 3 clones/)))
  assert.ok(ui.screen.getByText(/Editors, terminals or agents open in that folder/))
  assert.ok(ui.screen.getByText(/editor workspaces or scripts/))
  assert.deepEqual(called(native, 'RenameAccount'), [])

  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Cancel' }))
  await ui.waitFor(() => assert.ok(ui.screen.getByLabelText('Account key')))
  assert.deepEqual(called(native, 'RenameAccount'), [])
})

test('Cancel on the form goes back to the account, and Save goes back after saving', async (t) => {
  const { ui, native, closed } = await open(t, plan())
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Cancel' }))
  assert.deepEqual(closed, ['github-alice'])
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Save' }))
  await ui.waitFor(() => assert.equal(closed.length, 2))
  assert.equal(called(native, 'UpdateAccount').length, 1)
  assert.deepEqual(closed, ['github-alice', 'github-alice'])
})

test('Rename runs the rename after the warning', async (t) => {
  const { ui, native, closed } = await open(t, plan({ target: '~/git/github-work' }))
  await rename(ui, 'github-work')
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/No folder on disk yet\. New clones go to ~\/git\/github-work/)))
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Rename' }))
  await ui.waitFor(() => assert.deepEqual(called(native, 'RenameAccount'), [['github-alice', 'github-work']]))
  await ui.waitFor(() => assert.deepEqual(closed, ['github-work']), 'Save goes back to the account under its new key')
})

test('a conflict explains itself and refuses the rename', async (t) => {
  const { ui, native } = await open(t, plan({ target: '~/git/github-work', conflict: 'exists' }))
  await rename(ui, 'github-work')
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/A folder named ~\/git\/github-work already exists/)))
  assert.equal(ui.screen.getByRole('button', { name: 'Rename' }).disabled, true)
  assert.deepEqual(called(native, 'RenameAccount'), [])
})

// The page (#635): Back, the session it belongs to, and Check beside Settings.
test('the account page names its session and switches to Check', async (t) => {
  const { ui, native, closed } = await open(t, plan())
  const doc = ui.window.document
  assert.equal(doc.querySelector('[data-account-session]').textContent, 'This computer')
  assert.equal(doc.querySelector('[data-account-section="settings"]').getAttribute('aria-current'), 'page')
  await ui.fireEvent.click(doc.querySelector('[data-account-section="check"]'))
  await ui.waitFor(() => assert.ok(doc.querySelector('[data-account-check]')))
  assert.equal(doc.querySelector('[data-account-settings]'), null)
  assert.deepEqual(called(native, 'AccountCheck'), [['github-alice']])
  await ui.fireEvent.click(doc.querySelector('[data-account-back]'))
  assert.deepEqual(closed, ['github-alice'])
})
