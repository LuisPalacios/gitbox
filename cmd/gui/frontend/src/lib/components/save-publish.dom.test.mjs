import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// Save version and Publish (#550): the History strip offers the next step
// itself, and the Changes tab holds the full form. Go decides what may run;
// these tests check what the window sends and how it explains a refusal.

const HEAD = 'a'.repeat(40)
const graphPage = () => ({
  branch: 'main', upstream: 'origin/main', more: false,
  rows: [{ col: 0, in: null, through: null, out: null, hash: HEAD, parents: null, subject: 'Fixture version', author: 'Fixture Person', time: 1700000000, head: true }],
})

const basePlan = (extra = {}) => ({
  branch: 'main', head: HEAD, upstream: 'origin/main', ahead: 0, behind: 0,
  name: 'Fixture Person', email: 'person@example.invalid', verified: true,
  files: [
    { path: 'src/app.go', kind: 'modified' },
    { path: 'notes/new.md', kind: 'untracked', untracked: true },
    { path: 'docs/b.md', origPath: 'docs/a.md', kind: 'renamed', staged: true },
  ],
  checks: ['branch', 'conflict', 'inProgress', 'partialStaging', 'identity', 'signing'].map((key) => ({ key, ok: true })),
  publishBlocked: 'nothingToPublish',
  ...extra,
})

async function clone(t, { state = {}, plan = () => basePlan(), responses = {}, tab = 'History', actions = {}, onPull } = {}) {
  const ui = await mount(t)
  const native = ui.fakeBridge(ui.window, {
    GetIdentityProof: async () => ({ settings: [] }),
    GetRepoGraph: async () => graphPage(),
    GetRepoDetail: async () => ({ branch: 'main', ahead: 0, behind: 0, incoming: [], changed: [], untracked: [] }),
    GetCommitPlan: async () => plan(),
    ...responses,
  })
  ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'dirty', path: '/fixture/team/repo', ahead: 0, behind: 0, modified: 2, untracked: 1, branch: 'main', ...state },
      repoDetail: { branch: 'main', ahead: 0, behind: 0, incoming: [], changed: [], untracked: [] }, detailLoading: false,
      actions, issueActions: {}, source: 'account-a', repo: 'team/repo',
      credentialStatus: undefined, onFixCredential: () => {}, variant: 'page', onPull,
    },
  })
  if (tab !== 'History') await ui.fireEvent.click(ui.screen.getByRole('button', { name: tab }))
  const calls = (name) => native.calls.filter((c) => c.name === name || (c.name === 'SessionCall' && c.args[1] === name))
  return { ...ui, native, calls }
}

const strip = (ui) => ui.window.document.querySelector('.history-panel')

test('the strip saves the picked files under the account identity, without new files by default (#550)', async (t) => {
  let commit
  const ui = await clone(t, {
    responses: { CommitChanges: async (...args) => { commit = args; return { hash: 'b'.repeat(40) } } },
  })
  const { screen, within, fireEvent, waitFor } = ui
  const panel = await waitFor(() => {
    const found = strip(ui)
    assert.ok(within(found).getByRole('button', { name: /Save version…/ }))
    return found
  })
  // Closed, the strip is one line: no form inside it yet.
  assert.equal(panel.querySelector('.drawer'), null)
  assert.equal(panel.querySelector('textarea'), null)
  await fireEvent.click(within(panel).getByRole('button', { name: /Save version…/ }))
  const form = await waitFor(() => {
    const found = panel.querySelector('.drawer section')
    assert.ok(found.querySelector('.files'))
    return found
  })
  // The form opens inside the strip, above the graph, which keeps the width.
  const graph = await waitFor(() => screen.getByRole('list', { name: 'Versions of this clone' }))
  assert.ok(panel.compareDocumentPosition(graph) & ui.window.Node.DOCUMENT_POSITION_FOLLOWING)
  assert.match(form.textContent, /Saved as\s*Fixture Person\s*<person@example.invalid>/)
  assert.match(form.textContent, /Account identity/)
  const boxes = within(form).getAllByRole('checkbox')
  assert.deepEqual(boxes.map((b) => b.checked), [true, false, true], 'tracked changes start picked, new files do not')
  assert.match(form.textContent, /was docs\/a.md/)
  assert.match(form.textContent, /2 of 3 picked/)

  // Save without a message: one calm sentence, no call.
  await fireEvent.click(within(form).getByRole('button', { name: /^Save version/ }))
  await waitFor(() => assert.match(form.textContent, /Write a short description/))
  assert.equal(commit, undefined)
  assert.ok(form.querySelector('.blocked .lock'), 'a refusal shows a lock')

  const message = within(form).getByRole('textbox')
  await fireEvent.input(message, { target: { value: 'Explain the fixture\n\nSecond line ñ' } })
  await fireEvent.keyDown(message, { key: 'Enter', ctrlKey: true })
  await waitFor(() => assert.ok(commit))
  assert.deepEqual(commit, ['account-a', 'team/repo', 'Explain the fixture\n\nSecond line ñ', ['src/app.go', 'docs/b.md'], HEAD])
  // A save reads the plan again.
  await waitFor(() => assert.ok(ui.calls('GetCommitPlan').length >= 2))
  await waitFor(() => assert.match(form.textContent, /Saved as version bbbbbbb/))
  assert.deepEqual(ui.native.unexpected, [])
})

