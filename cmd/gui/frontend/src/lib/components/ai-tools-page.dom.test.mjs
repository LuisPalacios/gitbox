import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The AI tools manager is a page of the content view (#610): Manager in
// Preferences › AI tools opens it in a local session, and a session that
// shows a remote host keeps Manager off with the reason, since the AI tool
// list belongs to this computer.
function prefsProps(extra = {}) {
  const noop = () => {}
  const later = async () => {}
  return {
    onClose: noop, onRecipeImported: noop, configPath: '/fixture/gitbox.json', languageChoice: 'en',
    themeChoice: 'system', fetchInterval: 'off', lastFetchTime: '', autostartSupported: true, autostartOn: false,
    checkGitignorePref: false, doctorSummary: '', appVersion: 'test',
    openRoots: noop, setLanguage: later, setTheme: noop, setFetchInterval: noop, toggleAutostart: later,
    setPRBadgesEnabled: later, setPRIncludeDrafts: later, setCheckGitignorePref: later,
    openTerminals: noop, openAITools: noop,
    ...extra,
  }
}

test('Manager opens the AI tools page in a local session and stays off in a remote one', async (t) => {
  const ui = await mount(t)
  const { PreferencesPage, render, tick, activeSession, createStoreBundle, REMOTE_CAPABILITIES, get, blockedActionHint } = ui
  const native = ui.fakeBridge(ui.window, { GetCheckGlobalGitignore: async () => false, GetPRSettings: async () => ({ enabled: false, includeDrafts: false }) })
  const local = get(activeSession)
  const remote = createStoreBundle('remote:fixture')
  remote.capabilities.set(REMOTE_CAPABILITIES)
  let opened = 0
  render(PreferencesPage, { props: prefsProps({ openAITools: () => { opened++ } }) })
  const manager = () => ui.window.document.querySelector('[data-option="aiTools"] .pref-control button')

  manager().click()
  assert.equal(opened, 1, 'a local session opens the AI tools page')
  assert.notEqual(manager().getAttribute('aria-disabled'), 'true')

  activeSession.set(remote)
  await tick()
  assert.equal(manager().getAttribute('aria-disabled'), 'true', 'a remote session keeps Manager off')
  manager().focus()
  assert.equal(get(blockedActionHint), 'AI tools belong to this computer; change them in Preferences › AI tools of the local window')
  manager().click()
  assert.equal(opened, 1, 'a remote session never opens the AI tools page')

  activeSession.set(local)
  await tick()
  manager().click()
  assert.equal(opened, 2)
  assert.deepEqual(native.unexpected, [])
})

function fixtureTools() {
  return [
    { name: 'Claude Code', command: '/fixture/bin/claude', source: 'detected', default: true },
    { name: 'Gemini CLI', command: 'gemini', source: 'detected', missing: true },
    { name: 'Mine', command: '/fixture/bin/mine', args: ['--model', 'big model'], source: 'user' },
  ]
}

// The page as the window renders it: each save becomes the new list, as
// the store does after a successful save.
async function renderPage(ui, tools, extra = {}) {
  const saves = []
  let back = 0
  const view = ui.render(ui.AIToolsPage, {
    props: {
      tools,
      onSave: async (list) => { saves.push(structuredClone(list)); await view.rerender({ tools: list }) },
      onBack: () => { back++ },
      ...extra,
    },
  })
  await ui.tick()
  return { view, saves, back: () => back }
}

// settle lets a save finish: the page awaits onSave, which sets the new
// list, before it re-renders and enables its controls again.
async function settle(ui) {
  for (let i = 0; i < 5; i++) await ui.tick()
}

const row = (ui, name) => ui.window.document.querySelector(`tr[data-tool="${name}"]`)
const flags = (list) => Object.fromEntries(list.map((h) => [h.name, { default: !!h.default, hidden: !!h.hidden }]))

test('the AI tools page lists every tool and sets, clears, hides and shows in place', async (t) => {
  const ui = await mount(t)
  const { screen, fireEvent } = ui
  const native = ui.fakeBridge(ui.window, {})
  const { saves } = await renderPage(ui, fixtureTools())

  // Detected, not installed and user tools, each with its brand icon.
  assert.ok(row(ui, 'Claude Code').querySelector('svg, img, .brand-icon, [class*="brand"]'), 'a tool shows its brand icon')
  assert.ok(within(row(ui, 'Claude Code'), 'Detected'))
  assert.ok(within(row(ui, 'Gemini CLI'), 'Not installed'))
  assert.ok(within(row(ui, 'Mine'), 'Added by you'))
  // Both sections always show; the desktop one says it has no app (#627).
  const heading = (id) => ui.window.document.querySelector(`[data-heading="${id}"]`)?.textContent
  assert.equal(heading('cli'), 'CLI AI harness')
  assert.equal(heading('desktop'), 'Desktop AI harness')
  assert.equal(ui.window.document.querySelector('[data-group="desktop"]'), null, 'no desktop table without desktop apps')
  assert.ok(ui.window.document.querySelector('[data-empty="desktop"]'), 'the empty desktop section says so')
  // Detected tools have no edit or delete; the user's tool has both.
  assert.equal(row(ui, 'Claude Code').querySelector('.at-delete'), null)
  assert.equal(row(ui, 'Gemini CLI').querySelector('.at-edit'), null)
  assert.ok(row(ui, 'Mine').querySelector('.at-delete'))

  // Set another default: one default in the saved list, missing kept as received.
  await fireEvent.change(row(ui, 'Mine').querySelector('input[name="at-default"]'))
  await settle(ui)
  assert.deepEqual(flags(saves.at(-1)), {
    'Claude Code': { default: false, hidden: false }, 'Gemini CLI': { default: false, hidden: false }, Mine: { default: true, hidden: false },
  })
  assert.equal(saves.at(-1)[1].missing, true, 'the page never changes missing')

  // Clear the default.
  await fireEvent.click(screen.getByText('No default'))
  await settle(ui)
  assert.ok(saves.at(-1).every((h) => !h.default), 'no tool stays default')

  // Hide a detected tool, then show it again.
  await fireEvent.click(row(ui, 'Claude Code').querySelector('.at-hide'))
  await settle(ui)
  assert.equal(saves.at(-1)[0].hidden, true)
  assert.ok(row(ui, 'Claude Code').classList.contains('tp-row-hidden'))
  await fireEvent.click(row(ui, 'Claude Code').querySelector('.at-hide'))
  await settle(ui)
  assert.equal(saves.at(-1)[0].hidden, false)
  assert.equal(saves.length, 4)
  assert.deepEqual(native.unexpected, [])
})

function within(node, text) {
  return [...node.querySelectorAll('*')].find((el) => el.textContent.trim() === text)
}

test('the AI tools page adds, edits and deletes a user tool with arguments one per line', async (t) => {
  const ui = await mount(t)
  const { screen, fireEvent } = ui
  const native = ui.fakeBridge(ui.window, {})
  const { saves } = await renderPage(ui, fixtureTools())

  // Add a tool with an argument that holds a space.
  await fireEvent.click(screen.getByText('+ Add tool'))
  const add = ui.window.document.querySelector('.tp-row-add')
  await fireEvent.input(add.querySelector('.at-name'), { target: { value: 'Local agent' } })
  await fireEvent.input(add.querySelector('.at-command'), { target: { value: '/fixture/bin/agent' } })
  await fireEvent.input(add.querySelector('.at-args'), { target: { value: '--profile\n\nmy profile\n' } })
  await fireEvent.click(add.querySelector('.at-save'))
  await settle(ui)
  assert.deepEqual(saves.at(-1).at(-1), { name: 'Local agent', command: '/fixture/bin/agent', args: ['--profile', 'my profile'], source: 'user' })

  // Edit the existing user tool: the argument with a space round-trips
  // unchanged, and the fields the user did not edit pass through.
  await fireEvent.click(row(ui, 'Mine').querySelector('.at-edit'))
  const edit = row(ui, 'Mine')
  assert.equal(edit.querySelector('.at-args').value, '--model\nbig model')
  await fireEvent.input(edit.querySelector('.at-name'), { target: { value: 'Mine 2' } })
  await fireEvent.click(edit.querySelector('.at-save'))
  await settle(ui)
  assert.deepEqual(saves.at(-1)[2], { name: 'Mine 2', command: '/fixture/bin/mine', args: ['--model', 'big model'], source: 'user' })

  // Delete the user tool; the detected ones stay.
  await fireEvent.click(row(ui, 'Mine 2').querySelector('.at-delete'))
  await settle(ui)
  assert.deepEqual(saves.at(-1).map((h) => h.name), ['Claude Code', 'Gemini CLI', 'Local agent'])
  assert.deepEqual(native.unexpected, [])
})

test('the AI tools page re-detects, keeps the flags, shows a refusal and goes back', async (t) => {
  const ui = await mount(t)
  const { screen, fireEvent, waitFor } = ui
  // The re-detected list as Go returns it: Gemini is now installed, and the
  // default and hidden flags the sync keeps are there.
  const redetected = [
    { name: 'Claude Code', command: '/fixture/bin/claude', source: 'detected', default: true, hidden: true },
    { name: 'Gemini CLI', command: '/fixture/bin/gemini', source: 'detected' },
    { name: 'Desk', command: '/fixture/apps/desk', source: 'detected', kind: 'desktop' },
  ]
  const native = ui.fakeBridge(ui.window, { RedetectAIHarnesses: async () => redetected })
  const shown = []
  let refuse = false
  const saves = []
  let back = 0
  const view = ui.render(ui.AIToolsPage, {
    props: {
      tools: fixtureTools(),
      onSave: async (list) => {
        if (refuse) throw new Error('aiTools.duplicateName')
        saves.push(list)
        await view.rerender({ tools: list })
      },
      onRedetected: (list) => { shown.push(list); void view.rerender({ tools: list }) },
      onBack: () => { back++ },
    },
  })
  await ui.tick()

  await fireEvent.click(screen.getByText('Re-detect'))
  await waitFor(() => assert.equal(shown.length, 1))
  assert.deepEqual(shown[0], redetected, 'the window gets the re-detected list')
  await waitFor(() => assert.ok(within(row(ui, 'Gemini CLI'), 'Detected')))
  assert.ok(row(ui, 'Claude Code').classList.contains('tp-row-hidden'), 'hidden is kept')
  assert.equal(row(ui, 'Claude Code').querySelector('input[name="at-default"]').checked, true, 'the default is kept')
  assert.ok(ui.window.document.querySelector('[data-group="desktop"] tr[data-tool="Desk"]'), 'a desktop app shows in its own group')
  assert.equal(ui.window.document.querySelector('[data-group="cli"] tr[data-tool="Desk"]'), null, 'a desktop app is not a CLI harness')
  assert.equal(ui.window.document.querySelector('[data-empty="desktop"]'), null)
  assert.ok(screen.getByText('Detection finished.'))

  // A refused save shows the catalog text of the refusal and the list as it was.
  refuse = true
  await fireEvent.click(row(ui, 'Gemini CLI').querySelector('.at-hide'))
  await settle(ui)
  assert.ok(screen.getByText('Two AI tools have the same name. Give each one its own name.'))
  assert.equal(row(ui, 'Gemini CLI').classList.contains('tp-row-hidden'), false, 'the refused change is undone')
  assert.equal(saves.length, 0)

  // Back, by the button and by Escape.
  await fireEvent.click(screen.getByText('Preferences', { exact: false, selector: 'button' }))
  assert.equal(back, 1)
  await fireEvent.keyDown(ui.window.document.querySelector('.tp-page'), { key: 'Escape' })
  assert.equal(back, 2)
  assert.deepEqual(native.calls.map((c) => c.name).filter((n) => n === 'RedetectAIHarnesses'), ['RedetectAIHarnesses'])
  assert.deepEqual(native.unexpected, [])
})
