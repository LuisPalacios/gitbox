import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFile } from 'node:fs/promises'
import { mount } from '../testing/mount.mjs'

const source = 'fixture'
const account = 'demo'
const target = 'example/actionable'
const saved = 'example/saved'
const row = { source, repo: target }
const fixtureToken = 'test-only-token'

function status(repo, state) {
  return {
    source, repo, state, account, path: `/fixture/${repo}`, ahead: 0,
    behind: state === 'behind' ? 2 : 0, modified: 0, untracked: 0, conflicts: 0,
  }
}

// extra adds the bridge answers a test needs (#476).
async function dashboard(t, global = {}, extra = {}) {
  const ui = await mount(t)
  const { App, render, fakeBridge, waitFor, window } = ui
  let rows = [status(target, 'behind'), status(saved, 'clean')]
  let revision = 1
  const snapshot = () => ({
    eventWatermark: revision === 1 ? 10 : 19,
    config: {
      version: 5, revision,
      global: { roots: ['/fixture'], language: 'en', collapsed: { view: 'attention' }, ...global },
      accounts: { [account]: {
        provider: 'github', url: 'https://example.invalid', username: 'demo',
        name: 'Demo User', email: 'demo@example.invalid', default_credential_type: 'token',
      } },
      sources: { [source]: {
        account, repos: Object.fromEntries(rows.map(({ repo }) => [repo, {}])),
        repoOrder: rows.map(({ repo }) => repo),
      } },
      ...extra.config,
    },
    nesting: {}, credentialFindings: [], configPath: '/fixture/config.json',
    appVersion: 'test', os: 'darwin', serverOS: 'darwin',
  })
  const initial = Promise.withResolvers()
  const reloadStatuses = Promise.withResolvers()
  let stored = Promise.withResolvers()
  let tokenStored = false
  const completed = started => native.calls.find(call => call.name === started)
  const native = fakeBridge(window, {
    MarkStartup: async () => {},
    GetWindowMode: async () => 'main',
    CheckUpdateRecovery: async () => '',
    GetConfigLoadError: async () => '',
    IsFirstRun: async () => false,
    GetStartupSnapshot: async () => revision === 1 ? initial.promise : snapshot(),
    BeginStatus: async () => {},
    RunTask: async task => {
      assert.equal(task, 'fetch-all')
      emit('fetch:allstart', 12, '8', null)
      emit('fetch:alldone', 13, '8', {})
      return 'started'
    },
    CheckGlobalIdentity: async () => ({ hasName: false, hasEmail: false }),
    IsGlobalGCMConfigNeeded: async () => false,
    GetCheckGlobalGitignore: async () => false,
    GetAutostart: async () => false,
    GetPRSettings: async () => ({ enabled: false, includeDrafts: false }),
    Reconcile: async () => ({ adopted: 0, relinked: 0 }),
    RepoNesting: async () => ({}),
    SetCollapsed: async () => {},
    SetShowPullPlan: async () => {},
    ListRemotes: async () => ({ remotes: [], remoteEditors: [] }),
    PreviewPullAll: async () => ({
      planID: 'fixture-plan', configRevision: revision, stale: false,
      willClone: [], willUpdate: [{ ...row, behind: 1 }],
      skipped: [{ source, repo: saved, reason: 'dirty' }], offline: [], repairsPending: [],
    }),
    PullAll: async () => {},
    StopTrackingRepo: async (givenSource, repo) => {
      assert.equal(givenSource, source)
      rows = rows.filter(item => item.repo !== repo)
      revision++
    },
    ReloadConfig: async () => snapshot().config,
    GetAllStatus: async () => revision === 1 ? rows : reloadStatuses.promise,
    GetRepoDetail: async () => ({ branch: 'fixture-branch', changed: [], untracked: [], incoming: [] }),
    GetIdentityProof: async () => ({ git: {} }),
    GetRepoGraph: async () => ({ branch: 'fixture-branch', more: false, rows: [{ col: 0, in: null, through: null, out: null, hash: 'c'.repeat(40), parents: null, subject: 'Fixture version', author: 'Fixture Person', time: 1700000000, head: true }] }),
    // The Changes tab reads what Save version and Publish start from (#550).
    GetCommitPlan: async () => ({ branch: 'fixture-branch', head: 'c'.repeat(40), ahead: 0, behind: 0, name: 'Fixture Person', email: 'person@example.invalid', verified: true, files: [], checks: [], publishBlocked: 'nothingToPublish' }),
    CredentialVerify: async () => tokenStored
      ? { primary: 'ok', pat: 'none', status: 'ok' }
      : { primary: 'none', pat: 'none', status: 'none' },
    DoctorPrecheck: async () => ({ ok: true }),
    ChangeCredentialType: async () => {},
    GetTokenGuide: async () => ({ creationURL: 'https://example.invalid/token' }),
    CredentialStoreToken: async () => {
      const result = await stored.promise
      tokenStored = result.ok
      return result
    },
    ...extra.responses,
  })
  function emit(name, sequence, operationID, payload, configRevision = revision) {
    native.emit(name, { schema: 1, sequence, operationID, configRevision, payload })
  }
  const app = render(App)
  await waitFor(() => assert.ok(completed('GetStartupSnapshot')))
  const releaseSnapshot = () => initial.resolve(snapshot())
  const releaseReloadStatuses = () => reloadStatuses.resolve(rows)
  function replyToStore(result) {
    stored.resolve(result)
    stored = Promise.withResolvers()
  }
  async function hydrate(beforeStatuses = () => {}) {
    releaseSnapshot()
    await waitFor(() => assert.ok(completed('BeginStatus')))
    beforeStatuses()
    const [passID] = completed('BeginStatus').args
    emit('status:batch', 11, '7', { passID, revision, items: rows, done: true })
    await waitFor(() => {
      assert.ok(completed('Reconcile'))
      assert.ok(native.calls.some(call => call.name === 'CheckUpdateRecovery' && call.args[0]))
    })
  }
  const finish = async () => {
    await app.unmount()
    assert.deepEqual(native.activeEvents(), [])
    const count = native.calls.length
    window.dispatchEvent(new window.Event('blur'))
    window.dispatchEvent(new window.Event('focus'))
    await ui.tick()
    assert.equal(native.calls.length, count, 'unmounted dashboard should not respond to window focus')
    assert.deepEqual(native.unexpected, [])
  }
  return { ...ui, native, emit, hydrate, finish, completed, replyToStore, releaseSnapshot, releaseReloadStatuses }
}

