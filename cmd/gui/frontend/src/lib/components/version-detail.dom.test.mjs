import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createHash } from 'node:crypto'
import { mount } from '../testing/mount.mjs'

// The History's version detail (#574): a left click opens a version beside
// the graph or below it, its blocks say what Go read, its actions stay on
// the happy path, and its place and sizes follow global.history_detail.

const hash = (n) => n.toString(16).padStart(7, '0') + 'b'.repeat(33)
const edge = (lane, extra = {}) => ({ lane, ...extra })

const page = () => ({
  branch: 'feature', upstream: 'origin/feature', more: false,
  rows: [
    { col: 0, in: null, through: null, out: [edge(0, { dashed: true })], hash: '', parents: [hash(1)], subject: '', author: '', time: 0, unsaved: true },
    ...[0, 1, 2, 3].map((n) => ({
      col: 0, in: [edge(0, { main: true })], through: null, out: n === 3 ? null : [edge(0, { main: true })], main: true,
      hash: hash(n + 1), parents: n === 3 ? null : [hash(n + 2)], subject: `Version ${n}`, author: 'Fixture Person', time: 1700000000 - n * 60,
      ...(n === 0 ? { head: true, unpublished: true, refs: [{ name: 'feature', current: true }] } : {}),
      ...(n === 1 ? { refs: [{ name: 'main', default: true }, { name: 'origin/main', remote: true, default: true }] } : {}),
    })),
  ],
})

const person = (name, email) => ({ name, email, time: 1700000000 })
function answer(h, over = {}) {
  const n = Number.parseInt(h.slice(0, 7), 16) - 1
  return {
    detail: {
      hash: h, subject: `Version ${n}`, body: n === 1 ? 'First line of the body.\n\nSecond paragraph.' : '',
      author: person('Fixture Person', 'person@example.invalid'), committer: person('Fixture Person', 'person@example.invalid'),
      parents: n === 3 ? [] : [{ hash: hash(n + 2), subject: `Version ${n + 1}` }],
      refs: n === 0 ? [{ name: 'feature' }] : [{ name: 'feature' }, { name: 'main' }, { name: 'origin/main', remote: true }, { name: 'v1', tag: true }],
      onHead: true, distance: n, local: true, remote: n !== 0,
      files: [
        { path: 'src/app.go', kind: 'M', added: 3, removed: 1 },
        { path: 'docs/b.md', oldPath: 'docs/a.md', kind: 'R', added: 0, removed: 0 },
        { path: 'logo.png', kind: 'A', added: 0, removed: 0, binary: true },
      ],
      filesTotal: 3, added: 3, removed: 1,
    },
    identity: 'match', expectedName: 'Fixture Person', expectedEmail: 'person@example.invalid',
    ...(n !== 0 ? { webURL: `https://forge.example/team/repo/-/commit/${h}`, provider: 'gitlab' } : {}),
    ...over,
  }
}

// dock: a stage with the dashboard's dock in it (#580), as the split
// layout provides; the dock store is returned so a test can take it away.
async function history(t, { responses = {}, state = {}, pref, dock = false } = {}) {
  const ui = await mount(t)
  const saved = []
  ui.setHistoryDetailSaver((p) => saved.push(p))
  t.after(() => ui.setHistoryDetailSaver(null))
  if (pref) ui.historyDetail.set(pref)
  const native = ui.fakeBridge(ui.window, {
    GetIdentityProof: async () => ({ settings: [] }),
    GetRepoGraph: async () => page(),
    GetCommitDetail: async (_s, _r, h) => answer(h),
    GetCommitPlan: async () => ({ branch: 'feature', head: hash(1), ahead: 1, behind: 0, name: 'Fixture Person', email: 'person@example.invalid', verified: true,
      files: [{ path: 'src/app.go', kind: 'modified' }], checks: [], publishBlocked: 'noUpstream' }),
    ...responses,
  })
  let dockEl = null
  let dockStore
  const context = new Map()
  if (dock) {
    const stage = ui.window.document.createElement('div')
    stage.className = 'clones-stage'
    dockEl = ui.window.document.createElement('div')
    dockEl.className = 'detail-dock'
    stage.append(dockEl)
    ui.window.document.body.append(stage)
    t.after(() => stage.remove())
    dockStore = ui.writable(dockEl)
    context.set(ui.DETAIL_DOCK_KEY, dockStore)
  }
  ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'dirty', path: '/fixture/team/repo', ahead: 1, behind: 0, modified: 1, untracked: 0, branch: 'feature', ...state },
      repoDetail: null, detailLoading: false, actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo', accountKey: 'account-a',
      credentialStatus: undefined, onFixCredential: () => {}, variant: 'page',
    },
    context,
  })
  const list = await ui.waitFor(() => {
    const found = ui.screen.getByRole('list', { name: 'Versions of this clone' })
    assert.ok(found.querySelectorAll('.graph-row').length === 5)
    return found
  })
  const rows = () => [...list.querySelectorAll('.graph-row')]
  const detail = () => ui.window.document.querySelector('.version-detail')
  const calls = (name) => native.calls.filter((c) => c.name === name || (c.name === 'SessionCall' && c.args[1] === name))
  const open = async (index) => {
    await ui.fireEvent.click(rows()[index].querySelector('.subject'))
    await ui.waitFor(() => assert.match(detail()?.querySelector('.vd-subject')?.textContent ?? '', new RegExp(`Version ${index - 1}`)))
  }
  return { ...ui, native, list, rows, detail, calls, open, saved, dockEl, dockStore }
}

