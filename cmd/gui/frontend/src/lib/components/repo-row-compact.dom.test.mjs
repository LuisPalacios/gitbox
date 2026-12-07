import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'
import { iconText } from '../testing/icons.mjs'

// The clone list compacts every row's right block just in time (#569):
// lib/compact.ts puts the stage on the list as cumulative classes (c1 … c5)
// when the block is about to touch a clone's name, and RepoRow styles them.
// jsdom has no layout, so these cases set the classes themselves and read
// what stays displayed; the last ones drive the action with fake widths.

const account = 'demo-account'
const repoName = 'example-org/payments-api'
const STAGES = ['c1', 'c2', 'c3', 'c4', 'c5']

async function rowAt(t, stage, state = {}, extra = {}) {
  const ui = await mount(t)
  ui.window.document.body.classList.add('compact-rows', ...STAGES.slice(0, stage))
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
      ...extra,
    },
  })
  const row = ui.window.document.querySelector('.repo-row')
  const style = (el) => ui.window.getComputedStyle(el)
  const shown = (sel) => [...row.querySelectorAll(sel)].map((el) => style(el).display !== 'none')
  const visible = (sel) => { const all = shown(sel); assert.ok(all.length, `${sel} is in the markup`); return all.every(Boolean) }
  const hidden = (sel) => { const all = shown(sel); assert.ok(all.length, `${sel} is in the markup`); return all.every((s) => !s) }
  const hint = (el) => ui.window.document.getElementById(el.getAttribute('aria-describedby')).textContent
  return { ui, row, style, visible, hidden, hint }
}

test('the stages hang on the list classes; only the narrow-list rule stays a width query', async (t) => {
  const { ui } = await rowAt(t, 0)
  const selectors = []
  const widths = new Set()
  const walk = (rules) => {
    for (const rule of rules) {
      if (rule.selectorText) selectors.push(rule.selectorText)
      if (rule.containerName === 'content') widths.add(Number(/(\d+)px/.exec(rule.containerQuery)?.[1]))
      if (rule.cssRules) walk(rule.cssRules)
    }
  }
  for (const sheet of ui.window.document.styleSheets) walk(sheet.cssRules)
  for (const stage of STAGES) assert.ok(selectors.some((s) => s.includes(`.compact-rows.${stage}`)), `rules for ${stage}`)
  assert.ok(widths.has(620), 'the narrow-list rule is still a container query')
  for (const old of [800, 760, 720, 560, 480]) assert.ok(!widths.has(old), `no fixed ${old}px stage is left`)
})

test('stage 0 shows the whole block', async (t) => {
  const { row, visible, hidden } = await rowAt(t, 0)
  assert.ok(visible('.pr-count') && visible('.pull-text') && visible('.seg-branch') && visible('.seg-mark') && visible('.seg-paren'))
  assert.ok(hidden('.pull-icon') && hidden('.seg-glyph'))
  assert.equal(row.querySelectorAll('.launch-group > *').length, 5)
})

test('stage 1 only tightens the spacing', async (t) => {
  const { row, style, visible } = await rowAt(t, 1)
  assert.equal(style(row.querySelector('.row-end')).gap, '4px')
  assert.equal(style(row.querySelector('.launch-group')).gap, '1px')
  assert.ok(visible('.pr-count') && visible('.pull-text') && visible('.seg-branch'))
})

test('stage 2 keeps the badge emoji and the Pull arrow, with their names and help', async (t) => {
  const { row, visible, hidden, hint } = await rowAt(t, 2)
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
  const { row, visible, hidden, hint } = await rowAt(t, 3, { status: 'dirty', ahead: 1, behind: 2, modified: 2, untracked: 1 })
  assert.ok(hidden('.seg-branch') && hidden('.seg-mark') && hidden('.seg-paren') && hidden('.seg-tilde') && hidden('.seg-glyph'))
  assert.ok(visible('.seg-count'))
  assert.match(hint(row.querySelector('.seg')), /^feature\/login-flow-2 · /)
})

test('stage 3 keeps a glyph on a segment that has no symbols', async (t) => {
  const { row, visible } = await rowAt(t, 3, { status: 'no upstream', behind: 0 })
  assert.ok(row.querySelector('.seg').classList.contains('seg-bare'))
  assert.ok(visible('.seg-bare .seg-glyph'))
  assert.equal(iconText(row.querySelector('.seg-glyph')), '[status-tilde]')
})

// One mount per test: the jsdom globals do not survive a second mount.
for (const [name, state, glyph] of [
  ['behind', {}, '[arrow-down]'],
  ['diverged', { status: 'diverged', ahead: 1, behind: 2 }, '[warning]'],
  ['dirty', { status: 'dirty', modified: 1, behind: 0 }, '[pencil]'],
]) {
  test(`stage 4 keeps one coloured glyph for a ${name} clone, and the five launchers`, async (t) => {
    const { ui, row, visible, hidden, hint } = await rowAt(t, 4, state)
    assert.ok(hidden('.seg-count') && hidden('.seg-branch'))
    assert.ok(visible('.seg-glyph'))
    const seg = row.querySelector('.seg')
    assert.equal(iconText(row.querySelector('.seg-glyph')), glyph)
    assert.notEqual(ui.window.getComputedStyle(seg).color, '')
    assert.match(hint(seg), /^feature\/login-flow-2 · /)
    assert.equal(row.querySelectorAll('.launch-group > *').length, 5)
  })
}

