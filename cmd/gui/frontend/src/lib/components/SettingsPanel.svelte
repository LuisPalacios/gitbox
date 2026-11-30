<script lang="ts">
  // The Settings panel under the top bar (gear button).
  import { slide } from 'svelte/transition';
  import { bridge, settingsSaveFailed, bridgeFor, SESSION_VIEWS } from '../bridge';
  import type { SessionView, ViewModeInfo } from '../bridge';
  import { activeSession, configStore, prSettings } from '../stores';
  import { get } from 'svelte/store';
  import { t } from '../i18n';
  import { ro, remoteOff } from '../ro';
  import { remoteHost, capabilities } from '../stores';
  import FleetRecipe from './FleetRecipe.svelte';
  import { unavailableOff } from '../remotehost';
  import type { ConfigDTO } from '../types';
  import { tooltip } from '../tooltip';
  import { openExternal } from '../external';
  import type { ThemeChoice } from '../theme';

  const pullPlanChoices = ['auto', 'on', 'off'] as const;

  // The freshness choices of the session on screen (#436), the lists of
  // pkg/config (TestSettingsChoicesMatchConfig). The quick check row shows
  // in both modes; the maximum fetch age and the idle sweep in Advanced.
  const periodicSyncChoices = ['off', '1m', '5m', '15m', '30m'];
  const maxFetchAgeChoices = ['1h', '6h', '12h', '24h'];
  const idleSweepChoices = ['on', 'off'];
  let freshness: { maxFetchAge: string; idleSweep: string } | null = null;
  async function loadFreshness() {
    try { freshness = await bridge.getFreshness(); } catch (e) { console.error(e); }
  }
  $: if (showSettings) loadFreshness();

  async function setFreshnessChoice(save: () => Promise<void>, retry: () => void) {
    try {
      await save();
    } catch (error) {
      settingsSaveFailed(error, retry);
    }
    await loadFreshness();
  }
  const setMaxFetchAge = (choice: string) => setFreshnessChoice(() => bridge.setMaxFetchAge(choice), () => setMaxFetchAge(choice));
  const setIdleSweep = (choice: string) => setFreshnessChoice(() => bridge.setIdleSweep(choice), () => setIdleSweep(choice));
  $: pullPlanChoice = $configStore?.global?.show_pull_plan === undefined
    ? 'auto'
    : $configStore.global.show_pull_plan ? 'on' : 'off';

  async function setShowPullPlan(choice: typeof pullPlanChoices[number]) {
    // The session the action started in (#381), captured before any await.
    const session = get(activeSession);
    const api = bridgeFor(session);
    if (choice === pullPlanChoice) return;
    try {
      await api.setShowPullPlan(choice);
      session.configStore.update(cfg => cfg && {
        ...cfg, global: { ...cfg.global, show_pull_plan: choice === 'auto' ? undefined : choice === 'on' },
      });
    } catch (error) {
      settingsSaveFailed(error, () => setShowPullPlan(choice));
    }
  }

  // The view of the main window's sessions (#391), an app preference. Only
  // the main window reports one (mode), so only it shows the row. A change
  // to or from separate windows waits for the next launch: saved then
  // differs from the view on screen, and the row says so.
  const viewLabels: Record<SessionView, string> = {
    tabs: 'settings.sessionViewTabs', pill: 'settings.sessionViewPill', windows: 'settings.sessionViewWindows',
  };
  let view: ViewModeInfo | null = null;
  async function loadViewMode() {
    try { view = await bridge.getViewMode(); } catch (e) { console.error(e); }
  }
  $: if (showSettings) loadViewMode();

  async function setViewMode(mode: SessionView) {
    if (view?.saved === mode) return;
    try {
      await bridge.setViewMode(mode);
      await loadViewMode();
    } catch (error) {
      settingsSaveFailed(error, () => setViewMode(mode));
    }
  }

  export let showSettings: boolean;
  export let onRecipeImported: (cfg: ConfigDTO, added: string[]) => void;
  export let simple: boolean;
  export let configPath: string;
  export let languageChoice: 'en' | 'es';
  export let themeChoice: ThemeChoice;
  export let fetchInterval: string;
  export let lastFetchTime: string;
  export let autostartSupported: boolean;
  export let autostartOn: boolean;
  export let checkGitignorePref: boolean;
  export let doctorSummary: string;
  export let terminalsManagerOpening: boolean;
  export let appVersion: string;
  export let openRoots: () => void;
  $: roots = ($configStore?.global?.roots || []) as string[];
  export let setLanguage: (lang: 'en' | 'es') => Promise<void>;
  export let setTheme: (choice: ThemeChoice) => void;
  export let setFetchInterval: (val: string) => void;
  export let toggleAutostart: () => Promise<void>;
  export let setPRBadgesEnabled: (enabled: boolean) => Promise<void>;
  export let setPRIncludeDrafts: (include: boolean) => Promise<void>;
  export let setCheckGitignorePref: (enabled: boolean) => Promise<void>;
  export let openDoctorModal: () => void;
  export let openTerminalsManagerWindow: () => Promise<void>;