test('Needs attention hydrates without replaying an older clone completion', async t => {
  const { emit, hydrate, screen, within, waitFor, get, repoStates, finish } = await dashboard(t)
  // Give the completion a valid matching start. Without the snapshot watermark,
  // the queued pair would set the seeded row to error before the first scan.
  emit('clone:done', 9, '4', { ...row, error: 'stale clone failed' })
  emit('clone:start', 8, '4', row)
  await hydrate(() => assert.equal(get(repoStates)[`${source}/${target}`].status, 'unknown'))
  const main = within(screen.getByRole('main'))
  assert.ok(main.getByRole('heading', { name: 'Needs attention' }))
  assert.ok(main.getByText(target))
  assert.equal(main.queryByText(saved), null)
  assert.match(main.getByText(/Behind · ready to pull/).textContent, /· 1$/)

  // The same route accepts a fresh completion, then removes the row when the
  // host reports it healthy.
  emit('clone:start', 14, '9', row)
  emit('clone:done', 15, '9', { ...row, error: 'fresh clone failed' })
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${target}`].error, 'fresh clone failed'))
  assert.equal(main.queryByText(/Behind · ready to pull/), null)
  assert.match(main.getByText('Needs attention', { selector: '.group-h' }).textContent, /· 1$/)
  emit('status:updated', 16, '10', [status(target, 'clean'), status(saved, 'clean')])
  assert.ok(await main.findByText('Nothing needs you'))
  assert.equal(main.queryByText(target), null)
  await finish()
})

// A clone on a detached HEAD reports no upstream and never a default branch.
// Its row settles on a final status in Local work instead of checking (#528).
test('a clone on a detached HEAD leaves Checking and groups as local work (#528)', async t => {
  const { emit, hydrate, screen, within, waitFor, finish } = await dashboard(t)
  await hydrate()
  const main = within(screen.getByRole('main'))
  emit('status:updated', 16, '10', [{ ...status(target, 'no upstream'), branch: '(detached)', head: '1a2b3c4' }, status(saved, 'clean')])
  // Its status segment names the version by its short commit id (#569).
  await waitFor(() => assert.ok(main.getByText('1a2b3c4', { selector: '.seg-branch' })))
  assert.equal(main.queryByText('Checking…'), null)
  assert.match(main.getByText('Local work', { selector: '.group-h' }).textContent, /· 1$/)
  await finish()
})

test('a clone paused for safety explains the setting, where it lives and how to fix it (#344)', async t => {
  const { emit, hydrate, screen, within, fireEvent, window, finish } = await dashboard(t)
  await hydrate()
  const main = within(screen.getByRole('main'))
  emit('fetch:allstart', 30, '20', null)
  emit('fetch:done', 31, '21', {
    ...row, error: 'git config: unsafe_config (core.hooksPath)', code: 'git.unsafe_config',
    unsafeConfig: { setting: 'core.hooksPath', scope: 'local' },
  })
  emit('fetch:done', 32, '22', { source, repo: saved, error: 'fixture fetch failed' })
  emit('fetch:alldone', 33, '20', { error: '2 repository fetches failed' })
  assert.ok(await main.findByText('Gitbox paused this clone for safety'))
  assert.ok(main.getByText(/^The clone’s own config \(\.git\/config\) sets core\.hooksPath to a folder outside the clone/))
  assert.ok(main.getByText(/^Gitbox changed nothing\./))
  assert.equal(main.getByText(/--show-origin/).textContent, [
    'git -C "/fixture/example/actionable" config --show-origin --show-scope --get-all core.hooksPath',
    'git -C "/fixture/example/actionable" config --local --unset core.hooksPath',
  ].join('\n'))
  assert.ok(main.getByRole('button', { name: 'Copy commands' }))
  const notice = (await screen.findByText(/^Fetch finished/)).closest('.notice')
  const footer = notice.closest('footer.status-footer')
  const second = () => within(footer.querySelectorAll(':scope > .status-line')[1])
  const details = within(footer).getByRole('button', { name: 'Details' })
  details.focus()
  await fireEvent.click(details)
  assert.equal(window.document.activeElement, second().getByRole('button', { name: 'Back' }))
  assert.ok(second().getByText(/0 clones fetched/))
  await fireEvent.click(second().getByRole('button', { name: 'Next' }))
  assert.ok(second().getByText(/^1 skipped for safety: core\.hooksPath in its own Git config needs review\. Open it to see how to fix it/))
  await fireEvent.click(second().getByRole('button', { name: 'Next' }))
  assert.ok(second().getByText(/fixture fetch failed/))
  await fireEvent.click(second().getByRole('button', { name: 'Back' }))
  assert.ok(footer.querySelector('[data-status-summary]'), 'back restores the summary')
  assert.equal(window.document.activeElement, details, 'back restores keyboard focus')
  assert.ok(within(footer).getByText(/^Fetch finished/))
  assert.equal(screen.queryByText(/unsafe_config/), null)
  await finish()
})

test('a network failure takes priority over fetch progress and queues it for review', async t => {
  const { emit, hydrate, screen, within, fireEvent, waitFor, native, window, finish } = await dashboard(t)
  await hydrate()
  await waitFor(() => assert.equal(screen.getByTitle('Fetch all').disabled, false))
  const main = screen.getByRole('main')
  const body = main.closest('.body')
  const footer = window.document.querySelector('footer.status-footer')
  const lines = () => [...footer.querySelectorAll(':scope > .status-line')]
  const summary = () => footer.querySelector('[data-status-summary]')
  assert.ok(body.compareDocumentPosition(footer) & window.Node.DOCUMENT_POSITION_FOLLOWING)
  assert.equal(lines().length, 2)
  assert.match(summary().textContent, /up to date/)
  emit('network:state', 14, '9', { offline: true, hosts: ['example.invalid'] })
  const banner = (await screen.findByText(/^No connection/)).closest('.offline-banner')
  assert.equal(banner.closest('.status-line'), lines()[0])
  assert.match(banner.textContent, /example\.invalid/)
  assert.equal(screen.getByRole('main'), main, 'the view is still mounted')

  await fireEvent.click(within(banner).getByRole('button', { name: 'Retry' }))
  assert.equal(native.calls.filter(call => call.name === 'RunTask' && call.args[0] === 'fetch-all').length, 2)
  emit('fetch:allstart', 15, '10', null)
  const queued = await within(footer).findByRole('button', { name: /\+1 notice/ })
  assert.equal(footer.querySelector('.activity'), null, 'progress does not displace the actionable failure')
  assert.equal(summary().closest('.status-line'), lines()[1])

  await fireEvent.click(queued)
  assert.equal(footer.querySelector('.activity').closest('.status-line'), lines()[1])
  assert.equal(footer.querySelector('.offline-banner').closest('.status-line'), lines()[0])
  assert.equal(summary(), null, 'reviewing the queue temporarily replaces the summary')
  await fireEvent.click(within(lines()[1]).getByRole('button', { name: 'Back' }))
  assert.equal(summary().closest('.status-line'), lines()[1])
  await waitFor(() => assert.equal(window.document.activeElement, queued, 'Back returns focus to the queue'))

  emit('network:state', 16, '11', { offline: false, hosts: [] })
  await waitFor(() => assert.equal(footer.querySelector('.activity')?.closest('.status-line'), lines()[0]))
  assert.equal(footer.querySelector('.offline-banner'), null)
  assert.equal(within(footer).queryByRole('button', { name: /\+1 notice/ }), null)
  emit('fetch:done', 17, '12', row)
  emit('fetch:alldone', 18, '10', {})
  assert.equal((await within(footer).findByText(/^Fetch finished/)).closest('.status-line'), lines()[0])
  assert.equal(summary().closest('.status-line'), lines()[1])
  assert.equal(lines().length, 2)
  assert.equal(screen.getByRole('main').closest('.body'), body)
  await finish()
})

test('a second urgent message borrows the summary line until it is dismissed', async t => {
  const { defaultBundle, emit, hydrate, screen, within, fireEvent, waitFor, window, finish } = await dashboard(t)
  await hydrate()
  await waitFor(() => assert.equal(screen.getByTitle('Fetch all').disabled, false))
  const footer = window.document.querySelector('footer.status-footer')
  const first = () => within(footer.querySelector('[data-status-position="primary"]'))
  const second = () => within(footer.querySelector('[data-status-position="secondary"]'))
  emit('network:state', 14, '9', { offline: true, hosts: ['example.invalid'] })
  await first().findByText(/^No connection/)
  defaultBundle.pushNotice('error', 'Pull failed', ['Authentication failed'])
  await waitFor(() => assert.ok(second().getByText(/^Pull failed/)))
  assert.equal(footer.querySelector('[data-status-summary]'), null)
  assert.ok(first().getByRole('button', { name: 'Retry' }))
  await fireEvent.click(second().getByRole('button', { name: 'Dismiss' }))
  assert.match(footer.querySelector('[data-status-summary]').textContent, /up to date/)
  assert.ok(first().getByText(/^No connection/))
  assert.equal(footer.querySelectorAll('.status-line').length, 2)
  await finish()
})

test('a pull completion cannot restore a row after Stop showing this project', async t => {
  const { emit, hydrate, screen, within, fireEvent, waitFor, get, repoStates, finish, completed, releaseReloadStatuses, tick } = await dashboard(t)
  await hydrate()
  await fireEvent.click(screen.getByTitle('Delete mode'))
  const main = within(screen.getByRole('main'))
  await fireEvent.click(main.getByRole('button', { name: 'Stop showing example/actionable' }))
  const dialog = within(screen.getByRole('dialog'))
  // Mark the operation in flight while the project still exists.
  emit('pull:start', 14, '9', row)
  await waitFor(() => assert.equal(get(repoStates)[`${source}/${target}`].status, 'syncing'))
  await fireEvent.click(dialog.getByRole('button', { name: 'Stop showing this project' }))
  await waitFor(() => {
    assert.deepEqual(completed('StopTrackingRepo')?.args, [source, target])
    assert.equal(main.queryByText(target), null)
    assert.ok(completed('GetAllStatus'))
  })

  // The new config is authoritative while the previous row is still cached.
  // Give the completion a sequence and revision admissible to the router so
  // the configured-repo check, rather than the event watermark, must reject it.
  assert.equal(get(repoStates)[`${source}/${target}`].status, 'syncing')
  emit('pull:done', 20, '9', { ...row, behindBefore: 2 })
  emit('status:one', 21, '9', status(target, 'dirty'))
  await tick()
  assert.equal(get(repoStates)[`${source}/${target}`].status, 'syncing')
  releaseReloadStatuses()
  await waitFor(() => {
    assert.ok(main.getByText('Nothing needs you'))
    assert.equal(get(repoStates)[`${source}/${target}`], undefined)
  })
  assert.equal(main.queryByText(target), null)
  await finish()
})

test('CredentialModal erases the token before closing and restores focus', async t => {
  const { hydrate, screen, within, fireEvent, waitFor, window, replyToStore, completed, native, finish } = await dashboard(t)
  await hydrate()
  await fireEvent.click(screen.getByRole('button', { name: /All repos/ }))
  const invoker = screen.getByRole('button', { name: 'Account actions' })
  invoker.focus()
  await fireEvent.click(invoker)
  const change = screen.getByText('Change credential…')
  change.focus()
  await fireEvent.click(change)
  const modal = screen.getByRole('dialog', { name: 'Change credential — demo' })
  const dialog = within(modal)
  await waitFor(() => assert.equal(window.document.activeElement, modal))
  await fireEvent.click(dialog.getByRole('button', { name: 'Setup' }))
  const input = await dialog.findByLabelText('Token', { selector: 'input' })
  await fireEvent.input(input, { target: { value: fixtureToken } })
  await fireEvent.click(dialog.getByRole('button', { name: 'Store token' }))
  assert.deepEqual(completed('CredentialStoreToken')?.args, [account, fixtureToken])
  assert.equal(input.value, fixtureToken, 'wait for a successful store before clearing')
  replyToStore({ ok: false, message: 'Storage unavailable' })
  assert.ok(await dialog.findByText('Storage unavailable'))
  assert.equal(input.value, fixtureToken)
  assert.equal(input.closest('[hidden]'), null)
  const retry = dialog.getByRole('button', { name: 'Store token' })
  assert.equal(retry.disabled, false)
  await fireEvent.input(input, { target: { value: 'corrected-test-token' } })
  await fireEvent.click(retry)
  assert.deepEqual(native.calls.filter(call => call.name === 'CredentialStoreToken').at(-1)?.args, [account, 'corrected-test-token'])
  replyToStore({ ok: true, message: 'Fixture credential accepted' })
  const done = await dialog.findByRole('button', { name: 'Done' })
  assert.equal(input.value, '')
  assert.equal(dialog.queryByLabelText('Token', { selector: 'input' }), null)
  done.focus()
  await fireEvent.click(done)
  await waitFor(() => assert.equal(screen.queryByRole('dialog'), null))
  assert.equal(window.document.activeElement, invoker)
  await finish()
})

// Simple mode is gone (#473): a config that still carries its ui_mode
// loads, and the first screen has every control, with no switch between
// experiences.
test('a config with the retired ui_mode shows every control on first launch', async t => {
  const { hydrate, screen, within, fireEvent, native, finish } = await dashboard(t, { ui_mode: 'simple' })
  await hydrate()
  assert.equal(screen.queryByRole('switch'), null, 'a mode switch is still there')
  assert.ok(screen.getByTitle('Delete mode'))
  assert.ok(screen.getByTitle('Theme: System'))
  assert.ok(screen.getByTitle('Pull all'))
  assert.equal(screen.queryByRole('button', { name: /Mirrors/ }), null, 'the sidebar has no Mirrors view')
  await fireEvent.click(screen.getByRole('button', { name: /All repos/ }))
  const main = screen.getByRole('main')
  // The local window is never tinted, and never asks for the tint (#331).
  const root = main.ownerDocument.documentElement
  assert.equal(root.dataset.remoteTint, undefined)
  assert.equal(root.style.getPropertyValue('--tint-side'), '')
  assert.equal(root.style.getPropertyValue('--tint-border'), '')
  assert.equal(root.style.getPropertyValue('--tint-chip-bg'), '')
  assert.equal(native.calls.filter(call => call.name === 'GetRemoteTint').length, 0)
  const page = within(main)
  assert.ok(page.getByText(target), 'the row shows the full repo name')
  assert.ok(page.getAllByRole('button', { name: 'Fetch' }).length > 0, 'the rows have no fetch button')
  const rowPull = main.querySelector('.repo-row .btn-action')
  assert.equal(rowPull?.textContent.trim(), 'Pull', 'the row offers its Pull')
  assert.ok(rowPull.getAttribute('aria-describedby'), 'the row Pull carries its hover help')
  await fireEvent.click(screen.getByTitle('Preferences'))
  for (const label of ['Terminals', 'Config', 'Maximum fetch age', 'Idle sweep', 'PR / reviews', 'Global gitignore']) {
    assert.ok(screen.getByText(label, { exact: true, selector: 'span' }), `Preferences have no ${label} option`)
  }
  assert.equal(native.calls.some(call => call.name === 'SetUIMode' || call.name === 'GetUIMode'), false)
  await finish()
})

test('unmount cancels hydration while the startup snapshot is pending', async t => {
  const { releaseSnapshot, native, finish, tick } = await dashboard(t)
  assert.ok(native.activeEvents().includes('clone:done'))
  await finish()
  releaseSnapshot()
  await tick()
  assert.deepEqual(native.activeEvents(), [])
  assert.equal(native.calls.some(call => call.name === 'BeginStatus'), false)
})

test('the plan previews before pulling, cancels without pulling, and reports a changed plan', async t => {
  const { hydrate, screen, within, fireEvent, completed, native, emit, finish } = await dashboard(t, { show_pull_plan: true })
  await hydrate()
  const launch = () => fireEvent.click(screen.getByTitle('Pull all'))
  await launch()
  const dialog = await screen.findByRole('dialog', { name: 'Pull all plan' })
  assert.ok(within(dialog).getByRole('table'))
  assert.ok(within(dialog).getByText('Fast-forward (behind by 1)'))
  assert.ok(within(dialog).getByText('Skip · Local changes'))
  await fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
  assert.equal(completed('PullAll'), undefined)

  await launch()
  assert.equal(native.calls.filter(call => call.name === 'PreviewPullAll').length, 2)
  await fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Go' }))
  const [run, planID] = completed('PullAll').args
  assert.equal(planID, 'fixture-plan')
  emit('pull:allstart', 15, '9', { run, planID, pulls: [row], clones: [] })
  emit('pull:done', 16, '10', { ...row, run, behindBefore: 2, skipped: 'dirty', state: 'dirty' })
  emit('pull:alldone', 17, '9', { run, planID, skippedSincePreview: 1 })
  assert.ok((await screen.findByText(/1 skipped since preview/)).closest('footer.status-footer .notice'))
  await finish()
})

test('Pull all runs directly by default and can opt into the detailed plan', async t => {
  const { hydrate, screen, within, fireEvent, completed, native, emit, finish } = await dashboard(t)
  await hydrate()
  await fireEvent.click(screen.getByTitle('Pull all'))
  assert.equal(completed('PreviewPullAll'), undefined)
  const [run, planID] = completed('PullAll').args
  assert.equal(planID, '')
  emit('pull:allstart', 15, '9', { run, pulls: [row], clones: [] })
  emit('pull:alldone', 16, '9', { run })
  await fireEvent.click(screen.getByTitle('Preferences'))
  await fireEvent.click(window.document.querySelector('[data-option="pullPlan"] .seg button'))
  assert.deepEqual(completed('SetShowPullPlan')?.args, ['on'])
  await fireEvent.click(screen.getByTitle('Pull all'))
  const dialog = await screen.findByRole('dialog', { name: 'Pull all plan' })
  assert.ok(within(dialog).getByRole('table'))
  assert.ok(within(dialog).getByText('Fast-forward (behind by 1)'))
  assert.ok(within(dialog).getByText('Skip · Local changes'))
  await fireEvent.keyDown(dialog, { key: 'Escape' })
  assert.equal(screen.queryByRole('dialog'), null)
  assert.equal(native.calls.filter(call => call.name === 'PullAll').length, 1)
  await finish()
})

test('Spanish previews one pending commit and reports one omitted project', async t => {
  const { hydrate, screen, within, fireEvent, completed, emit, finish } = await dashboard(t, { language: 'es', show_pull_plan: true })
  await hydrate()
  await fireEvent.click(screen.getByTitle('Pull de todo'))
  const dialog = within(await screen.findByRole('dialog', { name: 'Plan de Pull de todo' }))
  assert.ok(dialog.getByText('Avance rápido (commits pendientes: 1)'))
  await fireEvent.click(dialog.getByRole('button', { name: 'Continuar' }))
  const [run, planID] = completed('PullAll').args
  emit('pull:allstart', 15, '9', { run, planID, pulls: [row], clones: [] })
  emit('pull:done', 16, '10', { ...row, run, behindBefore: 1, skipped: 'dirty', state: 'dirty' })
  emit('pull:alldone', 17, '9', { run, planID, skippedSincePreview: 1 })
  assert.ok(await screen.findByText(/Proyectos omitidos desde la vista previa: 1/))
  await finish()
})

test("an account's Pull plans and runs only that account, names it, and hides in delete mode (#392)", async t => {
  const { hydrate, screen, within, fireEvent, completed, native, emit, finish } = await dashboard(t,
    { show_pull_plan: true, collapsed: { view: `account:${account}` } },
    { responses: {
      PreviewPullAll: async scope => ({
        planID: 'account-plan', account: scope, configRevision: 1, stale: false,
        willClone: [], willUpdate: [{ ...row, behind: 1 }], skipped: [], offline: [], repairsPending: [],
      }),
    } })
  await hydrate()
  // The account's Pull, not a clone row's.
  const accountPull = () => screen.queryAllByRole('button', { name: 'Pull' }).find(button => !button.closest('.repo-row'))
  const pull = accountPull()
  assert.equal(pull.disabled, false)
  await fireEvent.click(pull)
  assert.deepEqual(completed('PreviewPullAll').args, [account])
  const dialog = await screen.findByRole('dialog', { name: `Pull plan for ${account}` })
  await fireEvent.click(within(dialog).getByRole('button', { name: 'Go' }))
  const [run, planID, scope] = completed('PullAll').args
  assert.deepEqual([planID, scope], ['account-plan', account])

  // One pull at a time: neither Pull all nor the account's Pull starts another.
  assert.equal(accountPull().disabled, true)
  emit('pull:allstart', 15, '9', { run, planID, account, pulls: [row], clones: [] })
  assert.ok((await screen.findByText(new RegExp(`^${account}: .+1`))).closest('footer.status-footer .activity'))
  emit('pull:done', 16, '10', { ...row, run, behindBefore: 2, state: 'clean' })
  emit('pull:alldone', 17, '9', { run, planID })
  assert.ok((await screen.findByText(new RegExp(`^Pull of ${account} finished`))).closest('footer.status-footer .notice'))
  assert.equal(native.calls.filter(call => call.name === 'PullAll').length, 1)

  await fireEvent.click(screen.getByTitle('Delete mode'))
  assert.equal(accountPull(), undefined)
  await finish()
})

test('delete mode ends every account and clone row with the same small ✕ (#476)', async t => {
  const { hydrate, screen, within, fireEvent, waitFor, window, finish } = await dashboard(t, {}, {
    responses: {
      AccountDeletionImpact: async () => ({ sources: [source], repo_count: 2, clone_count: 2 }),
    },
  })
  await hydrate()
  const main = within(screen.getByRole('main'))
  const footer = window.document.querySelector('footer.status-footer')
  assert.equal(footer.querySelector('.delete-mode-banner'), null)
  await fireEvent.click(screen.getByTitle('Delete mode'))
  const banner = footer.querySelector('.delete-mode-banner')
  assert.match(banner.textContent, /Delete mode/)

  // Each ✕ is the last control of its row, and the status mark stays.
  const atEnd = (button, row) => {
    assert.ok(row, button.getAttribute('aria-label'))
    let last = row.lastElementChild
    while (last && last !== button && last.lastElementChild) last = last.lastElementChild
    assert.equal(last, button, `${button.getAttribute('aria-label')} ends its row`)
  }
  // One look: the same classes (Svelte's scoping hash aside) and size.
  const look = button => {
    const style = window.getComputedStyle(button)
    return [[...button.classList].filter(c => !c.startsWith('svelte-')).sort().join(' '), style.width, style.height].join(' | ')
  }
  const deleteAccount = `Delete account ${account}`
  const cloneX = main.getByRole('button', { name: `Stop showing ${target}` })
  atEnd(cloneX, cloneX.closest('.repo-row'))
  assert.equal(look(cloneX), 'btn-delete-x icon-btn icon-btn-danger | 22px | 22px')
  assert.ok(cloneX.closest('.repo-row').querySelector('.dot'))
  const attentionHeaderX = main.getByRole('button', { name: deleteAccount })
  atEnd(attentionHeaderX, attentionHeaderX.closest('.acct-group-h'))
  assert.equal(look(attentionHeaderX), look(cloneX))

  // All repos: the account group header.
  await fireEvent.click(screen.getByRole('button', { name: /All repos/ }))
  const allHeaderX = await waitFor(() => within(screen.getByRole('main')).getByRole('button', { name: deleteAccount }))
  atEnd(allHeaderX, allHeaderX.closest('.acct-group-h'))
  assert.equal(look(allHeaderX), look(cloneX))

  // The account card: the health mark stays and its ✕ opens the confirmation.
  await fireEvent.click(screen.getAllByRole('button', { name: new RegExp(`^${account}`) }).find(b => b.closest('.side, nav, aside')))
  const cardX = await waitFor(() => within(screen.getByRole('main')).getByRole('button', { name: deleteAccount }))
  const card = cardX.closest('.acct-card')
  atEnd(cardX, cardX.closest('.line'))
  assert.ok(card.querySelector('.mark'))
  assert.equal(look(cardX), look(cloneX))
  await fireEvent.click(cardX)
  const dialog = await waitFor(() => screen.getByRole('dialog'))
  assert.ok(within(dialog).getByText(/Type the account name to confirm/))
  await fireEvent.keyDown(window, { key: 'Escape' })
  await waitFor(() => assert.equal(screen.queryByRole('dialog'), null))

  // Exit leaves delete mode.
  await fireEvent.click(within(banner).getByRole('button', { name: 'Exit' }))
  await waitFor(() => assert.equal(footer.querySelector('.delete-mode-banner'), null))
  assert.equal(screen.queryByRole('button', { name: deleteAccount }), null)
  await finish()
})

// #520: a harness launched from an account starts at once; the GitHub CLI
// check that follows shows a warning that stays, names both accounts and
// offers the switch command in its details, where it can be copied. A
// matching account or a failed check shows nothing.
test('a launch warns when the GitHub CLI acts as another account, and stays quiet otherwise (#520)', async t => {
  let answer = { host: 'github.com', active: 'Work-Account', username: 'demo', mismatch: true }
  const launched = []
  const { hydrate, screen, fireEvent, completed, native, finish, waitFor, window } = await dashboard(t,
    { collapsed: { view: `account:${account}` }, ai_harnesses: [{ name: 'Claude Code', command: 'claude', source: 'detected' }] },
    { responses: {
      OpenAccountInAIHarness: async (key, command) => { launched.push([key, command]) },
      CheckGitHubCLIAccount: async key => {
        assert.equal(key, account)
        if (answer instanceof Error) throw answer
        return answer
      },
    } })
  await hydrate()
  // No flag without an issue.
  assert.equal(window.document.querySelector('[data-profile-issue]'), null)

  const open = async () => {
    await fireEvent.click(screen.getByRole('button', { name: 'Account actions' }))
    await fireEvent.click(await screen.findByRole('menuitem', { name: /Claude Code/ }))
  }
  await open()
  assert.deepEqual(launched, [[account, 'claude']])
  const warning = await screen.findByText(/^GitHub CLI acts as Work-Account · On github\.com the GitHub CLI is active as Work-Account, but this clone belongs to demo/)
  assert.ok(warning.closest('footer.status-footer .notice-warning'))
  await fireEvent.click(screen.getByRole('button', { name: 'Details' }))
  await fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  assert.ok(await screen.findByText('gh auth switch --hostname github.com --user demo'))
  assert.ok(screen.getByRole('button', { name: 'Copy' }))

  // A match, or a check that fails, adds nothing.
  const notices = () => window.document.querySelectorAll('footer.status-footer .notice-warning').length
  const before = native.calls.filter(call => call.name === 'CheckGitHubCLIAccount').length
  answer = { host: 'github.com', active: 'DEMO', username: 'demo', mismatch: false }
  await open()
  answer = new Error('gh exploded')
  await open()
  await waitFor(() => assert.equal(native.calls.filter(call => call.name === 'CheckGitHubCLIAccount').length, before + 2))
  assert.ok(notices() <= 1)
  assert.equal(launched.length, 3)
  assert.ok(completed('OpenAccountInAIHarness'))
  await finish()
})

test('the account view and the account settings flag a missing or invalid harness folder (#520)', async t => {
  const { hydrate, screen, fireEvent, finish, window } = await dashboard(t,
    { collapsed: { view: `account:${account}` } },
    { config: { harnessProfileIssues: { [account]: { codex: 'missing', claude: 'invalid' } } },
      responses: {
        HarnessProfileTargets: async () => [
          { command: 'claude', name: 'Claude Code', variable: 'CLAUDE_CONFIG_DIR' },
          { command: 'codex', name: 'Codex CLI', variable: 'CODEX_HOME' },
        ],
      } })
  await hydrate()
  assert.ok(await screen.findByText('An AI harness folder of this account is missing or invalid. Check it in the account settings.'))
  await fireEvent.click(window.document.querySelector('[data-profile-issue] button'))
  const field = await screen.findByLabelText('Codex CLI')
  assert.equal(field.getAttribute('placeholder'), 'CODEX_HOME')
  assert.ok(window.document.querySelector('[data-profile-issue="codex"]').textContent.includes('does not exist yet'))
  assert.ok(window.document.querySelector('[data-profile-issue="claude"]').textContent.includes('not an absolute folder'))
  await finish()
})

test('an out-of-date global gitignore block warns at startup when Go omits the duplicates (#521)', async t => {
  // Go drops an empty duplicates list from the JSON; the footer must still
  // build its messages instead of failing on the missing field.
  const outdated = {
    path: '/fixture/.gitignore_global', defaultPath: '/fixture/.gitignore_global', excludesfile: '/fixture/.gitignore_global',
    excludesfileSet: true, fileExists: true, blockPresent: true, blockUpToDate: false, hasDuplicates: false, needsAction: true,
  }
  const { hydrate, screen, waitFor, finish, fireEvent } = await dashboard(t, {}, { responses: {
    GetCheckGlobalGitignore: async () => true, CheckGlobalGitignore: async () => outdated,
  } })
  await hydrate()
  await waitFor(() => assert.ok(screen.getByText('Global gitignore needs review')))
  assert.ok(screen.getByRole('button', { name: 'Install' }))
  await fireEvent.click(screen.getByRole('button', { name: 'Details' }))
  assert.ok(screen.getByText(/has an out-of-date recommended block/))
  await finish()
})

// #547: a clone opens on its own page. The page keeps every action its row
// offers in the list, then shows the Changes, History and Git configuration
// tabs; Back and Esc bring the list back as I left it.
const launchers = {
  editors: [{ id: 'code', name: 'Editor', command: 'code' }],
  ai_harnesses: [{ name: 'Example', command: 'example', source: 'detected' }],
  terminal_profiles: [{ id: 'terminal', name: 'Terminal', default: true }],
}

// rowActions is the checklist of a clone row: the name of each control and
// of each entry of its ⋯ menu.
async function rowActions({ within, fireEvent, waitFor }, row) {
  const controls = [...row.querySelectorAll('button')].map(b => b.getAttribute('aria-label') || b.textContent.trim() || b.title)
  const kebab = within(row).getByRole('button', { name: 'Actions' })
  await fireEvent.click(kebab)
  const menu = await waitFor(() => within(row).getByRole('menu'))
  const entries = within(menu).getAllByRole('menuitem').map(item => item.textContent.trim())
  await fireEvent.click(kebab)
  await waitFor(() => assert.equal(within(row).queryByRole('menu'), null))
  return { controls, entries }
}

test('a clone opens on its own page with every action of its row, and Back and Esc restore the list (#547)', async t => {
  const ui = await dashboard(t, { ...launchers, clone_layout: 'page' })
  const { hydrate, screen, within, fireEvent, waitFor, window, completed, finish } = ui
  await hydrate()
  const doc = window.document
  const list = doc.querySelector('.clones-list')
  const listRow = () => list.querySelector(`.repo-row[data-repo-key="${source}/${target}"]`)
  const before = await rowActions(ui, listRow())
  // Positive control: the checklist holds the row's real actions.
  for (const name of ['Pull', 'Fetch', 'Actions', 'Open with Example', 'Open with Editor', 'Open with Terminal']) {
    assert.ok(before.controls.some(control => control.startsWith(name)), `the row offers ${name}`)
  }
  assert.ok(before.entries.length >= 5, before.entries.join(', '))
  const scroller = list.querySelector('.view-scroll')
  scroller.scrollTop = 120

  await fireEvent.click(listRow())
  const page = await waitFor(() => doc.querySelector('.clone-page.cover'))
  await waitFor(() => assert.ok(completed('GetRepoDetail')))
  assert.equal(list.inert, true, 'the page covers the list')
  assert.equal(doc.activeElement, within(page).getByRole('button', { name: /Back/ }))
  const pageRow = page.querySelector('.repo-row')
  assert.match(pageRow.textContent, new RegExp(target))
  const after = await rowActions(ui, pageRow)
  for (const control of before.controls) assert.ok(after.controls.includes(control), `the page keeps ${control}`)
  assert.deepEqual(after.entries, before.entries)

  // The tabs: the page opens on History with its graph (#548), and Changes
  // shows the clone's details.
  const tabs = within(page.querySelector('.detail-tabs'))
  for (const name of ['Changes', 'History', 'Git configuration']) assert.ok(tabs.getByRole('button', { name }))
  assert.equal(tabs.getByRole('button', { name: 'History' }).getAttribute('aria-pressed'), 'true')
  await waitFor(() => assert.match(within(page).getByRole('list', { name: 'Versions of this clone' }).textContent, /Fixture version/))
  await fireEvent.click(tabs.getByRole('button', { name: 'Changes' }))
  await waitFor(() => assert.match(page.textContent, /fixture-branch/))

  // Back: the same list, scrolled as I left it, with the focus on the row.
  await fireEvent.click(within(page).getByRole('button', { name: /Back/ }))
  await waitFor(() => assert.equal(doc.querySelector('.clone-page'), null))
  assert.equal(list.inert, false)
  assert.equal(list.querySelector('.view-scroll'), scroller)
  assert.equal(scroller.scrollTop, 120)
  assert.equal(doc.activeElement, listRow())

  // Esc waits while a menu is open on the page, then closes it.
  await fireEvent.click(listRow())
  const again = await waitFor(() => doc.querySelector('.clone-page.cover'))
  const kebab = within(again.querySelector('.repo-row')).getByRole('button', { name: 'Actions' })
  await fireEvent.click(kebab)
  await waitFor(() => assert.ok(within(again).getByRole('menu')))
  await fireEvent.keyDown(window, { key: 'Escape' })
  assert.ok(doc.querySelector('.clone-page'))
  await fireEvent.click(kebab)
  await waitFor(() => assert.equal(within(again).queryByRole('menu'), null))
  await fireEvent.keyDown(window, { key: 'Escape' })
  await waitFor(() => assert.equal(doc.querySelector('.clone-page'), null))
  assert.equal(scroller.scrollTop, 120)
  assert.equal(doc.activeElement, listRow())
  assert.ok(screen.getByRole('main'))
  await finish()
})

test('↑ and ↓ open the clone above or below beside the list or under its row, not over it (#549)', async t => {
  const { hydrate, within, fireEvent, waitFor, window, finish } = await dashboard(t, { ...launchers, collapsed: { view: 'all' } }, {
    responses: { SetCloneLayout: async () => {} },
  })
  await hydrate()
  const doc = window.document
  const row = repo => doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${repo}"]`)
  const open = () => doc.querySelector('.clones-list .repo-row[aria-current="true"]')?.dataset.repoKey
  await waitFor(() => assert.ok(row(target) && row(saved)))
  // Positive control: the list shows both clones, in this order.
  const keys = [...doc.querySelectorAll('.clones-list .repo-row[data-repo-key]')].map(r => r.dataset.repoKey)
  assert.deepEqual(keys, [`${source}/${target}`, `${source}/${saved}`])

  await fireEvent.click(row(target))
  const side = await waitFor(() => doc.querySelector('.clones.split .clone-page'))
  await fireEvent.keyDown(window, { key: 'ArrowDown' })
  await waitFor(() => assert.equal(open(), `${source}/${saved}`))
  await waitFor(() => assert.equal(within(doc.querySelector('.clone-page')).getByRole('heading', { level: 2 }).textContent, saved))
  // The open row leads: the focus follows it and the row under the pointer
  // drops its hover until the mouse moves.
  const list = doc.querySelector('.clones-list')
  assert.equal(doc.activeElement, row(saved))
  assert.ok(list.classList.contains('key-nav'))
  await fireEvent.mouseMove(list)
  assert.ok(!list.classList.contains('key-nav'))
  // The last clone stays open on ↓, and a modifier leaves the key alone.
  await fireEvent.keyDown(window, { key: 'ArrowDown' })
  await fireEvent.keyDown(window, { key: 'ArrowUp', shiftKey: true })
  assert.equal(open(), `${source}/${saved}`)
  await fireEvent.keyDown(window, { key: 'ArrowUp' })
  await waitFor(() => assert.equal(open(), `${source}/${target}`))
  // A key the page's own controls take never moves the clone: on the
  // layout switch, ↓ picks the next layout and the clone stays.
  const radio = within(doc.querySelector('.clone-page')).getByRole('radio', { name: 'Split' })
  radio.focus()
  await fireEvent.keyDown(radio, { key: 'ArrowDown' })
  await waitFor(() => assert.ok(doc.querySelector('.clone-page.cover')))
  assert.equal(open(), `${source}/${target}`)
  // A page over the list keeps the keys: ↓ leaves the clone where it is.
  await fireEvent.keyDown(window, { key: 'ArrowDown' })
  assert.equal(open(), `${source}/${target}`)
  // Under its row, ↓ and ↑ move the open clone again.
  await fireEvent.click(within(doc.querySelector('.clone-page')).getByRole('radio', { name: 'Inline' }))
  await waitFor(() => assert.ok(doc.querySelector('.clones-list .repo-detail') && !doc.querySelector('.clone-page')))
  // Inline, the open clone is the row its details follow.
  const inline = () => doc.querySelector('.clones-list .repo-detail')?.previousElementSibling?.dataset?.repoKey
  assert.equal(inline(), `${source}/${target}`)
  await fireEvent.keyDown(window, { key: 'ArrowDown' })
  await waitFor(() => assert.equal(inline(), `${source}/${saved}`))
  assert.equal(doc.activeElement, row(saved))
  await fireEvent.keyDown(window, { key: 'ArrowUp' })
  await waitFor(() => assert.equal(inline(), `${source}/${target}`))
  assert.ok(side)
  await finish()
})

