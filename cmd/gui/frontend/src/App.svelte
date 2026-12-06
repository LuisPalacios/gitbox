<script lang="ts">
  import { createSessionController } from './lib/session/controller';
  import { onDestroy, onMount, tick } from 'svelte';
  import { get } from 'svelte/store';
  import { settingsSaveFailed, bridgeFor, events, sessionEvents, reloadFreshness } from './lib/bridge';
  import type { main } from '../wailsjs/go/models';
  import PullPlanModal from './lib/modals/PullPlanModal.svelte';
  import type { DoctorPrecheckDTO } from './lib/bridge';
  import { backgroundAllowed } from './lib/readonly';
  import { lookupPRSummary, themeStore } from './lib/stores';
  import { activeSession, defaultBundle } from './lib/session/active';
  import { detailLocked, detailFolds, pullSettled, accountHealth } from './lib/status';
  import { derivePresentation, CALM_RANK } from './lib/presentation';
  import { createDetailLoader } from './lib/repo-detail';
  import { canCreateWith, type HealthFix } from './lib/status';
  import { editorOff } from './lib/remotehost';
  import type { ErrorActions } from './lib/explain';
  import { commandKey, typingIn, dialogOnScreen } from './lib/keyboard';
  import { resolveView, viewAccount, accountView, attentionCounts } from './lib/views';
  import { createTexts, languageStore, normalizeLanguage } from './lib/i18n';
  import { errorText } from './lib/notices';
  import { launchWithGitHubCLICheck } from './lib/ghcheck';
  import { Quit } from '../wailsjs/runtime/runtime';
  import { TitleBarDoubleClick } from '../wailsjs/go/main/App';
  import type { ConfigDTO, CredentialFinding, CredentialStatus, RepoState, EditorInfo, AIHarnessInfo, TerminalAppInfo, ShellInfo, TerminalProfileInfo, WorkspaceChoiceDTO, RepoDetailView, GlobalIdentityWarn, GCMWarn, GitignoreWarn, GitignoreInstalled, StartupSnapshot } from './lib/types';
  import Onboarding from './lib/Onboarding.svelte';
  import ConfigErrorScreen from './lib/components/ConfigErrorScreen.svelte';
  import TopBar from './lib/components/TopBar.svelte';
  import SessionTabs from './lib/components/SessionTabs.svelte';
  import PreferencesPage from './lib/components/prefs/PreferencesPage.svelte';
  import Sidebar from './lib/components/Sidebar.svelte';
  import AttentionView from './lib/components/AttentionView.svelte';
  import AccountView from './lib/components/AccountView.svelte';
  import RepoList from './lib/components/RepoList.svelte';
  import type { RowProps } from './lib/components/RepoRow.svelte';
  import { cloneLayoutOf } from './lib/bridge';
  import type { CloneLayout } from './lib/bridge';
  import ClonePage from './lib/components/ClonePage.svelte';
  import SplitDivider from './lib/components/SplitDivider.svelte';
  import { CLONE_MIN_PX, LIST_MIN_PX, SPLIT_DEFAULT, cloneSplitOf, listMinOf, splitTooNarrow } from './lib/split';
  import { historyDetailOf } from './lib/versiondetail';
  import type { HistoryDetailPref } from './lib/versiondetail';
  import { historyDetail, provideDetailDock, setHistoryDetailSaver } from './lib/historydetail';
  import Footer from './lib/components/Footer.svelte';
  import UpdatePill from './lib/components/UpdatePill.svelte';
  import { prPanelOf, type PRSelection } from './lib/pr-status';
  import PRPanel from './lib/components/PRPanel.svelte';
  import { sessionStatus } from './lib/status-messages';
  import { blockedActionHint } from './lib/ro';
  import type { StoreBundle } from './lib/session/bundle';
  import { sessionTabs } from './lib/session/tabs';
  import type { TabStrip } from './lib/session/tabs';
  import type { SessionController, UpdateStores } from './lib/session/controller';
  import type { SessionInfo } from './lib/bridge';
  import ExternalConfirm from './lib/components/ExternalConfirm.svelte';
  import { openExternal, setLinkNoticeTitle } from './lib/external';
  import DiscoverModal from './lib/modals/DiscoverModal.svelte';
  import SshTokenModal from './lib/modals/SshTokenModal.svelte';
  import EditAccountModal from './lib/modals/EditAccountModal.svelte';
  import DeleteCloneModal from './lib/modals/DeleteCloneModal.svelte';
  import SweepModal from './lib/modals/SweepModal.svelte';
  import OrphansModal from './lib/modals/OrphansModal.svelte';
  import AddAccountModal from './lib/modals/AddAccountModal.svelte';
  import CredentialModal from './lib/modals/CredentialModal.svelte';
  import DeleteAccountModal from './lib/modals/DeleteAccountModal.svelte';
  import RootsModal from './lib/modals/RootsModal.svelte';
  import RootPickerModal from './lib/modals/RootPickerModal.svelte';
  import WorkspacePickerModal from './lib/modals/WorkspacePickerModal.svelte';
  import CreateRepoModal from './lib/modals/CreateRepoModal.svelte';
  import { repoTreeRows } from './lib/repo-tree';
  import { themeChoiceOf, accountPrefill } from './lib/theme';
  import { applyTint } from './lib/tint';
  import { compactRows } from './lib/compact';
  import type { ThemeChoice } from './lib/theme';

  // ── The session this shell shows (#353, #387) ──
  // A window shows its default session; the main window (Window.svelte)
  // also mounts one shell per tab (#386, #389). Each shell owns
  // its session's controller, layout, banners and modals, reads its own
  // store bundle and calls through its own bridge, so nothing it does
  // reaches another tab. Only the active shell renders its dashboard; a
  // hidden one keeps its timers, events and open modals for its return.
  /** The session's store bundle: the window's default one unless this is another tab. */
  export let stores: StoreBundle = defaultBundle;
  /** The tab's session, as Go reported it; null for the window's default session. */
  export let info: SessionInfo | null = null;
  /** Whether this shell is the one on screen. */
  export let active = true;
  /** Hands the window this shell's controller, for its tab. */
  export let onSession: ((controller: SessionController) => void) | null = null;
  /**
   * The update of the app, for another tab's footer: the window's default
   * session hears it (#389). Null for the default session, which has its own.
   */
  export let update: UpdateStores | null = null;
  /** The window's tab bar (#474), drawn below the logo bar while this shell is on screen; null without tabs. */
  export let strip: TabStrip | null = null;
  // The tabs of the window (#387), null in a window without tabs.
  const tabs = sessionTabs();
  // The default session runs the window's lifecycle: the window mode, the
  // startup timing, update recovery and quitting.
  const primary = info === null;

  let languageChoice: 'en' | 'es' = 'en';

  // A repo row toggles its detail panel once its first scan is in.
  function activateRepoRow(sourceKey: string, repoName: string, status: string) {
    if (status !== 'unknown') toggleRepoDetail(sourceKey, repoName, status);
  }

  // ── Action menu (kebab) ──
  let actionMenuRepo: string | null = null;
  let actionMenuAccount: string | null = null;
  $: configEditors = ($configStore?.global?.editors || []) as EditorInfo[];
  // Harnesses the Go-side sync flagged `missing` (binary uninstalled) stay
  // in config but never reach the launcher menus (issue #81).
  $: configAIHarnesses = (($configStore?.global?.ai_harnesses || []) as AIHarnessInfo[]).filter(h => !h.missing);
  // v2.1 Terminal Profile model (issue #69). configProfiles drives the
  // per-row launcher's terminal section; configApps + configShells are
  // referenced by the Gear-panel TerminalsSection for editing.
  $: configApps = ($configStore?.global?.terminal_apps || []) as TerminalAppInfo[];
  $: configShells = ($configStore?.global?.shells || []) as ShellInfo[];
  $: configProfiles = ($configStore?.global?.terminal_profiles || []) as TerminalProfileInfo[];

  // ── Global identity warning ──
  let globalIdentityWarn: GlobalIdentityWarn | null = null;

  // ── Global GCM credential-helper warning ──
  // Surfaces when a GCM account exists but ~/.gitconfig has no (or wrong)
  // global `credential.helper` / `credential.credentialStore`. Without those,
  // GCM fills fall through to a TTY prompt and fail with the cryptic
  // "Device not configured" error inside the GUI.
  let globalGCMWarn: GCMWarn | null = null;
  let globalGCMFixing = false;

  // ── Global gitignore warning ──
  // Banner shown when ~/.gitignore_global is missing the recommended block
  // (or core.excludesfile is unset, or duplicates live outside the sentinels).
  // The user can install in one click; gitbox creates a timestamped .bak-…
  // backup of any existing file. Gated by the check_global_gitignore
  // preference — the gear-panel toggle binds to `checkGitignorePref`.
  let gitignoreWarn: GitignoreWarn | null = null;
  let gitignoreInstalling = false;
  let gitignoreInstalled: GitignoreInstalled | null = null;
  let gitignoreError = '';
  let checkGitignorePref = true;

  // ── Session (#379, #380, #381, #383, #387) ──
  // The controller owns its event router and listeners, the run bookkeeping
  // they update and the lifecycle; the shell renders from its stores and
  // keeps layout, modals and navigation. What the shell changes in its
  // stores goes to its bundle (sessionStores), its notices go to that
  // session, and its calls go through its own bridge (#382), whichever tab
  // is active when they end. A tab's session leaves the startup timing to
  // the window's.
  const sessionStores = stores;
  const ownBridge = bridgeFor(sessionStores);
  const bridge: typeof ownBridge = primary ? ownBridge : { ...ownBridge, markStartup: async () => {} };
  const { t } = createTexts(sessionStores.remoteTextHost);
  const pushNotice = sessionStores.pushNotice;
  const { configStore, accounts, sources, repoStates, prSettings, workspacePlaceholders, remoteHost, notices, prsByAccount } = sessionStores;
  const session = createSessionController({
    bridge,
    subscribe: sessionEvents.forSession(info?.id ?? ''),
    stores: sessionStores,
    host: {
      applySnapshot,
      applyReload,
      startupChecks,
      askWorkspaceChoices: (choices) => { void askWorkspaceChoices(choices); },
      markRemote,
      refreshDetail,
      discoverDone: (data) => discoverDialog?.onDone(data),
      // A session Go shows, handed over by another process or opened by
      // Connect (#388), shows in its tab; the window reports a tab that
      // did not open.
      showSession: (id) => { void get(tabs)?.open(id); },
      quit: () => { if (primary) Quit(); },
    },
  });
  onSession?.(session);

  // follow puts this session on screen: the shared stores follow its bundle
  // and the components that subscribe through events follow its router. It
  // runs before the dashboard mounts, so its components subscribe to this
  // session. A shell that comes back on screen also gives the window its
  // theme, language and tint again (the tint follows active below).
  let shownActive = active;
  let loaded = false;
  function follow() {
    activeSession.set(sessionStores);
    events.follow(session.events);
  }
  if (active) follow();
  $: if (active !== shownActive) {
    shownActive = active;
    if (active) {
      follow();
      if (loaded) {
        applyTheme();
        languageStore.set(languageChoice);
      }
    }
  }
  const {
    syncing, fetchRun, pullRun, fetchingAll, fetchingRepos, lastFetchTime, networkDown, credStatuses,
    rollbackVersion, remoteTint,
    firstRun, cfgLoadErrorModal, cfgLoadErrorMsg, cfgLoadErrorBusy, cfgRepairFailure, cfgBackups, configPath, serverOS,
    reloadError, repoNesting, credentialFindings, orphanList, ignoredClones, skippedClones, skippedFolders, skippedScans,
    orphanCount, workspaceChoices, remoteState, remoteLoaded, remoteLoading,
    executePullAll, failPullAll, markSyncStart, verifyAllCredentials,
    reloadFromDisk, reloadConfigFromDisk, runReconcile, applyReconcile,
  } = session;

  // ── Update state ──
  // The logo bar shows the update of the app, the same in every tab: the default
  // session hears of it, and another tab shows that session's. The error
  // of applying it stays here.
  const { updateInfo, updateApplying, updateProgress, updateDone, updateDismissed } = update ?? session;
  let updateError = '';

  async function checkGlobalIdentity() {
    try {
      const gs = await bridge.checkGlobalIdentity();
      globalIdentityWarn = (gs.hasName || gs.hasEmail) ? gs : null;
    } catch { globalIdentityWarn = null; }
  }

  async function fixGlobalIdentity() {
    try {
      await bridge.removeGlobalIdentity();
      globalIdentityWarn = null;
    } catch (e: any) {
      console.error('Failed to remove global identity:', e);
    }
  }

  async function checkGlobalGCM() {
    try {
      const needed = await bridge.isGlobalGCMConfigNeeded();
      if (!needed) { globalGCMWarn = null; return; }
      const s = await bridge.checkGlobalGCMConfig();
      globalGCMWarn = s.needsFix ? s as GCMWarn : null;
    } catch { globalGCMWarn = null; }
  }

  async function fixGlobalGCM() {
    if (globalGCMFixing) return;
    globalGCMFixing = true;
    try {
      await bridge.fixGlobalGCMConfig();
      globalGCMWarn = null;
    } catch (e: any) {
      console.error('Failed to fix global GCM config:', e);
    } finally {
      globalGCMFixing = false;
    }
  }

  async function loadCheckGitignorePref() {
    try {
      checkGitignorePref = await bridge.getCheckGlobalGitignore();
    } catch { checkGitignorePref = true; }
  }

  async function setCheckGitignorePref(enabled: boolean) {
    try {
      await bridge.setCheckGlobalGitignore(enabled);
      checkGitignorePref = enabled;
      if (enabled) {
        // Re-run the check immediately so the user sees the result without
        // having to restart the app.
        checkGlobalGitignore();
      } else {
        // Dismiss any currently-shown banner when opting out.
        gitignoreWarn = null;
      }
    } catch (e: any) {
      settingsSaveFailed(e, () => setCheckGitignorePref(enabled));
    }
  }

  async function checkGlobalGitignore() {
    try {
      const s = await bridge.checkGlobalGitignore();
      gitignoreWarn = s.needsAction ? s : null;
    } catch (e: any) {
      console.error('Failed to check global gitignore:', e);
      gitignoreWarn = null;
    }
  }

  async function installGlobalGitignore() {
    gitignoreInstalling = true;
    gitignoreError = '';
    try {
      const res = await bridge.installGlobalGitignore();
      gitignoreInstalled = {
        backupPath: res.backupPath,
        setExcludesfile: res.setExcludesfile,
        alreadyUpToDate: res.alreadyUpToDate,
      };
      // Re-check so the banner reflects the post-install state.
      await checkGlobalGitignore();
    } catch (e: any) {
      console.error('Failed to install global gitignore:', e);
      gitignoreError = errorText(e);
    } finally {
      gitignoreInstalling = false;
    }
  }

  // ── Onboarding ──
  // The dashboard loads the language, but onboarding shows before it does.
  $: if ($firstRun) bridge.getLanguage().then((l) => showLanguage(normalizeLanguage(l))).catch(() => {});

  // ── Config-load-error screen (issue #60, smoke-test feedback) ──
  // Rendered when the session found a config file that existed but failed
  // to parse. Four recovery actions, the first three in the session:
  //   • Restore from a dated backup under ~/.config/gitbox/ (primary path)
  //   • Auto-repair — reload the file and save it back in the current format
  //   • Start fresh — walk through onboarding, overwriting the broken file
  //   • Exit — close GitboxApp so the user can fix the file manually
  //
  // Rendered as a full-screen Svelte view (NOT a window.confirm) because
  // macOS WebKit was observed to auto-dismiss confirm() without showing a
  // dialog, causing the app to flash and exit on corrupted configs.
  const { restoreBackup: cfgRestoreBackup, repairConfig: cfgDoRepair, startFresh: cfgStartFresh } = session;
  let rollbackBusy = false;
  let rollbackError = false;
  async function resolveUpdate(rollback: boolean) {
    rollbackBusy = true;
    rollbackError = false;
    try {
      await bridge.resolveUpdateRecovery(rollback);
      $rollbackVersion = '';
    } catch { rollbackError = true; }
    finally { rollbackBusy = false; }
  }

  async function finishOnboarding(result: { sourceKey: string; repos: string[] } | null) {
    await session.reset();
    if (result) await cloneRepos(result.sourceKey, result.repos);
  }

  const addAccount = () => addAccountDialog.open();

  // Re-run the scan for a container: nested clones gitbox recognises are
  // added on the spot; the Unmatched list opens for the rest.
  async function rescanContainer() {
    const res = await runReconcile();
    if ($orphanList.some(o => o.nested)) {
      showOrphanModal();
    } else if (res && res.adopted > 0) {
      pushNotice('info', $t(res.adopted === 1 ? 'notice.pickedUpOne' : 'notice.pickedUp', { n: res.adopted }));
    } else {
      pushNotice('info', $t('notice.noNested'));
    }
  }

  // ── Clone roots (settings) ──
  let rootsDialog: RootsModal;
  const openRoots = () => rootsDialog.openRoots();

  // ── Theme ──
  // Persisted as global.theme (empty = follow the OS).
  let themeChoice: ThemeChoice = 'system';
  let resolvedTheme: 'light' | 'dark' = 'dark';
  // remoteTint is the color a remote window tints its band and sidebar
  // with (#331); a local window never paints it.
  // The window shows the tint of the tab on screen.
  $: if (active) applyTint(document.documentElement, windowMode === 'remote' && $remoteTint ? $remoteTint : null, $themeStore);

  // applyTheme resolves the session's theme; the window takes it while the
  // session is on screen.
  function applyTheme() {
    if (themeChoice === 'system') {
      resolvedTheme = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    } else {
      resolvedTheme = themeChoice;
    }
    if (!active) return;
    themeStore.set(resolvedTheme);
    document.documentElement.setAttribute('data-theme', resolvedTheme);
  }

  // showLanguage gives the window the session's language while it is on screen.
  function showLanguage(lang: 'en' | 'es') {
    languageChoice = lang;
    if (active) languageStore.set(lang);
  }

  function setTheme(choice: ThemeChoice) {
    themeChoice = choice;
    applyTheme();
    bridge.setTheme(choice).catch((e) => console.error('saving theme failed', e));
  }

  function cycleTheme() {
    const order: ThemeChoice[] = ['system', 'light', 'dark'];
    setTheme(order[(order.indexOf(themeChoice) + 1) % 3]);
  }

  let pullPlan: main.PullPlanDTO | null = null;
  let loadingPullPlan = false;
  $: if (remoteOffline) pullPlan = null;

  // One pull run at a time: Pull all and every account's Pull wait for it.
  $: pullBusy = $syncing || loadingPullPlan || !!pullPlan || remoteOffline;

  const syncAll = () => startPull('');
  const pullAccount = (accountKey: string) => startPull(accountKey);

  // startPull runs Pull all, or the pull of one account's clones when account
  // is not empty, after its plan when Preferences asks for one.
  async function startPull(account: string) {
    // Live values, not pullBusy: a second click can land before Svelte
    // recomputes it.
    if ($syncing || loadingPullPlan || pullPlan || remoteOffline) return;
    if (!$configStore?.global?.show_pull_plan) {
      await executePullAll('', account);
      return;
    }
    loadingPullPlan = true;
    try {
      const plan = await bridge.previewPullAll(account);
      if (!lifetime.signal.aborted && !remoteOffline) pullPlan = plan;
    } catch (error) {
      failPullAll(String(error));
    } finally {
      loadingPullPlan = false;
    }
  }

  function confirmPullPlan() {
    if (!pullPlan) return;
    const { planID, account } = pullPlan;
    pullPlan = null;
    if (planID && !remoteOffline) void executePullAll(planID, account || '');
  }

  function syncRepo(sourceKey: string, repoKey: string) {
    const key = `${sourceKey}/${repoKey}`;
    // The open clone keeps Bring in updates on screen while it pulls (#566).
    if ($repoStates[key]?.status === 'syncing') return;
    markSyncStart(key, 'syncing');
    bridge.pullRepo(sourceKey, repoKey);
  }

  // startClone clones one repo into root ('' = its account's own root).
  function startClone(sourceKey: string, repoKey: string, root = '') {
    session.markCloneStart(`${sourceKey}/${repoKey}`);
    bridge.cloneRepo(sourceKey, repoKey, root);
  }

  // An explicit clone asks once which root the batch goes to (#149), when
  // there are two or more; cancelling clones nothing.
  let rootPicker: RootPickerModal;
  async function cloneRepos(sourceKey: string, repoKeys: string[]) {
    if (repoKeys.length === 0) return;
    const root = await rootPicker.pick(sourceKey, repoKeys);
    if (root === null) return;
    for (const repoKey of repoKeys) startClone(sourceKey, repoKey, root);
  }
  const cloneRepo = (sourceKey: string, repoKey: string) => cloneRepos(sourceKey, [repoKey]);

  function fetchRepo(sourceKey: string, repoKey: string) {
    const key = `${sourceKey}/${repoKey}`;
    $fetchingRepos[key] = true;
    bridge.fetchRepo(sourceKey, repoKey);
  }

  // ── Action menu (kebab) ──
  function toggleActionMenu(repoKey: string) {
    actionMenuRepo = actionMenuRepo === repoKey ? null : repoKey;
  }

  function closeActionMenu() {
    actionMenuRepo = null;
  }

  // ── Account-level actions (kebab on account card) ──
  function toggleAccountMenu(accountKey: string) {
    actionMenuAccount = actionMenuAccount === accountKey ? null : accountKey;
    actionMenuRepo = null;
  }

  function closeAccountMenu() {
    actionMenuAccount = null;
  }

  // saveTerminalProfilesAndReload pipes the TerminalsSection draft back to
  // disk and reloads the in-memory config so every consumer (kebab menus,
  // detail views) sees the new flags on the next tick.
  async function saveTerminalProfilesAndReload(apps: TerminalAppInfo[], shells: ShellInfo[], profiles: TerminalProfileInfo[]) {
    await bridge.saveTerminalProfiles(apps, shells, profiles);
    const fresh = await bridge.reloadConfig();
    sessionStores.configStore.set(fresh);
  }

  function onRecipeImported(cfg: ConfigDTO, added: string[]) {
    // Every account created by import still needs local sign-in.
    const refs = new Set(added);
    for (const [key, account] of Object.entries(cfg.accounts)) {
      if (refs.has(account.url + '/' + account.username)) $credStatuses[key] = {status: 'none'} as CredentialStatus;
    }
    sessionStores.configStore.set(cfg);
  }

  // openTerminalsManagerWindow asks the Go side to spawn a sub-process of
  // GitboxApp.exe with --terminals-window, which renders the standalone
  // Profile editor in its own OS window. Fire-and-forget; the parent
  // window stays interactive and refreshes config on focus when the user
  // clicks back here.
  let terminalsManagerOpening = false;
  let terminalsManagerHasOpened = false;
  async function openTerminalsManagerWindow() {
    if (terminalsManagerOpening) return;
    terminalsManagerOpening = true;
    // Cold-start of a Wails subprocess + WebView2/WebKitGTK + first paint
    // takes ~1.5s on Win/Linux. Subsequent re-opens go through
    // HideWindowOnClose + SingleInstanceLock and appear instantly, so
    // we cap the "Opening…" affordance shorter once we know the
    // subprocess is already alive (issue #69 user feedback).
    const cooldown = terminalsManagerHasOpened ? 250 : 1500;
    try {
      await bridge.openTerminalsManagerWindow();
      terminalsManagerHasOpened = true;
    } catch (e: any) {
      pushNotice('error', $t('notice.terminalsFailed'), [errorText(e)]);
    } finally {
      setTimeout(() => { terminalsManagerOpening = false; }, cooldown);
    }
  }

  // revealLabel is the OS-aware "Reveal in <file manager>" string passed to
  // every LauncherMenu instance. Computed once from hostOS so the kebabs
  // don't each re-derive it.
  $: revealLabel = hostOS === 'windows' ? $t('app.revealExplorer')
    : hostOS === 'darwin' ? $t('app.revealFinder')
    : $t('app.revealFiles');

  // ── Disk reconcile (#149) ──
  // The session runs the passes and keeps their lists; the Unmatched
  // clones list and the workspace picker are the window's.
  let orphansDialog: OrphansModal;
  const showOrphanModal = () => orphansDialog.showOrphanModal();

  // ── Container workspace files ──
  async function findWorkspaceFolder(path: string) {
    try {
      const found = await bridge.scanFolderForClones(path);
      orphansDialog.showWorkspaceSearch((found || []).filter(o => o.workspaceRoot === path));
    } catch (e) {
      pushNotice('error', $t('notice.reconcileFailed'), [errorText(e)]);
    }
  }


  // Containers whose root holds several .code-workspace files and no pick
  // (the session's workspaceChoices); each is asked once per session, then
  // keeps a "choose workspace" hint.
  const workspaceAsked = new Set<string>();
  let workspacePicker: WorkspacePickerModal;

  // askWorkspaceChoices opens the picker for each new choice, one after the
  // other, without holding up the pass that found them.
  async function askWorkspaceChoices(choices: WorkspaceChoiceDTO[]) {
    for (const c of choices) {
      const key = `${c.source}/${c.repo}`;
      if (workspaceAsked.has(key)) continue;
      workspaceAsked.add(key);
      await pickWorkspace(c.source, c.repo, c.files);
    }
  }

  async function pickWorkspace(sourceKey: string, repoName: string, files: string[]) {
    const current = $configStore?.sources?.[sourceKey]?.repos?.[repoName]?.workspace || '';
    const file = await workspacePicker.pick(repoName, files, current);
    if (!file || file === current) return;
    try {
      await bridge.setRepoWorkspace(sourceKey, repoName, file);
      // The pass below sees no change to report, so I reload the config
      // myself: the row's editor button reads repo.workspace from it.
      sessionStores.configStore.set(await bridge.reloadConfig());
      await runReconcile();
    } catch (e) {
      pushNotice('error', $t('notice.workspaceFailed'), [errorText(e)]);
    }
  }

  async function chooseWorkspace(sourceKey: string, repoName: string) {
    try {
      await pickWorkspace(sourceKey, repoName, await bridge.repoWorkspaceFiles(sourceKey, repoName));
    } catch (e) {
      pushNotice('error', $t('notice.workspaceFailed'), [errorText(e)]);
    }
  }

  // ── Collapse / expand (issue #117) ──
  // Folded account groups (source keys) and folded parent clones
  // ("source/repo"), persisted in global.collapsed. A clone is collapsible
  // because it has clones below it, whatever made them its children.
  let collapsedSources: Set<string> = new Set();
  let collapsedRepos: Set<string> = new Set();

  // ── Navigation (issue #138) ──
  // The selected view (attention, all or account:<key>) and the sidebar folded to its rail, both persisted in
  // global.collapsed. resolveView shows Needs attention for a missing
  // account without touching `view`, so the account coming back restores
  // it. A window narrower than
  // 780px starts on the rail; the sidebar button then widens the sidebar in
  // place and the content narrows to fit (railPeek, not saved).
  let view = 'attention';
  let sidebarCollapsed = false;
  let railPeek = false;
  let innerWidth = 1040;
  $: narrow = innerWidth < 780;
  $: if (!narrow) railPeek = false;
  $: rail = narrow ? !railPeek : sidebarCollapsed;
  $: currentView = resolveView(view, Object.keys($accounts));
  $: viewAcct = viewAccount(currentView);
  $: sidebarShortcut = hostOS === 'darwin' ? '⌘B' : 'Ctrl+B';

  // saveLayout persists the folded groups and clones, the sidebar and the view.
  function saveLayout() {
    bridge.setCollapsed({ sources: [...collapsedSources], repos: [...collapsedRepos], sidebar: sidebarCollapsed, view })
      .catch((e) => console.error('saving layout failed', e));
  }

  // setView switches views; the detail panel and any open menu close.
  function setView(next: string) {
    page = 'dashboard';
    view = next;
    expandedRepo = null;
    repoDetail = null;
    actionMenuRepo = null;
    actionMenuAccount = null;
    closePRPopover();
    saveLayout();
  }
  const showAccountView = (accountKey: string) => setView(accountView(accountKey));

  function toggleSidebar() {
    if (narrow) {
      railPeek = !railPeek;
      return;
    }
    sidebarCollapsed = !sidebarCollapsed;
    saveLayout();
  }

  // ⌘B (macOS) or Ctrl+B folds the sidebar of the session on screen, as
  // the logo does, in every session whose dashboard shows one (#460): this
  // computer's, a host's tab and a remote window. Each session keeps its
  // own folded state. Not while typing, on first run, on the config error
  // screen, or while a disconnected host's dashboard is dimmed.
  function sidebarKey(e: KeyboardEvent) {
    if (!active || e.key.toLowerCase() !== 'b' || !commandKey(e, hostOS === 'darwin')) return;
    if (!dashboard || remoteOffline || typingIn(e.target)) return;
    e.preventDefault();
    toggleSidebar();
  }

  // closeDetailIf drops the open detail panel when a collapse hides its row.
  function closeDetailIf(hidden: (key: string) => boolean) {
    if (expandedRepo && hidden(expandedRepo)) {
      expandedRepo = null;
      repoDetail = null;
    }
  }

  function toggleSourceCollapsed(sourceKey: string) {
    if (collapsedSources.has(sourceKey)) {
      collapsedSources.delete(sourceKey);
    } else {
      collapsedSources.add(sourceKey);
      const hidden = new Set((treeRows[sourceKey] || []).flatMap(row => [row.key, ...row.descendants]));
      closeDetailIf(k => hidden.has(k));
    }
    collapsedSources = collapsedSources;
    saveLayout();
  }

  function toggleRepoCollapsed(repoKey: string, descendants: string[]) {
    if (collapsedRepos.has(repoKey)) {
      collapsedRepos.delete(repoKey);
    } else {
      collapsedRepos.add(repoKey);
      const hidden = new Set(descendants);
      closeDetailIf(k => hidden.has(k));
    }
    collapsedRepos = collapsedRepos;
    saveLayout();
  }

  // How much each clone needs me, for Needs attention and the counts.
  $: rankOf = (key: string) => {
    return derivePresentation($repoStates[key]).attention;
  };
  // Clones in alphabetical order (repo-tree.ts).
  $: treeRows = repoTreeRows($sources, $repoNesting, collapsedRepos, $workspacePlaceholders);

  // How many repos need me, per account and in total; accounts whose
  // credential needs a fix count too (Needs attention lists them first).
  $: keysByAccount = (() => {
    const byAccount: Record<string, string[]> = Object.fromEntries(Object.keys($accounts).map((k) => [k, []]));
    for (const [sourceKey, source] of Object.entries($sources)) {
      (byAccount[source.account] ||= []).push(...Object.keys(source.repos).map((r) => `${sourceKey}/${r}`));
    }
    return byAccount;
  })();
  $: brokenAccounts = Object.keys($accounts).filter((k) => accountHealth($credStatuses[k]?.status).attention || $credStatuses[k]?.problem);
  $: attention = (() => {
    const counts = attentionCounts(keysByAccount, rankOf, CALM_RANK, brokenAccounts);
    return { ...counts, total: counts.total + ($configStore?.pathConflicts?.length ?? 0) };
  })();
  $: totalRepos = Object.values(keysByAccount).reduce((n, keys) => n + keys.length, 0);

  // ── Sweep branches modal ──
  let sweepDialog: SweepModal;
  const sweepBranches = (sourceKey: string, repoKey: string) => {
    const state = $repoStates[`${sourceKey}/${repoKey}`];
    const terminal = state && repoActions(sourceKey, repoKey, state, false).terminal;
    return sweepDialog.sweepBranches(sourceKey, repoKey, terminal);
  };

  // ── Repo detail panel ──
  let expandedRepo: string | null = null;
  let repoDetail: RepoDetailView | null = null;
  let detailLoading = false;
  const detailLoader = createDetailLoader(bridge.getRepoDetail);

  $: if (!expandedRepo) {
    detailLoader.cancel();
    detailLoading = false;
  }

  // ── Clone page (#547) ──
  // An opened clone shows beside the list (split, the default), on its own
  // page over the list, or under its row (inline): global.clone_layout,
  // chosen in Preferences or with the opened clone's mini switch. A switch
  // keeps the clone open in its new place.
  let cloneLayout: CloneLayout = 'split';
  async function setCloneLayout(next: CloneLayout) {
    if (next === cloneLayout) return;
    cloneLayout = next;
    bridge.setCloneLayout(next).catch((e) => settingsSaveFailed(e, () => setCloneLayout(next)));
    // The switch I used may be gone with its old place: the focus follows
    // the clone to the switch in its new one.
    if (!expandedRepo || page !== 'dashboard') return;
    await tick();
    // An inline panel on its way out still holds its own switch.
    const place = next === 'inline' ? '.clones-list .repo-detail' : '.clone-page';
    clonesEl?.querySelector<HTMLElement>(`${place} .layout-switch [aria-checked="true"]`)?.focus();
  }
  // The list's share of the split layout (#570): global.clone_split, moved
  // with the divider and saved when I settle on it.
  let cloneSplit = SPLIT_DEFAULT;
  function saveCloneSplit(next: number) {
    bridge.setCloneSplit(next).catch((e) => settingsSaveFailed(e, () => saveCloneSplit(next)));
  }
  // Where the History shows a version's detail and its sizes (#574):
  // global.history_detail, changed by the detail's switch, its dividers
  // and Preferences.
  function saveHistoryDetail(next: HistoryDetailPref) {
    bridge.setHistoryDetail(next.place, next.width, next.height, next.dock).catch((e) => settingsSaveFailed(e, () => saveHistoryDetail(next)));
  }
  setHistoryDetailSaver(saveHistoryDetail);
  // The dock under the list and the opened clone (#580): it exists only
  // while the split layout shows both, and the History inside places a
  // version's detail there when global.history_detail says full.
  const detailDockStore = provideDetailDock();
  let detailDockEl: HTMLElement | null = null;
  $: detailDockStore.set(clonePage && expandedRepo && !cloneCovers ? detailDockEl : null);
  // Too narrow for both panes at their minimums, the clone covers the list
  // as the page layout does, without touching the saved layout or share;
  // the split comes back as the window widens. The list's minimum is live:
  // --list-min on .clones (#569), or LIST_MIN_PX until something sets it.
  let clonesWidth = 0;
  let listMin = LIST_MIN_PX;
  function watchWidth(node: HTMLElement) {
    const read = () => {
      clonesWidth = node.getBoundingClientRect().width;
      listMin = listMinOf(getComputedStyle(node).getPropertyValue('--list-min'));
    };
    read();
    const resized = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(read);
    resized?.observe(node);
    const restyled = new MutationObserver(read);
    restyled.observe(node, { attributes: true, attributeFilter: ['style', 'class'] });
    return { destroy: () => { resized?.disconnect(); restyled.disconnect(); } };
  }
  $: splitCramped = splitTooNarrow(clonesWidth, listMin);
  $: clonePage = !!expandedRepo && cloneLayout !== 'inline';
  $: cloneCovers = clonePage && (cloneLayout === 'page' || splitCramped);
  let clonesList: HTMLElement | undefined;
  let clonesEl: HTMLElement | undefined;

  // closeClone is Back and Esc: the list comes back as I left it, with the
  // focus on the clone's row. The list stayed mounted under the page, so
  // its scroll position never moved.
  async function closeClone() {
    const key = expandedRepo;
    detailLoader.cancel();
    expandedRepo = null;
    repoDetail = null;
    await tick();
    const rows = clonesList?.querySelectorAll<HTMLElement>('.repo-row[data-repo-key]') ?? [];
    [...rows].find((row) => row.dataset.repoKey === key)?.focus();
  }

  // Esc closes the clone page. Beside the list or under its row, ↑ and ↓
  // open the clone above or below in the list as it shows; a page over the
  // list keeps them. Something above it can take the key: a dialog, an open
  // menu, the PR list or a text field.
  function clonePageKey(e: KeyboardEvent) {
    const move = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0;
    const open = move ? !!expandedRepo && !cloneCovers : clonePage;
    if ((e.key !== 'Escape' && !move) || !active || !open || page !== 'dashboard' || e.defaultPrevented) return;
    if (move && (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey)) return;
    if (prSelection || actionMenuRepo || actionMenuAccount || typingIn(e.target) || dialogOnScreen(document)) return;
    if ([...document.querySelectorAll('[role="menu"]')].some((el) => !el.closest('.inactive'))) return;
    e.preventDefault();
    if (move) openNeighbour(move);
    else void closeClone();
  }

  // Tab and Shift+Tab hop between the panels of an open clone beside the
  // list or under its row: the clone list (its open row) and the History
  // list, round and round. The version detail joins the cycle later. Tab
  // from any other control keeps its usual order.
  function panelTab(e: KeyboardEvent) {
    if (e.key !== 'Tab' || e.altKey || e.ctrlKey || e.metaKey || e.defaultPrevented) return;
    if (!active || page !== 'dashboard' || !expandedRepo || cloneCovers) return;
    if (dialogOnScreen(document) || [...document.querySelectorAll('[role="menu"]')].some((el) => !el.closest('.inactive'))) return;
    const rows = [...(clonesList?.querySelectorAll<HTMLElement>('.repo-row[data-repo-key]') ?? [])];
    const openRow = rows.find((row) => row.dataset.repoKey === expandedRepo);
    const history = clonesEl?.querySelector<HTMLElement>('.graph-scroll');
    const stops = [openRow, history].filter((el): el is HTMLElement => !!el);
    const target = e.target instanceof HTMLElement ? e.target : null;
    // Any row of the list counts as the list's stop.
    const at = target && rows.includes(target) ? 0 : stops.indexOf(target as HTMLElement);
    if (stops.length < 2 || at < 0) return;
    e.preventDefault();
    const next = stops[(at + (e.shiftKey ? -1 : 1) + stops.length) % stops.length];
    next.focus({ preventScroll: true });
    if (next === openRow) next.scrollIntoView?.({ block: 'nearest' });
  }

  // openNeighbour opens the nearest clone in that direction whose details
  // can open, in the order the list shows. It stops at either end.
  let keyNav = false;
  function openNeighbour(step: number) {
    const rows = [...(clonesList?.querySelectorAll<HTMLElement>('.repo-row[data-repo-key]') ?? [])];
    let at = rows.findIndex((row) => row.dataset.repoKey === expandedRepo);
    if (at < 0) return;
    for (at += step; at >= 0 && at < rows.length; at += step) {
      const key = rows[at].dataset.repoKey ?? '';
      const status = $repoStates[key]?.status;
      const slash = key.indexOf('/');
      if (!status || status === 'unknown' || detailLocked(status) || slash < 0) continue;
      toggleRepoDetail(key.substring(0, slash), key.substring(slash + 1), status);
      // The keys lead now: the row under a still pointer stops showing its
      // hover until the mouse moves, and beside the list the focus follows.
      keyNav = true;
      rows[at].focus({ preventScroll: true });
      rows[at].scrollIntoView?.({ block: 'nearest' });
      return;
    }
  }

  // Auto-collapse expanded detail when the clone becomes unavailable. A
  // pull keeps it open (#566).
  $: if (expandedRepo) {
    const st = $repoStates[expandedRepo];
    if (st && detailFolds(st.status)) {
      expandedRepo = null;
      repoDetail = null;
    }
  }

  // Once a pull of the open clone settles, its details read again.
  let watched: { key: string | null; status?: string } = { key: null };
  $: watchOpenClone(expandedRepo, expandedRepo ? $repoStates[expandedRepo]?.status : undefined);
  function watchOpenClone(key: string | null, status: string | undefined) {
    const settled = key !== null && key === watched.key && pullSettled(watched.status, status);
    watched = { key, status };
    if (settled) refreshDetail();
  }

  function toggleRepoDetail(sourceKey: string, repoName: string, status: string) {
    // I include incoming updates among the states with details to inspect.
    if (detailLocked(status)) return;
    const key = `${sourceKey}/${repoName}`;
    if (expandedRepo === key) {
      detailLoader.cancel();
      expandedRepo = null;
      repoDetail = null;
      return;
    }
    expandedRepo = key;
    if (status === 'clean') {
      detailLoader.cancel();
      repoDetail = null;
      detailLoading = false;
    } else {
      void loadRepoDetail(sourceKey, repoName);
    }
  }

  async function loadRepoDetail(sourceKey: string, repoName: string) {
    const key = `${sourceKey}/${repoName}`;
    repoDetail = null;
    detailLoading = true;
    const detail = await detailLoader.load(sourceKey, repoName);
    if (!detail || expandedRepo !== key) return;
    repoDetail = detail;
    detailLoading = false;
  }

  // refreshDetail reloads the open detail panel after a status refresh,
  // unless its clone is now unavailable (a reactive statement collapses it).
  function refreshDetail() {
    if (expandedRepo && !detailLocked($repoStates[expandedRepo]?.status)) {
      const slash = expandedRepo.indexOf('/');
      const sk = expandedRepo.substring(0, slash);
      const rn = expandedRepo.substring(slash + 1);
      void loadRepoDetail(sk, rn);
    }
  }

  // ── Discovery ──
  let discoverDialog: DiscoverModal;
  let sshTokenDialog: SshTokenModal;

  function openDiscover(accountKey: string) {
    const acct = $accounts[accountKey];
    // SSH accounts need a PAT for API discovery. Check if one exists by
    // attempting discovery — if it fails, the discover:done event will show
    // the error. Instead, proactively check: if SSH and credential is ok but
    // we know API access needs a token, show the token modal.
    if (acct?.default_credential_type === 'ssh') {
      // Try discovery — if it fails with "no API token", the event handler
      // will open the token modal. This avoids a redundant backend call.
      sshTokenDialog.close();
    }
    discoverDialog.open(accountKey);
  }

  // A reload from disk (the session's reloadFromDisk) also brings the
  // window settings the config holds: a renamed account's view (Go already
  // moved the saved view to its new key; a deleted one's goes back to
  // Needs attention) and the periodic sync.
  function applyReload(snapshot: StartupSnapshot) {
    const shown = viewAccount(view);
    if (shown && !snapshot.config.accounts?.[shown]) view = snapshot.config.global?.collapsed?.view || 'attention';
  }

  // ── Delete mode ──
  let deleteMode = false;
  let folderDeleteFailures: Record<string, string> = {};
  function setFolderDeleteFailure(key: string, message: string) {
    if (message) folderDeleteFailures[key] = message;
    else delete folderDeleteFailures[key];
    folderDeleteFailures = { ...folderDeleteFailures };
  }
  let deleteCloneDialog: DeleteCloneModal;
  const askDelete = (sourceKey: string, repoKey: string, status: string, removeFolder = false) => deleteCloneDialog.askDelete(sourceKey, repoKey, status, removeFolder);

  // ── Edit account ──
  let editAccountDialog: EditAccountModal;
  const openEditAccount = (key: string) => editAccountDialog.openEditAccount(key);

  // ── Add account ──
  let addAccountDialog: AddAccountModal;
  // An unmatched clone's server has no account (#351): the form starts
  // from that server, and a scan once the account exists turns the row
  // adoptable while the Unmatched list stays open.
  const addAccountForClone = (host: string) => addAccountDialog.open(accountPrefill(host), () => void runReconcile());

  // Shared credential operation state — used by BOTH add-account and change-credential flows.
  // Only one modal can be active at a time, so sharing is safe.
  let credResult: { ok: boolean; message: string; needsPAT?: boolean; sshPublicKey?: string; sshAddURL?: string; sshVerified?: boolean; findings?: CredentialFinding[] } | null = null;
  let credBusy = false;
  let credTokenInput = '';
  let credTokenGuide = '';
  let credTokenScopes = '';

  // Helper to reset all shared credential state.
  function resetCredState() {
    credResult = null;
    credBusy = false;
    credTokenInput = '';
    credTokenGuide = '';
    credTokenScopes = '';
    sshTokenDialog?.resetFields();
    credPrecheck = null;
  }

  // Precheck result for the credential type being set up. When non-OK, the
  // credential step renders a banner with install hints and skips the
  // automatic setup run — the user sees what's missing before they hit a
  // cryptic TTY / not-found error at auth time.
  let credPrecheck: DoctorPrecheckDTO | null = null;

  async function runCredentialPrecheck(credType: string) {
    credPrecheck = null;
    try {
      credPrecheck = await bridge.doctorPrecheck(credType);
    } catch {
      credPrecheck = null;
    }
  }

  // ── Shared credential functions (used by both add-account and change-credential) ──

  let sshKeyCopied = false;
  function copySSHKey(text: string) {
    navigator.clipboard.writeText(text).then(() => {
      sshKeyCopied = true;
      setTimeout(() => { sshKeyCopied = false; }, 2000);
    });
  }

  // Fetch token guide URL and scopes for the active account.
  async function fetchTokenGuide(accountKey: string) {
    const guide = await bridge.getTokenGuide(accountKey);
    credTokenGuide = guide.creationURL || '';
    credTokenScopes = guide.scopes || '';
  }

  // Post-setup: verify credential status on cards.
  async function credPostSetup(accountKey: string) {
    if (!credResult?.ok) return;
    bridge.credentialVerify(accountKey).then((cs) => {
      $credStatuses[accountKey] = { ...cs };
    }).catch(() => {
      $credStatuses[accountKey] = {status: 'ok', primary: 'ok', pat: 'ok', primaryMsg: '', patMsg: ''} as CredentialStatus;
    });
  }

  // Run credential setup (GCM, Token, or SSH) for the given account.
  async function runCredSetup(accountKey: string, credType: string) {
    credBusy = true;
    credResult = null;
    try {
      if (credType === 'gcm') {
        credResult = await bridge.credentialSetupGCM(accountKey);
      } else if (credType === 'token') {
        credResult = await bridge.credentialStoreToken(accountKey, credTokenInput);
        if (credResult?.ok) tokenStored(credResult);
      } else if (credType === 'ssh') {
        credResult = await bridge.credentialSetupSSH(accountKey);
      }
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
    }
    credBusy = false;
    await credPostSetup(accountKey);
  }

  // tokenStored clears the token field once the host has the token (#163,
  // #242) and shows what the credential audit found right after the store:
  // nothing found clears an earlier warning.
  function tokenStored(res: { findings?: CredentialFinding[] }) {
    credTokenInput = '';
    $credentialFindings = res.findings || [];
  }

  // Store a token for the account of the open credential modal (the
  // modal passes its account key).
  async function storeCredToken(key: string) {
    credBusy = true;
    try {
      credResult = await bridge.credentialStoreToken(key, credTokenInput);
      if (credResult?.ok) tokenStored(credResult);
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
    }
    credBusy = false;
    await credPostSetup(key);
  }

  // Verify SSH connection without regenerating the key.
  async function verifySSHConnection(key: string) {
    credBusy = true;
    credResult = null;
    try {
      credResult = await bridge.credentialSetupSSH(key);
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
    }
    credBusy = false;
    await credPostSetup(key);
  }

  // Regenerate SSH key (deletes old, creates new).
  async function regenerateSSHKey(key: string) {
    credBusy = true;
    credResult = null;
    try {
      credResult = await bridge.credentialRegenerateSSH(key);
    } catch (err: any) {
      credResult = { ok: false, message: err?.message || String(err) };
    }
    credBusy = false;
    await credPostSetup(key);
  }

  // ── Change credential type ──
  let credentialDialog: CredentialModal;
  const openCredChange = (accountKey: string, currentType: string) => credentialDialog.openCredChange(accountKey, currentType);

  // The account card's and Needs attention's fix action: retry re-checks
  // the connection; the others open the credential modal.
  function fixCredential(accountKey: string, fix: HealthFix) {
    if (fix === 'retry') retryCredential(accountKey);
    else if (fix) openCredChange(accountKey, $accounts[accountKey]?.default_credential_type || 'gcm');
  }

  async function retryCredential(accountKey: string) {
    const before = $credStatuses[accountKey];
    $credStatuses[accountKey] = { ...(before || {}), status: 'unknown', problem: undefined } as CredentialStatus;
    try {
      const cs = await bridge.credentialVerify(accountKey);
      $credStatuses[accountKey] = { ...cs };
    } catch (e) {
      console.error(e);
      $credStatuses[accountKey] = before;
    }
  }

  function fixProofCredential(accountKey: string) {
    const account = $accounts[accountKey];
    if (account) openCredChange(accountKey, account.default_credential_type || 'gcm');
  }

  // ── Delete account ──
  let deleteAccountDialog: DeleteAccountModal;
  const askDeleteAccount = (accountKey: string) => deleteAccountDialog.askDeleteAccount(accountKey);

  // Create repo modal
  let createRepoDialog: CreateRepoModal;
  const openCreateRepo = (accountKey: string) => createRepoDialog.openCreateRepo(accountKey);

  function repoActions(source: string, name: string, state: RepoState, forDetail: boolean, credentialStatus?: string): ErrorActions {
    const account = $sources[source]?.account;
    const path = state.path;
    const editor = configEditors.find((item) => !editorOff(item.command, $remoteHost));
    const profiles = configProfiles.filter((item) => !item.hidden);
    const profile = profiles.find((item) => item.default) || profiles[0];
    const [owner, repo, extra] = name.split('/');
    const retry = () => {
      if (!state.failedOperation) {
        void bridge.refreshStatus();
      } else if (state.failedOperation === 'clone') {
        void cloneRepo(source, name);
      } else if (state.failedOperation === 'pull') {
        syncRepo(source, name);
      } else if (!$fetchingRepos[`${source}/${name}`]) {
        fetchRepo(source, name);
      }
    };
    return {
      retry: forDetail ? () => void loadRepoDetail(source, name) : retry,
      credential: account ? () => fixCredential(account, 'change') : undefined,
      editor: path && editor ? () => void bridge.openInApp(path, editor.command).catch((error) => pushNotice('error', $t('notice.openEditor'), [errorText(error)])) : undefined,
      terminal: path && profile ? () => void launchWithGitHubCLICheck(account, () => bridge.openProfile(path, profile.id)).catch((error) => pushNotice('error', $t('notice.openTerminalFailed'), [errorText(error)])) : undefined,
      upstream: account && owner && repo && !extra && canCreateWith(credentialStatus) ? () => void createRepoDialog.openCreateRepo(account, { owner, name: repo }) : undefined,
    };
  }

  // ── Multi-repo container toggle ────────────────────────────────────

  function isContainerRepo(sourceKey: string, repoName: string): boolean {
    return !!$configStore?.sources?.[sourceKey]?.repos?.[repoName]?.container;
  }

  async function toggleContainer(sourceKey: string, repoName: string) {
    const next = !isContainerRepo(sourceKey, repoName);
    try {
      await bridge.setRepoContainer(sourceKey, repoName, next);
      sessionStores.configStore.set(await bridge.reloadConfig());
      if (next) {
        // Newly a container — rescan: recognised nested clones are added in
        // place; the Unmatched list opens for any it couldn't place.
        await runReconcile();
        if ($orphanList.some(o => o.nested)) showOrphanModal();
      }
    } catch (e) {
      pushNotice('error', $t('notice.containerFailed'), [errorText(e)]);
    }
  }

  // ── Settings ──
  let page: 'dashboard' | 'preferences' | 'remoteHosts' = 'dashboard';
  // Window calls this only on This computer, once that session is active.
  export function openRemoteHosts() { page = 'remoteHosts'; }
  const closePage = () => { page = 'dashboard'; };
  const toggleSettings = () => { page = page === 'preferences' ? 'dashboard' : 'preferences'; };
  let appVersion = '';
  // The system of this computer, "darwin" | "windows" | "linux"; the
  // session's serverOS is the host's whose data the window shows (#240).
  let hostOS = '';
  $: setLinkNoticeTitle($t('link.notOpened'));
  // windowMode tells the frontend which UI to render. The default "main"
  // shows the full gitbox app; "terminals" hides everything except the
  // standalone Profile editor window spawned by openTerminalsManagerWindow
  // (issue #69 — keeps the editor in its own OS window so the parent
  // stays interactive).
  // "remote" is the window of one remote (#239).
  let windowMode: 'main' | 'terminals' | 'remote' = 'main';
  // The remote view loads only in a remote window, so the main bundle
  // does not carry it.
  let RemoteConnected: typeof import('./lib/components/RemoteConnected.svelte').default | null = null;
  // Likewise the Profile editor loads only in the terminals window.
  let TerminalsModal: typeof import('./lib/TerminalsModal.svelte').default | null = null;
  // A remote window (#240) shows the connection card until the host's data
  // first arrives, then the full UI, limited to what its server serves
  // (#294). After a disconnect it keeps
  // the last state, dimmed, under a Reconnect banner. A host without a
  // config shows the first-run onboarding, run on the host (#349); while
  // that window is not connected it shows the card, which can reconnect.
  // The session follows the connection (remoteState, remoteLoaded,
  // remoteLoading).
  $: remoteShowMain = windowMode === 'remote' && $remoteLoaded && !($firstRun && $remoteState?.state !== 'connected');
  // Actions stay off from the disconnect until the host's state is known
  // again: through the reload, the reconcile and the status refresh that
  // follow each reconnect (#295).
  $: remoteOffline = remoteShowMain && ($remoteState?.state !== 'connected' || $remoteLoading);
  // The window frame (#474): the main window and a remote window show the
  // logo bar on every screen, the full one over the dashboard and the bare
  // one (logo and title) over onboarding, a config error and the
  // connection card, with the tab bar below it. The content of the
  // dashboard sits in a card under them.
  $: framed = windowMode === 'main' || windowMode === 'remote';
  $: dashboard = (windowMode === 'main' || remoteShowMain) && !$cfgLoadErrorModal && !$firstRun;
  $: if (active) {
    if (framed) document.documentElement.dataset.frame = '';
    else delete document.documentElement.dataset.frame;
  }
  // A double click on the empty logo bar does on macOS what a title bar
  // does there: zoom, fill, minimise or nothing, as the system setting
  // says, which Go reads at each click (#489). Its buttons, tabs and menus
  // are not draggable and never trigger it; Wails' drag starts only on a
  // single click.
  function zoomFromFrame(e: MouseEvent) {
    if (!('macInset' in document.documentElement.dataset) || !(e.target instanceof Element)) return;
    if (getComputedStyle(e.target).getPropertyValue('--wails-draggable').trim() !== 'drag') return;
    try { void TitleBarDoubleClick().catch(() => {}); } catch { /* no runtime */ }
  }

  // loadCapabilities reads what the window's session offers (#382): the
  // guard of its bridge and the controls that end in a refused call follow
  // them. The default session is the first one ListSessions reports.
  async function loadCapabilities() {
    try {
      const list = await bridge.listSessions();
      const own = info ? list.find((s) => s.id === info.id) : list[0];
      if (own) sessionStores.capabilities.set(own.capabilities);
    } catch (e) { console.error(e); }
  }

  // markRemote: a remote session connected, before it loads the host's
  // data; the session has marked its own stores already. What it offers is
  // read again from the connected session.
  function markRemote() {
    void loadCapabilities();
  }
  let autostartOn = false;
  let autostartSupported = true;

  // ── Preferences and System check (#475) ──
  // The gear opens Preferences in place of the clones; System check is its
  // page under Tools › Diagnostics, which the options page summarises.
  let doctorSummary = '';
  let prefsPage: 'options' | 'systemCheck' = 'options';
  $: if (page !== 'preferences') prefsPage = 'options';
  const openSystemCheck = () => { prefsPage = 'systemCheck'; page = 'preferences'; };

  async function loadAutostart() {
    try {
      autostartOn = await bridge.getAutostart();
      autostartSupported = true;
    } catch {
      autostartSupported = false;
    }
  }

  async function toggleAutostart() {
    const want = !autostartOn;
    try {
      await bridge.setAutostart(want);
      autostartOn = want;
    } catch (e: any) {
      console.error('Failed to set autostart:', e);
    }
  }

  // ── Quick check ── The session's interval, as Go resolved it (#436).
  $: fetchInterval = $configStore?.freshness?.choices.periodicSync ?? '';

  // ── PR badges (issue #29) ──
  async function loadPRSettings() {
    try {
      const s = await bridge.getPRSettings();
      sessionStores.prSettings.set({ enabled: !!s.enabled, includeDrafts: !!s.includeDrafts });
    } catch (e) { console.error(e); }
  }

  function refreshAllPRs() {
    let enabled = false;
    prSettings.subscribe((v) => { enabled = v.enabled; })();
    if (!enabled) return;
    bridge.runTask('pr-refresh').catch((e) => console.error(e));
  }

  async function setPRBadgesEnabled(enabled: boolean) {
    try {
      await bridge.setPRBadgesEnabled(enabled);
      sessionStores.prSettings.update((v) => ({ ...v, enabled }));
      if (enabled) refreshAllPRs();
      else sessionStores.prsByAccount.set({});
    } catch (e) { settingsSaveFailed(e, () => setPRBadgesEnabled(enabled)); }
  }

  async function setPRIncludeDrafts(include: boolean) {
    try {
      await bridge.setPRIncludeDrafts(include);
      sessionStores.prSettings.update((v) => ({ ...v, includeDrafts: include }));
      refreshAllPRs();
    } catch (e) { settingsSaveFailed(e, () => setPRIncludeDrafts(include)); }
  }

  // The PR badge whose pull requests show in the panel under it.
  let prSelection: PRSelection | null = null;
  $: prPanel = prSelection && !remoteOffline && !deleteMode && page === 'dashboard' ? prPanelOf(
    prSelection, lookupPRSummary($prsByAccount, prSelection.accountKey, prSelection.repoName), $accounts[prSelection.accountKey],
  ) : null;
  $: openPRPopover = prPanel ? prSelection?.key ?? null : null;
  function togglePRPopover(selection: PRSelection) {
    prSelection = prSelection?.key === selection.key ? null : selection;
  }
  function openPR(url: string) {
    void openExternal(url);
    closePRAndFocusBadge();
  }
  function closePRPopover() {
    prSelection = null;
  }
  function closePRAndFocusBadge() {
    const badge = document.querySelector<HTMLButtonElement>('[aria-controls="pr-status"][aria-expanded="true"]');
    closePRPopover();
    badge?.focus();
  }
  $: if (remoteOffline || deleteMode || page !== 'dashboard') closePRPopover();

  $: statusMessages = sessionStatus({
    remoteOffline, remote: windowMode === 'remote', remoteState: $remoteState,
    reloadError: $reloadError, networkDown: $networkDown, fetching: $fetchingAll, deleteMode,
    credentialFindings: $credentialFindings, runs: [$pullRun, $fetchRun], identity: globalIdentityWarn,
    gcm: globalGCMWarn, fixingGCM: globalGCMFixing, gitignore: gitignoreWarn, installingGitignore: gitignoreInstalling,
    gitignoreInstalled, gitignoreError, notices: $notices, hint: $blockedActionHint,
  }, $t, {
    reconnect: () => { void bridge.remoteReconnect().catch(console.error); }, retryFetch: () => { void runFetchAll(true); },
    exitDelete: () => { deleteMode = false; }, reviewCredentials: openSystemCheck,
    fixIdentity: fixGlobalIdentity, fixGCM: fixGlobalGCM, installGitignore: installGlobalGitignore,
    dismissReload: () => { $reloadError = ''; }, dismissIdentity: () => { globalIdentityWarn = null; },
    dismissGCM: () => { globalGCMWarn = null; }, dismissGitignore: () => { gitignoreWarn = null; },
    dismissGitignoreInstalled: () => { gitignoreInstalled = null; }, dismissGitignoreError: () => { gitignoreError = ''; },
    dismissNotice: sessionStores.dismissNotice,
  });

  async function setFetchInterval(val: string) {
    try {
      await bridge.setPeriodicSync(val);
    } catch (e) {
      pushNotice('error', errorText(e));
    }
    try { await reloadFreshness(sessionStores); } catch (e) { console.error(e); }
  }

  // runFetchAll fetches every clone through the session; a manual run
  // that started one also rescans the disk.
  async function runFetchAll(manual = false) {
    if (await session.runFetchAll(manual) && manual) runReconcile();
  }

  // Everything a clone row shares with its list, passed unchanged through
  // every repo view (RowProps in RepoRow.svelte).
  let rowProps: RowProps;
  $: rowProps = {
    deleteMode, folderDeleteFailures, fetchingRepos: $fetchingRepos, collapsedRepos, workspaceChoices: $workspaceChoices,
    revealLabel, configEditors, configProfiles, configAIHarnesses, actionMenuRepo, openPRPopover,
    expandedRepo, repoDetail, detailLoading, cloneLayout, setCloneLayout, repoActions, credentialStatuses: $credStatuses, fixProofCredential,
    activateRepoRow, askDelete, syncRepo, cloneRepo, fetchRepo, toggleActionMenu, closeActionMenu,
    togglePRPopover, sweepBranches,
    toggleContainer, rescanContainer, chooseWorkspace, findWorkspaceFolder, toggleRepoCollapsed, isContainerRepo, showAccountView,
  };

  // The first repo row on screen is a startup stage of the session.
  let rowObserver: MutationObserver | undefined;
  let firstRowSeen = false;
  function observeFirstRow() {
    if (firstRowSeen) return;
    const detect = () => {
      if (!document.querySelector('.repo-row')) return;
      firstRowSeen = true;
      session.markStartup('firstRow');
      rowObserver?.disconnect();
      rowObserver = undefined;
    };
    rowObserver?.disconnect();
    rowObserver = new MutationObserver(detect);
    rowObserver.observe(document.body, { childList: true, subtree: true });
    detect();
  }

  // ── Lifecycle ──
  // applySnapshot takes the window's own settings from the snapshot the
  // session loads its dashboard with.
  function applySnapshot(snapshot: StartupSnapshot, keepView: boolean) {
    const cfg = snapshot.config;
    themeChoice = themeChoiceOf(cfg.global?.theme);
    applyTheme();
    cloneLayout = cloneLayoutOf(cfg.global?.clone_layout);
    cloneSplit = cloneSplitOf(cfg.global?.clone_split);
    historyDetail.set(historyDetailOf(cfg.global?.history_detail));
    const collapsed = cfg.global?.collapsed;
    collapsedSources = new Set(collapsed?.sources || []);
    collapsedRepos = new Set(collapsed?.repos || []);
    sidebarCollapsed = !!collapsed?.sidebar;
    if (!keepView) view = collapsed?.view || 'attention';
    showLanguage(normalizeLanguage(cfg.global?.language));
    loaded = true;
    appVersion = snapshot.appVersion;
    hostOS = snapshot.os;
    observeFirstRow();
  }

  // startupChecks runs the window's checks once the first status is in.
  async function startupChecks() {
    // Check for global ~/.gitconfig identity (warns user if set).
    checkGlobalIdentity();

    // Check that ~/.gitconfig has the GCM credential.helper set globally
    // when at least one account uses GCM. Without this, GCM setup fails
    // with "Device not configured" on hosts that don't have a per-host
    // helper override.
    checkGlobalGCM();

    // Load the check-global-gitignore preference and, if enabled, run
    // the startup check so the banner surfaces immediately. Explicit
    // user actions (the gear toggle, the Install button) bypass the
    // preference and always run.
    await loadCheckGitignorePref();
    if (checkGitignorePref) {
      checkGlobalGitignore();
    }

    // Load autostart state. A remote window has no autostart of its own.
    if (windowMode !== 'remote') loadAutostart();

    // Start fleet work on the first batch, including the optional PR fetch.
    await loadPRSettings();
    refreshAllPRs();
  }

  async function setLanguage(lang: 'en' | 'es') {
    if (languageChoice === lang) return;
    showLanguage(lang);
    await bridge.setLanguage(lang);
    const cfg = await bridge.getConfig();
    sessionStores.configStore.set(cfg);
  }

  const lifetime = new AbortController();
  let focusTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => {
    lifetime.abort();
    session.stop();
    clearTimeout(focusTimer);
    rowObserver?.disconnect();
  });

  onMount(async () => {
    session.markStartup('mount');
    // Load the window mode before anything else — the terminals sub-process
    // skips most of the heavy init below and renders only the Profile
    // editor. A tab of a remote host renders as a remote window does.
    if (info) {
      windowMode = info.kind === 'remote' ? 'remote' : 'main';
    } else {
      try {
        const mode = await bridge.getWindowMode();
        if (mode === 'terminals') {
          windowMode = 'terminals';
        } else if (mode === 'remote') {
          windowMode = 'remote';
        }
      } catch { /* fall back to main mode */ }
    }

    if (lifetime.signal.aborted) return;

    if (windowMode === 'remote') {
      // The language is a client preference, so it is here
      // before the connection; the theme follows the OS until the host's
      // config arrives. The rest of the setup below runs too, and the
      // host's data loads once the connection is up (session.start).
      try { showLanguage(normalizeLanguage(await bridge.getLanguage())); } catch (e) { console.error(e); }
      loaded = true;
      try { hostOS = await bridge.getOS(); } catch (e) { console.error(e); }
      applyTheme();
      // The tint of remote windows, from this computer's preferences; the
      // Go side tells of a change any process saves (#331).
      await session.loadRemoteTint();
      RemoteConnected = (await import('./lib/components/RemoteConnected.svelte')).default;
    }

    if (windowMode === 'terminals') {
      // Terminals sub-process: just hydrate the bits the editor needs.
      // reloadConfig re-reads the file, so preferences another window saved
      // since this one opened show up too (#240).
      const hydrate = async () => {
        try {
          const cfg = await bridge.reloadConfig();
          sessionStores.configStore.set(cfg);
          themeChoice = themeChoiceOf(cfg.global?.theme);
        } catch (e) { console.error(e); }
        applyTheme();
      };
      try { hostOS = await bridge.getOS(); } catch (e) { console.error(e); }
      TerminalsModal = (await import('./lib/TerminalsModal.svelte')).default;
      await hydrate();
      if (lifetime.signal.aborted) return;
      session.markStartup('finished');
      // The parent uses HideWindowOnClose, so a "second open" of the
      // Manager just re-shows this same hidden window. Re-hydrate the
      // config on focus so the table reflects any wezterm.lua /
      // installed-shell changes the user made between visits. The Go
      // side also emits 'profiles:reloaded' from the
      // OnSecondInstanceLaunch hook after running SyncProfiles —
      // listen for that explicitly so we pick the refresh up even if
      // the focus event timing is flaky on Linux/Windows.
      window.addEventListener('focus', () => { hydrate(); }, { signal: lifetime.signal });
      session.watchProfiles(() => { hydrate(); });
      // The Wails subprocess starts hidden so the user never sees a
      // dark-empty-webview flash before Svelte mounts. Reveal the
      // window only after Svelte has flushed the DOM AND the browser
      // has rasterised the first frame — the canonical "after paint"
      // point is tick() + two requestAnimationFrames (the first RAF
      // runs before paint, the second runs after). Without this the
      // window appears black for a few frames on Windows + Linux.
      // (Issue #69 user feedback. macOS WebKit happens to paint
      // synchronously so it never showed the flash there.)
      await tick();
      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          bridge.showWindow();
        });
      });
      return;
    }

    if (lifetime.signal.aborted) return;
    applyTheme();
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
      if (themeChoice === 'system') applyTheme();
    }, { signal: lifetime.signal });

    // Re-read config when the window regains focus (picks up external edits),
    // and ask the Go side to re-probe AI harnesses (throttled there) so a
    // tool installed or removed while we were in the background shows up.
    let lostFocus = false;
    window.addEventListener('blur', () => { lostFocus = true; }, { signal: lifetime.signal });
    // A remote window does the same on the host (#295), only while it is
    // connected and not still syncing after a reconnect.
    window.addEventListener('focus', () => {
      // A tab in the background keeps its own timers; the tab on screen
      // picks up what changed while the window was away.
      if (!active) return;
      // Showing this window for the first time already has a fresh snapshot.
      if (!lostFocus && !session.statusComplete()) return;
      lostFocus = false;
      if ($firstRun) return; // The wizard owns the choice of the first project.
      if (windowMode === 'remote' && (!remoteShowMain || $remoteLoading || !backgroundAllowed(true, $remoteState?.state))) return;
      if (focusTimer) clearTimeout(focusTimer);
      focusTimer = setTimeout(() => reloadFromDisk().then(() => { runReconcile(); }, () => {}), 300);
      bridge.refreshAIHarnesses().catch(() => {});
    }, { signal: lifetime.signal });

    // ── Event listeners (always registered) ──
    session.listen();
    await loadCapabilities();
    if (lifetime.signal.aborted) return;

    // A remote window loads the host's data on each connection.
    if (windowMode === 'remote') {
      await session.start(true);
      return;
    }
    try { $rollbackVersion = await bridge.checkUpdateRecovery(false); }
    catch { pushNotice('error', $t('app.rollbackFailed')); }
    if (lifetime.signal.aborted) return;
    await session.start(false);
    // Let the first frame paint before confirmation and backup cleanup.
    if (!$rollbackVersion && !lifetime.signal.aborted) requestAnimationFrame(() => setTimeout(() => {
      if (lifetime.signal.aborted) return;
      bridge.checkUpdateRecovery(true).catch(() => pushNotice('error', $t('app.rollbackFailed')));
    }, 0));
  });

