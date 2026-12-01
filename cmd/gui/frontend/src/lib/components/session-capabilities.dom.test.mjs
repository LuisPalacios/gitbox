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

test('a remote action explains itself on focus or hover and clears on session change', async (t) => {
  const { window, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get, blockedActionHint, ro, remoteOff } = await mount(t)
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  const button = window.document.createElement('button')
  button.title = 'Open repository configuration'
  window.document.body.append(button)
  const block = ro(button, 'openRepoConfigInEditor')
  const launcher = window.document.createElement('button')
  launcher.title = 'Open in editor'
  window.document.body.append(launcher)
  const disableLauncher = remoteOff(launcher, 'editor')
  t.after(() => { block.destroy(); disableLauncher.destroy() })

  activeSession.set(remote)
  assert.equal(button.hasAttribute('title'), false)
  assert.equal(button.getAttribute('aria-disabled'), 'true')
  button.focus()
  assert.equal(get(blockedActionHint), 'Not available in a remote window')
  assert.equal(button.getAttribute('aria-description'), get(blockedActionHint))
  assert.equal(button.dispatchEvent(new window.MouseEvent('click', { cancelable: true })), false)

  launcher.dispatchEvent(new window.Event('pointerenter'))
  assert.equal(get(blockedActionHint), "This editor can't open folders on remote hosts")
  launcher.dispatchEvent(new window.Event('pointerleave'))
  assert.equal(get(blockedActionHint), 'Not available in a remote window')

  // CSS/title from a reactive control can change while the hint is active.
  button.title = 'Open config'
  await Promise.resolve()
  assert.equal(button.hasAttribute('title'), false)
  activeSession.set(local)
  assert.equal(get(blockedActionHint), '')
  assert.equal(button.title, 'Open config')
  assert.equal(button.hasAttribute('aria-disabled'), false)
  assert.equal(button.hasAttribute('aria-description'), false)
  assert.equal(button.dispatchEvent(new window.MouseEvent('click', { cancelable: true })), true)

  launcher.focus()
  assert.equal(get(blockedActionHint), "This editor can't open folders on remote hosts")
  disableLauncher.destroy()
  assert.equal(get(blockedActionHint), '')
  assert.equal(launcher.title, 'Open in editor')
})
