import type * as Bindings from '../../../wailsjs/go/main/App'
import type * as Runtime from '../../../wailsjs/runtime/runtime'
import type { Envelope, EventPayloads } from '../dto.generated'

type Calls = typeof Bindings
type Call = keyof Calls
type RuntimeCalls = Pick<typeof Runtime, 'WindowGetSize' | 'WindowGetPosition' | 'WindowSetMinSize' | 'WindowSetSize' | 'WindowSetPosition'>
type Listener = (envelope: unknown) => void

const LOCAL = { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false, terminalProfiles: true, aiTools: true }
const REMOTE = { fileManager: false, localEditor: false, folderPicker: false, gcm: false, autostart: false, recipes: false, diagnostics: false, allCalls: false, updateCheck: false, sharedPrefs: false, savesLayout: false, sshLaunch: true, terminalProfiles: false, aiTools: false }

// The default answers of the session dispatcher (#378, #382), unless a test
// gives its own. ListSessions reports the window's one session: remote when
// GetWindowMode says the window is a remote one, as a window launched with
// --remote is. SessionCall runs the named binding's response, so a test
// answers a call the same way whichever session it runs on; the call is
// recorded under that binding's name, with its session. As in Go, the main
// window shows its sessions as tabs (#389) and the other windows do not:
// GetViewMode reports tabs in the main window and no view elsewhere (#391),
// and SetWindowAway takes the away state.
function sessionDefaults(responses: Partial<Calls>, run: (name: Call, args: unknown[], session: string) => Promise<unknown>): Partial<Calls> {
  return {
    MultiSessionEnabled: (async () => {
      const mode = await responses.GetWindowMode?.()
      return mode === undefined || mode === 'main'
    }) as Calls['MultiSessionEnabled'],
    ListSessions: (async () => {
      const mode = await responses.GetWindowMode?.()
      return mode === 'remote'
        ? [{ id: 'remote:fixture', kind: 'remote', alias: 'fixture', state: 'connecting', capabilities: { ...REMOTE } }]
        : [{ id: 'local', kind: 'local', state: 'connected', capabilities: { ...LOCAL } }]
    }) as unknown as Calls['ListSessions'],
    SessionCall: ((session: string, method: string, args: unknown[]) => run(method as Call, args, session)) as Calls['SessionCall'],
    GetViewMode: (async () => {
      const mode = await responses.GetWindowMode?.()
      return { mode: mode === undefined || mode === 'main' ? 'tabs' : '', saved: 'tabs' }
    }) as unknown as Calls['GetViewMode'],
    // Every window reports at once that it starts in use (#436).
    SetWindowAway: (async () => {}) as Calls['SetWindowAway'],
    // The main window asks Go for the log requests it missed (#461).
    ReplayLogRequests: (async () => {}) as Calls['ReplayLogRequests'],
    TakeManageRemotesRequest: async () => false,
  }
}

/**
 * Keep the real bridge and event router in the module graph. Replace their native transport.
 * bySession answers a SessionCall of one session (#387) before responses does.
 */
export function fakeBridge(window: Window, responses: Partial<Calls>, runtime: Partial<RuntimeCalls> = {}, bySession: Record<string, Partial<Calls>> = {}) {
  const listeners = new Map<string, Set<Listener>>()
  const calls: { name: Call; args: unknown[]; session?: string }[] = []
  const unexpected: string[] = []
  function subscribe(name: string, handler: Listener) {
    const group = listeners.get(name) ?? new Set<Listener>()
    listeners.set(name, group)
    group.add(handler)
    return () => {
      group.delete(handler)
      if (!group.size) listeners.delete(name)
    }
  }
  async function run(name: Call, args: unknown[], session?: string) {
    if (name !== 'SessionCall' || responses.SessionCall) calls.push(session === undefined ? { name, args } : { name, args, session })
    const own = session === undefined ? undefined : bySession[session]?.[name]
    const respond = (own ?? responses[name] ?? defaults[name]) as ((...args: unknown[]) => unknown) | undefined
    if (respond) return respond(...args)
    unexpected.push(name)
    throw new Error(`Unexpected Wails call ${name}`)
  }
  const defaults = sessionDefaults(responses, run)
  const app = new Proxy({}, {
    get(_target, name: Call) {
      return (...args: unknown[]) => run(name, args)
    },
  })
  Object.assign(window, { go: { main: { App: app } }, runtime: { ...runtime, EventsOnMultiple: subscribe } })
  return {
    calls,
    unexpected,
    emit<K extends keyof EventPayloads>(name: K, envelope: Envelope<EventPayloads[K]>) {
      for (const handler of listeners.get(name) ?? []) handler(envelope)
    },
    activeEvents: () => [...listeners.keys()],
  }
}
