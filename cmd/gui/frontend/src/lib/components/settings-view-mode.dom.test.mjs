import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The view of the main window's sessions (#391) is an option of
// Preferences › General › Appearance (#475): Tabs, Pill or Windows as
// thumbnails, with the saved one checked. Tabs and pill
// apply at once; a change to or from Windows says it waits for the next
// launch. Only the main window has the row.
function settingsProps() {
  const noop = () => {}
  const later = async () => {}
  return {
    onClose: noop, onRecipeImported: noop, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', fetchInterval: 'off', lastFetchTime: '', autostartSupported: false, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', terminalsManagerOpening: false, appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later,
    openTerminalsManagerWindow: later,
  }
}

// viewBackend answers as Go does for a main window launched in launch:
// SetViewMode saves the view, and the view on screen follows it unless the
// change crosses separate windows.
function viewBackend(launch) {
  const state = { mode: launch, saved: launch }
  return {
    state,
    responses: {
      GetWindowMode: async () => 'main',
      GetViewMode: async () => ({ ...state }),
      SetViewMode: async (mode) => {
        state.saved = mode
        if (mode !== 'windows' && launch !== 'windows') state.mode = mode
      },
    },
  }
}

const pending = 'Applies the next time gitbox starts.'

async function settled(ui) {
  for (let i = 0; i < 5; i++) await ui.tick()
}

test('Preferences saves the view of the sessions', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen } = ui
  const backend = viewBackend('tabs')
  const native = ui.fakeBridge(ui.window, backend.responses)
  render(PreferencesPage, { props: settingsProps() })
  await settled(ui)

  const row = () => screen.getByRole('radiogroup', { name: 'Sessions' })
  const pressed = () => [...row().querySelectorAll('[role="radio"]')].filter((b) => b.getAttribute('aria-checked') === 'true').map((b) => b.textContent.trim())
  assert.deepEqual([...row().querySelectorAll('[role="radio"]')].map((b) => b.textContent.trim()), ['Tabs', 'Pill', 'Windows'])
  assert.deepEqual(pressed(), ['Tabs'])
  assert.equal(screen.queryByText(pending), null)

  screen.getByText('Pill', { exact: true }).click()
  await settled(ui)
  assert.deepEqual(pressed(), ['Pill'])
  assert.equal(screen.queryByText(pending), null, 'tabs to pill applies at once')

  screen.getByText('Windows', { exact: true }).click()
  await settled(ui)
  assert.deepEqual(pressed(), ['Windows'])
  assert.ok(screen.getByText(pending), 'separate windows waits for the next launch')

  screen.getByText('Windows', { exact: true }).click()
  await settled(ui)
  const sets = native.calls.filter((c) => c.name === 'SetViewMode').map((c) => c.args[0])
  assert.deepEqual(sets, ['pill', 'windows'], 'the saved view is not saved again')
  assert.deepEqual(native.unexpected, [])
})

test('A window launched in separate windows waits for the next launch to leave them', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen } = ui
  const backend = viewBackend('windows')
  ui.fakeBridge(ui.window, backend.responses)
  render(PreferencesPage, { props: settingsProps() })
  await settled(ui)

  assert.equal(screen.queryByText(pending), null)
  screen.getByText('Tabs', { exact: true }).click()
  await settled(ui)
  assert.equal(backend.state.saved, 'tabs')
  assert.ok(screen.getByText(pending), 'leaving separate windows waits for the next launch')
})

test('Only the main window shows the view of the sessions', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen } = ui
  const native = ui.fakeBridge(ui.window, { GetWindowMode: async () => 'remote' })
  render(PreferencesPage, { props: settingsProps() })
  await settled(ui)
  assert.equal(screen.queryByRole('radiogroup', { name: 'Sessions' }), null)
  assert.ok(native.calls.some((c) => c.name === 'GetViewMode'))
  assert.deepEqual(native.unexpected, [])
})

// The plan before Pull all is On or Off (#473). Unset, and the 'auto' that
// older builds saved, read as Off; pressing Off then saves nothing, so a
// stored 'auto' stays until I choose On.
test('Preferences shows the plan before Pull all as On or Off', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, defaultBundle } = ui
  const native = ui.fakeBridge(ui.window, { GetWindowMode: async () => 'main', SetShowPullPlan: async () => {} })
  defaultBundle.configStore.set({ version: 5, global: { roots: ['/fixture/root'] }, accounts: {}, sources: {}, mirrors: {} })
  render(PreferencesPage, { props: settingsProps() })
  await settled(ui)

  const row = () => ui.window.document.querySelector('[data-option="pullPlan"] .seg')
  const buttons = () => [...row().querySelectorAll('button')]
  const pressed = () => buttons().filter((b) => b.getAttribute('aria-pressed') === 'true').map((b) => b.textContent.trim())
  assert.deepEqual(buttons().map((b) => b.textContent.trim()), ['On', 'Off'])
  assert.deepEqual(pressed(), ['Off'])

  buttons()[1].click()
  await settled(ui)
  assert.deepEqual(native.calls.filter((c) => c.name === 'SetShowPullPlan'), [], 'Off over an unset value saved something')

  buttons()[0].click()
  await settled(ui)
  assert.deepEqual(native.calls.filter((c) => c.name === 'SetShowPullPlan').map((c) => c.args[0]), ['on'])
  assert.deepEqual(pressed(), ['On'])
})
