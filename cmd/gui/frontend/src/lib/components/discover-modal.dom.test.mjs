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
