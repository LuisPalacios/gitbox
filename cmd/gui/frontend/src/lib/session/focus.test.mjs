import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// Sessions Go shows in this window (#388): at start each session Go
// already holds beside the default one gets its tab, closed tabs aside,
// only the one Go shows is shown, so hosts reopened from the last quit
// leave this computer on screen (#523), and the shell asks Go once to
// replay the log requests it missed (#461). A refused open, a failed
// adopt or a failed replay breaks nothing else. focus.ts is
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

test('the sessions Go holds at start get their tabs, and only the one Go shows is shown', async () => {
  const opened = []
  let adopted = 0
  let replays = 0
  await showHeldSessions({
    replayLogRequests: async () => { replays++ },
    open: async (id) => { opened.push(id) },
    adopt: async () => {
      adopted++
      return [
        { id: 'local', kind: 'local', state: 'connected' },
        { id: 'remote:box', kind: 'remote', state: 'connecting', active: true },
        { id: 'remote:old', kind: 'remote', state: 'connected', closed: true },
        { id: 'remote:nas', kind: 'remote', state: 'connected' },
      ]
    },
  })
  assert.equal(adopted, 1, 'every held session gets its tab')
  assert.deepEqual(opened, ['remote:box'], 'only the session Go shows is shown')
  assert.equal(replays, 1, 'the window asks Go once for the log requests it missed')
})

test('hosts reopened from the last quit get their tabs without taking this computer away', async () => {
  const opened = []
  await showHeldSessions({
    replayLogRequests: async () => {},
    open: async (id) => { opened.push(id) },
    adopt: async () => [
      { id: 'local', kind: 'local', state: 'connected', active: true },
      { id: 'remote:box', kind: 'remote', state: 'connecting' },
      { id: 'remote:nas', kind: 'remote', state: 'connecting' },
    ],
  })
  assert.deepEqual(opened, [], 'the window stays on this computer')
})

test('a refused open, a failed adopt or a failed replay breaks nothing else', async () => {
  const opened = []
  const errors = []
  let replays = 0
  const replay = async () => { replays++ }
  const prev = console.error
  console.error = (e) => errors.push(e)
  try {
    await showHeldSessions({
      open: async (id) => { if (id === 'remote:full') throw new Error('session.limit'); opened.push(id) },
      adopt: async () => [{ id: 'local' }, { id: 'remote:full', active: true }, { id: 'remote:box' }],
      replayLogRequests: replay,
    })
    await showHeldSessions({ open: async () => {}, adopt: async () => { throw new Error('no sessions') }, replayLogRequests: replay })
    await showHeldSessions({
      open: async (id) => { opened.push(id) },
      adopt: async () => [{ id: 'local' }, { id: 'remote:nas', active: true }],
      replayLogRequests: async () => { throw new Error('no replay') },
    })
  } finally {
    console.error = prev
  }
  assert.deepEqual(opened, ['remote:nas'])
  assert.equal(replays, 2, 'a failed adopt still asks for the missed log requests')
  assert.deepEqual(errors.map((e) => e.message), ['session.limit', 'no sessions', 'no replay'])
})