test('a left click opens a version, another click shows that one, and the menus stay (#574)', async (t) => {
  const ui = await history(t)
  const { fireEvent, waitFor, screen, within } = ui
  assert.equal(ui.detail(), null)

  await ui.open(2)
  assert.deepEqual(ui.calls('GetCommitDetail').at(-1).args.slice(-3), ['account-a', 'team/repo', hash(2)])
  assert.ok(ui.rows()[2].classList.contains('selected'))
  assert.equal(ui.rows()[2].getAttribute('aria-current'), 'true')
  assert.match(ui.detail().querySelector('.vd-body').textContent, /First line of the body\.\s+Second paragraph\./)

  await ui.open(3)
  assert.ok(ui.rows()[3].classList.contains('selected') && !ui.rows()[2].classList.contains('selected'))

  // The right-click menu and the branch label's menu work as before.
  await fireEvent.contextMenu(ui.rows()[4])
  await waitFor(() => assert.ok(screen.getByRole('menu', { name: 'Actions for this version' })))
  await fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
  await fireEvent.click(ui.window.document.querySelector('.pill[data-branch="main"]'))
  await waitFor(() => assert.ok(screen.getByRole('menu', { name: 'Actions for main' })))
  assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 2/, 'a label click keeps the version open')

  // The unsaved changes row opens the save panel, not the detail.
  const before = ui.calls('GetCommitDetail').length
  await fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
  await fireEvent.click(ui.rows()[0])
  await waitFor(() => assert.equal(within(ui.window.document.querySelector('.history-panel')).getByRole('button', { name: /Close/ }).getAttribute('aria-expanded'), 'true'))
  assert.equal(ui.calls('GetCommitDetail').length, before)
})

test('the blocks: state, identity, place, files and parents (#574)', async (t) => {
  const ui = await history(t, {
    responses: {
      GetCommitDetail: async (_s, _r, h) => h === hash(2)
        ? answer(h, { identity: 'mismatch', detail: { ...answer(h).detail, author: person('Fixture Person', 'old@example.invalid'), committer: person('Forge', 'noreply@forge.example') } })
        : answer(h),
    },
  })
  const { fireEvent, waitFor, screen } = ui
  await ui.open(1)
  let text = ui.detail().textContent
  assert.match(text, /You are here/)
  assert.match(text, /Your identity in account-a/)
  assert.match(text, /Only on this computer/)
  assert.match(text, /This is where you are/)
  assert.match(text, /3 files\s*\+3\s*−1/)
  assert.ok(ui.detail().querySelector('.vd-bin'), 'the image is marked binary')
  assert.match(text, /docs\/a\.md → docs\/b\.md/)
  // On the current branch with no other label: no switch, no terminal note.
  assert.equal(screen.queryByRole('button', { name: /Switch to/ }), null)
  assert.doesNotMatch(text, /stays in your terminal/)
  assert.equal(screen.queryByRole('button', { name: /View on/ }), null, 'an unpublished version has no provider page')
  assert.equal(ui.detail().querySelector('.vd-path-link'), null, 'nor do its files')

  await ui.open(2)
  text = ui.detail().textContent
  assert.match(text, /Published/)
  assert.match(text, /On this computer and on the provider/)
  assert.match(text, /1 version before You are here/)
  assert.match(text, /Saved by Forge/)
  assert.match(text, /Made with old@example\.invalid, but this clone saves versions as person@example\.invalid\./)
  for (const name of ['feature', 'main', 'origin/main', 'v1']) assert.ok([...ui.detail().querySelectorAll('.vd-refs li')].some((li) => li.textContent === name), name)
  assert.equal(screen.queryByRole('button', { name: /amend|rewrite/i }), null)
  await fireEvent.click(screen.getByRole('button', { name: 'Open Git configuration' }))
  await waitFor(() => assert.equal(screen.getByRole('button', { name: 'Git configuration' }).getAttribute('aria-pressed'), 'true'))
})

