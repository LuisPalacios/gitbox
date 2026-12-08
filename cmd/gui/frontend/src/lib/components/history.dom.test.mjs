import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The History tab (#548): the clone's history as a read-only graph, with
// its next step beside it, the Git terms toggle, a virtual list and paging.

const hash = (n) => n.toString(16).padStart(7, '0') + 'a'.repeat(33)
const edge = (lane, extra = {}) => ({ lane, ...extra })

function commitRows(from, count, extra = () => ({})) {
  return Array.from({ length: count }, (_, i) => {
    const n = from + i
    return {
      col: 0, in: n === 0 ? null : [edge(0, { main: true })], through: null, out: [edge(0, { main: true })], main: true,
      hash: hash(n + 1), parents: [hash(n + 2)], subject: `Version ${n}`, author: 'Fixture Person', time: 1700000000 - n * 60,
      ...extra(n),
    }
  })
}

const firstPage = () => ({
  branch: 'main', upstream: 'origin/main', more: true,
  rows: [
    { col: 0, in: null, through: null, out: [edge(0, { dashed: true })], hash: '', parents: [hash(1)], subject: '', author: '', time: 0, unsaved: true },
    ...commitRows(0, 3, (n) => n === 0
      ? { head: true, unpublished: true, in: [edge(0, { dashed: true })], refs: [{ name: 'main', current: true }] }
      : n === 1 ? { refs: [{ name: 'origin/main', remote: true, upstream: true }, { name: 'topic' }] } : {}),
  ],
})

async function history(t, answers, state = {}) {
  const ui = await mount(t)
  const calls = []
  ui.fakeBridge(ui.window, {
    GetIdentityProof: async () => ({ settings: [] }),
    GetRepoGraph: async (...args) => { calls.push(args); return answers(args) },
  })
  ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'dirty', path: '/fixture/team/repo', ahead: 1, behind: 0, modified: 2, untracked: 1, branch: 'main', ...state },
      repoDetail: null, detailLoading: false, actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo',
      credentialStatus: undefined, onFixCredential: () => {}, variant: 'page',
    },
  })
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'History' }))
  const list = await ui.waitFor(() => {
    const found = ui.screen.getByRole('list', { name: 'Versions of this clone' })
    assert.ok(found.querySelector('.graph-row'))
    return found
  })
  return { ...ui, calls, list }
}

test('the History tab draws the unsaved changes, You are here, branches and the next step (#548)', async (t) => {
  const ui = await history(t, () => firstPage())
  const { list, within, screen } = ui
  assert.deepEqual(ui.calls[0], ['account-a', 'team/repo', 0, true])
  const rows = within(list).getAllByRole('listitem')
  assert.equal(rows.length, 4)
  assert.match(rows[0].textContent, /Unsaved changes\s*working tree/)
  assert.match(rows[0].textContent, /3 changed/)
  assert.match(rows[1].textContent, /You are here\s*HEAD/)
  assert.match(rows[1].textContent, /main/)
  assert.match(rows[1].textContent, /0000001/, 'the hash shows while Git terms is on')
  assert.ok(rows[1].querySelector('.halo'), 'You are here has its halo')
  assert.ok(rows[0].querySelector('path.dashed'), 'the unsaved line is dashed')
  // The upstream keeps its own pill, with the cloud, where it is.
  const upstream = within(rows[2]).getByTitle(/Your branch on the server reaches this version/)
  assert.match(upstream.textContent, /origin\/main/)
  assert.ok(upstream.querySelector('.cloud'))
  // The panel names the one next step.
  const panel = ui.window.document.querySelector('.history-panel')
  assert.match(panel.textContent, /Next step/)
  assert.match(panel.textContent, /Unsaved changes\s*working tree/)
  assert.match(panel.textContent, /3 files changed since your last version\./)
  // It sits in one line above the graph, which keeps the whole width.
  assert.ok(panel.compareDocumentPosition(list) & ui.window.Node.DOCUMENT_POSITION_FOLLOWING)
  assert.equal(panel.closest('.history-head').querySelector('[role="switch"]').getAttribute('role'), 'switch')
  void screen
})