test('a PR badge opens a panel under itself that lists its pull requests (#574)', async t => {
  const opened = []
  const { hydrate, fireEvent, waitFor, window, finish, defaultBundle } = await dashboard(t, launchers, {
    responses: { OpenInBrowser: async (url) => { opened.push(url); return { needsConfirm: false } } },
  })
  await hydrate()
  const doc = window.document
  const pr = (number, title, isDraft = false) => ({ number, title, url: `https://example.invalid/demo/${target}/pull/${number}`, author: 'demo', updated: '', isDraft, repoFull: target })
  defaultBundle.prSettings.set({ enabled: true, includeDrafts: true })
  defaultBundle.applyPRUpdate({ accountKey: account, byRepo: { [target]: { authored: [pr(4, 'First fixture change'), pr(5, 'Second fixture change', true)], reviewRequested: [] } } })
  const badge = await waitFor(() => {
    const found = doc.querySelector(`.repo-row[data-repo-key="${source}/${target}"] .pr-badge-authored`)
    assert.ok(found)
    return found
  })
  // Positive control: no panel before the click, and nothing in the status bar after it.
  assert.equal(doc.querySelector('.pr-panel'), null)
  await fireEvent.click(badge)
  const panel = await waitFor(() => {
    const found = doc.querySelector('.pr-panel')
    assert.ok(found)
    return found
  })
  assert.equal(panel.id, 'pr-status')
  assert.equal(badge.getAttribute('aria-expanded'), 'true')
  assert.equal(badge.getAttribute('aria-controls'), 'pr-status')
  assert.doesNotMatch(doc.querySelector('footer.status-footer').textContent, /fixture change/)
  // Both pull requests at once, the draft marked, and the provider's list last.
  const items = [...panel.querySelectorAll('.pr-item')].map((b) => b.textContent.replace(/\s+/g, ' ').trim())
  assert.deepEqual(items, ['#4 First fixture change ↗', '#5 Second fixture change draft ↗'])
  assert.match(panel.querySelector('.pr-all').textContent, /Open all PRs on provider/)

  // A pull request opens on the provider and the panel closes, the badge
  // keeping the focus.
  await fireEvent.click(panel.querySelectorAll('.pr-item')[1])
  await waitFor(() => assert.deepEqual(opened, [`https://example.invalid/demo/${target}/pull/5`]))
  await waitFor(() => assert.equal(doc.querySelector('.pr-panel'), null))
  assert.equal(doc.activeElement, badge)

  // Esc and a click elsewhere close it too; the badge again toggles it.
  await fireEvent.click(badge)
  await waitFor(() => assert.ok(doc.querySelector('.pr-panel')))
  await fireEvent.keyDown(window, { key: 'Escape' })
  await waitFor(() => assert.equal(doc.querySelector('.pr-panel'), null))
  await fireEvent.click(badge)
  await waitFor(() => assert.ok(doc.querySelector('.pr-panel')))
  await fireEvent.click(doc.querySelector('.status-footer'))
  await waitFor(() => assert.equal(doc.querySelector('.pr-panel'), null))
  await fireEvent.click(badge)
  await waitFor(() => assert.ok(doc.querySelector('.pr-panel')))
  await fireEvent.click(badge)
  await waitFor(() => assert.equal(doc.querySelector('.pr-panel'), null))
  // The provider's list opens from the panel's last line.
  await fireEvent.click(badge)
  await fireEvent.click(await waitFor(() => doc.querySelector('.pr-panel .pr-all')))
  await waitFor(() => assert.equal(opened.at(-1), `https://example.invalid/${target}/pulls`))
  await finish()
})