</script>

<svelte:window bind:innerWidth on:click={(e) => {
  const inMenu = e.target instanceof Element && e.target.closest('.action-menu-container');
  const inPRPopover = e.target instanceof Element && e.target.closest('.pr-badge-wrap, .pr-panel');
  if (actionMenuRepo && !inMenu) closeActionMenu();
  if (actionMenuAccount && !inMenu) closeAccountMenu();
  if (prSelection && !inPRPopover) closePRPopover();
}} on:keydown={(e) => {
  sidebarKey(e);
  panelTab(e);
  if (e.key === 'Escape' && prSelection && active) closePRAndFocusBadge();
  else clonePageKey(e);
}} />

<!-- ════════════════════════════════════════════════════════════ -->
<!--  TEMPLATE                                                   -->
<!-- ════════════════════════════════════════════════════════════ -->

<!-- ── TERMINALS SUB-PROCESS WINDOW (issue #69) ── -->
{#if windowMode === 'terminals' && TerminalsModal}
  <div class="terminals-window-host">
    <svelte:component this={TerminalsModal}
      open={true}
      mode="window"
      apps={configApps}
      shells={configShells}
      profiles={configProfiles}
      onSave={saveTerminalProfilesAndReload}
      onConfigReloaded={reloadConfigFromDisk}
      onClose={() => { /* no-op — closing happens via the OS window chrome */ }}
    />
  </div>
{/if}

<!-- ── WINDOW FRAME (#474): the logo bar and, below it, the tab bar ── -->
{#if active && framed}
  <!-- svelte-ignore a11y-no-static-element-interactions -->
  <div class="frame-head" on:dblclick={zoomFromFrame}>
    <TopBar bare={!dashboard} dimmed={dashboard && remoteOffline} syncing={$syncing} pullPlanBusy={loadingPullPlan || !!pullPlan} fetchingAll={$fetchingAll} {themeChoice} bind:deleteMode showSettings={page === 'preferences'} {toggleSettings} remote={windowMode === 'remote' ? $remoteState : null}
      {syncAll} runFetchAll={() => runFetchAll(true)} {cycleTheme} {rail} {sidebarShortcut} {toggleSidebar}>
      <UpdatePill bind:updateInfo={$updateInfo} bind:updateApplying={$updateApplying} bind:updateError bind:updateDismissed={$updateDismissed} updateProgress={$updateProgress} updateDone={$updateDone} />
    </TopBar>
    {#if strip}
      <SessionTabs {...strip} remote={windowMode === 'remote' ? $remoteState : null} mac={hostOS === 'darwin'} />
    {/if}
  </div>
{/if}

<!-- ── REMOTE WINDOW (#239, #240): the connection card until the host's
     data arrives, then the full UI below, limited ── -->
{#if windowMode === 'remote' && RemoteConnected && !remoteShowMain && active}
  <svelte:component this={RemoteConnected} />
{/if}

<!-- A shell in the background (#387) keeps its modals, onboarding and
     pull plan mounted and hidden, and renders no dashboard. -->
{#if windowMode === 'main' || remoteShowMain}

{#if $rollbackVersion}
  <div class="rollback-notice" role="status">
    <span class="rollback-title">{$t($rollbackVersion === 'previous' ? 'app.rollbackUnknown' : 'app.rollbackNotice', { version: $rollbackVersion })}</span>
    <button class="text-btn" disabled={rollbackBusy} on:click={() => resolveUpdate(true)}>{$t('app.rollback')}</button>
    {#if !$cfgLoadErrorModal}
      <button class="text-btn" disabled={rollbackBusy} on:click={() => resolveUpdate(false)}>{$t('app.keepUpdate')}</button>
    {/if}
    {#if rollbackError}<span role="alert">{$t('app.rollbackFailed')}</span>{/if}
  </div>
{/if}
<!-- ── CONFIG LOAD ERROR ── -->
{#if $cfgLoadErrorModal}
{#if active}
<ConfigErrorScreen configPath={$configPath} cfgLoadErrorMsg={$cfgLoadErrorMsg} cfgRepairFailure={$cfgRepairFailure} cfgBackups={$cfgBackups} cfgLoadErrorBusy={$cfgLoadErrorBusy} {cfgRestoreBackup} {cfgDoRepair} {cfgStartFresh} />
{/if}

<!-- ── ONBOARDING ── -->
{:else}
{#if $firstRun}
<div class="session-layer" class:inactive={!active || page === 'remoteHosts'}>
<Onboarding onDone={finishOnboarding} />
</div>
{/if}
{#if !$firstRun || page === 'remoteHosts'}

<div class="app" class:remote-offline={remoteOffline} class:inactive={!active}>

  {#if active}
  <!-- ══════ DASHBOARD ══════ -->
  <div class="body" inert={remoteOffline}>
    <!-- ── SIDEBAR ── -->
    {#if !$firstRun}
    <Sidebar view={currentView} {rail} credStatuses={$credStatuses} {attention} {totalRepos} orphanCount={$orphanCount} scanIncomplete={$skippedFolders > 0} ignoredCount={$ignoredClones.length}
      {setView} onAddAccount={addAccount} {showOrphanModal} />
    {/if}

    <main class="content">
    {#if page === 'remoteHosts'}
      {#await import('./lib/components/RemoteHostsPage.svelte') then manager}
        <svelte:component this={manager.default} onClose={closePage} />
      {/await}
    {:else if page === 'preferences'}
      <!-- ── PREFERENCES (#475) ── -->
      <PreferencesPage bind:page={prefsPage} onClose={closePage} {onRecipeImported} configPath={$configPath}
        {languageChoice} {themeChoice} {cloneLayout} {setCloneLayout} {fetchInterval} lastFetchTime={$lastFetchTime} {autostartSupported} {autostartOn}
        {checkGitignorePref} bind:doctorSummary bind:credentialFindings={$credentialFindings} {terminalsManagerOpening} {appVersion}
        {openRoots} {setLanguage} {setTheme} {setFetchInterval} {toggleAutostart} {setPRBadgesEnabled}
        {setPRIncludeDrafts} {setCheckGitignorePref} {openTerminalsManagerWindow} />
    {:else}
    <!-- ── CLONES: the list, and an opened clone's page over it or beside it (#547);
         under both, the dock of a version's full-width detail (#580) ── -->
    <div class="clones-stage">
    <div class="clones" class:split={clonePage && !cloneCovers} style:--split={cloneSplit}
      style:--list-min-fallback="{LIST_MIN_PX}px" style:--clone-min="{CLONE_MIN_PX}px" bind:this={clonesEl} use:watchWidth>
    <!-- svelte-ignore a11y-no-static-element-interactions (the mouse only hands the hover back after ↑ or ↓.) -->
    <div class="clones-list" use:compactRows class:key-nav={keyNav} bind:this={clonesList} inert={cloneCovers} aria-hidden={cloneCovers ? 'true' : undefined}
      on:mousemove={() => { if (keyNav) keyNav = false; }}>
    {#if currentView === 'attention'}
      <!-- ── NEEDS ATTENTION ── -->
      <AttentionView {rankOf} repoNesting={$repoNesting} credStatuses={$credStatuses} {rowProps} {setView} {fixCredential} onAddAccount={addAccount} {askDeleteAccount} />
    {:else if currentView === 'all'}
      <!-- ── ALL REPOS ── -->
      <RepoList {treeRows} {collapsedSources} credStatuses={$credStatuses} {actionMenuAccount} {rowProps}
        {toggleSourceCollapsed} {toggleAccountMenu} {closeAccountMenu} {askDeleteAccount} {openDiscover} {openCreateRepo} {openEditAccount} {openCredChange} />
    {:else}
      <!-- ── ONE ACCOUNT ── -->
      <AccountView accountKey={viewAcct} repoNesting={$repoNesting} {rankOf} credStatuses={$credStatuses} {actionMenuAccount} {rowProps}
        {toggleAccountMenu} {closeAccountMenu} {askDeleteAccount} {openEditAccount} {openCredChange} {openDiscover} {openCreateRepo} {fixCredential}
        {pullBusy} {pullAccount} />
    {/if}
    </div>
    {#if clonePage && expandedRepo && !cloneCovers}
      <SplitDivider bind:ratio={cloneSplit} container={clonesEl} {listMin} onSave={saveCloneSplit} />
    {/if}
    {#if clonePage && expandedRepo}
      {#key expandedRepo}
        <ClonePage repoKey={expandedRepo} {rowProps} cover={cloneCovers} onBack={closeClone} />
      {/key}
    {/if}
    </div>
    {#if clonePage && expandedRepo && !cloneCovers}
      <div class="detail-dock" bind:this={detailDockEl}></div>
    {/if}
    </div>
    {/if}
    </main>
  </div>

  <Footer messages={statusMessages} />
  {#if prPanel}<PRPanel panel={prPanel} anchor={prSelection?.anchor} onOpen={openPR} onClose={closePRAndFocusBadge} />{/if}
  {/if}

  {#if pullPlan}
    <PullPlanModal plan={pullPlan} onCancel={() => { pullPlan = null; }} onConfirm={confirmPullPlan} />
  {/if}

  <!-- ── DISCOVER MODAL ── -->
  <DiscoverModal bind:this={discoverDialog} {reloadFromDisk} {cloneRepos} {openCredChange} onNeedsToken={(acctKey) => sshTokenDialog.openFor(acctKey)} />

  <!-- ── TERMINALS & SHELLS (issue #69) ──
       The Manager opens in its own OS window via openTerminalsManagerWindow
       (subprocess spawn), so no in-app modal is mounted here. -->

  <!-- ── SSH DISCOVERY TOKEN MODAL ── -->
  <SshTokenModal bind:this={sshTokenDialog} {openDiscover} />

  <!-- ── EDIT ACCOUNT MODAL ── -->
  <EditAccountModal bind:this={editAccountDialog} {reloadFromDisk} />

  <!-- ── DELETE CONFIRMATION MODAL ── -->
  <DeleteCloneModal bind:this={deleteCloneDialog} bind:expandedRepo bind:repoDetail bind:deleteMode {reloadFromDisk} {setFolderDeleteFailure} />

  <!-- ── SWEEP CONFIRM MODAL ── -->
  <SweepModal bind:this={sweepDialog} {closeActionMenu} />

  <!-- ── ORPHAN ADOPTION MODAL ── -->
  <OrphansModal bind:this={orphansDialog} unmatched={$orphanList} ignored={$ignoredClones} skipped={$skippedClones} skippedFolders={$skippedFolders} skippedScans={$skippedScans} {applyReconcile} {revealLabel} profiles={configProfiles} addAccountFor={addAccountForClone} />

  <!-- ── ADD ACCOUNT MODAL ── -->

  <AddAccountModal bind:this={addAccountDialog} bind:credResult bind:credTokenInput bind:credPrecheck {credBusy} {credTokenGuide} {credTokenScopes} {sshKeyCopied} {copySSHKey} {resetCredState} {verifyAllCredentials} {reloadFromDisk} {runCredentialPrecheck} {runCredSetup} {fetchTokenGuide} {verifySSHConnection} {regenerateSSHKey} />

  <!-- ── CHANGE CREDENTIAL MODAL ── -->
  <CredentialModal bind:this={credentialDialog} bind:credResult bind:credBusy bind:credTokenInput bind:credPrecheck bind:credStatuses={$credStatuses} {credTokenGuide} {credTokenScopes} {sshKeyCopied} serverOS={$serverOS} {copySSHKey} {resetCredState} {verifyAllCredentials} {reloadFromDisk} {runCredentialPrecheck} {fetchTokenGuide} {credPostSetup} {storeCredToken} {verifySSHConnection} {regenerateSSHKey} />

  <!-- ── DELETE ACCOUNT MODAL ── -->
  <DeleteAccountModal bind:this={deleteAccountDialog} bind:deleteMode {reloadFromDisk} />

  <!-- ── CHANGE FOLDER MODAL ── -->
  <RootsModal bind:this={rootsDialog} {reloadFromDisk} {runReconcile} />
  <RootPickerModal bind:this={rootPicker} />
  <WorkspacePickerModal bind:this={workspacePicker} />

  <!-- ── CREATE REPO MODAL ── -->
  <CreateRepoModal bind:this={createRepoDialog} />

  {#if active}
    <ExternalConfirm />
  {/if}

</div>
{/if}
{/if}

{/if}
<!-- /windowMode === 'main' -->

<!-- ════════════════════════════════════════════════════════════ -->
<!--  STYLES                                                     -->
<!-- ════════════════════════════════════════════════════════════ -->

<style>
  /* The notice is the app's, so it stays over every tab, below the tab bar. */
  .rollback-notice {
    position: fixed; top: calc(12px + var(--frame-top, 0px)); right: 12px; z-index: 10001;
    display: flex; flex-wrap: wrap; gap: 8px; align-items: center;
    width: min(400px, calc(100vw - 24px)); box-sizing: border-box;
    padding: 12px; background: var(--bg-card); color: var(--text-primary);
    border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 8px 28px #0004;
  }
  .rollback-title { width: 100%; }
  /* The logo bar and the tab bar (#474) take --frame-top off the top. The
     logo bar and the tabs stay above the card, so a menu of the + opens
     over it. */
  .frame-head { position: relative; z-index: 20; }
  .app { height: calc(100vh - var(--frame-top, 0px)); display: flex; flex-direction: column; overflow: hidden; }
  /* The dashboard is a rounded card on the window's chrome, topped by the
     4px band of its session: the same thickness for every session, so
     switching tabs never moves the content. */
  :global(html[data-frame]) .app {
    height: calc(100vh - var(--frame-top, 0px) - 8px); margin: 0 8px 8px;
    background: var(--bg-base); border: 1px solid var(--frame-border);
    border-top-width: 4px; border-top-color: var(--session-band); border-radius: 10px;
  }
  /* A shell in the background: its modals stay mounted, out of sight. */
  .inactive { display: none !important; }
  /* The status area keeps Reconnect and error details usable during an SSH outage. */
  .app.remote-offline > :global(:not(.status-footer)) { opacity: 0.45; pointer-events: none; filter: grayscale(0.6); transition: opacity 0.2s; }
  /* Sidebar next to the view; each view scrolls on its own. */
  .body { flex: 1; min-height: 0; display: flex; position: relative; }
  .content { flex: 1; min-width: 0; display: flex; flex-direction: column; container: content / inline-size; }
  /* In the card, the first item of every view keeps some air under the
     session's band (#474), like the sidebar (Sidebar.svelte). */
  :global(html[data-frame]) .content { padding-top: 10px; }
  /* The list and an opened clone (#547). The list stays mounted under a
     page that covers it, so it keeps its scroll; split shares the width. */
  .clones-stage { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .clones { flex: 1; min-height: 0; display: flex; position: relative; }
  /* Empty until a version's detail moves in (#580); the pane inside sets
     its height. */
  .detail-dock { flex: none; display: flex; flex-direction: column; min-height: 0; }
  .clones-list { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; container: content / inline-size; }
  /* The divider (#570) sets the list's share; CSS keeps both minimums as
     the window narrows, and the share comes back as it widens. --list-min
     follows the rows (#569); the fallbacks come from lib/split.ts. Narrower
     than both, the clone covers the list instead. */
  .clones.split > .clones-list {
    flex: 0 0 clamp(var(--list-min, var(--list-min-fallback)), calc(var(--split, 0.42) * 100%), calc(100% - var(--clone-min)));
    min-width: var(--list-min, var(--list-min-fallback)); border-right: 1px solid var(--border);
  }

  /* Holds the rail's place while the full sidebar opens over the content. */
</style>
