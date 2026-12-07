import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The Preferences page (#475): the gear opens it in place of the clones,
// its index lists the four sections, search filters the options, each
// option explains itself inline, thumbnails choose the theme and the
// session view, and System check is a page of Tools › Diagnostics. The
// accounts, paths and tools are fixtures: no host, no token.

function prefsProps(extra = {}) {
  const noop = () => {}
  const later = async () => {}
  return {
    onClose: noop, onRecipeImported: noop, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', cloneLayout: 'split', fetchInterval: 'off', lastFetchTime: '', autostartSupported: true, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setCloneLayout: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later,
    openTerminals: noop,
    ...extra,
  }
}

const doctor = {
  DoctorRun: async () => ({
    allOk: false, missingReq: 0, missingOpt: 1, credentialFindings: [],
    tools: [
      { name: 'git', displayName: 'git', purpose: 'Version control', found: true, path: '/fixture/bin/git', version: '2.50.1', required: true },
      { name: 'wsl', displayName: 'wsl', purpose: 'Linux shells', found: false, required: false, installHint: 'fixture install' },
    ],
  }),
  GetScheduledTasks: async () => [{ name: 'fetch-all', inFlight: false, lastResult: 'ok', nextAt: 0 }],
  GetStartupTiming: async () => ({ decode: 12, firstRow: 48 }),
}

function backend(extra = {}) {
  return {
    GetWindowMode: async () => 'main',
    GetCheckGlobalGitignore: async () => false,
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    ...doctor,
    ...extra,
  }
}

const settled = async (ui) => { for (let i = 0; i < 6; i++) await ui.tick() }

test('the index lists the four sections and their groups', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, within } = ui
  ui.fakeBridge(ui.window, backend())
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const index = within(screen.getByRole('navigation', { name: 'Preference sections' }))
  const sections = [...index.getAllByRole('listitem')].filter((li) => li.classList.contains('index-section'))
    .map((li) => li.querySelector('.index-section-btn').textContent.trim())
  assert.deepEqual(sections, ['General', 'This computer', 'Tools', 'About'])
  for (const group of ['Appearance', 'Startup', 'Configuration', 'Clones', 'Updates', 'Pull requests', 'Global Git', 'Terminals', 'Diagnostics', 'Version and author']) {
    assert.ok(index.getByRole('button', { name: group }), `${group} is in the index`)
  }
  for (const heading of ['General', 'This computer', 'Tools', 'About']) {
    assert.ok(screen.getByRole('heading', { level: 3, name: heading }))
  }
})

test('every option reachable from the old panel has a home on the page', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, defaultBundle } = ui
  ui.fakeBridge(ui.window, backend())
  defaultBundle.prSettings.set({ enabled: true, includeDrafts: false })
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const ids = [...ui.window.document.querySelectorAll('[data-option]')].map((el) => el.dataset.option)
  assert.deepEqual(ids, ['language', 'theme', 'sessionView', 'cloneLayout', 'historyDetail', 'runAtStartup', 'configFile', 'fleetRecipe', 'roots',
    'quickCheck', 'maxFetchAge', 'idleSweep', 'pullPlan', 'prBadges', 'includeDrafts', 'globalGitignore',
    'terminals', 'aiTools', 'systemCheck', 'version', 'author'])
  assert.ok(screen.getByRole('button', { name: 'Open in Editor' }))
  assert.ok(screen.getByRole('button', { name: 'Export recipe' }))
  assert.ok(screen.getByRole('button', { name: 'Import recipe' }))
  assert.ok(screen.getByRole('button', { name: 'Change' }))
  assert.equal(screen.getAllByRole('button', { name: 'Manager' }).length, 2, 'Terminals and AI tools')
  assert.ok(screen.getByRole('button', { name: 'Run' }))
})

test('search filters the options', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, fireEvent } = ui
  ui.fakeBridge(ui.window, backend())
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const ids = () => [...ui.window.document.querySelectorAll('[data-option]')].map((el) => el.dataset.option)
  const search = screen.getByRole('searchbox', { name: 'Search preferences' })

  await fireEvent.input(search, { target: { value: 'fetch' } })
  await settled(ui)
  assert.deepEqual(ids(), ['quickCheck', 'maxFetchAge', 'idleSweep'])
  assert.equal(screen.queryByRole('heading', { level: 3, name: 'General' }), null, 'a section with no match hides')

  await fireEvent.input(search, { target: { value: 'terminal' } })
  await settled(ui)
  assert.deepEqual(ids(), ['terminals'])

  await fireEvent.input(search, { target: { value: 'nothing-matches-this' } })
  await settled(ui)
  assert.deepEqual(ids(), [])
  assert.ok(screen.getByText('No preference matches “nothing-matches-this”.'))

  await fireEvent.keyDown(search, { key: 'Escape' })
  await settled(ui)
  assert.equal(search.value, '', 'Escape clears the search')
  assert.ok(ids().length > 10)
})

