import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// Sessions Go shows in this window (#388): at start the shell opens each
// session Go already holds beside the default one, closed tabs aside, and
// asks Go once to replay the log requests it missed (#461). A refused open,
// a failed list or a failed replay breaks nothing else. focus.ts is
// bundled with vite, as in registry.test.mjs. No host, no account, no token.
const root = fileURLToPath(new URL('../../../', import.meta.url))
const lib = fileURLToPath(new URL('../', import.meta.url))
const scratch = await mkdtemp(join(root, 'node_modules', '.focus-test-'))
after(() => rm(scratch, { recursive: true, force: true }))
const entry = join(scratch, 'entry.ts')
await writeFile(entry, `export { showHeldSessions } from ${JSON.stringify(join(lib, 'session/focus.ts'))}\n`)
const bundle = await build({
  configFile: false, root, logLevel: 'error',
  build: { write: false, minify: false, lib: { entry, formats: ['es'] }, rolldownOptions: { output: { codeSplitting: false } } },
})
const out = join(scratch, 'focus.mjs')
await writeFile(out, (Array.isArray(bundle) ? bundle[0] : bundle).output[0].code)
const { showHeldSessions } = await import(pathToFileURL(out).href)

test('the sessions Go holds at start open in the registry, but the default one and closed tabs', async () => {
  const opened = []
  let replays = 0
  await showHeldSessions({
    replayLogRequests: async () => { replays++ },
    open: async (id) => { opened.push(id) },
    listSessions: async () => [
      { id: 'local', kind: 'local', state: 'connected' },
      { id: 'remote:box', kind: 'remote', state: 'connecting' },
      { id: 'remote:old', kind: 'remote', state: 'connected', closed: true },
      { id: 'remote:nas', kind: 'remote', state: 'connected' },
    ],
  })
  assert.deepEqual(opened, ['remote:box', 'remote:nas'])
  assert.equal(replays, 1, 'the window asks Go once for the log requests it missed')
})

test('a refused open, a failed list or a failed replay breaks nothing else', async () => {
  const opened = []
  const errors = []
  let replays = 0
  const replay = async () => { replays++ }
  const prev = console.error
  console.error = (e) => errors.push(e)
  try {
    await showHeldSessions({
      open: async (id) => { if (id === 'remote:full') throw new Error('session.limit'); opened.push(id) },
      listSessions: async () => [{ id: 'local' }, { id: 'remote:full' }, { id: 'remote:box' }],
      replayLogRequests: replay,
    })
    await showHeldSessions({ open: async () => {}, listSessions: async () => { throw new Error('no sessions') }, replayLogRequests: replay })
    await showHeldSessions({
      open: async (id) => { opened.push(id) },
      listSessions: async () => [{ id: 'local' }, { id: 'remote:nas' }],
      replayLogRequests: async () => { throw new Error('no replay') },
    })
  } finally {
    console.error = prev
  }
  assert.deepEqual(opened, ['remote:box', 'remote:nas'])
  assert.equal(replays, 2, 'a failed list still asks for the missed log requests')
  assert.deepEqual(errors.map((e) => e.message), ['session.limit', 'no sessions', 'no replay'])
})
