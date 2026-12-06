import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Linked worktrees under their clone (#521): each shows its folder, branch
// and local changes; its launchers open in the worktree folder as the
// clone's account, with the GitHub CLI check; a missing one shows its path
// and nothing to click.
const repoKey = 'src/me/app'
const harnesses = [{ name: 'Claude Code', command: 'claude', args: [] }, { name: 'Codex', command: 'codex', args: ['--full-auto'] }]
const editors = [{ name: 'VS Code', command: 'code' }]
const profiles = [{ id: 'wez', name: 'WezTerm', terminal: 'WezTerm', shell: 'zsh', default: true }]
const worktrees = [
  { path: '/clones/app-feature', shortPath: '~/app-feature', branch: 'feature/login', changesKnown: true, modified: 2, untracked: 1 },
  { path: '/clones/app-review', detached: true, changesKnown: true, locked: true },
  { path: '/clones/app-gone', branch: 'old', missing: true },
  { path: '/clones/app-slow', branch: 'slow\u001b[31m\r\nbranch' },
]

const called = (native, name) => native.calls.filter((c) => c.name === name).map((c) => c.args)

async function show(t, { actionMenuRepo = null, showWorktrees = true, omitted = 0, fadeHealthy = false, list = worktrees } = {}) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    OpenInAIHarness: async () => {}, OpenInApp: async () => {}, OpenProfile: async () => {}, OpenInExplorer: async () => {},
    CheckGitHubCLIAccount: async () => ({ mismatch: false }),
  })
  ui.defaultBundle.configStore.set({ accounts: { 'github-me': { provider: 'github' } }, sources: { src: { account: 'github-me', repos: { 'me/app': {} } } } })
  ui.repoStates.set({ [repoKey]: { status: 'clean', path: '/clones/app', progress: 0, behind: 0, ahead: 0, modified: 0, untracked: 0, worktrees: list, worktreesOmitted: omitted } })
  const toggled = []
  const rowProps = {
    deleteMode: false, folderDeleteFailures: {}, fetchingRepos: {}, collapsedRepos: new Set(), workspaceChoices: new Set(),
    revealLabel: 'Reveal in Finder', configEditors: editors, configProfiles: profiles, configAIHarnesses: harnesses,
    actionMenuRepo, openPRPopover: null, expandedRepo: null, repoDetail: null, detailLoading: false,
    repoActions: () => ({}), credentialStatuses: {}, fixProofCredential: () => {}, activateRepoRow: () => {}, askDelete: () => {},
    syncRepo: () => {}, cloneRepo: () => {}, fetchRepo: () => {}, toggleActionMenu: (key) => toggled.push(key), closeActionMenu: () => {},
    togglePRPopover: () => {}, sweepBranches: () => {}, toggleContainer: async () => {}, rescanContainer: async () => {},
    chooseWorkspace: async () => {}, findWorkspaceFolder: async () => {}, toggleRepoCollapsed: () => {}, isContainerRepo: () => false,
    showAccountView: () => {},
  }
  ui.render(ui.RepoTree, {
    props: { rows: [{ key: repoKey, sourceKey: 'src', repoName: 'me/app', depth: 0, childCount: 0, descendants: [], placeholders: 0 }], groupSource: 'src', rowProps, showWorktrees, fadeHealthy },
  })
  return { ui, native, toggled }
}

const rowOf = (ui, name) => {
  const el = ui.screen.getByText(name, { selector: '.worktree-row .name' }).closest('.worktree-row')
  return { el, q: ui.within(el) }
}

test('each linked worktree shows its folder, branch and local changes under its clone', async (t) => {
  const { ui } = await show(t)
  const names = [...ui.window.document.querySelectorAll('.worktree-row .name')].map((el) => el.textContent)
  assert.deepEqual(names, ['app-feature', 'app-gone', 'app-review', 'app-slow'])
  const feature = rowOf(ui, 'app-feature')
  // The path shows from ~ under the name; the hover text keeps it whole.
  assert.ok(feature.q.getByText('~/app-feature', { selector: '.names > .path' }))
  assert.match(feature.el.title, /\/clones\/app-feature/)
  assert.ok(rowOf(ui, 'app-review').q.getByText('/clones/app-review', { selector: '.names > .path' }), 'a path outside the home folder stays whole')
  assert.ok(feature.q.getByText('feature/login'))
  assert.ok(feature.q.getByText('local changes'))
  assert.ok(feature.q.getByText('✎2'))
  const review = rowOf(ui, 'app-review')
  assert.ok(review.q.getByText('detached HEAD'))
  assert.ok(review.q.getByText('locked'))
  assert.ok(review.q.getByText('no local changes'))
  assert.ok(rowOf(ui, 'app-slow').q.getByText('changes not checked'))
  // A branch name with control characters is text, not markup.
  const badge = rowOf(ui, 'app-slow').el.querySelector('.branch-badge')
  assert.equal(badge.textContent, 'slow\u001b[31m\r\nbranch')
  assert.equal(badge.children.length, 0)
})