test('Tab and Shift+Tab hop between the clone list and History, round and round (#574)', async t => {
  const { hydrate, fireEvent, waitFor, window, finish } = await dashboard(t, { ...launchers, collapsed: { view: 'all' } }, {
    // ↓ in History opens You are here: its detail answers with a read error.
    responses: { SetCloneLayout: async () => {}, GetCommitDetail: async () => ({ error: 'unreadable' }) },
  })
  await hydrate()
  const doc = window.document
  const row = repo => doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${repo}"]`)
  const open = () => doc.querySelector('.clones-list .repo-row[aria-current="true"]')?.dataset.repoKey
  await waitFor(() => assert.ok(row(target) && row(saved)))
  await fireEvent.click(row(target))
  await waitFor(() => assert.ok(doc.querySelector('.clones.split .clone-page')))
  const history = await waitFor(() => {
    const found = doc.querySelector('.clone-page .graph-scroll')
    assert.ok(found)
    return found
  })
  // Positive control: before any key, the focus is on neither stop.
  history.blur()
  row(target).focus()
  assert.equal(doc.activeElement, row(target))

  const hop = async (shiftKey) => {
    const from = doc.activeElement
    const event = await fireEvent.keyDown(from, { key: 'Tab', shiftKey })
    assert.equal(event, false, 'the hop takes the key')
  }
  await hop(false)
  assert.equal(doc.activeElement, history)
  // The keys bring the marker: You are here opens in History, and the open
  // clone keeps its own marker in the list.
  await waitFor(() => assert.ok(history.querySelector('.graph-row.head.selected')))
  assert.ok(row(target).classList.contains('repo-row-open'))
  await hop(false)
  assert.equal(doc.activeElement, row(target))
  assert.ok(history.querySelector('.graph-row.selected'), 'the open version keeps its marker too')
  await hop(true)
  assert.equal(doc.activeElement, history)
  await hop(true)
  assert.equal(doc.activeElement, row(target))
  // From History, ↓ stays in it: the open clone does not change.
  history.focus()
  await fireEvent.keyDown(history, { key: 'ArrowDown' })
  assert.equal(open(), `${source}/${target}`)
  // Back in the list, ↓ opens the next clone, and Tab still hops to its History.
  await hop(true)
  await fireEvent.keyDown(row(target), { key: 'ArrowDown' })
  await waitFor(() => assert.equal(open(), `${source}/${saved}`))
  const next = await waitFor(() => {
    const found = doc.querySelector('.clone-page .graph-scroll')
    assert.ok(found && found !== history)
    return found
  })
  await hop(false)
  assert.equal(doc.activeElement, next)
  // Tab from a control inside a row keeps its usual order.
  const kebab = row(saved).querySelector('button')
  kebab.focus()
  assert.equal(await fireEvent.keyDown(kebab, { key: 'Tab' }), true)
  await finish()
})