test('help opens inline below its option', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, fireEvent, within } = ui
  ui.fakeBridge(ui.window, backend())
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const option = ui.window.document.querySelector('[data-option="quickCheck"]')
  const help = within(option).getByRole('button', { name: 'What “Quick check” does' })
  assert.equal(help.getAttribute('aria-expanded'), 'false')
  assert.equal(option.querySelector('.pref-help'), null)
  await fireEvent.click(help)
  await settled(ui)
  assert.equal(help.getAttribute('aria-expanded'), 'true')
  const text = option.querySelector('.pref-help')
  assert.equal(text.id, help.getAttribute('aria-controls'))
  assert.match(text.textContent, /^How often Gitbox looks for new commits/)
  const idle = ui.window.document.querySelector('[data-option="idleSweep"]')
  await fireEvent.click(within(idle).getByRole('button', { name: 'What “Idle sweep” does' }))
  await settled(ui)
  assert.match(idle.querySelector('.pref-help').textContent, /untouched for 5 minutes/)
  await fireEvent.click(help)
  await settled(ui)
  assert.equal(help.getAttribute('aria-expanded'), 'false')
})

test('thumbnails choose the theme and the session view', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, fireEvent, within } = ui
  const native = ui.fakeBridge(ui.window, backend({ SetViewMode: async () => {} }))
  const themes = []
  render(PreferencesPage, { props: prefsProps({ setTheme: (choice) => themes.push(choice) }) })
  await settled(ui)
  const theme = within(screen.getByRole('radiogroup', { name: 'Theme' }))
  assert.deepEqual(theme.getAllByRole('radio').map((r) => r.textContent.trim()), ['System', 'Light', 'Dark'])
  assert.equal(theme.getByRole('radio', { name: 'System' }).getAttribute('aria-checked'), 'true')
  assert.equal(theme.getAllByRole('radio')[0].querySelectorAll('svg').length, 1, 'each choice depicts itself')
  await fireEvent.click(theme.getByRole('radio', { name: 'Dark' }))
  await fireEvent.keyDown(theme.getByRole('radio', { name: 'System' }), { key: 'ArrowRight' })
  assert.deepEqual(themes, ['dark', 'light'])

  const view = within(screen.getByRole('radiogroup', { name: 'Sessions' }))
  assert.deepEqual(view.getAllByRole('radio').map((r) => r.textContent.trim()), ['Tabs', 'Pill'])
  await fireEvent.click(view.getByRole('radio', { name: 'Pill' }))
  await settled(ui)
  assert.deepEqual(native.calls.filter((c) => c.name === 'SetViewMode').map((c) => c.args[0]), ['pill'])
})

test('the session section names the host of a remote session', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get } = ui
  ui.fakeBridge(ui.window, backend())
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  remote.remoteTextHost.set('fixture')
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const indexEntry = () => screen.getByRole('navigation', { name: 'Preference sections' }).querySelectorAll('.index-section-btn')[1].textContent.trim()
  assert.ok(screen.getByRole('heading', { level: 3, name: 'This computer' }))
  assert.equal(indexEntry(), 'This computer')

  activeSession.set(remote)
  await tick()
  assert.ok(screen.getByRole('heading', { level: 3, name: 'Host fixture' }))
  assert.equal(screen.queryByRole('heading', { level: 3, name: 'This computer' }), null)
  assert.equal(indexEntry(), 'Host fixture')
  assert.equal(ui.window.document.querySelector('[data-section="session"] h3').textContent, 'Host fixture', 'the section id stays')

  activeSession.set(local)
  await tick()
  assert.equal(indexEntry(), 'This computer')
})