test('stage 5 squeezes the gaps and buttons, keeps the art and the launchers, and lets the account pill give way', async (t) => {
  const { row, style, visible } = await rowAt(t, 5, {}, { showAccount: true })
  assert.equal(style(row.querySelector('.row-end')).gap, '1px')
  assert.equal(style(row.querySelector('.launch-group')).gap, '0px')
  const buttons = [...row.querySelectorAll('.launch-group .icon-btn')]
  assert.equal(buttons.length, 5, 'AI, editor, terminal, fetch and ⋯ all stay')
  for (const b of buttons) assert.equal(style(b).width, '24px', b.getAttribute('aria-label'))
  // The art keeps its 18px: the buttons narrow around it.
  const art = [...row.querySelectorAll('.launch-group .ui-icon, .launch-group .brand-icon')]
  assert.ok(art.length >= 2)
  for (const a of art) assert.ok(a.style.width === '18px' || a.getAttribute('width') === '18', a.outerHTML.slice(0, 60))
  assert.ok(visible('.seg-glyph') && visible('.pull-icon'))
  const pill = row.querySelector('.acct-pill')
  assert.equal(style(pill).maxWidth, '6rem')
  assert.equal(style(pill).textOverflow, 'ellipsis')
})

// The action itself, on a list with fake widths: each stage frees room in
// the right block, and the name's box is what the row leaves it.
async function fakeList(t, { width, text = 160, fixed = 60, end = [300, 280, 250, 150, 130, 110] }) {
  const ui = await mount(t)
  const doc = ui.window.document
  const parent = doc.createElement('div')
  const list = doc.createElement('div')
  list.className = 'clones-list'
  list.innerHTML = '<div class="repo-row"><span class="repo-name">example-org/payments-api</span><div class="row-end"></div></div>'
  parent.append(list)
  doc.body.append(parent)
  const geo = { width }
  const stage = () => STAGES.filter((c) => list.classList.contains(c)).length
  const name = list.querySelector('.repo-name')
  const rowEnd = list.querySelector('.row-end')
  const box = () => Math.max(64, geo.width - fixed - end[stage()])
  const def = (el, props) => { for (const [k, get] of Object.entries(props)) Object.defineProperty(el, k, { configurable: true, get }) }
  def(list, { clientWidth: () => geo.width })
  def(name, { clientWidth: box, scrollWidth: () => Math.max(text, box()) })
  def(rowEnd, { clientWidth: () => Math.min(end[stage()], geo.width - fixed - 64), scrollWidth: () => end[stage()] })
  // The name's text measures through a Range, which jsdom does not lay out.
  ui.window.Range.prototype.getBoundingClientRect = () => ({ width: text })
  const frame = () => new Promise((resolve) => ui.window.requestAnimationFrame(() => resolve()))
  return { ui, list, parent, geo, stage, frame }
}

test('the action takes the first stage that keeps every name whole, both ways, and publishes --list-min', async (t) => {
  const { ui, list, parent, geo, stage, frame } = await fakeList(t, { width: 1000 })
  const action = ui.compactRows(list)
  await frame()
  assert.ok(list.classList.contains('compact-rows'))
  assert.equal(stage(), 0)
  // 470 - 60 - 250 = 160, the name's width: stage 2 is just in time.
  geo.width = 470; action.update(); await frame()
  assert.deepEqual(STAGES.map((c) => list.classList.contains(c)), [true, true, false, false, false])
  geo.width = 360; action.update(); await frame()
  assert.equal(stage(), 4)
  geo.width = 1000; action.update(); await frame()
  assert.equal(stage(), 0, 'widening gives back the same stage as before: no hysteresis')
  // At full squeeze 60 + 110 hold the row; the name may lose 1em of its 160.
  const em = parseFloat(ui.window.getComputedStyle(list.querySelector('.repo-name')).fontSize) || 13
  assert.equal(parent.style.getPropertyValue('--list-min'), `${Math.ceil(60 + 110 + 160 - em)}px`)
  action.destroy()
  assert.equal(list.className, 'clones-list')
  assert.equal(parent.style.getPropertyValue('--list-min'), '')
})

test('a hidden list keeps its stage, and the clone page row does not publish a minimum', async (t) => {
  const { ui, list, parent, geo, stage, frame } = await fakeList(t, { width: 360 })
  const action = ui.compactRows(list, { publishMin: false })
  await frame()
  assert.equal(stage(), 4)
  assert.equal(parent.style.getPropertyValue('--list-min'), '')
  geo.width = 0; action.update(); await frame()
  assert.equal(stage(), 4)
  action.destroy()
})
