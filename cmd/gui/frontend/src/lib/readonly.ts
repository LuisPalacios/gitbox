// The limited remote (#240, #294, #295, #242, #244): a remote session changes
// the host only through the methods its server serves. The Go side refuses every
// other mutation before it leaves this machine; this module is the
// frontend's backstop, so a control that was missed fails at once with the
// refusal message instead of half-starting an action. Dimmed controls
// (lib/ro.ts) are only the visible part. What a session refuses follows its
// capabilities (#382). It has no runtime imports, so readonly.test.mjs can
// load it alone.

// Capabilities is what a session offers the window (cmd/gui
// session_capabilities.go, SessionCapabilities): ListSessions reports them
// per session (#376, #378). A local session offers everything but the ssh
// launches; a remote one only those.
export interface Capabilities {
  fileManager: boolean;
  localEditor: boolean;
  folderPicker: boolean;
  gcm: boolean;
  autostart: boolean;
  recipes: boolean;
  diagnostics: boolean;
  allCalls: boolean;
  updateCheck: boolean;
  sharedPrefs: boolean;
  savesLayout: boolean;
  sshLaunch: boolean;
  terminalProfiles: boolean;
  aiTools: boolean;
}

export const LOCAL_CAPABILITIES: Readonly<Capabilities> = Object.freeze({
  fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true,
  diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false,
  terminalProfiles: true, aiTools: true,
});

export const REMOTE_CAPABILITIES: Readonly<Capabilities> = Object.freeze({
  fileManager: false, localEditor: false, folderPicker: false, gcm: false, autostart: false, recipes: false,
  diagnostics: false, allCalls: false, updateCheck: false, sharedPrefs: false, savesLayout: false, sshLaunch: true,
  terminalProfiles: false, aiTools: false,
});

// BLOCKED_WITHOUT names the capability each refusable call needs. Every
// mutation is served since #244 (the config mutations since #294, the
// repository mutations since #295, the token credentials since #242, whose
// host refuses GCM itself, and the SSH keys since #244), so what is left
// are the launches with no remote equivalent (the file manager, the account
// folder and the host's config files: the Go side refuses them with
// not_available_remote), and autostart, which a remote session keeps off.
// Terminal profiles belong to this computer, so a remote session neither
// saves nor re-detects them (#598), and it never saves the AI tool list
// (#608) nor re-detects it (#610), and it never starts an AI desktop app,
// which runs only on this computer (#612). A mutation a remote server does
// not serve would need allCalls. The editor, terminal and AI harness launches open the host's folders over
// ssh (#243), and the harness refresh is a read. Every other call is a
// read, a served mutation or a client preference.
export const BLOCKED_WITHOUT: Readonly<Record<string, keyof Capabilities>> = Object.freeze({
  openAccountFolder: 'fileManager',
  openInExplorer: 'fileManager',
  openFileInEditor: 'localEditor',
  openRepoConfigInEditor: 'localEditor',
  setAutostart: 'autostart',
  saveTerminalProfiles: 'terminalProfiles',
  redetectProfiles: 'terminalProfiles',
  saveAIHarnesses: 'aiTools',
  redetectAIHarnesses: 'aiTools',
  openInAIDesktopApp: 'aiTools',
});

// READ_ONLY_BLOCKED are the calls a session can refuse.
export const READ_ONLY_BLOCKED: ReadonlySet<string> = new Set(Object.keys(BLOCKED_WITHOUT));

// isBlocked: a session without the capability the call needs refuses it.
// A local session refuses nothing.
export function isBlocked(name: string, capabilities: Readonly<Capabilities>): boolean {
  const needs = BLOCKED_WITHOUT[name];
  return needs !== undefined && !capabilities[needs];
}

// anyBlocked: a control that ends in any of these calls is dimmed.
export function anyBlocked(names: string | readonly string[], capabilities: Readonly<Capabilities>): boolean {
  return (typeof names === 'string' ? [names] : names).some((name) => isBlocked(name, capabilities));
}