// #618: a remote session's Preferences say whose they are at a glance.
test('the header takes the tint and names the host only in a remote session', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get, applyTint } = ui
  ui.fakeBridge(ui.window, backend())
  const root = ui.window.document.documentElement
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  remote.remoteTextHost.set('fixture')
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const head = () => ui.window.document.querySelector('.prefs-head')
  // jsdom resolves no var() and its CSS parser stops short of the bundled
  // sheet, so the test reads the rule that fills the header with the
  // tint's solid shade from the style text and asks whether it applies.
  const css = [...ui.window.document.querySelectorAll('style')].map((s) => s.textContent).join('\n')
  const tinted = css.match(/(html\[data-remote-tint\] \.prefs-head\.remote[\w.-]*)\s*\{[^}]*background: var\(--tint-chip-bg\)/)
  assert.ok(tinted, 'a rule fills the remote header with the tint')
  const painted = () => head().matches(tinted[1])
  assert.ok(screen.getByRole('heading', { level: 2, name: 'Preferences' }))
  assert.equal(head().classList.contains('remote'), false, 'the local session keeps the plain header')
  assert.equal(painted(), false)

  activeSession.set(remote)
  applyTint(root, '#14b8a6', 'light')
  t.after(() => applyTint(root, null, 'light'))
  await tick()
  assert.ok(screen.getByRole('heading', { level: 2, name: 'Preferences of fixture' }))
  assert.equal(head().classList.contains('remote'), true)
  assert.equal(painted(), true, 'the header takes the tint')

  activeSession.set(local)
  applyTint(root, null, 'light')
  await tick()
  assert.ok(screen.getByRole('heading', { level: 2, name: 'Preferences' }))
  assert.equal(head().classList.contains('remote'), false)
  assert.equal(painted(), false, 'back on this computer the header is plain again')
})

test('System check is a page with Export diagnostics and Check again in its header', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, fireEvent, waitFor, within } = ui
  const native = ui.fakeBridge(ui.window, backend({
    PreviewDiagnostics: async () => '{\n  "schemaVersion": 2\n}\n',
    ExportDiagnostics: async () => true,
  }))
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  await fireEvent.click(screen.getByRole('button', { name: 'Run' }))
  const page = within(await screen.findByRole('region', { name: 'System check' }))
  const header = within(ui.window.document.querySelector('.sc-head'))
  assert.ok(header.getByRole('button', { name: 'Export diagnostics…' }))
  assert.ok(header.getByRole('button', { name: 'Check again' }))
  await waitFor(() => assert.ok(page.getByText('Tools found')))
  assert.equal(page.getByText('1/2').textContent, '1/2')
  assert.ok(page.getByText('Configuration loaded'))
  assert.equal(ui.window.document.querySelectorAll('.sc-bar').length, 2, 'one timing bar per stage')
  assert.ok(page.getByText('fixture install'))
  assert.equal(ui.window.document.querySelector('[data-option]'), null, 'the page replaces the options')
  assert.ok(screen.getByRole('navigation', { name: 'Location in Preferences' }))

  await fireEvent.click(header.getByRole('button', { name: 'Check again' }))
  await settled(ui)
  assert.equal(native.calls.filter((c) => c.name === 'DoctorRun').length, 2)

  await fireEvent.click(header.getByRole('button', { name: 'Export diagnostics…' }))
  const preview = await page.findByRole('textbox', { name: 'Diagnostics preview' })
  assert.match(preview.value, /"schemaVersion": 2/)
  await fireEvent.click(page.getByRole('button', { name: 'Save JSON…' }))
  assert.ok(await page.findByText('Diagnostics file saved.'))
  assert.deepEqual(native.calls.find((c) => c.name === 'ExportDiagnostics').args, [preview.value])
  assert.deepEqual(native.unexpected, [])
})

// ── The gear, in the whole window ──
const source = 'fixture'
const account = 'demo'
const repo = 'example/actionable'

async function dashboard(t, findings = []) {
  const ui = await mount(t)
  const { App, render, fakeBridge, waitFor, window } = ui
  const row = { source, repo, state: 'clean', account, path: `/fixture/${repo}`, ahead: 0, behind: 0, modified: 0, untracked: 0, conflicts: 0 }
  const native = fakeBridge(window, {
    ...backend(),
    MarkStartup: async () => {},
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    GetStartupSnapshot: async () => ({
      eventWatermark: 10,
      config: {
        version: 5, revision: 1,
        global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'all' } },
        accounts: { [account]: { provider: 'github', url: 'https://example.invalid', username: 'demo', name: 'Demo', email: 'demo@example.invalid', default_credential_type: 'token' } },
        sources: { [source]: { account, repos: { [repo]: {} }, repoOrder: [repo] } },
      },
      nesting: {}, credentialFindings: findings, configPath: '/fixture/config.json',
      appVersion: 'test', os: 'darwin', serverOS: 'darwin',
    }),
    BeginStatus: async () => {},
    RunTask: async () => 'started',
    CheckGlobalIdentity: async () => ({ hasName: true, hasEmail: true }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetAutostart: async () => false,
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    ListRemotes: async () => ({ remotes: [], remoteEditors: [] }),
    GetAllStatus: async () => [row],
    CredentialVerify: async () => ({ primary: 'ok', pat: 'none', status: 'ok' }),
  })
  const app = render(App)
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'BeginStatus')))
  return { ...ui, native, app }
}

