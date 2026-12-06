import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The Terminals manager is a page of the content view (#598): Manager in
// Preferences › Terminals opens it in a local session, and a session that
// shows a remote host keeps Manager off with the reason, since terminal
// profiles belong to this computer.
function prefsProps(extra = {}) {
  const noop = () => {}
  const later = async () => {}
  return {
    onClose: noop, onRecipeImported: noop, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', fetchInterval: 'off', lastFetchTime: '', autostartSupported: true, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later,
    openTerminals: noop,
    ...extra,
  }
}

test('Manager opens the Terminals page in a local session and stays off in a remote one', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get, blockedActionHint } = ui
  const native = ui.fakeBridge(ui.window, { GetCheckGlobalGitignore: async () => false, GetPRSettings: async () => ({ enabled: false, includeDrafts: false }) })
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  let opened = 0
  render(PreferencesPage, { props: prefsProps({ openTerminals: () => { opened++ } }) })
  const manager = () => ui.window.document.querySelector('[data-option="terminals"] .pref-control button')

  manager().click()
  assert.equal(opened, 1, 'a local session opens the Terminals page')
  assert.notEqual(manager().getAttribute('aria-disabled'), 'true')

  activeSession.set(remote)
  await tick()
  assert.equal(manager().getAttribute('aria-disabled'), 'true', 'a remote session keeps Manager off')
  manager().focus()
  assert.equal(get(blockedActionHint), 'Terminal profiles belong to this computer; edit them in Preferences › Terminals of the local window')
  manager().click()
  assert.equal(opened, 1, 'a remote session never opens the Terminals page')

  activeSession.set(local)
  await tick()
  manager().click()
  assert.equal(opened, 2)
  assert.deepEqual(native.unexpected, [])
})

function fixtureLists() {
  return {
    apps: [{ id: 'wez', name: 'WezTerm', command: 'wezterm', args_template: [] }],
    shells: [{ id: 'zsh', name: 'zsh', command: '/bin/zsh', args: ['-l'] }],
    profiles: [
      { id: 'wez-login', name: 'WezTerm', terminal: 'wez', shell: '', args: [], default: true, preferred: false, hidden: false, source: 'auto' },
      { id: 'wez-zsh-mine', name: 'Mine', terminal: 'wez', shell: 'zsh', args: [], default: false, preferred: false, hidden: false, source: 'user' },
    ],
  }
}

test('the Terminals page edits the profiles in place and goes back to Preferences', async (t) => {
  const ui = await mount(t)
  const { TerminalsPage, render, screen, tick, fireEvent } = ui
  const native = ui.fakeBridge(ui.window, { GetOS: async () => 'linux', MissingModernTerminal: async () => false })
  const saves = []
  let back = 0
  render(TerminalsPage, {
    props: {
      ...fixtureLists(),
      onSave: async (apps, shells, profiles) => { saves.push(profiles.map((p) => ({ id: p.id, default: p.default }))) },
      onBack: () => { back++ },
    },
  })
  await tick()
  assert.ok(screen.getByText('wezterm', { selector: 'td.tp-mono' }), 'the detected terminals show')
  assert.ok(screen.getByText('/bin/zsh', { selector: 'td.tp-mono' }), 'the detected shells show')

  // Set another default: one save with the new default.
  const radios = ui.window.document.querySelectorAll('input[name="tp-default"]')
  await fireEvent.change(radios[1])
  assert.deepEqual(saves.at(-1), [{ id: 'wez-login', default: false }, { id: 'wez-zsh-mine', default: true }])

  // Add a profile: the row saves with the new one at the end.
  await fireEvent.click(screen.getByText('+ Add profile'))
  const name = ui.window.document.querySelector('.tp-row-add input')
  await fireEvent.input(name, { target: { value: 'Another' } })
  await fireEvent.click(screen.getByText('Add', { selector: 'button' }))
  assert.equal(saves.at(-1).length, 3, 'the new profile is saved')

  // Delete a user profile.
  const del = ui.window.document.querySelectorAll('.tp-icon-danger')
  await fireEvent.click(del[0])
  assert.equal(saves.at(-1).length, 2, 'a user profile is deleted')

  // Back, by the button and by Escape.
  await fireEvent.click(screen.getByText('Preferences', { exact: false, selector: 'button' }))
  assert.equal(back, 1)
  await fireEvent.keyDown(ui.window.document.querySelector('.tp-page'), { key: 'Escape' })
  assert.equal(back, 2)
  assert.deepEqual(native.unexpected, [])
})