test('a missing worktree shows its path and offers nothing to click', async (t) => {
  const { ui } = await show(t)
  const gone = rowOf(ui, 'app-gone')
  assert.ok(gone.q.getByText('folder missing'))
  assert.ok(gone.q.getByText('/clones/app-gone'))
  assert.equal(gone.el.querySelectorAll('button').length, 0)
  // Positive control: a present worktree has its four buttons.
  assert.equal(rowOf(ui, 'app-feature').el.querySelectorAll('button').length, 4)
})

test('the launchers open in the worktree folder as the clone account, with the gh check', async (t) => {
  const { ui, native } = await show(t)
  const feature = rowOf(ui, 'app-feature')
  await ui.fireEvent.click(feature.q.getByRole('button', { name: 'Open with Claude Code' }))
  await ui.fireEvent.click(feature.q.getByRole('button', { name: 'Open with VS Code' }))
  await ui.fireEvent.click(feature.q.getByRole('button', { name: 'Open with WezTerm' }))
  await ui.waitFor(() => assert.equal(called(native, 'CheckGitHubCLIAccount').length, 2))
  assert.deepEqual(called(native, 'OpenInAIHarness'), [['github-me', '/clones/app-feature', 'claude', []]])
  assert.deepEqual(called(native, 'OpenInApp'), [['/clones/app-feature', 'code']])
  assert.deepEqual(called(native, 'OpenProfile'), [['/clones/app-feature', 'wez']])
  assert.deepEqual(called(native, 'CheckGitHubCLIAccount'), [['github-me'], ['github-me']])
})

test("a worktree's menu reveals its folder and opens it with every launcher, without the provider page", async (t) => {
  const { ui, native, toggled } = await show(t, { actionMenuRepo: `${repoKey}@worktree:/clones/app-review` })
  const review = rowOf(ui, 'app-review')
  await ui.fireEvent.click(review.q.getByRole('button', { name: 'Worktree actions' }))
  assert.deepEqual(toggled, [`${repoKey}@worktree:/clones/app-review`])
  const menu = ui.within(review.el.querySelector('.launcher-menu'))
  assert.equal(menu.queryByRole('menuitem', { name: /Navigate to repo/ }), null)
  await ui.fireEvent.click(menu.getByRole('menuitem', { name: /Codex/ }))
  await ui.fireEvent.click(menu.getByRole('menuitem', { name: /Reveal in Finder/ }))
  await ui.waitFor(() => assert.equal(called(native, 'CheckGitHubCLIAccount').length, 1))
  assert.deepEqual(called(native, 'OpenInAIHarness'), [['github-me', '/clones/app-review', 'codex', ['--full-auto']]])
  assert.deepEqual(called(native, 'OpenInExplorer'), [['/clones/app-review']])
})

test("the clone row's own menu still opens the provider page", async (t) => {
  const { ui } = await show(t, { actionMenuRepo: repoKey })
  const menu = ui.within(ui.window.document.querySelector('.repo-row .launcher-menu'))
  assert.ok(menu.getByRole('menuitem', { name: /Navigate to repo/ }))
  assert.ok(menu.getByRole('menuitem', { name: /Reveal in Finder/ }))
})

// Copy path (#580): the Actions menu puts the folder's full path on the
// clipboard and says so; a folder that is not on disk offers no entry.
function stubClipboard(ui) {
  const copied = []
  Object.defineProperty(ui.window.navigator, 'clipboard', { configurable: true, value: { writeText: async (text) => { copied.push(text) } } })
  return copied
}
const lastNotice = (ui) => ui.get(ui.defaultBundle.notices).at(-1)

test("the clone's menu copies its full path and confirms it (#580)", async (t) => {
  const { ui } = await show(t, { actionMenuRepo: repoKey })
  const copied = stubClipboard(ui)
  const menu = ui.within(ui.window.document.querySelector('.repo-row .launcher-menu'))
  await ui.fireEvent.click(menu.getByRole('menuitem', { name: /Copy path/ }))
  await ui.waitFor(() => assert.deepEqual(copied, ['/clones/app']))
  assert.equal(lastNotice(ui).kind, 'success')
  assert.equal(lastNotice(ui).title, 'Path copied')
  assert.deepEqual(lastNotice(ui).lines, ['/clones/app'])
})