// ReadOnlyError is what a blocked call rejects with.
export class ReadOnlyError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ReadOnlyError';
  }
}

type Calls = Record<string, (...args: never[]) => unknown>;

// guardCalls returns calls with every blocked one refusing while the
// session's capabilities() lack what it needs, and every failure passed
// through normalize (see decodeWindowError). message() gives the
// translated refusal.
export function guardCalls<T extends Calls>(calls: T, capabilities: () => Readonly<Capabilities>, message: () => string, normalize: (e: unknown, name: string) => unknown = (e) => e): T {
  const out: Record<string, unknown> = {};
  for (const [name, fn] of Object.entries(calls)) {
    const call = (...args: never[]) => {
      const result = fn(...args);
      return result instanceof Promise ? result.catch((e: unknown) => { throw normalize(e, name); }) : result;
    };
    out[name] = READ_ONLY_BLOCKED.has(name)
      ? (...args: never[]) => (isBlocked(name, capabilities()) ? Promise.reject(new ReadOnlyError(message())) : call(...args))
      : call;
  }
  return out as T;
}

// WindowError is a failed call of a remote window: its message is what to
// show, and code and hint say what failed (cmd/gui/errors.go, WindowErrorDTO).
export class WindowError extends Error {
  code: string;
  hint: string;
  constructor(message: string, code: string, hint: string, public detail = "", public retryAt?: number) {
    super(message);
    this.name = 'WindowError';
    this.code = code;
    this.hint = hint;
  }
}

const IDENTIFIER = /^[A-Za-z0-9._-]{1,64}$/;

// decodeWindowError turns the JSON text a remote window's calls fail with
// back into a WindowError whose message is the translated hint, or the
// backend's text when the catalog has none (tr returns the key itself).
// Anything else, such as the plain text of a local window, comes back as it
// came.
export function decodeWindowError(e: unknown, tr: (key: string) => string): unknown {
  const text = e instanceof Error ? e.message : typeof e === 'string' ? e : '';
  if (!text.startsWith('{')) return e;
  let dto: { message?: unknown; code?: unknown; hint?: unknown; detail?: unknown; retryAt?: unknown };
  try { dto = JSON.parse(text); } catch { return e; }
  if (!dto || typeof dto.message !== 'string') return e;
  const code = typeof dto.code === 'string' && IDENTIFIER.test(dto.code) ? dto.code : '';
  const hint = typeof dto.hint === 'string' && IDENTIFIER.test(dto.hint) ? dto.hint : '';
  const translated = hint ? tr(hint) : '';
  return new WindowError(translated && translated !== hint ? translated : dto.message, code, hint, typeof dto.detail === "string" ? dto.detail.slice(0, 300) : "", typeof dto.retryAt === "number" && Number.isFinite(dto.retryAt) ? dto.retryAt : undefined);
}

// isDisconnectError: the call failed because the remote window was not
// connected.
export function isDisconnectError(e: unknown): boolean {
  return e instanceof WindowError && e.code === 'remote.not_connected';
}

// backgroundAllowed: a remote window starts no background call (the focus
// reload, the periodic fetch) while it is not connected; the disconnect
// banner already says why nothing changes.
export function backgroundAllowed(remoteWindow: boolean, state: string | undefined): boolean {
  return !remoteWindow || state === 'connected';
}

// reloadErrorShown: a failed reload raises the config error banner, unless
// it failed because the remote window was not connected.
export function reloadErrorShown(e: unknown, remoteWindow: boolean, state: string | undefined): boolean {
  return !isDisconnectError(e) && backgroundAllowed(remoteWindow, state);
}

// clearsOnReconnect: a new connection clears the errors the disconnection
// left behind.
export function clearsOnReconnect(previous: string | undefined, next: string): boolean {
  return next === 'connected' && previous !== 'connected';
}
