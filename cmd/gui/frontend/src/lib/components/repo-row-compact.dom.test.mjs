import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// A narrow list compacts the right block of every clone row in stages
// (#569), so the clone's name keeps its text. jsdom has no layout and does
// not evaluate container queries, so each case applies the real rules of
// the stylesheet for one list width and reads what stays displayed.
function applyContentRules(window, width) {
  const thresholds = []
  for (const sheet of window.document.styleSheets) {
    for (let i = sheet.cssRules.length - 1; i >= 0; i--) {
      const rule = sheet.cssRules[i]
      if (rule.containerName !== 'content') continue
      const match = /^\(max-width:\s*(\d+)px\)$/.exec(rule.containerQuery)
      assert.ok(match, `Unhandled content query: ${rule.conditionText}`)
      thresholds.push(Number(match[1]))
      if (width > Number(match[1])) continue
      sheet.deleteRule(i)
      for (const child of [...rule.cssRules].reverse()) sheet.insertRule(child.cssText, i)
    }
  }
  return thresholds
}

const account = 'demo-account'
const repoName = 'example-org/payments-api'

async function rowAt(t, width, state = {}) {
  const ui = await mount(t)
  const thresholds = applyContentRules(ui.window, width)
  ui.defaultBundle.configStore.set({ accounts: { [account]: { provider: 'github' } }, sources: {} })
  ui.defaultBundle.prsByAccount.set({ [account]: { [repoName]: {
    authored: [{ number: 1, repoFull: repoName, title: 'a' }],
    reviewRequested: [{ number: 2, repoFull: repoName, title: 'b' }, { number: 3, repoFull: repoName, title: 'c' }],
  } } })
  ui.render(ui.RepoRow, {
    props: {
      sourceKey: 's', rowSourceKey: 's', rowAccountKey: account, repoName, repoKey: 's/' + repoName,
      depth: 0, childCount: 0, descendants: [], isContainer: false, rowOpensDetail: true,
      state: { status: 'behind', behind: 3, branch: 'feature/login-flow-2', isDefault: false, progress: 0, ahead: 0, modified: 0, untracked: 0, path: '/x', ...state },
      deleteMode: false, fetchingRepos: {}, collapsedRepos: new Set(), workspaceChoices: new Set(), revealLabel: 'R',
      configEditors: [{ id: 'code', name: 'VS Code', command: 'code' }], configAIHarnesses: [{ name: 'Claude Code', command: 'claude' }],
      configProfiles: [{ id: 'w', name: 'WezTerm', terminal: 'wezterm', shell: 'zsh', default: true }],
      actionMenuRepo: null, openPRPopover: null, syncRepo: () => {},
    },
  })
  const row = ui.window.document.querySelector('.repo-row')
  const shown = (sel) => [...row.querySelectorAll(sel)].map((el) => ui.window.getComputedStyle(el).display !== 'none')
  const visible = (sel) => { const all = shown(sel); assert.ok(all.length, `${sel} is in the markup`); return all.every(Boolean) }
  const hidden = (sel) => { const all = shown(sel); assert.ok(all.length, `${sel} is in the markup`); return all.every((s) => !s) }
  const hint = (el) => ui.window.document.getElementById(el.getAttribute('aria-describedby')).textContent
  return { ui, row, visible, hidden, hint, thresholds }
}

test('the stages come in order as the list narrows', async (t) => {
  const { thresholds } = await rowAt(t, 2000)
  // The clone row's four stages, plus the older 620 px narrow rule.
  for (const width of [800, 760, 720, 620, 560]) assert.ok(thresholds.includes(width), `a rule at ${width}px`)
})

test('a wide list shows the whole block', async (t) => {
  const { row, visible, hidden } = await rowAt(t, 1000)
  assert.ok(visible('.pr-count') && visible('.pull-text') && visible('.seg-branch') && visible('.seg-mark') && visible('.seg-paren'))
  assert.ok(hidden('.pull-icon') && hidden('.seg-glyph'))
  assert.equal(row.querySelectorAll('.launch-group > *').length, 5)
})

test('stage 1 only tightens the spacing', async (t) => {
  const { ui, row, visible } = await rowAt(t, 790)
  assert.equal(ui.window.getComputedStyle(row.querySelector('.row-end')).gap, '4px')
  assert.equal(ui.window.getComputedStyle(row.querySelector('.launch-group')).gap, '1px')
  assert.ok(visible('.pr-count') && visible('.pull-text') && visible('.seg-branch'))
})

test('stage 2 keeps the badge emoji and the Pull arrow, with their names and help', async (t) => {
  const { row, visible, hidden, hint } = await rowAt(t, 740)
  assert.ok(hidden('.pr-count') && hidden('.pull-text'))
  assert.ok(visible('.pull-icon') && visible('.seg-branch'))
  const pull = row.querySelector('.btn-pull')
  assert.equal(pull.getAttribute('aria-label'), 'Pull')
  assert.match(hint(pull), /git pull --ff-only/)
  assert.equal(hint(row.querySelector('.pr-badge-authored')), '1 pull request of yours is open · click to see it')
  assert.equal(hint(row.querySelector('.pr-badge-review')), '2 pull requests wait for your review · click to see them')
  assert.equal(row.querySelectorAll('.launch-group > *').length, 5)
})

test('stage 3 keeps the segment symbols and counts; the branch moves to its help', async (t) => {
  const { row, visible, hidden, hint } = await rowAt(t, 700, { status: 'dirty', ahead: 1, behind: 2, modified: 2, untracked: 1 })
  assert.ok(hidden('.seg-branch') && hidden('.seg-mark') && hidden('.seg-paren') && hidden('.seg-tilde') && hidden('.seg-glyph'))
  assert.ok(visible('.seg-count'))
  assert.match(hint(row.querySelector('.seg')), /^feature\/login-flow-2 · /)
})

test('stage 3 keeps a glyph on a segment that has no symbols', async (t) => {
  const { row, visible } = await rowAt(t, 700, { status: 'no upstream', behind: 0 })
  assert.ok(row.querySelector('.seg').classList.contains('seg-bare'))
  assert.ok(visible('.seg-bare .seg-glyph'))
  assert.equal(row.querySelector('.seg-glyph').textContent, '~')
})

// One mount per test: the jsdom globals do not survive a second mount.
for (const [name, state, glyph] of [
  ['behind', {}, '↓'],
  ['diverged', { status: 'diverged', ahead: 1, behind: 2 }, '⚠'],
  ['dirty', { status: 'dirty', modified: 1, behind: 0 }, '✎'],
]) {
  test(`stage 4 keeps one coloured glyph for a ${name} clone, and the five launchers`, async (t) => {
    const { ui, row, visible, hidden, hint } = await rowAt(t, 500, state)
    assert.ok(hidden('.seg-count') && hidden('.seg-branch'))
    assert.ok(visible('.seg-glyph'))
    const seg = row.querySelector('.seg')
    assert.equal(row.querySelector('.seg-glyph').textContent, glyph)
    assert.notEqual(ui.window.getComputedStyle(seg).color, '')
    assert.match(hint(seg), /^feature\/login-flow-2 · /)
    assert.equal(row.querySelectorAll('.launch-group > *').length, 5)
  })
}