test('up, down, a parent and close move through the loaded versions (#574)', async (t) => {
  const ui = await history(t)
  const { fireEvent, waitFor, screen } = ui
  await ui.open(1)
  assert.ok(screen.getByRole('button', { name: 'Newer version' }).disabled, 'the newest version has nothing above it')
  await fireEvent.click(screen.getByRole('button', { name: 'Older version' }))
  await waitFor(() => assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 1/))
  await fireEvent.keyDown(ui.detail(), { key: 'ArrowDown' })
  await waitFor(() => assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 2/))
  await fireEvent.keyDown(ui.detail(), { key: 'ArrowUp' })
  await waitFor(() => assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 1/))
  await fireEvent.click(ui.detail().querySelector('.vd-parent'))
  await waitFor(() => assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 2/))
  assert.ok(ui.rows()[3].classList.contains('selected'))
  await ui.open(4)
  assert.match(ui.detail().textContent, /This is the first version of the history\./)
  assert.ok(screen.getByRole('button', { name: 'Older version' }).disabled)
  await fireEvent.click(screen.getByRole('button', { name: 'Close the version detail' }))
  assert.equal(ui.detail(), null)
  assert.ok(!ui.window.document.querySelector('.history-body').classList.contains('with-detail'))
})

test('a click gives the History list the keys: ↑ and ↓ move the version and stay in the list (#574)', async (t) => {
  const ui = await history(t)
  const { fireEvent, waitFor } = ui
  const subject = () => ui.detail()?.querySelector('.vd-subject')?.textContent ?? ''
  const outside = []
  ui.window.addEventListener('keydown', (e) => { if (!e.defaultPrevented) outside.push(e.key) })
  // Positive control: the list is a focus stop of its own.
  assert.equal(ui.list.tabIndex, 0)

  await ui.open(2)
  assert.equal(ui.window.document.activeElement, ui.list)
  await fireEvent.keyDown(ui.list, { key: 'ArrowDown' })
  await waitFor(() => assert.match(subject(), /Version 2/))
  await fireEvent.keyDown(ui.list, { key: 'ArrowUp' })
  await fireEvent.keyDown(ui.list, { key: 'ArrowUp' })
  await waitFor(() => assert.match(subject(), /Version 0/))
  // At the top the key still stays in the list, so the window cannot use it
  // to change the clone.
  await fireEvent.keyDown(ui.list, { key: 'ArrowUp' })
  assert.match(subject(), /Version 0/)
  assert.deepEqual(outside, [])
  // A modifier leaves the key alone.
  await fireEvent.keyDown(ui.list, { key: 'ArrowDown', shiftKey: true })
  assert.deepEqual(outside, ['ArrowDown'])
  assert.match(subject(), /Version 0/)

  // Esc closes the version; then ↓ opens You are here again.
  await fireEvent.keyDown(ui.list, { key: 'Escape' })
  assert.equal(ui.detail(), null)
  await fireEvent.keyDown(ui.list, { key: 'ArrowDown' })
  await waitFor(() => assert.match(subject(), /Version 0/))
  assert.ok(ui.rows()[1].classList.contains('selected'))

  // The keyboard arriving in the list with no version open brings the
  // marker: You are here opens. A pointer arriving does not.
  await fireEvent.keyDown(ui.list, { key: 'Escape' })
  ui.list.blur()
  await fireEvent.pointerDown(ui.list)
  ui.list.focus()
  assert.equal(ui.detail(), null)
  ui.list.blur()
  await new Promise((resolve) => setTimeout(resolve))
  ui.list.focus()
  await waitFor(() => assert.match(subject(), /Version 0/))
})

