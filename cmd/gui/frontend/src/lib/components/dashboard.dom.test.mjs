import assert from 'node:assert/strict'
import { test } from 'node:test'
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

// extra adds mirror groups and bridge answers a test needs (#476).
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
      mirrors: extra.mirrors ?? {},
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
      if (extra.mirrors && task === 'mirror-status') return 'started'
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
  assert.ok(screen.getByRole('button', { name: /Mirrors/ }))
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
  assert.ok(page.getByText('FF only'), 'the pull button is not the full one')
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
  const pull = screen.getByRole('button', { name: 'Pull' })
  assert.equal(pull.disabled, false)
  await fireEvent.click(pull)
  assert.deepEqual(completed('PreviewPullAll').args, [account])
  const dialog = await screen.findByRole('dialog', { name: `Pull plan for ${account}` })
  await fireEvent.click(within(dialog).getByRole('button', { name: 'Go' }))
  const [run, planID, scope] = completed('PullAll').args
  assert.deepEqual([planID, scope], ['account-plan', account])

  // One pull at a time: neither Pull all nor the account's Pull starts another.
  assert.equal(screen.getByRole('button', { name: 'Pull' }).disabled, true)
  emit('pull:allstart', 15, '9', { run, planID, account, pulls: [row], clones: [] })
  assert.ok((await screen.findByText(new RegExp(`^${account}: .+1`))).closest('footer.status-footer .activity'))
  emit('pull:done', 16, '10', { ...row, run, behindBefore: 2, state: 'clean' })
  emit('pull:alldone', 17, '9', { run, planID })
  assert.ok((await screen.findByText(new RegExp(`^Pull of ${account} finished`))).closest('footer.status-footer .notice'))
  assert.equal(native.calls.filter(call => call.name === 'PullAll').length, 1)

  await fireEvent.click(screen.getByTitle('Delete mode'))
  assert.equal(screen.queryByRole('button', { name: 'Pull' }), null)
  await finish()
})

test('delete mode ends every account, clone and mirror row with the same small ✕ (#476)', async t => {
  const mirrored = 'example/mirrored'
  const { hydrate, screen, within, fireEvent, waitFor, window, finish } = await dashboard(t, {}, {
    mirrors: { 'mirror-a': { account_src: account, account_dst: account, repos: { [mirrored]: { direction: 'push', origin: 'src' } }, repoOrder: [mirrored] } },
    responses: {
      AccountDeletionImpact: async () => ({ sources: [source], mirrors: ['mirror-a'], repo_count: 2, clone_count: 2 }),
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

  // Mirrors take the same ✕ through the shared class.
  await fireEvent.click(screen.getByRole('button', { name: /Mirrors/ }))
  const mirrorX = await waitFor(() => screen.getByRole('button', { name: `Delete ${mirrored} from mirror-a` }))
  assert.equal(look(mirrorX), look(cloneX))
  atEnd(mirrorX, mirrorX.closest('.mirror-row'))

  // Exit leaves delete mode.
  await fireEvent.click(within(banner).getByRole('button', { name: 'Exit' }))
  await waitFor(() => assert.equal(footer.querySelector('.delete-mode-banner'), null))
  assert.equal(screen.queryByRole('button', { name: `Delete ${mirrored} from mirror-a` }), null)
  await finish()
})
