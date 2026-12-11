import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'
import { iconText, hintKeys } from '../testing/icons.mjs'

// The right side of a clone row (#569): one block of PR badges, the status
// segment, Pull or Clone and the launcher group, with a light hover help.
const account = 'demo-account'
const repoName = 'example/project'
const repoKey = 'fixture/' + repoName
const harness = { name: 'Claude Code', command: 'claude', args: [] }
const editor = { id: 'code', name: 'VS Code', command: 'code' }
const profile = { id: 'wez', name: 'WezTerm', terminal: 'wezterm', shell: 'zsh', default: true }

async function rowUI(t, { provider = 'github' } = {}) {
  const ui = await mount(t)
  ui.defaultBundle.configStore.set({ accounts: { [account]: { provider } }, sources: { fixture: { account, repos: { [repoName]: {} } } } })
  const calls = []
  const show = (state, props = {}) => {
    ui.cleanup()
    ui.render(ui.RepoRow, {
      props: {
        sourceKey: 'fixture', rowSourceKey: 'fixture', rowAccountKey: account, repoName, repoKey,
        depth: 0, childCount: 0, descendants: [], isContainer: false, rowOpensDetail: true,
        state: { status: 'clean', branch: 'main', isDefault: true, progress: 0, ahead: 0, behind: 0, modified: 0, untracked: 0, path: '/clones/project', ...state },
        deleteMode: false, fetchingRepos: {}, collapsedRepos: new Set(), workspaceChoices: new Set(), revealLabel: 'Reveal',
        configEditors: [editor], configAIHarnesses: [harness], configProfiles: [profile],
        actionMenuRepo: null, openPRPopover: null,
        activateRepoRow: () => calls.push('open'), togglePRPopover: (sel) => calls.push(sel.kind),
        syncRepo: () => calls.push('pull'), cloneRepo: () => calls.push('clone'), fetchRepo: () => calls.push('fetch'),
        ...props,
      },
    })
    return ui.window.document.querySelector('.repo-row')
  }
  return { ui, show, calls }
}

// The pill's visible text at full width: its marks and the compact glyph aside.
const pill = (row) => {
  const seg = row.querySelector('.seg').cloneNode(true)
  seg.querySelector('.seg-glyph')?.remove()
  seg.querySelector('.seg-mark')?.remove()
  return iconText(seg).replace(/\s+/g, ' ').trim()
}
const colourOf = (row) => row.querySelector('.seg').style.color
// The palette value as the DOM normalizes it.
const css = (ui, value) => Object.assign(ui.window.document.createElement('i').style, { color: value }).color

test('the segment reads like a prompt, in one colour from the status palette of each theme', async (t) => {
  const { ui, show } = await rowUI(t)
  const cases = [
    [{ status: 'clean' }, '( main [equals] )', 'clean'],
    [{ status: 'behind', behind: 3 }, '( main [arrow-down]3 )', 'behind'],
    [{ status: 'ahead', ahead: 2 }, '( main [arrow-up]2 )', 'ahead'],
    [{ status: 'diverged', ahead: 1, behind: 2 }, '( main [arrow-up]1 [arrow-down]2 )', 'diverged'],
    [{ status: 'dirty', ahead: 1, behind: 2, modified: 2, untracked: 1 }, '( main [arrow-up]1 [arrow-down]2 [pencil]~2?1 )', 'dirty'],
    [{ status: 'no upstream', branch: 'spike', isDefault: false }, '( spike )', 'no upstream'],
    [{ status: 'dirty', branch: 'spike', isDefault: false, noUpstream: true, modified: 2 }, '( spike [pencil]~2 )', 'dirty'],
    [{ status: 'no upstream', branch: '(detached)', head: '1a2b3c4', isDefault: undefined }, '( 1a2b3c4 )', 'no upstream'],
    [{ status: 'no upstream', branch: '(detached)', isDefault: undefined }, '( detached )', 'no upstream'],
    [{ status: 'clean', branch: 'feature/a-really-long-branch-name' }, '( feature/a-really-long-br… [equals] )', 'clean'],
  ]
  for (const theme of ['dark', 'light']) {
    ui.themeStore.set(theme)
    for (const [state, text, key] of cases) {
      const row = show(state)
      assert.equal(pill(row), text, `${theme} ${JSON.stringify(state)}`)
      assert.equal(colourOf(row), css(ui, ui.statusColor(key, theme)), `${theme} ${text} is coloured as ${key}`)
    }
  }
  // Positive control: two states with different palette entries differ.
  assert.notEqual(ui.statusColor('behind', 'light'), ui.statusColor('ahead', 'light'))
  // No separate branch badge any more, and no words beside a plain segment.
  const row = show({ status: 'behind', behind: 3, branch: 'feature/x', isDefault: false })
  assert.equal(row.querySelector('.branch-badge'), null)
  assert.equal(row.querySelector('.status-text'), null)
})

