import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The double click on the logo bar (#489). On macOS the window has no
// title row: a double click on the empty logo bar, or the empty space
// around the tabs, asks Go to do what the system's title bar setting says
// (TitleBarDoubleClick reads the setting and zooms, fills, minimises or
// does nothing; titlebar_test.go covers that mapping). A double click on
// a button or a tab never does, and without the macOS inset (Windows,
// Linux, full screen) nothing is asked. The account is a fixture: no
// host, no token.
const source = 'fixture'
const account = 'demo'

// settle lets every pending promise and render run before a check that
// something did not happen.
const settle = () => new Promise((resolve) => setTimeout(resolve, 50))

async function openWindow(t) {
  const ui = await mount(t)
  const { Window, render, fakeBridge, waitFor, window } = ui
  const snapshot = {
    eventWatermark: 10,
    config: {
      version: 5, revision: 1,
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' } },
      accounts: { [account]: {
        provider: 'github', url: 'https://example.invalid', username: 'demo',
        name: 'Demo User', email: 'demo@example.invalid', default_credential_type: 'token',
      } },
      sources: { [source]: { account, repos: {}, repoOrder: [] } },
      mirrors: {},
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: 'darwin',
  }
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'main',
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    GetStartupSnapshot: async () => snapshot,
    BeginStatus: async () => {},
    RunTask: async () => 'finished',
    CheckGlobalIdentity: async () => ({ hasName: false, hasEmail: false }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetAutostart: async () => false,
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    ListRemotes: async () => ({ remotes: [], remoteEditors: [] }),
    GetAllStatus: async () => [],
    CredentialVerify: async () => ({ primary: 'ok', pat: 'none', status: 'ok' }),
    TitleBarDoubleClick: async () => {},
  })
  const app = render(Window)
  await waitFor(() => assert.ok(window.document.querySelector('.frame-head [role="tab"]'), 'the logo bar and its tabs show'))
  const head = window.document.querySelector('.frame-head')
  const asked = () => native.calls.filter((c) => c.name === 'TitleBarDoubleClick').length
  const dblclick = async (element) => {
    element.dispatchEvent(new window.MouseEvent('dblclick', { bubbles: true, detail: 2 }))
    await settle()
  }
  const finish = async () => {
    await app.unmount()
    assert.deepEqual(native.unexpected, [])
  }
  return { window, head, asked, dblclick, finish }
}

test('a double click on the empty logo bar follows the macOS title bar setting', async (t) => {
  const { window, head, asked, dblclick, finish } = await openWindow(t)
  window.document.documentElement.dataset.macInset = ''

  // The empty logo bar: the bar itself and the empty strip inside it
  // inherit its drag region.
  await dblclick(head)
  assert.equal(asked(), 1, 'the empty logo bar asks Go once')
  await dblclick(head.querySelector('.topbar'))
  assert.equal(asked(), 2, 'the empty part of the bar asks Go too')
  await finish()
})

test('a double click on a button or a tab of the logo bar never does', async (t) => {
  const { window, head, asked, dblclick, finish } = await openWindow(t)
  window.document.documentElement.dataset.macInset = ''

  const buttons = [...head.querySelectorAll('button')]
  assert.ok(buttons.length >= 3, `the logo bar has its buttons: ${buttons.length}`)
  for (const button of buttons) await dblclick(button)
  await dblclick(head.querySelector('[role="tab"]'))
  assert.equal(asked(), 0, 'a button or a tab asked Go')

  // Positive control: the same window answers on the empty bar.
  await dblclick(head)
  assert.equal(asked(), 1)
  await finish()
})

test('without the macOS inset the logo bar keeps no title bar behavior', async (t) => {
  const { window, head, asked, dblclick, finish } = await openWindow(t)
  // Windows, Linux and full screen: the system frame or none.
  delete window.document.documentElement.dataset.macInset
  await dblclick(head)
  await dblclick(head.querySelector('.topbar'))
  assert.equal(asked(), 0, 'a window without the inset asked Go')
  await finish()
})