test('the actions: switch through the menu checks, the provider page, copy and more (#574)', async (t) => {
  let blocked = true
  const switched = []
  const ui = await history(t, {
    responses: {
      GetGraphActions: async (_s, _r, kind, name) => ({ actions: [{ id: 'switch', method: 'SwitchBranch', mutating: true, available: !blocked || kind === 'commit' ? kind !== 'commit' : false, reason: blocked && kind !== 'commit' ? 'dirty' : kind === 'commit' ? 'notBranch' : undefined, count: 1, target: name }] }),
      SwitchBranch: async (...args) => { switched.push(args); return { ok: true, branch: 'main', previous: 'feature', files: 2 } },
      OpenInBrowser: async (url) => { switched.push(['open', url]); return { needsConfirm: false } },
    },
  })
  const { fireEvent, waitFor, screen, within } = ui
  const copied = []
  Object.defineProperty(ui.window.navigator, 'clipboard', { configurable: true, value: { writeText: async (text) => { copied.push(text) } } })

  await ui.open(2)
  const sw = screen.getByRole('button', { name: /Switch to main/ })
  await fireEvent.click(sw)
  await waitFor(() => assert.deepEqual(ui.calls('GetGraphActions').at(-1).args.slice(-5), ['account-a', 'team/repo', 'local', 'main', '']))
  assert.equal(switched.length, 0, 'unsaved changes block the switch, as in the menu')
  blocked = false
  await fireEvent.click(sw)
  await waitFor(() => assert.deepEqual(switched.at(-1), ['account-a', 'team/repo', 'main', false]))

  await fireEvent.click(screen.getByRole('button', { name: 'View on GitLab' }))
  await waitFor(() => assert.deepEqual(switched.at(-1), ['open', `https://forge.example/team/repo/-/commit/${hash(2)}`]))

  // A file opens the same page at its own diff: GitLab names it by the
  // path's SHA-1.
  const anchor = createHash('sha1').update('src/app.go').digest('hex')
  await fireEvent.click(ui.detail().querySelector('.vd-path-link'))
  await waitFor(() => assert.deepEqual(switched.at(-1), ['open', `https://forge.example/team/repo/-/commit/${hash(2)}#${anchor}`]))
  assert.match(ui.detail().querySelector('.vd-path-link').title, /src\/app\.go\nView this file on GitLab/)

  // Copy, the provider page and ⋯ sit in the top that stays in view, with
  // the title under them; the foot keeps only the switch.
  const top = ui.detail().querySelector('.vd-top')
  for (const name of ['Copy', 'View on GitLab', 'More actions']) assert.ok(within(top).getByRole('button', { name }), `${name} is in the top`)
  assert.match(top.querySelector('.vd-subject').textContent, /Version 1/)
  const foot = [...ui.detail().querySelectorAll('.vd-actions button')]
  assert.equal(foot.length, 1)
  assert.match(foot[0].textContent, /^Switch to main/)
  assert.equal(ui.detail().querySelectorAll('button[title="Copy the full id of this version"]').length, 1, 'one Copy')
  await fireEvent.click(top.querySelector('button[title="Copy the full id of this version"]'))
  await waitFor(() => assert.deepEqual(copied, [hash(2)]))

  await fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  await waitFor(() => assert.ok(screen.getByRole('menu', { name: 'Actions for this version' })))
  assert.deepEqual(ui.calls('GetGraphActions').at(-1).args.slice(-3), ['commit', '', hash(2)])
  await fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })

  // No branch points at version 2: switching stays in the terminal.
  await ui.open(3)
  assert.equal(screen.queryByRole('button', { name: /Switch to/ }), null)
  assert.match(ui.detail().textContent, /No branch points at this version\. Switching to a single version stays in your terminal\./)
})

test('the switch moves the detail below and back, and the preference saves (#574)', async (t) => {
  const ui = await history(t)
  const { fireEvent, waitFor, screen, get, historyDetail } = ui
  await ui.open(2)
  const body = ui.window.document.querySelector('.history-body')
  assert.ok(body.classList.contains('right'))
  await fireEvent.click(screen.getByRole('radio', { name: 'Below the graph' }))
  await waitFor(() => assert.ok(body.classList.contains('below')))
  assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 1/, 'the open version stays open')
  assert.deepEqual(ui.saved.at(-1), { place: 'below', width: 380, height: 232, dock: 320 })
  assert.equal(get(historyDetail).place, 'below')
  assert.ok(screen.getByRole('separator', { name: 'Height of the graph and the version detail' }))
  await fireEvent.keyDown(screen.getByRole('radio', { name: 'Below the graph' }), { key: 'ArrowLeft' })
  await waitFor(() => assert.ok(body.classList.contains('right')))
  assert.deepEqual(ui.saved.at(-1), { place: 'right', width: 380, height: 232, dock: 320 })
})