test('a clone in error says why on History and Git configuration, never All up to date (#629)', async (t) => {
  const problem = { code: 'git.checkout_failed', detail: 'git checkout: checkout_failed' }
  const ui = await history(t, () => firstPage(), { status: 'error', modified: 0, untracked: 0, ahead: 0, problem })
  const doc = ui.window.document
  const cause = () => doc.querySelector('.repo-detail').textContent
  assert.match(cause(), /The files are not on this computer/)
  const panel = doc.querySelector('.history-panel')
  assert.match(panel.textContent, /This clone has a problem/)
  assert.doesNotMatch(panel.textContent, /All up to date/)
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Git configuration' }))
  await ui.waitFor(() => assert.match(cause(), /The files are not on this computer/))
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'Changes' }))
  // Changes shows the cause once, not twice.
  await ui.waitFor(() => assert.equal(cause().split('The files are not on this computer').length - 1, 1))
})

test('an opened clone always starts on its History, whatever its state', async (t) => {
  for (const status of ['clean', 'dirty', 'behind']) {
    const ui = await mount(t)
    ui.fakeBridge(ui.window, { GetIdentityProof: async () => ({ settings: [] }), GetRepoGraph: async () => firstPage() })
    ui.render(ui.RepoDetail, {
      props: {
        state: { status, ahead: 0, behind: 0, modified: 0, untracked: 0 }, repoDetail: null, detailLoading: false,
        actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo', credentialStatus: undefined, onFixCredential: () => {},
      },
    })
    assert.equal(ui.screen.getByRole('button', { name: 'History' }).getAttribute('aria-pressed'), 'true', status)
    await ui.waitFor(() => assert.ok(ui.screen.getByRole('list', { name: 'Versions of this clone' })))
    ui.cleanup()
  }
})

for (const [lang, changes, dirty, editor] of [
  ['en', 'Changes', 'Changes in the clone', 'Open in editor'],
  ['es', 'Cambios', 'Cambios en el clon', 'Abrir en el editor'],
]) {
  test(`the Changes tab still explains a skipped dirty clone in ${lang}`, async (t) => {
    const ui = await mount(t)
    ui.languageStore.set(lang)
    ui.fakeBridge(ui.window, { GetIdentityProof: async () => ({ settings: [] }), GetRepoGraph: async () => firstPage() })
    const actions = { retry() {}, credential() {}, editor() {} }
    ui.render(ui.RepoDetail, {
      props: {
        state: { status: 'dirty', behind: 1 }, repoDetail: null, detailLoading: false,
        actions, issueActions: actions, source: 'account-a', repo: 'team/repo', credentialStatus: undefined, onFixCredential: () => {},
      },
    })
    await ui.fireEvent.click(ui.screen.getByRole('button', { name: changes }))
    assert.ok(ui.screen.getByText(dirty))
    assert.ok(ui.screen.getByRole('button', { name: editor }))
  })
}