test('a clone opens beside the list by default, and Preferences or its mini switch moves it (#547)', async t => {
  const { hydrate, screen, within, fireEvent, waitFor, window, native, finish } = await dashboard(t, launchers, {
    responses: { SetCloneLayout: async () => {} },
  })
  await hydrate()
  const doc = window.document
  const saved = () => native.calls.filter(call => call.name === 'SetCloneLayout').map(call => call.args[0])
  // Preferences replaces the list, so each look finds it anew.
  const listRow = () => doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${target}"]`)
  const switchIn = element => within(within(element).getByRole('radiogroup', { name: 'Where the clone shows' }))

  // Split, the default: the list stays usable beside the clone, its row
  // marked open, and the clone's header repeats nothing of that row.
  await fireEvent.click(listRow())
  const side = await waitFor(() => doc.querySelector('.clones.split .clone-page:not(.cover)'))
  assert.equal(doc.querySelector('.clones-list').inert, false)
  assert.equal(listRow().getAttribute('aria-current'), 'true')
  assert.equal(doc.querySelector('.clones-list .repo-detail'), null)
  assert.equal(side.querySelector('.repo-row'), null)
  assert.equal(within(side).getByRole('heading', { level: 2 }).textContent, target)
  assert.ok(within(side).getByRole('button', { name: 'History' }))
  assert.equal(switchIn(side).getByRole('radio', { name: 'Split' }).getAttribute('aria-checked'), 'true')
  await fireEvent.keyDown(window, { key: 'Escape' })
  await waitFor(() => assert.equal(doc.querySelector('.clone-page'), null))
  assert.equal(listRow().getAttribute('aria-current'), null)

  // Preferences: the layout is a choice of Appearance, saved at once.
  await fireEvent.click(screen.getByTitle('Preferences'))
  const choices = within(await waitFor(() => doc.querySelector('[data-option="cloneLayout"]')))
  assert.equal(choices.getByRole('radio', { name: 'Split' }).getAttribute('aria-checked'), 'true')
  await fireEvent.click(choices.getByRole('radio', { name: 'Inline' }))
  assert.deepEqual(saved(), ['inline'])
  await fireEvent.click(screen.getByRole('button', { name: /Back/ }))

  // Inline: the panel opens under the row with the mini switch, which
  // moves the open clone beside the list and then over it.
  await waitFor(() => assert.ok(listRow()))
  await fireEvent.click(listRow())
  const panel = await waitFor(() => doc.querySelector('.clones-list .repo-detail'))
  assert.equal(doc.querySelector('.clone-page'), null)
  await fireEvent.click(switchIn(panel).getByRole('radio', { name: 'Split' }))
  const beside = await waitFor(() => doc.querySelector('.clones.split .clone-page:not(.cover)'))
  assert.equal(doc.querySelector('.clones-list .repo-detail'), null)
  await waitFor(() => assert.equal(doc.activeElement, switchIn(beside).getByRole('radio', { name: 'Split' })))
  await fireEvent.click(switchIn(beside).getByRole('radio', { name: 'Page' }))
  const page = await waitFor(() => doc.querySelector('.clone-page.cover'))
  assert.equal(doc.querySelector('.clones-list').inert, true)
  assert.ok(page.querySelector('.repo-row'))
  assert.equal(switchIn(page).getByRole('radio', { name: 'Page' }).getAttribute('aria-checked'), 'true')
  assert.deepEqual(saved(), ['inline', 'split', 'page'])

  // Back from the page leaves the clone and lands on its row.
  await fireEvent.click(within(page).getByRole('button', { name: /Back/ }))
  await waitFor(() => assert.equal(doc.querySelector('.clone-page'), null))
  assert.equal(doc.querySelector('.clones-list .repo-detail'), null)
  assert.equal(doc.activeElement, listRow())
  await finish()
})