test('the dividers keep their limits, step with the keys and reset on double-click (#574)', async (t) => {
  const ui = await history(t)
  const { fireEvent, waitFor, screen, tick } = ui
  await ui.open(2)
  const width = () => screen.getByRole('separator', { name: 'Width of the History and the version detail' })
  await fireEvent.keyDown(width(), { key: 'ArrowLeft' })
  assert.equal(width().getAttribute('aria-valuenow'), '396')
  await waitFor(() => assert.deepEqual(ui.saved.at(-1), { place: 'right', width: 396, height: 232, dock: 320 }), { timeout: 2000 })
  for (let i = 0; i < 20; i++) await fireEvent.keyDown(width(), { key: 'ArrowRight' })
  assert.equal(width().getAttribute('aria-valuenow'), '300', 'the detail keeps 300 px')
  for (let i = 0; i < 20; i++) await fireEvent.keyDown(width(), { key: 'ArrowLeft' })
  assert.equal(width().getAttribute('aria-valuenow'), '620', 'the detail grows past its old 560 px cap')
  await fireEvent.dblClick(width())
  await tick()
  assert.equal(width().getAttribute('aria-valuenow'), '380')
  assert.deepEqual(ui.saved.at(-1), { place: 'right', width: 380, height: 232, dock: 320 })

  await fireEvent.click(screen.getByRole('radio', { name: 'Below the graph' }))
  const height = await waitFor(() => screen.getByRole('separator', { name: 'Height of the graph and the version detail' }))
  for (let i = 0; i < 20; i++) await fireEvent.keyDown(height, { key: 'ArrowUp' })
  assert.equal(height.getAttribute('aria-valuenow'), '120', 'the graph keeps 120 px')
  await fireEvent.dblClick(height)
  await tick()
  assert.equal(height.getAttribute('aria-valuenow'), '232')
  assert.deepEqual(ui.saved.at(-1), { place: 'below', width: 380, height: 232, dock: 320 })
})

test('a saved place and size load, and a narrow History shows the detail below without changing the preference (#574)', async (t) => {
  const observers = []
  globalThis.ResizeObserver = class { constructor(cb) { observers.push(cb) } observe() {} disconnect() {} }
  t.after(() => { delete globalThis.ResizeObserver })
  let bodyWidth = 1200
  const ui = await history(t, { pref: { place: 'right', width: 420, height: 300, dock: 320 } })
  Object.defineProperty(ui.window.HTMLElement.prototype, 'clientWidth', {
    configurable: true, get() { return this.classList?.contains('history-body') ? bodyWidth : 0 },
  })
  const { fireEvent, waitFor, screen } = ui
  await ui.open(2)
  observers.forEach((cb) => cb([]))
  const body = ui.window.document.querySelector('.history-body')
  await waitFor(() => assert.ok(body.classList.contains('right')))
  assert.match(body.getAttribute('style'), /--detail-width: 420px; --graph-height: 300px/)
  bodyWidth = 560
  observers.forEach((cb) => cb([]))
  await waitFor(() => assert.ok(body.classList.contains('below')))
  assert.equal(screen.getByRole('radio', { name: 'To the right of the History' }).getAttribute('aria-checked'), 'true', 'the switch still shows right')
  assert.equal(ui.saved.length, 0, 'the fallback saves nothing')
  bodyWidth = 1200
  observers.forEach((cb) => cb([]))
  await waitFor(() => assert.ok(body.classList.contains('right')))
  await fireEvent.click(screen.getByRole('button', { name: 'Close the version detail' }))
})

