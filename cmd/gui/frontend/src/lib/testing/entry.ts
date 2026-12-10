export { render, cleanup, fireEvent, screen, waitFor, within } from '@testing-library/svelte/pure'
export { tick } from 'svelte'
export { default as App } from '../../App.svelte'
export { default as RepoRow } from '../components/RepoRow.svelte'
export { fakeBridge } from './fakeBridge'
export { languageStore } from '../i18n'
import '../../style.css'
import '../modals/modals.css'
export { get } from 'svelte/store'
export { default as HostSwitcher } from '../components/HostSwitcher.svelte'
export { default as RemoteHostsPage } from '../components/RemoteHostsPage.svelte'
export { default as PreferencesPage } from '../components/prefs/PreferencesPage.svelte'
// The Terminals manager, a page of Preferences (#598).
export { default as TerminalsPage } from '../components/prefs/TerminalsPage.svelte'
// The AI tools manager, a page of Preferences (#610).
export { default as AIToolsPage } from '../components/prefs/AIToolsPage.svelte'
export { default as RemoteConnected } from '../components/RemoteConnected.svelte'
export { default as OrphansModal } from '../modals/OrphansModal.svelte'
// The repo tree with linked worktrees (#521).
export { default as RepoTree } from '../components/RepoTree.svelte'
// The window's own stores: the default session's bundle, which the shared
// stores follow while it is active (#381).
import { defaultBundle } from '../session/active'
export const { repoStates, remoteWindow, remoteHost, configStore } = defaultBundle
// Sessions and their capabilities (#382): a test can make another session
// active and watch the controls follow it.
export { activeSession } from '../session/active'
export { createStoreBundle } from '../session/bundle'
export { LOCAL_CAPABILITIES, REMOTE_CAPABILITIES } from '../readonly'
// Sessions beside the default one (#386, #387): the window with its tabs,
// the registry and what a test needs to build a session's controller.
export { default as Window } from '../../Window.svelte'
export { createSessionRegistry } from '../session/registry'
export { createSessionController } from '../session/controller'
export { bridgeFor, sessionEvents } from '../bridge'
export { defaultBundle } from '../session/active'
// The clone details panel and its Git configuration tab (#476).
export { default as RepoDetail } from '../components/RepoDetail.svelte'
export { blockedActionHint, ro, remoteOff } from '../ro'
// The first-project step of onboarding and Find projects (#532, #521).
export { default as FirstProject } from '../FirstProject.svelte'
export { default as DiscoverModal } from '../modals/DiscoverModal.svelte'
// A component rendered alone has no session to release its events: a test
// makes the window's events follow a router that is already past startup.
export { events } from '../bridge'
export { createEventRouter } from '../events'
// The History graph's action registry (#549): a test adds an action to the
// mounted module graph's registry.
export { registerGraphAction } from '../graphActions'
// The theme, the palette and the hover help delay of the clone row (#569).
export { themeStore } from '../stores'
export { statusColor } from '../status'
export { HINT_DELAY_MS } from '../hint'
// The clone list's just-in-time compaction (#569).
export { compactRows } from '../compact'
// The History's version detail preference (#574).
export { historyDetail, setHistoryDetailSaver, DETAIL_DOCK_KEY } from '../historydetail'
export { writable } from 'svelte/store'
// The remote tint App.svelte paints on <html> (#331, #618).
export { applyTint } from '../tint'
// Edit account and its rename warning (#634).
export { default as EditAccountModal } from '../modals/EditAccountModal.svelte'
// Tidy up (#635): the account card's hint and the window.
export { default as AccountHeader } from '../components/AccountHeader.svelte'
export { default as TidyClonesModal } from '../modals/TidyClonesModal.svelte'
// Account check (#635): its window, the call that opens it and the account menu.
export { default as AccountCheckModal } from '../modals/AccountCheckModal.svelte'
export { openAccountCheck } from '../accountCheck'
export { default as AccountMenu } from '../components/AccountMenu.svelte'