test('the upstream mark is the provider logo, a cloud without one, and absent without an upstream', async (t) => {
  const { show } = await rowUI(t)
  assert.ok(show({ status: 'clean' }).querySelector('.seg-mark .brand-icon'), 'the provider logo')
  assert.equal(show({ status: 'no upstream', isDefault: false }).querySelector('.seg-mark'), null)
  assert.equal(show({ status: 'dirty', branch: 'spike', isDefault: false, noUpstream: true, modified: 1 }).querySelector('.seg-mark'), null)
})

test('a provider without a logo gets a small cloud as its upstream mark', async (t) => {
  const { show } = await rowUI(t, { provider: 'unknown-forge' })
  const mark = show({ status: 'clean' }).querySelector('.seg-mark')
  assert.equal(mark.querySelector('.brand-icon'), null)
  assert.equal(iconText(mark), '[cloud]')
})

test('conflict, error and upstream gone keep their word after the segment; a branchless error keeps the word alone', async (t) => {
  const { show } = await rowUI(t)
  for (const [status, word] of [['conflict', 'Conflict'], ['error', 'Error'], ['upstream gone', 'Upstream gone']]) {
    const row = show({ status, ahead: 1 })
    assert.equal(pill(row), '( main [arrow-up]1 )', status)
    assert.equal(row.querySelector('.seg').nextElementSibling, row.querySelector('.status-text'))
    assert.equal(row.querySelector('.status-text').textContent.trim(), word)
  }
  const bare = show({ status: 'error', branch: undefined })
  assert.equal(bare.querySelector('.seg'), null)
  assert.equal(bare.querySelector('.status-text').textContent.trim(), 'Error')
})

test('the right block keeps no empty slot: Pull only when behind, Clone right-most', async (t) => {
  const { show, calls } = await rowUI(t)
  const kinds = (row) => [...row.querySelector('.row-end').children].map((c) => c.className.split(' ')[0])
  const clean = show({ status: 'clean' })
  assert.deepEqual(kinds(clean), ['seg', 'launch-group'], 'the segment sits right next to the launchers')
  assert.equal(clean.querySelector('.btn-action'), null)

  const behind = show({ status: 'behind', behind: 3 })
  assert.deepEqual(kinds(behind), ['seg', 'btn-action', 'launch-group'])
  const pull = behind.querySelector('.btn-action')
  assert.equal(pull.textContent.trim(), 'Pull')
  assert.equal(pull.querySelector('.btn-tag'), null)
  pull.click()
  assert.deepEqual(calls.splice(0), ['pull'], 'Pull runs the same pull, and only it')

  const notCloned = show({ status: 'not cloned', branch: undefined, path: undefined })
  const end = notCloned.querySelector('.row-end')
  assert.equal(end.lastElementChild.textContent.trim(), 'Clone')
  assert.equal(notCloned.querySelector('.launch-group'), null)
})

test('AI, editor, terminal, fetch and ⋯ form one group and keep their logos', async (t) => {
  const { ui, show } = await rowUI(t)
  const group = (row) => [...row.querySelector('.launch-group').children]
  const row = show({ status: 'clean' })
  assert.deepEqual(group(row).map((c) => c.getAttribute('aria-label') ?? c.className.split(' ')[0]),
    ['Open with Claude Code', 'Open with VS Code', 'Open with WezTerm', 'Fetch', 'action-menu-container'])
  // Each known tool shows its own logo; the light theme shows colour
  // images, the dark theme single-colour art.
  const art = (r) => group(r).slice(0, 3).map((b) => b.querySelector('.brand-icon').outerHTML)
  ui.themeStore.set('light')
  const light = art(show({ status: 'clean' }))
  assert.ok(light.every((html) => html.startsWith('<img')), light.join('\n'))
  assert.equal(new Set(light).size, 3, 'three different logos')
  ui.themeStore.set('dark')
  const known = art(show({ status: 'clean' }))
  // Unknown tools fall back to the generic icons.
  const unknown = art(show({ status: 'clean' }, {
    configAIHarnesses: [{ name: 'Helper', command: 'helper' }], configEditors: [{ id: 'ed', name: 'Ed', command: 'ed' }],
    configProfiles: [{ id: 'x', name: 'Shell', terminal: '', shell: '' }],
  }))
  assert.equal(new Set(unknown).size, 3)
  for (let i = 0; i < 3; i++) assert.notEqual(known[i], unknown[i], `launcher ${i} shows its tool's logo, not the generic icon`)
})

