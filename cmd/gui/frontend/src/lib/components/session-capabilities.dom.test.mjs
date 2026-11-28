import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The controls that only one kind of session offers follow the
// capabilities of the active session (#382), not a window flag: switching
// the active session to a remote one hides the fleet recipe and dims the
// autostart choice, and switching back restores them. The sessions are
// fixtures: no host, no server.
function settingsProps() {
  const noop = () => {}
  const later = async () => {}
  return {
    showSettings: true, onRecipeImported: noop, simple: false, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', fetchInterval: 'off', lastFetchTime: '', autostartSupported: true, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', terminalsManagerOpening: false, appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later, openDoctorModal: noop,
    openTerminalsManagerWindow: later,
  }
}

test('Settings follows the capabilities of the active session', async (t) => {
  const ui = await mount(t)
  const { SettingsPanel, render, screen, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get } = ui
  const native = ui.fakeBridge(ui.window, { GetCheckGlobalGitignore: async () => false, GetPRSettings: async () => ({ enabled: false, includeDrafts: false }) })
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  render(SettingsPanel, { props: settingsProps() })
  const autostart = () => screen.getByText('Run at startup').closest('.settings-row').querySelectorAll('button')
  const dimmed = () => [...autostart()].map((b) => b.getAttribute('aria-disabled') === 'true')

  assert.ok(screen.getByText('Fleet recipe', { exact: true }), 'a local session offers the fleet recipe')
  assert.deepEqual(dimmed(), [false, false])

  activeSession.set(remote)
  await tick()
  assert.equal(screen.queryByText('Fleet recipe', { exact: true }), null, 'a remote session offers no fleet recipe')
  assert.deepEqual(dimmed(), [true, true], 'a remote session keeps autostart off')

  activeSession.set(local)
  await tick()
  assert.ok(screen.getByText('Fleet recipe', { exact: true }))
  assert.deepEqual(dimmed(), [false, false])
  assert.deepEqual(native.unexpected, [])
})
