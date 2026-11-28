import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The Sessions panel of --multi-session (#386): it opens a configured remote
// host as a session beside the window's own, runs Fetch all on that session
// alone, shows its own events while the window shows the local session,
// and closes and reopens its tab. The hosts are fixtures: no host, no
// server, no token.
test('the Sessions panel opens a remote session beside the local one and acts on it alone', async (t) => {
  const ui = await mount(t)
  const { SessionsPanel, render, screen, fireEvent, waitFor, within, tick, get, activeSession, createSessionRegistry, createSessionController, bridgeFor, sessionEvents, defaultBundle } = ui
  const go = [{ id: 'local', kind: 'local', state: 'connected', capabilities: { ...get(defaultBundle.capabilities) } }]
  const remote = (alias) => ({ id: `remote:${alias}`, kind: 'remote', alias, state: 'connecting', capabilities: { sshLaunch: true } })
  const native = ui.fakeBridge(ui.window, {
    MultiSessionEnabled: async () => true,
    ListSessions: async () => go.map((s) => ({ ...s })),
    OpenSession: async (id) => {
      let s = go.find((x) => x.id === id)
      if (!s) go.push(s = remote(id.slice('remote:'.length)))
      delete s.closed
      return { ...s }
    },
    CloseSession: async (id) => { go.find((x) => x.id === id).closed = true },
    ListRemotes: async () => ({ remotes: [{ alias: 'alpha' }, { alias: 'beta' }], remoteEditors: [] }),
    RemoteInfo: async () => ({ state: 'connecting', alias: 'alpha' }),
    RunTask: async () => 'started',
    MarkStartup: async () => {},
  })
  const host = { simple: () => false, applySnapshot() {}, applyReload() {}, async startupChecks() {}, askWorkspaceChoices() {}, markRemote() {}, refreshDetail() {}, discoverDone() {}, quit() {} }
  const controllerOf = (id, stores) => createSessionController({ bridge: bridgeFor(stores), subscribe: sessionEvents.forSession(id), stores, host })
  const own = controllerOf('', defaultBundle)
  const registry = createSessionRegistry({ calls: bridgeFor(defaultBundle), controllerFor: (info, stores) => controllerOf(info.id, stores) })
  t.after(() => { registry.stopAll(); own.stop() })
  render(SessionsPanel, { props: { registry, defaultInfo: go[0], defaultStores: defaultBundle, defaultController: own } })

  const panel = screen.getByRole('complementary', { name: 'Sessions (preview)' })
  const row = (id) => panel.querySelector(`[data-session="${id}"]`)
  assert.ok(within(row('local')).getByText('This computer'))
  assert.equal(within(row('local')).queryByText('Close tab'), null, 'the window\'s own session has no tab to close')
  const select = within(panel).getByRole('combobox', { name: 'Remote host…' })
  await waitFor(() => assert.deepEqual([...select.options].map((o) => o.value), ['', 'alpha', 'beta']))

  await fireEvent.change(select, { target: { value: 'alpha' } })
  await fireEvent.click(within(panel).getByRole('button', { name: 'Open' }))
  await waitFor(() => assert.ok(row('remote:alpha')))
  const opens = native.calls.filter((c) => c.name === 'OpenSession').map((c) => c.args[0])
  assert.deepEqual(opens, ['remote:alpha', 'local'], 'Go goes back to the session the window shows')
  assert.equal(get(activeSession), defaultBundle, 'the window keeps showing its own session')
  assert.deepEqual([...select.options].map((o) => o.value), ['', 'beta'], 'an open host is not offered again')

  // Fetch all on alpha runs on alpha only.
  await fireEvent.click(within(row('remote:alpha')).getByRole('button', { name: 'Fetch all' }))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'RunTask')))
  assert.deepEqual(native.calls.filter((c) => c.name === 'RunTask'), [{ name: 'RunTask', args: ['fetch-all'], session: 'remote:alpha' }])
  await waitFor(() => assert.ok(within(row('remote:alpha')).getByText('fetching…')))
  assert.equal(within(row('local')).queryByText('fetching…'), null, 'the local session runs no fetch')

  // alpha's own events reach its row while the window shows the local session.
  // The fixture host never connects, so nothing loads alpha's snapshot:
  // release its startup queue as that load would.
  get(registry.sessions)[0].controller.events.snapshot(0, () => 0)
  native.emit('fetch:start', { schema: 1, sequence: 1, operationID: '1', configRevision: 0, session: 'remote:alpha', payload: { source: 'fixture', repo: 'example/one' } })
  native.emit('fetch:alldone', { schema: 1, sequence: 2, operationID: '1', configRevision: 0, session: 'remote:alpha', payload: {} })
  await tick()
  await waitFor(() => assert.equal(within(row('remote:alpha')).queryByText('fetching…'), null))
  assert.equal(within(row('local')).queryByText('fetching…'), null)
  assert.ok(row('remote:alpha').querySelector('[data-fact="last-fetch"]'), 'alpha\'s run ended in alpha\'s row')
  assert.equal(row('local').querySelector('[data-fact="last-fetch"]'), null, 'and not in the local one')

  // Closing the tab keeps the session; reopening it keeps its controller.
  await fireEvent.click(within(row('remote:alpha')).getByRole('button', { name: 'Close tab' }))
  await waitFor(() => assert.ok(within(row('remote:alpha')).getByText(/tab closed/)))
  assert.ok(native.calls.some((c) => c.name === 'CloseSession' && c.args[0] === 'remote:alpha'))
  const [kept] = get(registry.sessions)
  await fireEvent.click(within(row('remote:alpha')).getByRole('button', { name: 'Reopen' }))
  await waitFor(() => assert.equal(within(row('remote:alpha')).queryByText(/tab closed/), null))
  assert.equal(get(registry.sessions)[0].controller, kept.controller)
  assert.deepEqual(native.unexpected, [])
})
