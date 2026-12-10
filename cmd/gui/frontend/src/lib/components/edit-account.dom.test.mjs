import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Edit account shows the account folder, and a new account key opens a
// short warning before anything changes (#634).
const account = { provider: 'github', url: 'https://github.com', username: 'alice', name: 'Alice', email: 'alice@example.com' }
const plan = (extra = {}) => ({ follows: true, moves: [], target: '~/git/github-alice', clones: 0, conflict: '', ...extra })
const called = (native, name) => native.calls.filter((c) => c.name === name).map((c) => c.args)

async function open(t, renamePlan) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    AccountRenamePlan: async (oldKey, newKey) => oldKey === newKey ? plan() : renamePlan,
    RenameAccount: async () => ({ ok: true, steps: [] }),
    UpdateAccount: async () => {},
    HarnessProfileTargets: async () => [],
  })
  ui.configStore.set({ accounts: { 'github-alice': account }, sources: {} })
  const view = ui.render(ui.EditAccountModal, { props: { reloadFromDisk: async () => {} } })
  view.component.openEditAccount('github-alice')
  await ui.waitFor(() => assert.ok(ui.screen.getByRole('dialog')))
  await ui.waitFor(() => assert.ok(ui.screen.getByText('~/git/github-alice')))
  return { ui, native }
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
  const view = ui.render(ui.EditAccountModal, { props: { reloadFromDisk: async () => {} } })
  view.component.openEditAccount('github-alice')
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

test('Rename runs the rename after the warning', async (t) => {
  const { ui, native } = await open(t, plan({ target: '~/git/github-work' }))
  await rename(ui, 'github-work')
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/No folder on disk yet\. New clones go to ~\/git\/github-work/)))
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Rename' }))
  await ui.waitFor(() => assert.deepEqual(called(native, 'RenameAccount'), [['github-alice', 'github-work']]))
})

test('a conflict explains itself and refuses the rename', async (t) => {
  const { ui, native } = await open(t, plan({ target: '~/git/github-work', conflict: 'exists' }))
  await rename(ui, 'github-work')
  await ui.waitFor(() => assert.ok(ui.screen.getByText(/A folder named ~\/git\/github-work already exists/)))
  assert.equal(ui.screen.getByRole('button', { name: 'Rename' }).disabled, true)
  assert.deepEqual(called(native, 'RenameAccount'), [])
})

// Account check (#635) opens from Edit account's header too.
test('Edit account offers Account check for the account it edits', async (t) => {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    AccountRenamePlan: async () => plan(),
    HarnessProfileTargets: async () => [],
    AccountCheck: async () => ({ folders: [], inside: 0, outside: 0, stay: 0, missing: 0 }),
  })
  ui.configStore.set({ accounts: { 'github-alice': account }, sources: {} })
  const view = ui.render(ui.EditAccountModal, { props: { reloadFromDisk: async () => {} } })
  ui.render(ui.AccountCheckModal, { props: { credStatuses: {}, rankOf: () => 1000, openTidy: () => {}, retryCredential: () => {} } })
  view.component.openEditAccount('github-alice')
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('[data-edit-check]')))
  await ui.fireEvent.click(ui.window.document.querySelector('[data-edit-check]'))
  await ui.waitFor(() => assert.ok(ui.screen.getByText('Account check · github-alice')))
  assert.deepEqual(called(native, 'AccountCheck'), [['github-alice']])
})