test('a refused save explains itself with a lock and hands a hook failure to the terminal (#550)', async (t) => {
  let terminal = 0
  let answer = { blocked: 'changedSincePlan' }
  const ui = await clone(t, {
    tab: 'Changes',
    actions: { terminal: () => { terminal++ } },
    responses: { CommitChanges: async () => answer },
  })
  const { within, fireEvent, waitFor } = ui
  const form = await waitFor(() => {
    const found = ui.window.document.querySelector('.save-publish section[aria-label="Save a version"]')
    assert.ok(found)
    return found
  })
  // The full form lists the checks.
  assert.match(form.textContent, /On a branch/)
  assert.match(form.textContent, /Account identity confirmed/)
  await fireEvent.input(within(form).getByRole('textbox'), { target: { value: 'Fixture' } })
  const before = ui.calls('GetCommitPlan').length
  assert.ok(before >= 1)
  await fireEvent.click(within(form).getByRole('button', { name: /^Save version/ }))
  await waitFor(() => assert.match(form.textContent, /The clone changed since you opened this/))
  // The clone moved under the panel: it reads the plan again.
  await waitFor(() => assert.equal(ui.calls('GetCommitPlan').length, before + 1))

  answer = { error: 'commit: hook_rejected', problem: { code: 'git.hook_rejected' } }
  await fireEvent.click(within(form).getByRole('button', { name: /^Save version/ }))
  await waitFor(() => assert.match(form.textContent, /A Git hook refused it/))
  assert.doesNotMatch(form.textContent, /gbx-canary/)
  await fireEvent.click(within(form).getByRole('button', { name: 'Open terminal' }))
  assert.equal(terminal, 1)
})

test('a read-only host dims Save version and says why (#550)', async (t) => {
  const ui = await clone(t, { tab: 'Changes', plan: () => basePlan({ readOnly: true, blocked: 'readOnly', publishBlocked: 'readOnly', ahead: 1 }) })
  const { within, waitFor } = ui
  const box = await waitFor(() => {
    const found = ui.window.document.querySelector('.save-publish')
    assert.match(found.textContent, /This host is read-only: Gitbox shows its clones and saves nothing there/)
    return found
  })
  assert.equal(within(box).getByRole('button', { name: /^Save version/ }).disabled, true)
  assert.equal(within(box).getByRole('button', { name: /^Publish/ }).disabled, true)
  assert.match(box.textContent, /This host is read-only: Gitbox publishes nothing from it/)
})

test('Publish runs inline in the strip toward its cloud and only adds versions (#550)', async (t) => {
  let push
  const ui = await clone(t, {
    state: { status: 'ahead', ahead: 2, modified: 0, untracked: 0 },
    plan: () => basePlan({ files: [], ahead: 2, publishBlocked: '' }),
    responses: { PushBranch: async (...args) => { push = args; return { pushed: true, upstream: 'origin/main', ahead: 0, behind: 0 } } },
  })
  const { within, fireEvent, waitFor } = ui
  const panel = await waitFor(() => {
    const found = strip(ui)
    assert.equal(within(found).getByRole('button', { name: /^Publish/ }).disabled, false)
    return found
  })
  assert.match(panel.textContent, /2 versions are only in this clone, not on the server yet\./)
  assert.ok(panel.querySelector('.strip .ghost .cloud'), 'the ghost cloud sits in the strip')
  assert.match(panel.textContent, /to origin\/main/)
  await fireEvent.click(within(panel).getByRole('button', { name: /^Publish/ }))
  await waitFor(() => assert.ok(push))
  assert.deepEqual(push, ['account-a', 'team/repo', false])
  await waitFor(() => assert.match(panel.textContent, /Published to origin\/main/))
})