test('a version the clone cannot read says why and its files block says when it is missing (#574)', async (t) => {
  const ui = await history(t, {
    responses: {
      GetCommitDetail: async (_s, _r, h) => h === hash(2)
        ? answer(h, { detail: { ...answer(h).detail, files: [], filesTotal: 0, added: 0, removed: 0, filesUnavailable: true } })
        : { error: 'git log failed', problem: { code: 'git.timeout' } },
    },
  })
  await ui.open(2)
  assert.match(ui.detail().textContent, /The changed files are not available here/)
  assert.match(ui.detail().textContent, /Only on this computer|On this computer and on the provider/)
  await ui.fireEvent.click(ui.rows()[3].querySelector('.subject'))
  await ui.waitFor(() => assert.ok(ui.detail().querySelector('.explanation, [class*="error"]'), 'the failure is explained'))
})

test('without the dock, the switch offers right and below, and a saved full width shows below (#580)', async (t) => {
  const ui = await history(t, { pref: { place: 'full', width: 380, height: 232, dock: 320 } })
  const { screen } = ui
  await ui.open(2)
  const body = ui.window.document.querySelector('.history-body')
  assert.ok(body.classList.contains('below'), 'the page and inline layouts show it below the graph')
  assert.equal(screen.queryByRole('radio', { name: 'Below the list and the History' }), null, 'no third place offered')
  assert.equal(screen.getByRole('radio', { name: 'Below the graph' }).getAttribute('aria-checked'), 'true')
  assert.ok(body.contains(ui.detail()), 'the detail stays in the History')
  assert.equal(ui.saved.length, 0, 'the fallback saves nothing')
})

test('with the dock, the detail moves under the list and the History, resizes and saves (#580)', async (t) => {
  const ui = await history(t, { dock: true })
  const { fireEvent, waitFor, screen, tick, get, historyDetail } = ui
  await ui.open(2)
  const body = ui.window.document.querySelector('.history-body')
  assert.ok(body.classList.contains('right'), 'positive control: the default place is beside the graph')
  assert.ok(!ui.dockEl.contains(ui.detail()))
  await fireEvent.click(screen.getByRole('radio', { name: 'Below the list and the History' }))
  await waitFor(() => assert.ok(ui.dockEl.contains(ui.detail()), 'the detail lives in the dock'))
  assert.ok(!body.classList.contains('right') && !body.classList.contains('below'), 'the History keeps its whole column')
  assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 1/, 'the open version stays open')
  assert.deepEqual(ui.saved.at(-1), { place: 'full', width: 380, height: 232, dock: 320 })
  assert.equal(get(historyDetail).place, 'full')
  assert.equal(screen.getByRole('radio', { name: 'Below the list and the History' }).getAttribute('aria-checked'), 'true')
  const pane = ui.dockEl.querySelector('.dock-pane')
  assert.match(pane.getAttribute('style'), /--dock-height: 320px/)
  // The divider counts the detail's height from the foot: up grows it.
  const divider = screen.getByRole('separator', { name: 'Height of the version detail under the list and the History' })
  await fireEvent.keyDown(divider, { key: 'ArrowUp' })
  assert.equal(divider.getAttribute('aria-valuenow'), '336')
  await waitFor(() => assert.deepEqual(ui.saved.at(-1), { place: 'full', width: 380, height: 232, dock: 336 }), { timeout: 2000 })
  for (let i = 0; i < 20; i++) await fireEvent.keyDown(divider, { key: 'ArrowDown' })
  assert.equal(divider.getAttribute('aria-valuenow'), '200', 'the detail keeps 200 px')
  await fireEvent.dblClick(divider)
  await tick()
  assert.equal(divider.getAttribute('aria-valuenow'), '320')
  // The arrows still move between versions, and Esc closes from the dock.
  await fireEvent.keyDown(ui.detail(), { key: 'ArrowDown' })
  await waitFor(() => assert.match(ui.detail().querySelector('.vd-subject').textContent, /Version 2/))
  await fireEvent.keyDown(ui.detail(), { key: 'Escape' })
  await waitFor(() => assert.equal(ui.detail(), null))
  assert.equal(ui.dockEl.children.length, 0, 'closing leaves the dock empty')
})

