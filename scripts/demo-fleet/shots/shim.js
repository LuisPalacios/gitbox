// shim.js — The Wails bindings of a GitboxApp window, for a page that
// capture.mjs renders in headless Chrome.
//
// capture.mjs injects it before the app loads, after window.__SHOTS__ (the
// image's language, theme, clone layout, page clock and served methods).
// A method that gitbox-server serves goes to the server through the
// capture.mjs bridge (/__rpc), and the server's events come back on
// /__events. Every other binding belongs to the window's own process: the
// shim answers it here with fixed fake values. A binding in neither list
// fails the run, so a screenshot never shows a half-answered window.
(() => {
  const shots = window.__SHOTS__;
  const served = new Set(shots.served);

  // The page clock starts at a fixed instant and runs from there, so every
  // relative time ("3w ago") reads the same on every run.
  const RealDate = Date;
  const started = performance.now();
  const now = () => shots.clock + Math.floor(performance.now() - started);
  class FixedDate extends RealDate {
    constructor(...args) { if (args.length) super(...args); else super(now()); }
    static now() { return now(); }
  }
  window.Date = FixedDate;

  // Idle tracking: capture.mjs shoots once no call is pending and the page
  // has not changed for a while.
  let pending = 0;
  let changed = performance.now();
  const unexpected = [];
  new MutationObserver(() => { changed = performance.now(); })
    .observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
  addEventListener('DOMContentLoaded', () => {
    const style = document.createElement('style');
    style.textContent = '* { caret-color: transparent !important; }';
    document.head.append(style);
  });

  // The window's tools: fake, the same on every machine.
  const tools = {
    editors: [{ name: 'VS Code', command: 'code' }],
    terminal_apps: [{ id: 'terminal', name: 'Terminal', command: 'open', args_template: ['-a', 'Terminal', '{path}'] }],
    shells: [{ id: 'zsh', name: 'zsh', command: '/bin/zsh', args: ['-l'] }],
    terminal_profiles: [{ id: 'terminal-zsh', name: 'Terminal', terminal: 'terminal', shell: 'zsh', default: true, source: 'detected' }],
    ai_harnesses: [
      { name: 'Claude Code', command: 'claude', source: 'detected' },
      { name: 'Codex CLI', command: 'codex', source: 'detected' },
    ],
  };
  const freshness = {
    choices: { periodicSync: 'off', maxFetchAge: '24h', idleSweep: 'off' }, off: true,
    periodicSyncChoices: ['off', '1m', '5m', '15m', '30m'], maxFetchAgeChoices: ['1h', '6h', '12h', '24h'], idleSweepChoices: ['on', 'off'],
  };
  const prefs = { language: shots.lang, theme: shots.theme, clone_layout: shots.layout, session_view: 'tabs', periodic_sync: 'off' };
  function withPrefs(config) {
    if (!config || !config.global) return config;
    Object.assign(config.global, prefs, tools);
    config.freshness = freshness;
    return config;
  }
  const after = {
    GetConfig: withPrefs,
    ReloadConfig: withPrefs,
    RedetectProfiles: withPrefs,
    GetStartupSnapshot: snap => { if (snap) withPrefs(snap.config); return snap; },
    // The app's scheduler runs a Fetch all at launch, which also checks
    // every credential; the server runs it when the first status pass starts.
    BeginStatus: result => {
      if (!fetched) { fetched = true; call('RunFleetCheck', ['fetch-all']).catch(() => {}); }
      return result;
    },
  };
  let fetched = false;

  const capabilities = { fileManager: true, localEditor: true, folderPicker: true, gcm: true, autostart: true, recipes: true, diagnostics: true, allCalls: true, updateCheck: true, sharedPrefs: true, savesLayout: true, sshLaunch: false };
  const remotes = [
    { alias: 'buildbox', serverDir: '', editor: '' },
    { alias: 'nas-lab', serverDir: '', editor: '' },
  ];
  const nothing = async () => {};
  // The window's own bindings (the LOCAL rows of cmd/gui/classification.go).
  const local = {
    GetWindowMode: async () => 'main',
    MultiSessionEnabled: async () => true,
    ListSessions: async () => [{ id: 'local', kind: 'local', state: 'connected', capabilities, active: true }],
    GetViewMode: async () => ({ mode: 'tabs', saved: 'tabs' }),
    SetViewMode: nothing,
    SetTabOrder: nothing,
    SetWindowAway: nothing,
    ReplayLogRequests: nothing,
    // Manage remote hosts asks Go, which hands the request back to the
    // main window (remote:manage), as it does here.
    TakeManageRemotesRequest: async () => { const asked = manageAsked; manageAsked = false; return asked; },
    OpenRemotesWindow: async () => { manageAsked = true; setTimeout(() => emit('remote:manage', ''), 0); return {}; },
    MarkStartup: nothing,
    GetStartupTiming: async () => ({}),
    CheckUpdateRecovery: async () => '',
    ResolveUpdateRecovery: nothing,
    GetAutostart: async () => false,
    SetAutostart: nothing,
    GetLanguage: async () => shots.lang,
    SetLanguage: nothing,
    SetTheme: nothing,
    SetCloneLayout: nothing,
    SetCloneSplit: nothing,
    SetHistoryDetail: nothing,
    SetShowPullPlan: nothing,
    GetFreshness: async () => freshness,
    GetPeriodicSync: async () => 'off',
    SetPeriodicSync: nothing,
    SetMaxFetchAge: nothing,
    SetIdleSweep: nothing,
    GetRemoteTint: async () => 'blue',
    SetRemoteTint: nothing,
    ListRemotes: async () => ({ remotes, remoteEditors: ['code', 'cursor'] }),
    ListSSHHosts: async () => [{ alias: 'pi-cluster', names: ['pi-cluster'] }, { alias: 'workstation', names: ['workstation'] }],
    RemoteInfo: async () => ({ state: 'connected', alias: '' }),
    GetScheduledTasks: async () => [],
    HarnessProfileTargets: async () => [{ command: 'claude', name: 'Claude Code', variable: 'CLAUDE_CONFIG_DIR' }],
    MissingModernTerminal: async () => false,
    // The default session's checks run on the server (RunFleetCheck).
    RunTask: async name => { await call('RunFleetCheck', [name]); return 'finished'; },
    TitleBarDoubleClick: nothing,
    // A sidebar or section fold is the window's layout; the screenshot keeps it.
    SetCollapsed: nothing,
    ShowWindow: nothing,
  };

  async function server(method, args) {
    const response = await fetch('/__rpc', { method: 'POST', body: JSON.stringify({ method, args }) });
    const answer = await response.json();
    if (answer.error) {
      const data = answer.error.data || {};
      throw new Error(JSON.stringify({ message: data.message || answer.error.message || 'error', code: data.code || '', hint: data.hint || '' }));
    }
    return answer.result;
  }

  async function call(name, args) {
    pending++;
    try {
      if (Object.hasOwn(local, name)) return await local[name](...args);
      if (served.has(name)) {
        const result = await server(name, args);
        return after[name] ? after[name](result) : result;
      }
      unexpected.push(name);
      throw new Error(`shots: no answer for the binding ${name}`);
    } finally {
      pending--;
      changed = performance.now();
    }
  }

  let manageAsked = false;
  const listeners = new Map();
  function emit(name, ...payload) {
    for (const entry of [...(listeners.get(name) ?? [])]) entry.callback(...payload);
    changed = performance.now();
  }
  function on(name, callback, max = -1) {
    const entry = { left: max, callback: (...args) => { if (entry.left > 0 && --entry.left === 0) group.delete(entry); callback(...args); } };
    const group = listeners.get(name) ?? new Set();
    listeners.set(name, group);
    group.add(entry);
    return () => group.delete(entry);
  }
  // The server detects the AI harnesses of the machine it runs on; the
  // window shows the fake ones instead.
  const events = { 'harnesses:updated': () => [tools.ai_harnesses] };
  new EventSource('/__events').onmessage = message => {
    const { name, payload } = JSON.parse(message.data);
    emit(name, ...(events[name] ? events[name](payload) : payload));
  };

  window.go = { main: { App: new Proxy({}, { get: (_, name) => (...args) => call(String(name), args) }) } };
  window.runtime = {
    EventsOnMultiple: on,
    EventsOn: (name, callback) => on(name, callback),
    EventsOnce: (name, callback) => on(name, callback, 1),
    EventsOff: name => listeners.delete(name),
    EventsOffAll: () => listeners.clear(),
    EventsEmit: () => {},
    WindowIsFullscreen: async () => false,
    WindowGetSize: async () => ({ w: innerWidth, h: innerHeight }),
    WindowGetPosition: async () => ({ x: 0, y: 0 }),
    WindowSetMinSize: () => {},
    WindowSetSize: () => {},
    WindowSetPosition: () => {},
    WindowSetTitle: () => {},
    BrowserOpenURL: () => {},
    LogPrint: () => {}, LogTrace: () => {}, LogDebug: () => {}, LogInfo: () => {},
    LogWarning: () => {}, LogError: () => {}, LogFatal: () => {},
    Environment: async () => ({ buildType: 'production', platform: 'darwin', arch: 'arm64' }),
    Quit: () => {},
  };

  window.__shots = {
    state: () => ({ pending, quiet: Math.floor(performance.now() - changed), unexpected: [...unexpected] }),
  };
})();
