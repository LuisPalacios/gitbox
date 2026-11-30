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
    onClose: noop, onRecipeImported: noop, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', fetchInterval: 'off', lastFetchTime: '', autostartSupported: true, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', terminalsManagerOpening: false, appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later,
    openTerminalsManagerWindow: later,
  }
}

test('Preferences follow the capabilities of the active session', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, screen, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get } = ui
  const native = ui.fakeBridge(ui.window, { GetCheckGlobalGitignore: async () => false, GetPRSettings: async () => ({ enabled: false, includeDrafts: false }) })
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  render(PreferencesPage, { props: settingsProps() })
  const autostart = () => ui.window.document.querySelector('[data-option="runAtStartup"] .seg').querySelectorAll('button')
  const dimmed = () => [...autostart()].map((b) => b.getAttribute('aria-disabled') === 'true')

  assert.ok(screen.getByText('Fleet recipe', { exact: true, selector: 'span' }), 'a local session offers the fleet recipe')
  assert.deepEqual(dimmed(), [false, false])

  activeSession.set(remote)
  await tick()
  assert.equal(screen.queryByText('Fleet recipe', { exact: true, selector: 'span' }), null, 'a remote session offers no fleet recipe')
  assert.deepEqual(dimmed(), [true, true], 'a remote session keeps autostart off')

  activeSession.set(local)
  await tick()
  assert.ok(screen.getByText('Fleet recipe', { exact: true, selector: 'span' }))
  assert.deepEqual(dimmed(), [false, false])
  assert.deepEqual(native.unexpected, [])
})