test('a first publish asks before it creates the branch on the server (#550)', async (t) => {
  const pushes = []
  const ui = await clone(t, {
    state: { status: 'no upstream', ahead: 0, modified: 0, untracked: 0 },
    plan: () => basePlan({ files: [], upstream: '', publishBlocked: 'needsUpstream' }),
    responses: { PushBranch: async (...args) => { pushes.push(args); return { pushed: true, upstream: 'origin/main', ahead: 0, behind: 0 } } },
  })
  const { within, fireEvent, waitFor } = ui
  const panel = await waitFor(() => {
    const found = strip(ui)
    assert.equal(within(found).getByRole('button', { name: /^Publish/ }).disabled, false)
    return found
  })
  await fireEvent.click(within(panel).getByRole('button', { name: /^Publish/ }))
  const confirm = await waitFor(() => within(panel).getByRole('group', { name: 'Create main on the server and publish it?' }))
  assert.match(confirm.textContent, /Gitbox creates origin\/main and follows it from now on/)
  assert.deepEqual(pushes, [], 'nothing runs before I confirm')
  await fireEvent.click(within(confirm).getByRole('button', { name: 'Create and publish' }))
  await waitFor(() => assert.deepEqual(pushes, [['account-a', 'team/repo', true]]))
})

test('a branch that moved on both sides gets a lock and the terminal, never a push (#550)', async (t) => {
  let terminal = 0
  let pulled = 0
  const ui = await clone(t, {
    tab: 'Changes',
    state: { status: 'diverged', ahead: 1, behind: 1, modified: 0, untracked: 0 },
    plan: () => basePlan({ files: [], ahead: 1, behind: 1, publishBlocked: 'diverged' }),
    actions: { terminal: () => { terminal++ } },
    onPull: () => { pulled++ },
  })
  const { within, fireEvent, waitFor } = ui
  const box = await waitFor(() => {
    const found = ui.window.document.querySelector('.save-publish')
    assert.match(found.textContent, /each have versions the other lacks/)
    return found
  })
  assert.equal(within(box).getByRole('button', { name: /^Publish/ }).disabled, true)
  assert.ok(box.querySelector('.blocked .lock'))
  await fireEvent.click(within(box).getByRole('button', { name: 'Open terminal' }))
  assert.equal(terminal, 1)
  assert.equal(pulled, 0)
  assert.equal(ui.calls('PushBranch').length, 0)
})

test('the strip brings in incoming versions with the row Pull, labelled and explained like it (#550, #569)', async (t) => {
  let pulled = 0
  const ui = await clone(t, {
    state: { status: 'behind', ahead: 0, behind: 3, modified: 0, untracked: 0 },
    onPull: () => { pulled++ },
  })
  const { within, fireEvent, waitFor } = ui
  const button = await waitFor(() => within(strip(ui)).getByRole('button', { name: 'Pull' }))
  assert.match(strip(ui).textContent, /3 new versions on the server\./)
  assert.equal(button.querySelector('.git-term'), null, 'no Git term tag beside it')
  const help = ui.window.document.getElementById(button.getAttribute('aria-describedby'))
  assert.match(help.textContent, /fast-forward/)
  assert.equal(help.querySelector('.gitbox-hint-code').textContent, 'git pull --ff-only')
  await fireEvent.click(button)
  assert.equal(pulled, 1)
  assert.equal(ui.calls('GetCommitPlan').length, 0, 'bringing in needs no plan')
})

test('the Changes tab offers the row Pull in place of Publish when only the server moved (#569)', async (t) => {
  let pulled = 0
  const ui = await clone(t, {
    tab: 'Changes',
    state: { status: 'behind', ahead: 0, behind: 3, modified: 0, untracked: 0 },
    plan: () => basePlan({ files: [], ahead: 0, behind: 3 }),
    onPull: () => { pulled++ },
  })
  const { within, fireEvent, waitFor } = ui
  const box = await waitFor(() => {
    const found = ui.window.document.querySelector('.save-publish .publish')
    assert.ok(found)
    return found
  })
  const button = within(box).getByRole('button', { name: 'Pull' })
  assert.equal(within(box).queryByRole('button', { name: /^Publish/ }), null)
  assert.match(box.textContent, /New versions on the server: 3\. Bring them in first\./)
  assert.equal(button.querySelector('.git-term'), null)
  const help = ui.window.document.getElementById(button.getAttribute('aria-describedby'))
  assert.equal(help.querySelector('.gitbox-hint-code').textContent, 'git pull --ff-only')
  await fireEvent.click(button)
  assert.equal(pulled, 1)
  assert.equal(ui.calls('PushBranch').length, 0)
})