test("a worktree's menu copies the worktree's path (#580)", async (t) => {
  const { ui } = await show(t, { actionMenuRepo: `${repoKey}@worktree:/clones/app-review` })
  const copied = stubClipboard(ui)
  const menu = ui.within(rowOf(ui, 'app-review').el.querySelector('.launcher-menu'))
  await ui.fireEvent.click(menu.getByRole('menuitem', { name: /Copy path/ }))
  await ui.waitFor(() => assert.deepEqual(copied, ['/clones/app-review']))
  assert.equal(lastNotice(ui).title, 'Path copied')
})

test('a clone not on disk offers no Copy path, and a refused clipboard says so (#580)', async (t) => {
  const { ui } = await show(t, { actionMenuRepo: repoKey })
  const menu = () => ui.within(ui.window.document.querySelector('.repo-row .launcher-menu'))
  assert.ok(menu().getByRole('menuitem', { name: /Copy path/ }), 'positive control: a clone on disk offers it')
  Object.defineProperty(ui.window.navigator, 'clipboard', { configurable: true, value: { writeText: async () => { throw new Error('denied') } } })
  await ui.fireEvent.click(menu().getByRole('menuitem', { name: /Copy path/ }))
  await ui.waitFor(() => assert.equal(lastNotice(ui).kind, 'error'))
  assert.equal(lastNotice(ui).title, 'Could not copy the path')
  ui.repoStates.update((all) => ({ ...all, [repoKey]: { ...all[repoKey], path: undefined } }))
  await ui.tick()
  assert.equal(menu().queryByRole('menuitem', { name: /Copy path/ }), null)
})

test('a view without worktrees shows none', async (t) => {
  const { ui } = await show(t, { showWorktrees: false })
  assert.ok(ui.window.document.querySelector('.repo-row'))
  assert.equal(ui.window.document.querySelectorAll('.worktree-row').length, 0)
})

test('worktrees past the cap show as one line', async (t) => {
  const { ui } = await show(t, { omitted: 5 })
  assert.ok(ui.screen.getByText('and 5 more linked worktrees'))
})

// The launcher group, by class: AI, editor and terminal, then the clone's
// refresh button or the worktree's empty slot in the same place, then the
// ⋯ menu, all in one evenly spaced group (#544, #569).
const tail = (el) => [...el.querySelector('.launch-group').children]
  .map((c) => (c.classList.contains('btn-launch') ? 'launcher' : c.classList.contains('action-menu-container') ? 'menu' : 'slot'))

test("a worktree's launchers sit in the clone row's columns", async (t) => {
  const { ui } = await show(t)
  const clone = ui.window.document.querySelector('.repo-row')
  const feature = rowOf(ui, 'app-feature').el
  assert.deepEqual(tail(clone), ['launcher', 'launcher', 'launcher', 'slot', 'menu'])
  assert.deepEqual(tail(feature), tail(clone))
  // The same logos, drawn the same way, in both rows.
  const art = (el) => [...el.querySelectorAll('.launch-group .btn-launch')].map((b) => b.innerHTML)
  assert.equal(art(clone).length, 3)
  assert.deepEqual(art(feature), art(clone))
  const slot = feature.querySelector('.fetch-slot')
  assert.equal(slot.getAttribute('aria-hidden'), 'true')
  assert.equal(slot.children.length, 0)
})

test('a clean worktree fades with the calm clone rows, one with changes does not', async (t) => {
  const { ui } = await show(t, { fadeHealthy: true })
  assert.ok(rowOf(ui, 'app-review').el.classList.contains('calm'))
  assert.ok(!rowOf(ui, 'app-feature').el.classList.contains('calm'))
  assert.ok(!rowOf(ui, 'app-gone').el.classList.contains('calm'))
})

test('worktrees stay at full strength when nothing in the view needs me', async (t) => {
  const { ui } = await show(t)
  assert.equal(ui.window.document.querySelectorAll('.repo-row.calm').length, 0)
  assert.equal(ui.window.document.querySelectorAll('.worktree-row.calm').length, 0)
})