// The split's minimums live in lib/split.ts; the tests read them from there.
const splitSource = await readFile(new URL('../split.ts', import.meta.url), 'utf8')
const LIST_MIN = Number(splitSource.match(/LIST_MIN_PX = (\d+);/)[1])
const CLONE_MIN = Number(splitSource.match(/CLONE_MIN_PX = (\d+);/)[1])
const round3 = ratio => Math.round(ratio * 1000) / 1000

test('the split divider drags within both minimums, resets on double-click and steps with the arrow keys (#570)', async t => {
  const { hydrate, screen, within, fireEvent, waitFor, window, native, finish } = await dashboard(t, launchers, {
    responses: { SetCloneSplit: async () => {}, SetCloneLayout: async () => {} },
  })
  await hydrate()
  const doc = window.document
  const savedSplits = () => native.calls.filter(call => call.name === 'SetCloneSplit').map(call => call.args[0])
  const share = () => doc.querySelector('.clones').style.getPropertyValue('--split')
  await fireEvent.click(doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${target}"]`))
  await waitFor(() => doc.querySelector('.clones.split .clone-page'))
  const divider = screen.getByRole('separator', { name: 'Width of the list and the opened clone' })
  assert.equal(divider.getAttribute('aria-orientation'), 'vertical')
  assert.equal(divider.tabIndex, 0)
  // The highlight on hover is enough: no tooltip and no hint text.
  assert.equal(divider.getAttribute('title'), null)
  assert.equal(divider.textContent.trim(), '')
  assert.equal(divider.getAttribute('aria-valuenow'), '42')
  assert.equal(share(), '0.42')
  // It sits between the list and the clone.
  assert.equal(divider.previousElementSibling, doc.querySelector('.clones-list'))
  assert.ok(divider.nextElementSibling.classList.contains('clone-page'))

  // jsdom has no layout: the list and the clone share 1000 px from x = 100.
  doc.querySelector('.clones').getBoundingClientRect = () => ({ left: 100, top: 0, width: 1000, height: 600, right: 1100, bottom: 600 })
  const narrowest = round3(LIST_MIN / 1000)
  const widest = round3(1 - CLONE_MIN / 1000)
  // Positive control: 1000 px holds both panes with room to move.
  assert.ok(narrowest < widest && narrowest >= 0.3, `${narrowest} to ${widest}`)
  await fireEvent.pointerDown(divider, { button: 0, pointerId: 1, clientX: 520 })
  await fireEvent.pointerMove(divider, { pointerId: 1, clientX: 150 })
  // The list never gets narrower than its minimum.
  await waitFor(() => assert.equal(share(), String(narrowest)))
  assert.equal(divider.getAttribute('aria-valuenow'), String(Math.round(narrowest * 100)))
  assert.equal(divider.getAttribute('aria-valuemin'), String(Math.ceil((LIST_MIN / 1000) * 100)))
  assert.equal(divider.getAttribute('aria-valuemax'), String(Math.floor((1 - CLONE_MIN / 1000) * 100)))
  assert.deepEqual(savedSplits(), [], 'nothing saves while the drag runs')
  await fireEvent.pointerUp(divider, { pointerId: 1, clientX: 150 })
  await waitFor(() => assert.deepEqual(savedSplits(), [narrowest]))
  // The clone never gets narrower than 380 px.
  await fireEvent.pointerDown(divider, { button: 0, pointerId: 1, clientX: 400 })
  await fireEvent.pointerMove(divider, { pointerId: 1, clientX: 1050 })
  await fireEvent.pointerUp(divider, { pointerId: 1, clientX: 1050 })
  await waitFor(() => assert.deepEqual(savedSplits(), [narrowest, widest]))
  assert.equal(share(), String(widest))
  // A click without a move saves nothing.
  await fireEvent.pointerDown(divider, { button: 0, pointerId: 1, clientX: 720 })
  await fireEvent.pointerUp(divider, { pointerId: 1, clientX: 720 })
  assert.deepEqual(savedSplits(), [narrowest, widest])

  // Double-click restores 42 %.
  await fireEvent.dblClick(divider)
  await waitFor(() => assert.deepEqual(savedSplits(), [narrowest, widest, 0.42]))
  assert.equal(share(), '0.42')

  // The arrow keys move it by 2 % from where it shows and save once they
  // rest.
  const keyed = round3(Math.max(0.42, narrowest) + 0.04)
  divider.focus()
  await fireEvent.keyDown(divider, { key: 'ArrowRight' })
  await fireEvent.keyDown(divider, { key: 'ArrowRight' })
  await fireEvent.keyDown(divider, { key: 'ArrowRight' })
  await fireEvent.keyDown(divider, { key: 'ArrowLeft' })
  assert.equal(divider.getAttribute('aria-valuenow'), String(Math.round(keyed * 100)))
  assert.equal(share(), String(keyed))
  assert.deepEqual(savedSplits(), [narrowest, widest, 0.42], 'key steps wait before saving')
  await waitFor(() => assert.deepEqual(savedSplits(), [narrowest, widest, 0.42, keyed]), { timeout: 2000 })
  // ↓ still belongs to the list, not to the divider.
  await fireEvent.keyDown(divider, { key: 'ArrowUp' })
  assert.equal(share(), String(keyed))

  // Over the list there is no divider.
  await fireEvent.click(within(doc.querySelector('.clone-page')).getByRole('radio', { name: 'Page' }))
  await waitFor(() => assert.ok(doc.querySelector('.clone-page.cover')))
  assert.equal(screen.queryByRole('separator', { name: 'Width of the list and the opened clone' }), null)
  await finish()
})

for (const [savedShare, shown] of [[0.3, '0.3'], [0.95, '0.42']]) {
  test(`a saved split share of ${savedShare} shows as ${shown} at start (#570)`, async t => {
    const { hydrate, screen, fireEvent, waitFor, window, finish } = await dashboard(t, { ...launchers, clone_split: savedShare })
    await hydrate()
    const doc = window.document
    await fireEvent.click(doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${target}"]`))
    const divider = await waitFor(() => screen.getByRole('separator', { name: 'Width of the list and the opened clone' }))
    assert.equal(doc.querySelector('.clones').style.getPropertyValue('--split'), shown)
    assert.equal(divider.getAttribute('aria-valuenow'), String(Math.round(Number(shown) * 100)))
    await finish()
  })
}

test('too narrow for both panes, the opened clone covers the list until the window widens (#570)', async t => {
  // jsdom has no ResizeObserver: a fake one lets the test resize .clones.
  const observers = []
  const prior = Object.getOwnPropertyDescriptor(globalThis, 'ResizeObserver')
  globalThis.ResizeObserver = class {
    constructor(callback) { this.callback = callback; observers.push(this) }
    observe(node) { this.node = node }
    disconnect() { this.node = null }
  }
  t.after(() => { if (prior) Object.defineProperty(globalThis, 'ResizeObserver', prior); else delete globalThis.ResizeObserver })
  const { hydrate, screen, fireEvent, waitFor, window, native, finish } = await dashboard(t, { ...launchers, clone_split: 0.5, collapsed: { view: 'all' } }, {
    responses: { SetCloneSplit: async () => {}, SetCloneLayout: async () => {} },
  })
  await hydrate()
  const doc = window.document
  const clones = doc.querySelector('.clones')
  const resize = async width => {
    clones.getBoundingClientRect = () => ({ left: 0, top: 0, width, height: 600, right: width, bottom: 600 })
    for (const observer of observers.filter(o => o.node === clones)) observer.callback([])
    await new Promise(resolve => setTimeout(resolve, 0))
  }
  const divider = () => screen.queryByRole('separator', { name: 'Width of the list and the opened clone' })
  const openKey = () => doc.querySelector('.clones-list .repo-row[aria-current="true"]')?.dataset.repoKey
  const list = doc.querySelector('.clones-list')
  // Positive control: the App watches the width of the list and the clone.
  assert.ok(observers.some(o => o.node === clones))

  await resize(1200)
  await fireEvent.click(doc.querySelector(`.clones-list .repo-row[data-repo-key="${source}/${target}"]`))
  await waitFor(() => assert.ok(doc.querySelector('.clones.split .clone-page:not(.cover)') && divider()))

  // One pixel short of both minimums: the clone covers the list, which
  // stays mounted under it, and there is no divider.
  await resize(LIST_MIN + 1 + CLONE_MIN - 1)
  await waitFor(() => assert.ok(doc.querySelector('.clone-page.cover')))
  assert.ok(!clones.classList.contains('split'))
  assert.equal(divider(), null)
  assert.equal(doc.querySelector('.clones-list'), list)
  assert.equal(list.inert, true)
  // As over the list, ↓ leaves the clone where it is.
  await fireEvent.keyDown(window, { key: 'ArrowDown' })
  assert.equal(openKey(), `${source}/${target}`)

  // Wide enough again: the split returns with the saved share.
  await resize(LIST_MIN + 1 + CLONE_MIN)
  await waitFor(() => assert.ok(doc.querySelector('.clones.split .clone-page:not(.cover)')))
  assert.ok(divider())
  assert.equal(list.inert, false)
  assert.equal(clones.style.getPropertyValue('--split'), '0.5')
  // The App sets only the fallbacks: --list-min belongs to the rows (#569).
  assert.equal(clones.style.getPropertyValue('--list-min'), '')
  assert.equal(clones.style.getPropertyValue('--list-min-fallback'), `${LIST_MIN}px`)
  assert.equal(clones.style.getPropertyValue('--clone-min'), `${CLONE_MIN}px`)

  // A live --list-min moves the edge: the same width now covers.
  clones.style.setProperty('--list-min', '480px')
  await waitFor(() => assert.ok(doc.querySelector('.clone-page.cover')))
  assert.equal(divider(), null)
  await resize(480 + 1 + CLONE_MIN)
  await waitFor(() => assert.ok(doc.querySelector('.clones.split .clone-page:not(.cover)')))
  // The divider's bounds follow it too.
  await waitFor(() => assert.equal(divider().getAttribute('aria-valuemin'), String(Math.ceil((480 / (480 + 1 + CLONE_MIN)) * 100))))
  assert.equal(divider().getAttribute('aria-valuenow'), divider().getAttribute('aria-valuemin'), 'the saved 50 % shows at the live minimum')
  // Unreadable again, the fallback returns.
  clones.style.setProperty('--list-min', 'auto')
  await waitFor(() => assert.equal(divider().getAttribute('aria-valuemin'), String(Math.ceil((LIST_MIN / (480 + 1 + CLONE_MIN)) * 100))))
  // The cover is derived: it never saved a layout or a share.
  assert.deepEqual(native.calls.filter(call => call.name === 'SetCloneLayout' || call.name === 'SetCloneSplit'), [])
  await finish()
})

// #608: the AI tool marked default is the quick tool of every clone row,
// the primary entry of the clone's launcher menu and of the account menu;
// hidden tools leave rows and menus, and a hidden or missing default falls
// back to the first visible installed tool until it comes back.
test('every quick launcher uses the default AI tool and falls back while it is hidden (#608)', async t => {
  const tools = (codex = {}) => [
    { name: 'Claude Code', command: 'claude', source: 'detected' },
    { name: 'Codex CLI', command: 'codex', source: 'detected', default: true, ...codex },
    { name: 'Aider', command: 'aider', source: 'user', hidden: true },
  ]
  const launched = []
  const { hydrate, emit, screen, within, fireEvent, waitFor, window, finish } = await dashboard(t,
    { collapsed: { view: `account:${account}` }, ai_harnesses: tools() },
    { responses: {
      OpenAccountInAIHarness: async (key, command) => { launched.push(['account', command]) },
      OpenInAIHarness: async (key, path, command) => { launched.push(['clone', command]) },
      CheckGitHubCLIAccount: async () => ({ mismatch: false }),
    } })
  await hydrate()
  const cloneRow = () => window.document.querySelector(`.repo-row[data-repo-key="${source}/${target}"]`)
  const aiEntries = menu => within(menu).getAllByRole('menuitem').map(item => item.textContent.replace(/\s+/g, ' ').trim())
    .filter(text => /Claude Code|Codex CLI|Aider/.test(text))

  // The account menu: Codex CLI first and tagged default, Aider hidden.
  await fireEvent.click(screen.getByRole('button', { name: 'Account actions' }))
  let menu = await screen.findByRole('menu')
  assert.deepEqual(aiEntries(menu), ['Codex CLI default', 'Claude Code'])
  await fireEvent.click(within(menu).getByRole('menuitem', { name: /Codex CLI/ }))
  await waitFor(() => assert.deepEqual(launched, [['account', 'codex']]))

  // The clone row: its quick button and its launcher menu.
  const row = await waitFor(() => cloneRow())
  assert.ok(within(row).getByRole('button', { name: 'Open with Codex CLI' }))
  assert.equal(within(row).queryByRole('button', { name: 'Open with Claude Code' }), null)
  await fireEvent.click(within(row).getByRole('button', { name: 'Actions' }))
  menu = await waitFor(() => within(row).getByRole('menu'))
  assert.deepEqual(aiEntries(menu), ['Codex CLI default', 'Claude Code'])
  await fireEvent.click(within(row).getByRole('button', { name: 'Actions' }))
  await fireEvent.click(within(row).getByRole('button', { name: 'Open with Codex CLI' }))
  await waitFor(() => assert.deepEqual(launched.at(-1), ['clone', 'codex']))

  // Hidden or missing default: the first visible installed tool, no error.
  let sequence = 30
  for (const change of [{ hidden: true }, { missing: true }]) {
    emit('harnesses:updated', sequence++, '9', tools(change))
    await waitFor(() => assert.ok(within(cloneRow()).getByRole('button', { name: 'Open with Claude Code' })))
    assert.equal(within(cloneRow()).queryByRole('button', { name: 'Open with Codex CLI' }), null)
    emit('harnesses:updated', sequence++, '9', tools())
    await waitFor(() => assert.ok(within(cloneRow()).getByRole('button', { name: 'Open with Codex CLI' })))
  }
  await finish()
})

// #612: a desktop app opens from the account menu on the account's folder
// (an empty path). The remote filter is covered in aitools.test.mjs.
const desktopTools = () => [
  { name: 'Claude Code', command: 'claude', source: 'detected' },
  { name: 'Claude Desktop', command: 'Claude_pzs8sxrjxfjjc', source: 'detected', kind: 'desktop', default: true },
]

test('the account menu opens a desktop app on the account folder and says the folder was not passed (#612)', async t => {
  const launched = []
  const { hydrate, screen, within, fireEvent, waitFor, window, finish } = await dashboard(t,
    { collapsed: { view: `account:${account}` }, ai_harnesses: desktopTools() },
    { responses: {
      OpenInAIDesktopApp: async (key, path, name) => { launched.push([key, path, name]); return { folderPassed: false } },
      CheckGitHubCLIAccount: async () => ({ mismatch: false }),
    } })
  await hydrate()
  await fireEvent.click(screen.getByRole('button', { name: 'Account actions' }))
  const menu = await screen.findByRole('menu')
  await fireEvent.click(within(menu).getByRole('menuitem', { name: /Claude Desktop/ }))
  await waitFor(() => assert.deepEqual(launched, [[account, '', 'Claude Desktop']]))
  await waitFor(() => assert.ok(window.document.body.textContent.includes('Claude Desktop opened without the folder')))
  await finish()
})