test('the detail goes back below the graph when the dock goes or the window is too short (#580)', async (t) => {
  const observers = []
  globalThis.ResizeObserver = class { constructor(cb) { observers.push(cb) } observe() {} disconnect() {} }
  t.after(() => { delete globalThis.ResizeObserver })
  let stageHeight = 900
  const ui = await history(t, { dock: true, pref: { place: 'full', width: 380, height: 232, dock: 320 } })
  Object.defineProperty(ui.window.HTMLElement.prototype, 'clientHeight', {
    configurable: true, get() { return this.classList?.contains('clones-stage') ? stageHeight : 0 },
  })
  const { waitFor } = ui
  await ui.open(2)
  observers.forEach((cb) => cb([]))
  const body = ui.window.document.querySelector('.history-body')
  await waitFor(() => assert.ok(ui.dockEl.contains(ui.detail())))
  // Too short for the list and the History over a 200 px detail.
  stageHeight = 500
  observers.forEach((cb) => cb([]))
  await waitFor(() => assert.ok(body.classList.contains('below') && body.contains(ui.detail())))
  assert.equal(ui.dockEl.children.length, 0)
  stageHeight = 900
  observers.forEach((cb) => cb([]))
  await waitFor(() => assert.ok(ui.dockEl.contains(ui.detail())))
  // The layout takes the dock away (page or inline): below the graph.
  ui.dockStore.set(null)
  await waitFor(() => assert.ok(body.classList.contains('below') && body.contains(ui.detail())))
  assert.equal(ui.dockEl.children.length, 0)
  assert.equal(ui.saved.length, 0, 'the fallbacks save nothing')
})

// Changing clones while the detail is open keeps it open (#580): the next
// clone shows its newest version, a clone I come back to shows the one I
// left it on (read as deep as it was), and closing the detail lets the
// next clone open without it.
test('the detail stays open across clones and each clone keeps its version (#580)', async (t) => {
  const ui = await mount(t)
  // Two pages: versions 0 to 3, then 4 and 5 under Load older history.
  const deep = (offset) => {
    const base = page()
    if (offset === 0) return { ...base, more: true }
    return {
      branch: 'feature', upstream: 'origin/feature', more: false,
      rows: [4, 5].map((n) => ({
        col: 0, in: [edge(0, { main: true })], through: null, out: n === 5 ? null : [edge(0, { main: true })], main: true,
        hash: hash(n + 1), parents: n === 5 ? null : [hash(n + 2)], subject: `Version ${n}`, author: 'Fixture Person', time: 1700000000 - n * 60,
      })),
    }
  }
  ui.fakeBridge(ui.window, {
    GetIdentityProof: async () => ({ settings: [] }),
    GetRepoGraph: async (_s, _r, offset) => deep(offset),
    GetCommitDetail: async (_s, _r, h) => answer(h),
  })
  const { screen, fireEvent, waitFor, tick } = ui
  const subject = () => ui.window.document.querySelector('.version-detail .vd-subject')?.textContent ?? null
  const show = async (repo) => {
    const view = ui.render(ui.RepoDetail, {
      props: {
        state: { status: 'clean', path: `/fixture/${repo}`, ahead: 0, behind: 0, modified: 0, untracked: 0, branch: 'feature' },
        repoDetail: null, detailLoading: false, actions: {}, issueActions: {}, source: 'account-a', repo, accountKey: 'account-a',
        credentialStatus: undefined, onFixCredential: () => {}, variant: 'page',
      },
    })
    await waitFor(() => assert.ok(screen.getByRole('list', { name: 'Versions of this clone' }).querySelector('.graph-row')))
    return view
  }
  const settle = async () => { for (let i = 0; i < 5; i++) await tick() }

  // Clone A opens with no detail: nothing was open before.
  let view = await show('team/a')
  await settle()
  assert.equal(subject(), null, 'positive control: no detail until I open one')
  await fireEvent.click(screen.getByRole('button', { name: 'Load older history' }))
  await waitFor(() => assert.ok(screen.getByText('Version 4')))
  await fireEvent.click(screen.getByText('Version 4'))
  await waitFor(() => assert.equal(subject(), 'Version 4'))
  view.unmount()

  // Clone B keeps the detail open, on its newest version.
  view = await show('team/b')
  await waitFor(() => assert.equal(subject(), 'Version 0'))
  view.unmount()

  // Back on clone A: the version I left, after its older page loads again.
  view = await show('team/a')
  await waitFor(() => assert.equal(subject(), 'Version 4'))
  // Closing the detail lets the next clone open without it.
  await fireEvent.click(screen.getByRole('button', { name: 'Close the version detail' }))
  await waitFor(() => assert.equal(subject(), null))
  view.unmount()
  view = await show('team/b')
  await settle()
  assert.equal(subject(), null)
  view.unmount()
})
