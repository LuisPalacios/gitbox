import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Step 1 of the first-run onboarding in this computer's window (#355): the
// guided setup and the Skip that opens gitbox. The fixtures are fake: no
// account, no token.
const root = '/fixture/00.git'

async function firstRun(t, { preview = {}, initRoot, withTabs = false } = {}) {
  const ui = await mount(t)
  const { App, Window, render, fakeBridge, waitFor, window } = ui
  let saved = ''
  let pendingManage = false
  const snapshot = () => ({
    eventWatermark: 10,
    config: {
      version: 5, revision: 1,
      global: { roots: [saved], language: 'en', collapsed: { view: 'attention' } },
      accounts: {}, sources: {},
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: 'darwin',
  })
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    OpenRemotesWindow: async () => {
      pendingManage = true
      native.emit('remote:manage', { schema: 1, sequence: 1, operationID: '1', configRevision: 0, payload: null })
      return {}
    },
    TakeManageRemotesRequest: async () => {
      const requested = pendingManage
      pendingManage = false
      return requested
    },
    ListRemotes: async () => ({ remotes: [] }),
    GetRemoteTint: async () => '#8b5cf6',
    ListSSHHosts: async () => [],
    GetWindowMode: async () => 'main',
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => !saved,
    GetLanguage: async () => 'en',
    DoctorPrecheck: async () => ({ ok: true }),
    PreviewRoot: async (path) => ({
      abs: path || root, exists: false, isDir: false, writable: true, existingClones: 0, sampled: false, ...preview,
    }),
    CheckGlobalIdentity: async () => ({ name: '', email: '' }),
    InitRoot: initRoot ?? (async (folder) => { saved = folder }),
    SuggestAccountKey: async (kind, user) => `${kind}-${user}`,
    GetStartupSnapshot: async () => snapshot(),
    BeginStatus: async () => {},
    RunTask: async () => 'finished',
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    GetOS: async () => 'darwin',
  })
  render(withTabs ? Window : App)
  await waitFor(() => assert.ok(ui.screen.getByText('Welcome to gitbox')))
  const calls = (name) => native.calls.filter((call) => call.name === name)
  return { ...ui, native, calls }
}

const guided = (screen) => screen.getByRole('button', { name: 'Guided setup' })
const skip = (screen) => screen.getByRole('button', { name: 'Skip and open gitbox' })

test('step 1 offers the guided setup, says what it covers, and goes on to connect an account', async (t) => {
  const { screen, fireEvent, waitFor, native, calls } = await firstRun(t)
  assert.ok(screen.getByText('Connect an account and get your first project.'))
  assert.equal(screen.queryByRole('button', { name: 'Download a project' }), null)
  assert.equal(screen.queryByRole('button', { name: 'Use an existing project' }), null)
  await waitFor(() => assert.equal(guided(screen).disabled, false))
  await fireEvent.click(guided(screen))
  await waitFor(() => assert.ok(screen.getByText('Connect where your projects are stored')))
  assert.deepEqual(calls('InitRoot').map((call) => call.args), [[root]])
  assert.equal(calls('GetStartupSnapshot').length, 0, 'the guide opened the dashboard')
  assert.deepEqual(native.unexpected, [])
})

test('Bitbucket asks for the workspace that discovery lists, not the user name (#533)', async (t) => {
  const { screen, fireEvent, waitFor, native } = await firstRun(t)
  await waitFor(() => assert.equal(guided(screen).disabled, false))
  await fireEvent.click(guided(screen))
  await waitFor(() => assert.ok(screen.getByLabelText('Your GitHub username')))
  assert.equal(screen.queryByText(/bitbucket\.org\/<workspace>/), null)
  await fireEvent.click(screen.getByRole('button', { name: 'Bitbucket' }))
  await waitFor(() => assert.ok(screen.getByLabelText('Your Bitbucket workspace')))
  assert.equal(screen.getByLabelText('Your Bitbucket workspace').getAttribute('autocomplete'), 'off')
  assert.ok(screen.getByText(/bitbucket\.org\/<workspace>\/<repo>, which can differ from your user name/))
  assert.deepEqual(native.unexpected, [])
})

