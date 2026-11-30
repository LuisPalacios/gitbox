import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'vite'

// The order of the host tabs (#460): the window keeps the order I dragged
// them to, new hosts open last, and a move happens among the tabs on
// screen while a tab the pill closed keeps its place. tabs.ts is bundled
// with vite, as in focus.test.mjs. No host, no account, no token.
const root = fileURLToPath(new URL('../../../', import.meta.url))
const lib = fileURLToPath(new URL('../', import.meta.url))
const scratch = await mkdtemp(join(root, 'node_modules', '.tabs-test-'))
after(() => rm(scratch, { recursive: true, force: true }))
const entry = join(scratch, 'entry.ts')
await writeFile(entry, `export { arrange, moveTab } from ${JSON.stringify(join(lib, 'session/tabs.ts'))}\n`)
const bundle = await build({
  configFile: false, root, logLevel: 'error',
  build: { write: false, minify: false, lib: { entry, formats: ['es'] }, rolldownOptions: { output: { codeSplitting: false } } },
})
const out = join(scratch, 'tabs.mjs')
await writeFile(out, (Array.isArray(bundle) ? bundle[0] : bundle).output[0].code)
const { arrange, moveTab } = await import(pathToFileURL(out).href)

const session = (id) => ({ info: { id } })
const ids = (list) => list.map((s) => s.info.id)

test('arrange follows the dragged order and puts new sessions last, as they opened', () => {
  const list = ['remote:a', 'remote:b', 'remote:c', 'remote:d'].map(session)
  assert.deepEqual(ids(arrange(list, [])), ['remote:a', 'remote:b', 'remote:c', 'remote:d'])
  assert.deepEqual(ids(arrange(list, ['remote:c', 'remote:a'])), ['remote:c', 'remote:a', 'remote:b', 'remote:d'])
  // An id with no session left changes nothing.
  assert.deepEqual(ids(arrange(list, ['remote:gone', 'remote:d'])), ['remote:d', 'remote:a', 'remote:b', 'remote:c'])
  assert.deepEqual(ids(list), ['remote:a', 'remote:b', 'remote:c', 'remote:d'], 'the list itself stays as it was')
})

test('moveTab moves a host among the tabs on screen and clamps to the ends', () => {
  const order = ['remote:a', 'remote:b', 'remote:c']
  assert.deepEqual(moveTab(order, order, 'remote:c', 0), ['remote:c', 'remote:a', 'remote:b'])
  assert.deepEqual(moveTab(order, order, 'remote:a', 1), ['remote:b', 'remote:a', 'remote:c'])
  assert.deepEqual(moveTab(order, order, 'remote:a', 99), ['remote:b', 'remote:c', 'remote:a'])
  assert.deepEqual(moveTab(order, order, 'remote:b', -4), ['remote:b', 'remote:a', 'remote:c'])
  assert.deepEqual(moveTab(order, order, 'remote:b', 1), order, 'a move to its own place changes nothing')
  assert.deepEqual(moveTab(order, order, 'local', 0), order, 'a session without a host tab does not move')
})

test('a tab the pill closed keeps its place while the tabs on screen move', () => {
  // b is closed but alive (#390): no tab, its slot kept.
  const order = ['remote:a', 'remote:b', 'remote:c', 'remote:d']
  const visible = ['remote:a', 'remote:c', 'remote:d']
  assert.deepEqual(moveTab(order, visible, 'remote:d', 0), ['remote:d', 'remote:b', 'remote:a', 'remote:c'])
  assert.deepEqual(moveTab(order, visible, 'remote:a', 2), ['remote:c', 'remote:b', 'remote:d', 'remote:a'])
  assert.deepEqual(moveTab(order, visible, 'remote:b', 0), order, 'a closed tab is not dragged')
})
