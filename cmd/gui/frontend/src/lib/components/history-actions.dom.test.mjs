import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The History graph's menu (#549): a branch label or a version opens the
// actions Go lists for it, an unavailable one says why, and a switch shows
// what it did with the way back.

const hash = (n) => n.toString(16).padStart(7, '0') + 'a'.repeat(33)
const edge = (lane, extra = {}) => ({ lane, ...extra })

const page = (branch = 'main') => ({
  branch, upstream: 'origin/main', more: false,
  rows: [0, 1, 2].map((n) => ({
    col: 0, in: n === 0 ? null : [edge(0, { main: true })], through: null, out: [edge(0, { main: true })], main: true,
    hash: hash(n + 1), parents: [hash(n + 2)], subject: `Version ${n}`, author: n === 2 ? 'Other Person' : 'Fixture Person', time: 1700000000 - n * 60,
    ...(n === 0 ? { head: true, refs: [{ name: branch, current: true, default: branch === 'main' }] } : {}),
    ...(n === 1 ? { refs: [{ name: 'origin/main', remote: true, upstream: true, default: true }, { name: 'topic' }] } : {}),
  })),
})

const action = (fields = {}) => ({ id: 'switch', method: 'SwitchBranch', mutating: true, available: true, ...fields })

// graph renders the History tab with menus answered by menus(kind, name).
async function graph(t, menus, more = {}) {
  const ui = await mount(t)
  const calls = { menu: [], switch: [], graph: 0 }
  ui.fakeBridge(ui.window, {
    GetIdentityProof: async () => ({ settings: [] }),
    GetRepoGraph: async () => {
      calls.graph++
      const p = page(calls.switch.at(-1)?.[2] ?? 'main')
      if (calls.dropTopic) p.rows[1].refs = p.rows[1].refs.filter((r) => r.name !== 'topic')
      return p
    },
    GetGraphActions: async (...args) => { calls.menu.push(args); return { actions: menus(args[2], args[3]) } },
    ...more,
  })
  const view = ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'clean', path: '/fixture/team/repo', ahead: 0, behind: 0, modified: 0, untracked: 0, branch: 'main' },
      repoDetail: null, detailLoading: false, actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo',
      credentialStatus: undefined, onFixCredential: () => {}, variant: 'page',
    },
  })
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: 'History' }))
  await ui.waitFor(() => assert.ok(ui.window.document.querySelector('.pill[data-branch="topic"]')))
  const pill = (name) => ui.window.document.querySelector(`[data-branch="${name}"]`)
  const menu = (name) => ui.waitFor(() => {
    const found = ui.screen.getByRole('menu', { name })
    assert.ok(found.querySelector('[role="menuitem"]'), 'the menu has its entries')
    return found
  })
  return { ...ui, calls, pill, menu, view }
}