test('a worktree compacts with the clone rows, stage by stage, and its hover help keeps the rest (#574)', async (t) => {
  const { ui } = await show(t)
  const doc = ui.window.document
  const shown = (el) => ui.window.getComputedStyle(el).display !== 'none'
  const feature = rowOf(ui, 'app-feature').el
  const review = rowOf(ui, 'app-review').el
  const part = (row, sel) => row.querySelector(sel)
  const stage = (n) => {
    doc.body.classList.add('compact-rows')
    for (let i = 1; i <= 5; i++) doc.body.classList.toggle(`c${i}`, i <= n)
  }
  // Positive control: at stage 0 everything shows.
  stage(0)
  assert.ok(shown(part(feature, '.path')) && shown(part(feature, '.words')) && shown(part(feature, '.branch-badge')))
  assert.ok(!shown(part(review, '.branch-badge .short')))
  // Stage 1: the launchers tighten; the path stays on its own line at
  // every stage.
  stage(1)
  assert.ok(shown(part(feature, '.words')))
  // Stage 2: the words go, the counts stay; a gone worktree keeps its word.
  stage(2)
  assert.ok(!shown(part(feature, '.words')) && !shown(part(review, '.words')))
  assert.ok(shown(part(feature, '.sbadge')))
  assert.ok(shown(part(rowOf(ui, 'app-gone').el, '.words')))
  assert.ok(shown(part(feature, '.branch-badge')))
  // Stage 3: the branch and the locked tag go; a detached HEAD keeps a short mark.
  stage(3)
  assert.ok(!shown(part(feature, '.branch-badge')))
  assert.ok(!shown(part(review, '.tag')))
  assert.ok(shown(part(review, '.branch-badge')) && shown(part(review, '.branch-badge .short')) && !shown(part(review, '.branch-badge .long')))
  stage(5)
  assert.ok(shown(part(feature, '.path')) && shown(part(review, '.path')))
  // The hover help holds the folder, the branch, the lock and the state.
  assert.equal(feature.title, 'Linked worktree of this clone at /clones/app-feature · feature/login · local changes')
  assert.equal(review.title, 'Linked worktree of this clone at /clones/app-review · detached HEAD · locked · no local changes')
})

// Coding agents' worktrees (#597) hide under a small mark on the clone row
// that says how many; a click shows them, labelled and faded, under the
// clone, and another hides them. The user's own worktrees always show.
const agentWorktrees = [
  ...worktrees,
  { path: '/clones/app/.claude/worktrees/brave-cat', branch: 'claude/brave-cat', changesKnown: true },
  { path: 'C:\\Users\\me\\.codex\\worktrees\\a1b2\\app', branch: 'codex/task', changesKnown: true, modified: 1 },
]
const shownNames = (ui) => [...ui.window.document.querySelectorAll('.worktree-row .name')].map((el) => el.textContent)

test("an agent's worktrees hide under a mark on the clone row until I click it", async (t) => {
  const { ui } = await show(t, { list: agentWorktrees })
  assert.deepEqual(shownNames(ui), ['app-feature', 'app-gone', 'app-review', 'app-slow'])
  const mark = ui.screen.getByRole('button', { name: '2 temporary AI worktrees: click to show them' })
  assert.ok(mark.closest('.repo-row'), 'the mark sits on the clone row')
  assert.ok(mark.previousElementSibling.classList.contains('repo-name'), 'right after the name')
  assert.equal(mark.closest('.row-end'), null, "away from the clone's actions")
  assert.equal(mark.textContent, '⎇2')
  assert.equal(mark.getAttribute('aria-pressed'), 'false')
  await ui.fireEvent.click(mark)
  assert.deepEqual(shownNames(ui), ['app', 'app-feature', 'app-gone', 'app-review', 'app-slow', 'brave-cat'])
  assert.equal(mark.getAttribute('aria-pressed'), 'true')
  assert.equal(mark.title, 'Hide the 2 temporary AI worktrees')
  const claude = rowOf(ui, 'brave-cat')
  assert.ok(claude.q.getByText('Claude Code', { selector: '.tag.agent' }))
  assert.ok(claude.el.classList.contains('calm'), 'an agent worktree steps back')
  assert.ok(rowOf(ui, 'app').q.getByText('Codex', { selector: '.tag.agent' }))
  assert.ok(rowOf(ui, 'app').el.classList.contains('calm'), 'even with changes')
  assert.equal(rowOf(ui, 'app-feature').el.querySelector('.tag.agent'), null, "the user's own worktree has no agent label")
  await ui.fireEvent.click(mark)
  assert.deepEqual(shownNames(ui), ['app-feature', 'app-gone', 'app-review', 'app-slow'])
})

test('one agent worktree reads in the singular', async (t) => {
  const { ui } = await show(t, { list: [worktrees[0], agentWorktrees[4]] })
  assert.ok(ui.screen.getByRole('button', { name: '1 temporary AI worktree: click to show it' }))
})

test('a clone without agent worktrees shows no mark', async (t) => {
  const { ui } = await show(t)
  assert.ok(ui.window.document.querySelector('.worktree-row'), 'positive control: its own worktrees show')
  assert.equal(ui.window.document.querySelector('.agent-worktrees'), null)
})

test('a view without worktrees shows no agent mark either', async (t) => {
  const { ui } = await show(t, { list: agentWorktrees, showWorktrees: false })
  assert.ok(ui.window.document.querySelector('.repo-row'))
  assert.equal(ui.window.document.querySelector('.agent-worktrees'), null)
})