test('the suggested account folder reads as a hint beside its edit link (#532)', async (t) => {
  const { screen, fireEvent, waitFor, window, native } = await firstRun(t)
  await waitFor(() => assert.equal(guided(screen).disabled, false))
  await fireEvent.click(guided(screen))
  await waitFor(() => assert.ok(screen.getByText('Connect where your projects are stored')))
  await fireEvent.input(window.document.getElementById('ob-user'), { target: { value: 'fixture' } })
  const value = await screen.findByText('github-fixture', { selector: 'code' })
  const row = value.closest('.ob-row')
  assert.equal(value.parentElement.className.split(' ').includes('ob-hint'), true, 'the label matches the form hints')
  assert.ok(row.classList.contains('ob-folder'))
  assert.match(value.parentElement.textContent, /^Account folder name github-fixture$/)
  const edit = screen.getByRole('button', { name: 'Edit folder name' })
  assert.equal(edit.parentElement, row)
  await fireEvent.click(edit)
  assert.equal(window.document.getElementById('ob-account-folder').value, 'github-fixture')
  assert.deepEqual(native.unexpected, [])
})

test('managing remote hosts during local setup keeps the folder being edited', async (t) => {
  const { screen, fireEvent, waitFor, within, native, calls } = await firstRun(t, { withTabs: true })
  const folder = screen.getByRole('textbox')
  await fireEvent.input(folder, { target: { value: '/fixture/other' } })
  await fireEvent.click(await screen.findByRole('button', { name: 'Open a remote host' }))
  await fireEvent.click(await screen.findByRole('menuitem', { name: 'Manage remote hosts…' }))

  const heading = await screen.findByRole('heading', { name: 'Remote hosts' })
  assert.equal(screen.queryByRole('button', { name: 'Guided setup' }), null)
  await fireEvent.click(within(heading.closest('main')).getByRole('button', { name: /Back/ }))
  await waitFor(() => assert.equal(screen.getByRole('textbox').value, '/fixture/other'))
  assert.ok(guided(screen))
  assert.equal(calls('InitRoot').length, 0)
  assert.deepEqual(native.unexpected, [])
})

test('a root that holds clones still shows a single guided button', async (t) => {
  const { screen, waitFor, native } = await firstRun(t, { preview: { exists: true, isDir: true, existingClones: 3 } })
  await waitFor(() => assert.ok(screen.getByText('Existing projects found: 3.')))
  assert.equal(screen.getAllByRole('button', { name: 'Guided setup' }).length, 1)
  assert.equal(screen.queryByRole('button', { name: 'Use an existing project' }), null)
  assert.deepEqual(native.unexpected, [])
})

test('Skip saves the root and opens gitbox, with Add account in the empty view', async (t) => {
  const { screen, fireEvent, waitFor, within, native, calls } = await firstRun(t)
  await waitFor(() => assert.equal(skip(screen).disabled, false))
  await fireEvent.click(skip(screen))
  await waitFor(() => assert.ok(screen.getByText('No accounts yet.')))
  assert.deepEqual(calls('InitRoot').map((call) => call.args), [[root]])
  assert.equal(screen.queryByText('Connect where your projects are stored'), null, 'Skip went through the guide')
  assert.equal(screen.queryByText('Welcome to gitbox'), null)
  const empty = screen.getByText('No accounts yet.').closest('.empty')
  assert.ok(within(empty).getByRole('button', { name: 'Add account' }), 'no Add account in the empty view')
  assert.deepEqual(native.unexpected, [])
})

test('an unwritable folder disables both choices', async (t) => {
  const { screen, waitFor, native } = await firstRun(t, { preview: { writable: false } })
  await waitFor(() => assert.ok(screen.getByText('Choose a writable folder on this computer.')))
  assert.equal(guided(screen).disabled, true)
  assert.equal(skip(screen).disabled, true)
  assert.deepEqual(native.unexpected, [])
})

test('a failed save stays on step 1 and explains the failure', async (t) => {
  const failing = await firstRun(t, { initRoot: async () => { throw new Error('config.save_failed') } })
  const { screen, fireEvent, waitFor, native, calls } = failing
  await waitFor(() => assert.equal(skip(screen).disabled, false))
  await fireEvent.click(skip(screen))
  await waitFor(() => assert.equal(calls('InitRoot').length, 1))
  await waitFor(() => assert.equal(skip(screen).disabled, false))
  assert.ok(screen.getByText('Welcome to gitbox'), 'a failed save left step 1')
  assert.equal(calls('GetStartupSnapshot').length, 0, 'a failed save opened the dashboard')
  assert.ok(failing.window.document.querySelector('.ob-card .explanation'), 'the failure is not explained')
  assert.deepEqual(native.unexpected, [])
})