test('the default branch and its copy on origin turn blue only while I am on another branch', async (t) => {
  const elsewhere = () => {
    const p = page('feature')
    p.rows[0].refs = [{ name: 'feature', current: true }]
    p.rows[1].refs = [{ name: 'main', default: true }, { name: 'origin/main', remote: true, default: true }, { name: 'topic' }]
    return p
  }
  const ui = await graph(t, () => [], { GetRepoGraph: async () => elsewhere() })
  const main = ui.pill('main')
  assert.ok(main.classList.contains('pill') && main.classList.contains('home-branch') && main.querySelector('svg.home'))
  assert.match(main.getAttribute('style'), /--home-bg: #[0-9a-f]{6}(33)?; --home-fg: #[0-9a-f]{6}/)
  const copy = ui.pill('origin/main')
  assert.ok(copy.classList.contains('home-copy') && !copy.classList.contains('home-branch'), 'its copy on origin takes the lighter blue')
  assert.match(copy.getAttribute('style'), /--copy-bg: #[0-9a-f]{6}; --copy-fg: #[0-9a-f]{6}/)
  const topic = ui.pill('topic')
  assert.ok(!topic.classList.contains('home-branch') && !topic.classList.contains('home-copy'), 'another branch keeps its grey pill')
  assert.equal(topic.getAttribute('style'), null)
  assert.ok(!ui.pill('feature').classList.contains('home-branch'), 'the current branch stays in You are here')
})

test('a branch label, a remote label and a version each open their own menu (#549)', async (t) => {
  const ui = await graph(t, (kind, name) => kind === 'commit'
    ? [action({ available: false, reason: 'notBranch' })]
    : kind === 'remote' ? [action({ target: name.replace('origin/', ''), creates: true })] : [action({ target: name })])
  const { fireEvent, within, window } = ui

  await fireEvent.click(ui.pill('topic'))
  let menu = await ui.menu('Actions for topic')
  let item = within(menu).getByRole('menuitem')
  assert.match(item.textContent, /Switch to this branch\s*switch/)
  assert.equal(item.getAttribute('aria-disabled'), null)
  assert.deepEqual(ui.calls.menu.at(-1), ['account-a', 'team/repo', 'local', 'topic', ''])

  // A second label replaces the menu and asks Go about its own node.
  await fireEvent.contextMenu(ui.pill('origin/main'))
  menu = await ui.menu('Actions for origin/main')
  item = within(menu).getByRole('menuitem')
  assert.match(item.textContent, /switch --track/)
  assert.match(item.textContent, /Makes a local branch main that follows origin\/main\./)
  assert.deepEqual(ui.calls.menu.at(-1), ['account-a', 'team/repo', 'remote', 'origin/main', ''])
  assert.equal(window.document.querySelectorAll('[role="menu"]').length, 1)

  const row = within(ui.screen.getByRole('list', { name: 'Versions of this clone' })).getAllByRole('listitem')[2]
  await fireEvent.contextMenu(row)
  menu = await ui.menu('Actions for this version')
  item = within(menu).getByRole('menuitem')
  assert.match(item.textContent, /Switch to this version/)
  assert.match(item.textContent, /Pick a branch label to switch/)
  assert.equal(item.getAttribute('aria-disabled'), 'true')
  assert.ok(item.querySelector('svg.lock'))
  assert.deepEqual(ui.calls.menu.at(-1), ['account-a', 'team/repo', 'commit', '', hash(3)])

  await fireEvent.keyDown(item, { key: 'Escape' })
  assert.equal(ui.screen.queryByRole('menu'), null)
})

test('You are here carries the current branch, the house marks the default and its copy takes a softer tone (#549)', async (t) => {
  const ui = await graph(t, () => [])
  const head = ui.window.document.querySelector('.graph-row.head')
  const main = ui.pill('main')
  // The current branch lives inside You are here: no separate pill.
  assert.ok(main.classList.contains('here') && head.contains(main), 'main is in the You are here chip')
  assert.match(main.textContent, /You are here(\s*HEAD)?\s*·\s*main/)
  assert.ok(main.classList.contains('default') && main.querySelector('svg.home'), 'the house marks the default branch')
  assert.equal(head.querySelectorAll('.pill[data-branch="main"]').length, 0)
  assert.ok(!ui.pill('topic').classList.contains('default') && !ui.pill('topic').querySelector('svg.home'))
  assert.match(main.getAttribute('style'), /--chip-bg: #[0-9a-f]{6}; --chip-fg: .+; --chip-border: #[0-9a-f]{6}/)
  assert.match(head.getAttribute('style'), /--here-band: #[0-9a-f]{6}1f/)
  // The current branch's copy on the server takes a softer tone of You are here.
  const upstream = ui.pill('origin/main')
  assert.ok(upstream.classList.contains('upstream'))
  assert.ok(!upstream.classList.contains('home-copy'), 'as my upstream it keeps the green tone')
  assert.match(upstream.getAttribute('style'), /--up-bg: #[0-9a-f]{6}(33)?; --up-fg: #[0-9a-f]{6}/)
  assert.ok(!ui.pill('topic').classList.contains('upstream'))
  // The chip still opens the branch's menu.
  await ui.fireEvent.click(main)
  await ui.screen.findByRole('menu')
  assert.deepEqual(ui.calls.menu.at(-1).slice(2, 4), ['local', 'main'])
})

test('a refresh reads the graph again even when the status stays the same (#549)', async (t) => {
  const ui = await graph(t, () => [])
  assert.ok(ui.pill('topic'), 'positive control: topic shows before the refresh')
  const reads = ui.calls.graph
  // A branch deleted in a terminal changes no status; the refreshed details do arrive.
  ui.calls.dropTopic = true
  const fresh = { branch: 'main', ahead: 0, behind: 0 }
  await ui.view.rerender({ repoDetail: fresh })
  await ui.waitFor(() => assert.equal(ui.pill('topic'), null))
  assert.equal(ui.calls.graph, reads + 1)
  assert.equal(ui.window.document.querySelector('.history-note'), null, 'no loading note while it refreshes')
  // The same details again read nothing.
  await ui.view.rerender({ repoDetail: fresh })
  assert.equal(ui.calls.graph, reads + 1)
})

test('a change of author draws a line, and the same author again dims the name (#549)', async (t) => {
  const ui = await graph(t, () => [])
  const rows = [...ui.window.document.querySelectorAll('.graph-row')]
  // Positive control: the fixture has three commits, the last by someone else.
  assert.deepEqual(rows.map((r) => r.querySelector('.author').textContent), ['Fixture Person', 'Fixture Person', 'Other Person'])
  assert.deepEqual(rows.map((r) => r.classList.contains('author-start')), [false, false, true])
  assert.deepEqual(rows.map((r) => r.classList.contains('author-repeat')), [false, true, false])
  assert.match(rows[2].getAttribute('style'), /--author-line: #[0-9a-f]{6}59/)
})

test('a locked entry says why in one sentence and never runs (#549)', async (t) => {
  let answer = action({ available: false, reason: 'dirty', count: 3, target: 'topic' })
  const ui = await graph(t, () => [answer], { SwitchBranch: async () => { throw new Error('a locked entry ran') } })
  const { fireEvent, within } = ui

  await fireEvent.click(ui.pill('topic'))
  let item = within(await ui.menu('Actions for topic')).getByRole('menuitem')
  assert.match(item.textContent, /Save your 3 changes first\./)
  await fireEvent.click(item)
  assert.ok(ui.screen.getByRole('menu', { name: 'Actions for topic' }), 'a locked entry keeps the menu open')

  answer = action({ available: false, reason: 'worktree', worktree: '/work/other-folder', target: 'topic' })
  await fireEvent.keyDown(item, { key: 'Escape' })
  await fireEvent.click(ui.pill('topic'))
  item = within(await ui.menu('Actions for topic')).getByRole('menuitem')
  assert.match(item.textContent, /Another folder of this clone has this branch: \/work\/other-folder\./)
  assert.equal(item.querySelector('.item-reason').getAttribute('title'), '/work/other-folder')

  // A read-only host lists the switch, locked.
  answer = action({ available: false, reason: 'readOnly' })
  await fireEvent.keyDown(item, { key: 'Escape' })
  await fireEvent.click(ui.pill('topic'))
  item = within(await ui.menu('Actions for topic')).getByRole('menuitem')
  assert.match(item.textContent, /This host is read-only: nothing changes here\./)
  await fireEvent.click(item)
  assert.equal(ui.calls.switch.length, 0)
})

test('a test-only action joins the menu without changes to the menu or the graph (#549)', async (t) => {
  const ui = await graph(t, () => [action({ target: 'topic' }), { id: 'test-only', method: 'GetRepoGraph', mutating: false, available: true }])
  const ran = []
  ui.registerGraphAction({
    id: 'test-only', call: 'getRepoGraph',
    label: (node) => `Look at ${node.name}`, gitTerm: () => 'log',
    run: async (ctx) => { ran.push(ctx.node.name); return { done: { text: 'Looked.' } } },
  })
  await ui.fireEvent.click(ui.pill('topic'))
  const items = ui.within(await ui.menu('Actions for topic')).getAllByRole('menuitem')
  assert.deepEqual(items.map((item) => item.dataset.action), ['switch', 'test-only'])
  await ui.fireEvent.click(items[1])
  await ui.waitFor(() => assert.deepEqual(last(ui)?.lines, ['Looked.']))
  assert.deepEqual(ran, ['topic'])
})

// The result of an action goes to the session's status bar as a notice,
// never as a toast over the graph.
const last = (ui) => ui.get(ui.defaultBundle.notices).at(-1)

test('a switch reports the files it changed in the status bar, with Go back (#549)', async (t) => {
  let ui
  const switchBranch = async (...args) => {
    ui.calls.switch.push(args)
    return args[2] === 'topic'
      ? { ok: true, branch: 'topic', previous: 'main', files: 12 }
      : { ok: true, branch: 'main', previous: 'topic', files: 12 }
  }
  ui = await graph(t, (_kind, name) => [action({ target: name })], { SwitchBranch: switchBranch })
  const { fireEvent, within, screen, waitFor, window } = ui
  const before = ui.calls.graph

  await fireEvent.click(ui.pill('topic'))
  await fireEvent.click(within(await ui.menu('Actions for topic')).getByRole('menuitem'))
  assert.equal(screen.queryByRole('menu'), null, 'the menu closes at once')
  const notice = await waitFor(() => {
    const found = last(ui)
    assert.equal(found?.kind, 'success')
    return found
  })
  assert.equal(notice.title, 'team/repo')
  assert.deepEqual(notice.lines, ['Switched to topic. Files changed in the folder: 12.'])
  assert.equal(notice.action.label, 'Go back')
  assert.equal(window.document.querySelector('.action-toast'), null, 'no toast floats over the graph')
  assert.deepEqual(ui.calls.switch[0], ['account-a', 'team/repo', 'topic', false])
  await waitFor(() => assert.ok(ui.calls.graph > before, 'the graph reloads after the switch'))

  notice.action.run()
  await waitFor(() => assert.deepEqual(last(ui)?.lines, ['Switched to main. Files changed in the folder: 12.']))
  assert.deepEqual(ui.calls.switch[1], ['account-a', 'team/repo', 'main', false])
})

test('a refused switch explains itself in the status bar, without Go back (#549)', async (t) => {
  const ui = await graph(t, (_kind, name) => [action({ target: name })], {
    SwitchBranch: async () => ({ ok: false, files: 0, blocked: 'dirty', count: 1 }),
  })
  await ui.fireEvent.click(ui.pill('topic'))
  await ui.fireEvent.click(ui.within(await ui.menu('Actions for topic')).getByRole('menuitem'))
  const notice = await ui.waitFor(() => {
    const found = last(ui)
    assert.equal(found?.kind, 'warning')
    return found
  })
  assert.equal(notice.title, 'team/repo')
  assert.match(notice.lines[0], /Save your 1 change first\./)
  assert.equal(notice.action, undefined)
})