// Each row tells the date and the time, so two versions of one day read
// apart (#580). The fixture's versions are one minute apart.
for (const lang of ['en', 'es']) {
  test(`each History row shows its date and time in ${lang} (#580)`, async (t) => {
    const ui = await history(t, () => firstPage())
    ui.languageStore.set(lang)
    await ui.tick()
    const format = new Intl.DateTimeFormat(lang, { year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
    const dates = [...ui.list.querySelectorAll('.graph-row .date')].map((d) => d.textContent)
    assert.deepEqual(dates, [0, 1, 2].map((n) => format.format(new Date((1700000000 - n * 60) * 1000))))
    assert.notEqual(dates[0], dates[1], 'versions a minute apart read apart')
    assert.match(dates[0], /\d{1,2}:\d{2}/, 'the time shows hours and minutes')
  })
}

test('Git terms starts on and hides every Git term and hash when off', async (t) => {
  const ui = await history(t, () => firstPage())
  const toggle = ui.screen.getByRole('switch', { name: 'Git terms' })
  assert.equal(toggle.checked, true)
  await ui.fireEvent.click(toggle)
  await ui.tick()
  const text = ui.window.document.querySelector('.history').textContent
  for (const term of ['HEAD', 'working tree', '0000001']) assert.doesNotMatch(text, new RegExp(term))
  assert.match(text, /You are here/)
  assert.match(text, /Unsaved changes/)
  await ui.fireEvent.click(toggle)
  await ui.tick()
  assert.match(ui.window.document.querySelector('.history').textContent, /HEAD/)
})

test('older history loads on request and the list renders only the rows in view', async (t) => {
  const ui = await history(t, ([, , skip]) => skip === 0
    ? { branch: 'main', upstream: 'origin/main', more: true, rows: commitRows(0, 200, (n) => n === 0 ? { head: true, in: null } : {}) }
    : { branch: 'main', upstream: 'origin/main', more: skip < 2800, rows: commitRows(skip, 200) },
  { status: 'clean', ahead: 0, modified: 0, untracked: 0 })
  const { list, fireEvent, waitFor, screen } = ui
  assert.deepEqual(ui.calls[0], ['account-a', 'team/repo', 0, false])
  for (let page = 1; page < 15; page++) {
    await fireEvent.click(screen.getByRole('button', { name: 'Load older history' }))
    await waitFor(() => assert.equal(ui.calls.length, page + 1))
    assert.equal(ui.calls[page][2], page * 200, 'the next page skips the commits already loaded')
    await waitFor(() => assert.equal(list.querySelector('.graph-space').style.height, `${(page + 1) * 200 * 44 + (page < 14 ? 48 : 0)}px`))
  }
  // Three thousand rows loaded, a screenful in the document.
  assert.equal(screen.queryByRole('button', { name: 'Load older history' }), null)
  const rendered = () => list.querySelectorAll('.graph-row').length
  assert.ok(rendered() < 40, `${rendered()} rows in the document`)
  list.scrollTop = 44 * 2500
  await fireEvent.scroll(list)
  await waitFor(() => assert.match(list.querySelector('.graph-row').textContent, /Version 24\d\d/))
  assert.ok(rendered() < 40)
})

test('a failed read explains itself instead of drawing an empty graph', async (t) => {
  const ui = await mount(t)
  ui.fakeBridge(ui.window, { GetIdentityProof: async () => ({ settings: [] }), GetRepoGraph: async () => ({ rows: [], more: false, error: 'git log failed', problem: { code: 'git.timeout' } }) })
  ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'clean', ahead: 0, behind: 0, modified: 0, untracked: 0 }, repoDetail: null, detailLoading: false,
      actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo', credentialStatus: undefined, onFixCredential: () => {},
    },
  })
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'History' }))
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('.history .explanation')))
  assert.equal(ui.window.document.querySelector('.graph-row'), null)
  assert.doesNotMatch(ui.window.document.querySelector('.history').textContent, /no saved versions/)
})

// Finding You are here (#570): the jump control, its scroll target and the
// mark on the scroll track. jsdom has no layout, so the list reads as the
// 640 px a first paint assumes; its rows are 44 px tall.
const clean = { status: 'clean', ahead: 0, modified: 0, untracked: 0 }
const headAt = (index, count = 200) => commitRows(0, count, (n) => n === index ? { head: true, refs: [{ name: 'feature/old', current: true }] } : {})
const jumpControl = (list) => list.parentElement.querySelector('.here-jump')
const arrow = (button) => button.querySelector('.jump-arrow path').getAttribute('d').startsWith('M12 5') ? 'down' : 'up'

test('a far You are here gets a control that scrolls to it, flashes it, then offers Most recent (#570)', async (t) => {
  const ui = await history(t, () => ({ branch: 'feature/old', upstream: 'origin/feature/old', more: true, rows: headAt(120) }), clean)
  const { list, fireEvent, waitFor } = ui
  // Positive control: the row of You are here is not drawn yet.
  assert.equal(list.querySelector('.graph-row.head'), null)
  const control = await waitFor(() => { const found = jumpControl(list); assert.ok(found); return found })
  assert.equal(arrow(control), 'down')
  assert.match(control.textContent, /You are here/)
  assert.equal(control.querySelector('.jump-branch').textContent, 'feature/old')
  // The arrow says which way: no distance beside it.
  const noDistance = (button) => assert.doesNotMatch(button.textContent, /\d|versions?|further|·/)
  noDistance(control)
  // The mark sits at the row's place along the list (200 rows, the foot).
  const space = 200 * 44 + 48
  assert.equal(list.parentElement.querySelector('.here-mark').style.top, `${(120.5 * 44 / space) * 100}%`)

  // Without reduced motion the list glides there, centring the row.
  const glides = []
  list.scrollTo = (options) => { glides.push(options); list.scrollTop = options.top }
  await fireEvent.click(control)
  const centred = 120 * 44 + 22 - 320
  assert.deepEqual(glides, [{ top: centred, behavior: 'smooth' }])
  await waitFor(() => assert.ok(list.querySelector('.graph-row.head.flash')))
  // While the glide runs the control steps aside; it arrives, and the
  // control offers the most recent version.
  assert.equal(jumpControl(list), null)
  await fireEvent.scroll(list)
  const back = await waitFor(() => { const found = jumpControl(list); assert.match(found.textContent, /Most recent/); return found })
  assert.equal(arrow(back), 'up')

  // With reduced motion the list moves at once.
  const prior = Object.getOwnPropertyDescriptor(globalThis, 'matchMedia')
  globalThis.matchMedia = (query) => ({ media: query, matches: query.includes('reduce') })
  t.after(() => { if (prior) Object.defineProperty(globalThis, 'matchMedia', prior); else delete globalThis.matchMedia })
  await fireEvent.click(back)
  assert.equal(glides.length, 1, 'no glide with reduced motion')
  assert.equal(list.scrollTop, 0)
  // At the top, You are here is out of view again.
  await waitFor(() => assert.match(jumpControl(list).textContent, /You are here/))
  assert.equal(arrow(jumpControl(list)), 'down')
})