test('the hover help waits, never flashes while sweeping, and describes its control', async (t) => {
  const { ui, show } = await rowUI(t)
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const prs = { authored: [{ number: 1, repoFull: repoName, title: 'A' }], reviewRequested: [{ number: 2, repoFull: repoName, title: 'B' }, { number: 3, repoFull: repoName, title: 'C' }] }
  ui.defaultBundle.prsByAccount.set({ [account]: { [repoName]: prs } })
  const row = show({ status: 'behind', behind: 3 })
  const doc = ui.window.document
  const card = (el) => doc.getElementById(el.getAttribute('aria-describedby'))
  const enter = (el) => el.dispatchEvent(new ui.window.MouseEvent('mouseenter'))
  const leave = (el) => el.dispatchEvent(new ui.window.MouseEvent('mouseleave'))
  const seg = row.querySelector('.seg')

  assert.equal(card(seg).getAttribute('role'), 'tooltip')
  assert.equal(card(seg).hidden, true)
  // Sweeping across: each control is left before the delay ends.
  for (const el of [seg, row.querySelector('.pr-badge-authored'), row.querySelector('.btn-action')]) {
    enter(el)
    t.mock.timers.tick(ui.HINT_DELAY_MS - 50)
    leave(el)
  }
  t.mock.timers.tick(1000)
  assert.equal(doc.querySelectorAll('.gitbox-hint:not([hidden])').length, 0, 'no help flashed')

  enter(seg)
  t.mock.timers.tick(ui.HINT_DELAY_MS)
  assert.equal(card(seg).hidden, false)
  assert.equal(card(seg).querySelector('.gitbox-hint-text').textContent, 'main · 3 new versions in origin')
  assert.equal(hintKeys(card(seg)), '[arrow-down] in origin')
  leave(seg)
  assert.equal(card(seg).hidden, true)

  const pull = row.querySelector('.btn-action')
  assert.match(card(pull).textContent, /fast-forward.*never merges/)
  assert.equal(card(pull).querySelector('.gitbox-hint-code').textContent, 'git pull --ff-only')
  assert.equal(card(row.querySelector('.pr-badge-authored')).textContent, '1 pull request of yours is open · click to see it')
  assert.equal(card(row.querySelector('.pr-badge-review')).textContent, '2 pull requests wait for your review · click to see them')
  assert.equal(iconText(row.querySelector('.pr-badge-authored')).trim(), '[document]1')
  assert.equal(row.querySelector('.pr-badge-authored .pr-count').textContent, '1')
  assert.equal(row.querySelector('.pr-badge-review .pr-count').textContent, '2')

  // Keyboard focus shows it too.
  seg.focus()
  t.mock.timers.tick(ui.HINT_DELAY_MS)
  assert.equal(card(seg).hidden, false)
  seg.blur()
  assert.equal(card(seg).hidden, true)

  ui.languageStore.set('es')
  await ui.tick()
  assert.equal(card(seg).querySelector('.gitbox-hint-text').textContent, 'main · 3 versiones nuevas en origin')
  assert.match(card(pull).textContent, /avance rápido|fast-forward/)
  ui.languageStore.set('en')

  // The cards leave with their row.
  ui.cleanup()
  assert.equal(doc.querySelectorAll('.gitbox-hint').length, 0)
})

test('the segment hint keeps the full branch and why a pull skipped the clone', async (t) => {
  const { ui, show } = await rowUI(t)
  const long = 'feature/a-really-long-branch-name'
  const row = show({ status: 'dirty', branch: long, modified: 2, untracked: 1, pullSkipped: 'dirty' })
  const card = ui.window.document.getElementById(row.querySelector('.seg').getAttribute('aria-describedby'))
  assert.equal(card.querySelector('.gitbox-hint-text').textContent,
    `${long} · up to date with origin · 2 changed files · 1 untracked file\nUpdate skipped because this clone has local changes`)
  assert.equal(hintKeys(card), '[equals] up to date  ~ changed  ? untracked')
})

test('a dirty branch without upstream names the case in its hint, never "up to date"', async (t) => {
  const { ui, show } = await rowUI(t)
  const row = show({ status: 'dirty', branch: 'spike', isDefault: false, noUpstream: true, modified: 2 })
  const card = ui.window.document.getElementById(row.querySelector('.seg').getAttribute('aria-describedby'))
  assert.equal(card.querySelector('.gitbox-hint-text').textContent, 'spike · Local branch · 2 changed files')
  assert.equal(hintKeys(card), '~ changed')
})

test('Pull stays off while the startup fetch or a Fetch all runs', async (t) => {
  const { show, calls } = await rowUI(t)
  const waiting = show({ status: 'behind', behind: 3 }, { pullWaitsFetch: true })
  const pull = waiting.querySelector('.btn-pull')
  assert.equal(pull.disabled, true, 'the counts are stale until the fetch ends')
  pull.click()
  assert.deepEqual(calls.splice(0), [])

  const ready = show({ status: 'behind', behind: 3 })
  assert.equal(ready.querySelector('.btn-pull').disabled, false, 'positive control')
})