test('the gear opens Preferences in place of the clones and the back button returns', async (t) => {
  const { screen, within, fireEvent, waitFor, native } = await dashboard(t)
  const main = () => within(screen.getByRole('main'))
  await waitFor(() => assert.ok(main().getByText(repo)))
  const gear = screen.getByRole('button', { name: 'Preferences' })
  assert.equal(gear.getAttribute('aria-pressed'), 'false')

  await fireEvent.click(gear)
  await waitFor(() => assert.ok(main().getByRole('heading', { level: 2, name: 'Preferences' })))
  assert.equal(main().queryByText(repo), null, 'the page takes the place of the clones')
  assert.equal(gear.getAttribute('aria-pressed'), 'true')
  assert.ok(screen.getByRole('navigation', { name: 'Preference sections' }))

  await fireEvent.click(main().getByRole('button', { name: 'Back' }))
  await waitFor(() => assert.ok(main().getByText(repo)))
  assert.equal(screen.queryByRole('heading', { level: 2, name: 'Preferences' }), null)

  await fireEvent.click(gear)
  await waitFor(() => assert.ok(main().getByRole('heading', { level: 2, name: 'Preferences' })))
  await fireEvent.click(gear)
  await waitFor(() => assert.ok(main().getByText(repo)), 'the gear toggles back to the clones')

  // Back returns to the view I came from, not always to the clones.
  await fireEvent.click(screen.getByRole('button', { name: /Needs attention/ }))
  const viewHeading = await waitFor(() => main().getAllByRole('heading')[0].textContent)
  await fireEvent.click(gear)
  await waitFor(() => assert.ok(main().getByRole('heading', { level: 2, name: 'Preferences' })))
  await fireEvent.click(main().getByRole('button', { name: 'Back' }))
  await waitFor(() => assert.equal(main().getAllByRole('heading')[0].textContent, viewHeading))
  assert.equal(main().queryByText(repo), null, 'Back returns to Needs attention')
  assert.deepEqual(native.unexpected, [])
})

test('the credential warning opens System check under Preferences', async (t) => {
  const finding = { path: '/fixture/credentials/demo', problem: 'file_mode', hint: 'restrict_file', exposed: true }
  const { screen, within, fireEvent, waitFor, native } = await dashboard(t, [finding])
  await fireEvent.click(await screen.findByRole('button', { name: 'Review permissions' }))
  const main = within(screen.getByRole('main'))
  await waitFor(() => assert.ok(main.getByRole('region', { name: 'System check' })))
  assert.ok(main.getByRole('heading', { level: 2, name: 'Preferences' }))
  await waitFor(() => assert.ok(native.calls.some((c) => c.name === 'DoctorRun')))
  assert.deepEqual(native.unexpected, [])
})

test('the version detail choice follows and changes the History detail preference (#574)', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, fireEvent, waitFor, get, historyDetail, setHistoryDetailSaver } = ui
  const saved = []
  setHistoryDetailSaver((p) => saved.push(p))
  t.after(() => setHistoryDetailSaver(null))
  ui.fakeBridge(ui.window, backend())
  historyDetail.set({ place: 'right', width: 420, height: 300 })
  render(PreferencesPage, { props: prefsProps() })
  await settled(ui)
  const group = screen.getByRole('radiogroup', { name: 'Version detail' })
  const right = ui.within(group).getByRole('radio', { name: 'Right' })
  const below = ui.within(group).getByRole('radio', { name: 'Below' })
  assert.equal(right.getAttribute('aria-checked'), 'true')
  await fireEvent.click(below)
  await waitFor(() => assert.equal(below.getAttribute('aria-checked'), 'true'))
  assert.deepEqual(get(historyDetail), { place: 'below', width: 420, height: 300 })
  assert.deepEqual(saved, [{ place: 'below', width: 420, height: 300 }])
  // The detail's switch changes the same store: the page follows it.
  historyDetail.set({ place: 'right', width: 420, height: 300 })
  await waitFor(() => assert.equal(right.getAttribute('aria-checked'), 'true'))
})