</script>

{#if showSettings}
  <div class="settings" transition:slide={{ duration: 150 }}>
    <section class="settings-section" aria-labelledby="settings-general-title">
      <h3 class="settings-section-title" id="settings-general-title">{$t('settings.general')}</h3>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.languageTip')}>{$t('settings.language')}</span>
        <div class="theme-toggle">
          <button class="theme-btn" class:theme-active={languageChoice === 'en'} on:click={() => setLanguage('en')} translate="no">English</button>
          <button class="theme-btn" class:theme-active={languageChoice === 'es'} on:click={() => setLanguage('es')} translate="no">Español</button>
        </div>
      </div>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.themeTip')}>{$t('settings.theme')}</span>
        <div class="theme-toggle">
          <button class="theme-btn" class:theme-active={themeChoice === 'system'} on:click={() => setTheme('system')}>{$t('theme.system')}</button>
          <button class="theme-btn" class:theme-active={themeChoice === 'light'} on:click={() => setTheme('light')}>{$t('theme.light')}</button>
          <button class="theme-btn" class:theme-active={themeChoice === 'dark'} on:click={() => setTheme('dark')}>{$t('theme.dark')}</button>
        </div>
      </div>
      {#if view?.mode}
        <div class="settings-row">
          <span class="settings-label" use:tooltip={$t('settings.sessionViewTip')}>{$t('settings.sessionView')}</span>
          <div class="theme-toggle">
            {#each SESSION_VIEWS as choice}
              <button class="theme-btn" class:theme-active={view.saved === choice} aria-pressed={view.saved === choice}
                on:click={() => setViewMode(choice)}>{$t(viewLabels[choice])}</button>
            {/each}
          </div>
          {#if view.saved !== view.mode}
            <span class="settings-value settings-pending">{$t('settings.sessionViewRestart')}</span>
          {/if}
        </div>
      {/if}
      {#if autostartSupported}
        <div class="settings-row">
          <span class="settings-label" use:tooltip={$t('settings.runAtStartupTip')}>{$t('settings.runAtStartup')}</span>
          <div class="theme-toggle">
            <button use:ro={'setAutostart'} class="theme-btn" class:theme-active={!autostartOn} on:click={() => { if (autostartOn) toggleAutostart(); }}>{$t('common.off')}</button>
            <button use:ro={'setAutostart'} class="theme-btn" class:theme-active={autostartOn} on:click={() => { if (!autostartOn) toggleAutostart(); }}>{$t('common.on')}</button>
          </div>
        </div>
      {/if}
      {#if !simple}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.terminalsTip')}>{$t('settings.terminals')}</span>
        <button class="settings-action-btn" on:click={openTerminalsManagerWindow} disabled={terminalsManagerOpening}>
          {#if terminalsManagerOpening}
            <span class="settings-action-spinner" aria-hidden="true"></span>
            {$t('settings.opening')}
          {:else}
            {$t('settings.manager')}
          {/if}
        </button>
      </div>
      {/if}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.versionTip')}>{$t('settings.version')}</span>
        <span class="settings-value">{appVersion}</span>
      </div>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.authorTip')}>{$t('settings.author')}</span>
        <span class="settings-value" translate="no">Luis Palacios Derqui &mdash; <a href="https://github.com/LuisPalacios/gitbox" on:click|preventDefault={() => openExternal('https://github.com/LuisPalacios/gitbox')}>github.com/LuisPalacios/gitbox</a></span>
      </div>
    </section>
    <section class="settings-section" aria-labelledby="settings-session-title">
      <h3 class="settings-section-title" id="settings-session-title">{$t('settings.session')}</h3>
      {#if !simple}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.configTip')}>{$t('settings.config')}</span>
        <button use:remoteOff={unavailableOff($remoteHost)} class="settings-action-btn" on:click={() => bridge.openFileInEditor(configPath)}>{$t('settings.openInEditor')}</button>
        <span class="settings-value">{configPath}</span>
      </div>
      {/if}
      {#if $capabilities.recipes}<FleetRecipe {roots} onImported={onRecipeImported} />{/if}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.rootsTip')}>{$t('settings.roots')}</span>
        <button class="settings-action-btn" on:click={openRoots}>{$t('settings.change')}</button>
        <span class="settings-value">{roots[0] || $t('settings.notSet')}{#if roots.length > 1}&nbsp;<span class="roots-more">{$t('settings.rootsMore', { n: roots.length - 1 })}</span>{/if}</span>
      </div>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.periodicStatusTip')}>{simple ? $t('simple.checkChanges') : $t('settings.periodicStatus')}</span>
        <div class="theme-toggle">
          {#each periodicSyncChoices as choice}
            <button class="theme-btn" class:theme-active={fetchInterval === choice} aria-pressed={fetchInterval === choice}
              on:click={() => setFetchInterval(choice)}>{#if choice === 'off'}{$t('common.off')}{:else}<span translate="no">{choice}</span>{/if}</button>
          {/each}
        </div>
        {#if lastFetchTime}
          <span class="settings-value" style="font-size:10px; margin-left:4px">{$t('settings.lastFetch', { time: lastFetchTime })}</span>
        {/if}
      </div>
      {#if !simple}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.maxFetchAgeTip')}>{$t('settings.maxFetchAge')}</span>
        <div class="theme-toggle">
          {#each maxFetchAgeChoices as choice}
            <button class="theme-btn" class:theme-active={freshness?.maxFetchAge === choice} aria-pressed={freshness?.maxFetchAge === choice}
              disabled={fetchInterval === 'off'} on:click={() => setMaxFetchAge(choice)}><span translate="no">{choice}</span></button>
          {/each}
        </div>
      </div>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.idleSweepTip')}>{$t('settings.idleSweep')}</span>
        <div class="theme-toggle">
          {#each idleSweepChoices as choice}
            <button class="theme-btn" class:theme-active={freshness?.idleSweep === choice} aria-pressed={freshness?.idleSweep === choice}
              disabled={fetchInterval === 'off'} on:click={() => setIdleSweep(choice)}>{$t(choice === 'on' ? 'common.on' : 'common.off')}</button>
          {/each}
        </div>
      </div>
      {/if}
      <div class="settings-row">
        <span class="settings-label">{$t(simple ? 'settings.showUpdatePlan' : 'settings.showPullPlan')}</span>
        <div class="theme-toggle">
          {#each pullPlanChoices as choice}
            <button class="theme-btn" class:theme-active={pullPlanChoice === choice} aria-pressed={pullPlanChoice === choice}
              on:click={() => setShowPullPlan(choice)}>{$t(`pullPlan.preference.${choice}`)}</button>
          {/each}
        </div>
      </div>
      {#if !simple}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.prReviewsTip')}>{$t('settings.prReviews')}</span>
        <div class="theme-toggle">
          <button use:ro={'setPRBadgesEnabled'} class="theme-btn" class:theme-active={!$prSettings.enabled} on:click={() => { if ($prSettings.enabled) setPRBadgesEnabled(false); }}>{$t('common.off')}</button>
          <button use:ro={'setPRBadgesEnabled'} class="theme-btn" class:theme-active={$prSettings.enabled} on:click={() => { if (!$prSettings.enabled) setPRBadgesEnabled(true); }}>{$t('common.on')}</button>
        </div>
        {#if $prSettings.enabled}
          <span class="settings-sublabel" use:tooltip={$t('settings.includeDraftsTip')}>{$t('settings.includeDrafts')}</span>
          <div class="theme-toggle">
            <button use:ro={'setPRIncludeDrafts'} class="theme-btn" class:theme-active={!$prSettings.includeDrafts} on:click={() => { if ($prSettings.includeDrafts) setPRIncludeDrafts(false); }}>{$t('common.off')}</button>
            <button use:ro={'setPRIncludeDrafts'} class="theme-btn" class:theme-active={$prSettings.includeDrafts} on:click={() => { if (!$prSettings.includeDrafts) setPRIncludeDrafts(true); }}>{$t('common.on')}</button>
          </div>
        {/if}
      </div>
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.globalGitignoreTip')}>{$t('settings.globalGitignore')}</span>
        <div class="theme-toggle">
          <button use:ro={'setCheckGlobalGitignore'} class="theme-btn" class:theme-active={!checkGitignorePref} on:click={() => { if (checkGitignorePref) setCheckGitignorePref(false); }}>{$t('common.off')}</button>
          <button use:ro={'setCheckGlobalGitignore'} class="theme-btn" class:theme-active={checkGitignorePref} on:click={() => { if (!checkGitignorePref) setCheckGitignorePref(true); }}>{$t('common.on')}</button>
        </div>
      </div>
      {/if}
      <div class="settings-row">
        <span class="settings-label" use:tooltip={$t('settings.systemCheckTip')}>{$t('settings.systemCheck')}</span>
        <button class="settings-action-btn" on:click={openDoctorModal}>{$t('settings.run')}</button>
        {#if doctorSummary}
          <span class="settings-sublabel settings-doctor-summary">{doctorSummary}</span>
        {/if}
      </div>
    </section>
  </div>
{/if}

<style>
  .settings {
    padding: 14px 24px; border-bottom: 1px solid var(--border);
    background: var(--bg-card); display: flex; flex-direction: column; gap: 8px;
  }
  /* General holds the app's own preferences; Session, those of the
     config this window manages. */
  .settings-section { display: flex; flex-direction: column; gap: 8px; }
  .settings-section + .settings-section { border-top: 1px solid var(--border); padding-top: 10px; margin-top: 2px; }
  .settings-section-title {
    margin: 0; font-size: 10px; font-weight: 700; letter-spacing: 0.06em;
    text-transform: uppercase; color: var(--text-muted);
  }
  .settings-row { display: flex; align-items: center; gap: 12px; }
  .settings-label { font-size: 11px; font-weight: 600; color: var(--text-muted); width: 80px; flex-shrink: 0; }
  .settings-sublabel { font-size: 11px; font-weight: 500; color: var(--text-muted); margin-left: 12px; flex-shrink: 0; }
  .settings-value { font-size: 12px; color: var(--text-secondary); font-family: monospace; flex: 1; }
  .roots-more { font-family: inherit; color: var(--text-muted); }
  /* Action buttons (Open in editor / Change / Run / Manager) — same shape
     across every Gear row, sitting immediately right of the label so the
     eye doesn't have to hunt. The subtle blue tint distinguishes them
     from the option toggles (English/Español/System/Light/Dark) which are
     stateful selectors, not actions. */
  .settings-action-btn {
    padding: 3px 12px;
    font-size: 11px;
    font-weight: 500;
    background: rgba(59, 130, 246, 0.10);  /* blue-500 @ 10% — soft tint */
    border: 1px solid rgba(59, 130, 246, 0.28);
    color: var(--text-primary);
    border-radius: 5px;
    cursor: pointer;
    transition: background 0.12s, border-color 0.12s, color 0.12s;
    white-space: nowrap;
    flex-shrink: 0;
  }
  .settings-action-btn:hover {
    background: rgba(59, 130, 246, 0.18);
    border-color: rgba(59, 130, 246, 0.44);
  }
  /* Light theme reads better with a touch more saturation. */
  :global([data-theme="light"]) .settings-action-btn {
    background: rgba(59, 130, 246, 0.08);
    border-color: rgba(59, 130, 246, 0.32);
  }
  :global([data-theme="light"]) .settings-action-btn:hover {
    background: rgba(59, 130, 246, 0.14);
    border-color: rgba(59, 130, 246, 0.50);
  }
  .settings-action-btn:disabled {
    opacity: 0.7;
    cursor: progress;
  }
  .settings-action-btn:disabled:hover {
    background: rgba(59, 130, 246, 0.10);
    border-color: rgba(59, 130, 246, 0.28);
  }
  /* Tiny inline spinner shown next to "Opening…" while a Manager
     subprocess cold-start is in flight. Borderless ring driven by a
     1s rotate. */
  .settings-action-spinner {
    display: inline-block;
    width: 9px;
    height: 9px;
    margin-right: 6px;
    vertical-align: -1px;
    border: 1.5px solid rgba(59, 130, 246, 0.30);
    border-top-color: rgb(59, 130, 246);
    border-radius: 50%;
    animation: gb-spin 0.85s linear infinite;
  }
  @keyframes gb-spin {
    to { transform: rotate(360deg); }
  }
  .theme-toggle { display: flex; align-items: center; gap: 4px; }
  /* The view waits for the next launch: a plain sentence, not a value. */
  .settings-pending { font-family: inherit; font-style: italic; }
  .theme-btn {
    padding: 3px 10px; font-size: 11px; border: 1px solid var(--border);
    background: transparent; color: var(--text-secondary); border-radius: 5px;
    cursor: pointer; transition: all 0.12s;
  }
  .theme-btn:hover { background: var(--bg-hover); color: var(--text-primary); }
  .theme-active { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }
  /* .settings-action shared with .settings-btn / .settings-action-btn —
     unified rule lives near .settings-row above. */
  .settings-doctor-summary { margin-left: 8px; }
</style>