test('the control points up when You are here is above the view, and hides when both ends show (#570)', async (t) => {
  const ui = await history(t, () => ({ branch: 'main', upstream: 'origin/main', more: false, rows: headAt(1) }), clean)
  const { list, fireEvent, waitFor, screen } = ui
  // You are here and the top in view: no control.
  assert.ok(list.querySelector('.graph-row.head'))
  assert.equal(jumpControl(list), null)
  list.scrollTop = 44 * 100
  await fireEvent.scroll(list)
  const control = await waitFor(() => { const found = jumpControl(list); assert.ok(found); return found })
  assert.equal(arrow(control), 'up')
  assert.match(control.textContent, /You are here/)
  assert.doesNotMatch(control.textContent, /\d|versions?|·/)
  // Git terms names HEAD beside You are here, as the row's chip does.
  const terms = screen.getByRole('switch', { name: 'Git terms' })
  if (!terms.checked) await fireEvent.click(terms)
  await waitFor(() => assert.match(jumpControl(list).textContent, /HEAD/))
  await fireEvent.click(terms)
  await waitFor(() => assert.doesNotMatch(jumpControl(list).textContent, /HEAD/))
  // Scrolled one version short of it, the row shows and Most recent remains.
  list.scrollTop = 44 * 1
  await fireEvent.scroll(list)
  await waitFor(() => assert.match(jumpControl(list).textContent, /Most recent/))
  list.scrollTop = 0
  await fireEvent.scroll(list)
  await waitFor(() => assert.equal(jumpControl(list), null))
})

test('You are here in older history loads pages until it arrives, then scrolls to it (#570)', async (t) => {
  const ui = await history(t, ([, , skip]) => skip === 0
    ? { branch: 'feature/old', more: true, rows: commitRows(0, 200) }
    : { branch: 'feature/old', more: true, rows: commitRows(skip, 200, (n) => n === 330 ? { head: true } : {}) }, clean)
  const { list, fireEvent, waitFor, calls } = ui
  const control = await waitFor(() => { const found = jumpControl(list); assert.ok(found); return found })
  assert.equal(arrow(control), 'down')
  assert.match(control.textContent, /You are here/)
  assert.doesNotMatch(control.textContent, /further|\d|·/)
  // No mark while the row is not loaded.
  assert.equal(list.parentElement.querySelector('.here-mark'), null)
  await fireEvent.click(control)
  await waitFor(() => assert.ok(list.querySelector('.graph-row.head.flash')))
  assert.deepEqual(calls.map((c) => c[2]), [0, 200], 'one page more held You are here')
  assert.equal(list.scrollTop, 330 * 44 + 22 - 320)
  assert.ok(list.parentElement.querySelector('.here-mark'))
})

test('the control goes away when older history ends without You are here (#570)', async (t) => {
  const ui = await history(t, ([, , skip]) => skip === 0
    ? { branch: 'main', more: true, rows: commitRows(0, 200) }
    : { branch: 'main', more: false, rows: commitRows(skip, 50) }, clean)
  const { list, fireEvent, waitFor } = ui
  const control = await waitFor(() => { const found = jumpControl(list); assert.ok(found); return found })
  await fireEvent.click(control)
  await waitFor(() => assert.equal(jumpControl(list), null))
  assert.equal(list.scrollTop, 0)
})
