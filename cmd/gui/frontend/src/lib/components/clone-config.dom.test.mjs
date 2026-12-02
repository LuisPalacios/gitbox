import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mount } from '../testing/mount.mjs'

// The clone details panel explains the clone's Git configuration (#476):
// tabs "Changes" and "Git configuration", a file-style box with each value,
// its Git key and its source, and the repair actions only on a mismatch.

const none = []
const settings = (overrides = {}) => [
  { key: 'user.name', value: 'Fixture Person', source: 'local', conflicts: none },
  { key: 'user.email', value: 'person@example.invalid', source: 'global', conflicts: none },
  { key: 'remote.origin.url', value: 'https://git.example.invalid/team/repo.git', source: 'local', conflicts: none },
  { key: 'credential.helper', value: '', source: 'local', conflicts: none },
  { key: 'credential.username', value: 'person', source: 'url', conflicts: none },
].map((s) => ({ ...s, ...(overrides[s.key] ?? {}) }))

const proof = (fields = {}) => ({
  account: 'account-a', server: 'git.example.invalid', username: 'person',
  nameSource: 'account', emailSource: 'account', originURL: 'https://git.example.invalid/team/repo.git',
  helperChain: ['reset', 'store'], credentialFile: '/fixture/credentials/account-a',
  overrides: [], settings: settings(), verdict: 'safe', ...fields,
})

const mismatch = () => {
  const conflict = { scope: 'local', key: 'author.email', value: 'redacted' }
  return proof({
    verdict: 'unsafe', reason: 'mismatch', overrides: [conflict],
    settings: settings({ 'user.email': { value: 'redacted', source: 'local', conflicts: [conflict] } }),
  })
}

async function panel(t, answer, lang = 'en') {
  const ui = await mount(t)
  ui.languageStore.set(lang)
  let fixes = 0
  ui.fakeBridge(ui.window, { GetIdentityProof: async () => answer, RepairRepoIdentity: async () => {}, OpenRepoConfigInEditor: async () => {}, GetRepoGraph: async () => ({ rows: [], more: false }) })
  ui.render(ui.RepoDetail, {
    props: {
      state: { status: 'clean', path: '/fixture/team/repo' }, repoDetail: null, detailLoading: false,
      actions: {}, issueActions: {}, source: 'account-a', repo: 'team/repo', credentialStatus: undefined,
      onFixCredential: () => { fixes++ },
    },
  })
  // A clone opens on its History (#548); this panel lives on the next tab.
  await ui.fireEvent.click(ui.screen.getByRole('button', { name: lang === 'es' ? 'Configuración git' : 'Git configuration' }))
  const box = await ui.waitFor(() => {
    const found = ui.window.document.querySelector('.config-file')
    assert.ok(found)
    return found
  })
  return { ...ui, box, fixes: () => fixes }
}

const actionNames = (screen) => ['Repair', 'Fix credential', 'Open .git/config']
  .filter((name) => screen.queryByRole('button', { name }))

for (const [lang, tabs, title] of [
  ['en', ['Changes', 'Git configuration'], 'Explained contents of .git/config'],
  ['es', ['Cambios', 'Configuración git'], 'Contenido explicado de .git/config'],
]) {
  test(`the clone panel names its tabs and the explained file in ${lang}`, async (t) => {
    const { screen, box } = await panel(t, proof(), lang)
    for (const name of tabs) assert.ok(screen.getByRole('button', { name }), name)
    assert.equal(screen.getByRole('button', { name: tabs[1] }).getAttribute('aria-pressed'), 'true')
    assert.equal(box.querySelector('figcaption').textContent.trim(), title)
  })
}

test('each value shows its plain name, its Git key and its source', async (t) => {
  const { box } = await panel(t, proof())
  const row = (key) => box.querySelector(`[data-key="${key}"]`)
  const read = (key) => ({
    name: row(key).querySelector('.row-name').textContent.trim(),
    code: row(key).querySelector('.row-code').textContent.replace(/\s+/g, ' ').trim(),
    source: row(key).querySelector('.row-source').textContent.trim(),
  })
  assert.deepEqual(read('user.name'), { name: 'Commit author name', code: 'user.name = Fixture Person', source: 'Repository config' })
  assert.deepEqual(read('user.email'), { name: 'Commit author email', code: 'user.email = person@example.invalid', source: 'Global config' })
  assert.deepEqual(read('credential.helper'), { name: 'Credential helpers', code: 'credential.helper = Reset inherited helpers → Credential store', source: 'Repository config' })
  assert.deepEqual(read('credential.username'), { name: 'Sign-in username', code: 'credential.username = person', source: 'Fetch URL' })
  assert.equal(read('account').source, 'Gitbox account')
  assert.equal(read('credential-file').source, 'Gitbox account')
  assert.equal(box.querySelectorAll('[data-mismatch]').length, 0)
})

test('a matching clone shows only the confirmation and Check again', async (t) => {
  const { screen } = await panel(t, proof())
  assert.ok(screen.getByText(/^Every value matches the account account-a\./))
  assert.ok(screen.getByRole('button', { name: 'Check again' }))
  assert.deepEqual(actionNames(screen), [])
})

for (const reason of ['unverified', 'stale']) {
  test(`a matching clone whose check is ${reason} keeps only the confirmation`, async (t) => {
    const { screen } = await panel(t, proof({ verdict: 'warning', reason }))
    assert.ok(screen.getByText(/^Every value matches the account account-a\./))
    assert.ok(screen.getByRole('button', { name: 'Check again' }))
    assert.deepEqual(actionNames(screen), [])
  })
}

for (const reason of ['checkFailed', 'expires']) {
  test(`a matching clone whose credential reports ${reason} offers only Fix credential`, async (t) => {
    const ui = await panel(t, proof({ verdict: 'warning', reason }))
    assert.ok(ui.screen.getByText(/^Every value matches the account account-a\./))
    assert.deepEqual(actionNames(ui.screen), ['Fix credential'])
    ui.screen.getByRole('button', { name: 'Fix credential' }).click()
    assert.equal(ui.fixes(), 1)
  })
}

test('a mismatch highlights its row with the reason and shows the three actions', async (t) => {
  const { screen, box } = await panel(t, mismatch())
  assert.ok(screen.getByText('1 value doesn’t match the account account-a.'))
  const flagged = [...box.querySelectorAll('[data-mismatch]')].map((row) => row.dataset.key)
  assert.deepEqual(flagged, ['user.email'])
  const row = box.querySelector('[data-key="user.email"]')
  assert.equal(row.querySelector('.row-reason').textContent.trim(), 'author.email overrides it. Source: Repository config.')
  assert.equal(row.querySelector('.row-value').textContent.trim(), 'Hidden value')
  assert.deepEqual(actionNames(screen), ['Repair', 'Fix credential', 'Open .git/config'])
  assert.ok(screen.getByRole('button', { name: 'Check again' }))
})
