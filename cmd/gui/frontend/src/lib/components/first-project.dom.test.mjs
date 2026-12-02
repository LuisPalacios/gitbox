import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The first project of onboarding (#532): a failed download says why it
// failed, through the shared explanation, instead of blaming the folder.
// The fixtures are fake: no account, no token.
const accountKey = 'github-fixture'
const project = 'fixture/app'
const destination = '/fixture/00.git/github-fixture/fixture/app'

async function firstProject(t, responses = {}) {
  const ui = await mount(t)
  let sequence = 0
  const native = ui.fakeBridge(ui.window, {
    GetConfig: async () => ({ version: 6, accounts: {}, sources: { [accountKey]: { account: accountKey, repos: {} } } }),
    Discover: async () => {
      queueMicrotask(() => emit('discover:done', { accountKey, repos: [{ fullName: project, description: '', private: true, fork: false, archived: false }] }))
    },
    PreviewClonePath: async () => destination,
    AddDiscoveredRepos: async () => {},
    ...responses,
  })
  function emit(name, payload) {
    native.emit(name, { schema: 1, sequence: ++sequence, operationID: String(sequence), configRevision: 0, payload })
  }
  // No session controller here: deliver events as onboarding does once the
  // window knows it is a first run.
  const router = ui.createEventRouter(ui.sessionEvents.forSession(''))
  router.snapshot(0, () => 0)
  ui.events.follow(router)
  const credential = []
  ui.render(ui.FirstProject, {
    props: {
      reopenCredential: () => credential.push('opened'), openTokenPage: undefined, tokenScopes: '',
      accountKey, provider: 'github', url: 'https://github.com', username: 'fixture', folder: '/fixture/00.git',
      initialRoute: 'download', onDone: () => {},
    },
  })
  const { screen, fireEvent, waitFor } = ui
  await fireEvent.click(await screen.findByRole('radio'))
  const download = await screen.findByRole('button', { name: `Download ${project}` })
  await waitFor(() => assert.ok(screen.getByText(destination)))
  return { ...ui, native, emit, credential, download }
}

test('a clone that failed on Git sign-in explains it and offers the credential', async (t) => {
  const { screen, fireEvent, waitFor, native, emit, credential, download } = await firstProject(t, {
    CloneRepo: async () => {
      queueMicrotask(() => emit('clone:done', {
        source: accountKey, repo: project, path: destination,
        error: 'clone failed: authentication failed', code: 'git.auth_failed',
      }))
    },
  })
  await fireEvent.click(download)
  assert.ok(await screen.findByText('Sign-in needed'))
  assert.equal(screen.queryByText(/could not be prepared/), null, 'the folder is not blamed')
  await fireEvent.click(screen.getByRole('button', { name: 'Fix credential' }))
  assert.deepEqual(credential, ['opened'])
  await waitFor(() => assert.equal(screen.getByRole('button', { name: `Download ${project}` }).disabled, false))
  assert.deepEqual(native.unexpected, [])
})

test('a clone with no typed cause keeps the bounded detail, and a later success clears it', async (t) => {
  let attempt = 0
  const { screen, fireEvent, emit, native, download } = await firstProject(t, {
    CloneRepo: async () => {
      const failed = ++attempt === 1
      queueMicrotask(() => emit('clone:done', failed
        ? { source: accountKey, repo: project, path: destination, error: 'fixture clone failed' }
        : { source: accountKey, repo: project, path: destination }))
    },
    GetAllStatus: async () => [{ source: accountKey, repo: project, path: destination, state: 'clean' }],
  })
  await fireEvent.click(download)
  assert.ok(await screen.findByText('fixture clone failed'))
  assert.equal(screen.queryByText(/could not be prepared/), null)

  await fireEvent.click(screen.getByRole('button', { name: `Download ${project}` }))
  assert.ok(await screen.findByRole('heading', { name: /One project is ready/ }))
  assert.deepEqual(native.unexpected, [])
})

test('a skipped clone with no cause keeps the generic message', async (t) => {
  const { screen, fireEvent, emit, download } = await firstProject(t, {
    CloneRepo: async () => {
      queueMicrotask(() => emit('clone:done', { source: accountKey, repo: project, skipped: true }))
    },
  })
  await fireEvent.click(download)
  assert.ok(await screen.findByText(/could not be prepared/))
})
