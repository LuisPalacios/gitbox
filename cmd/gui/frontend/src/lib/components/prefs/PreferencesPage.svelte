<script lang="ts">
  // The Preferences page (#475). The gear opens it in place of the clone
  // list: a left index of sections and groups, a search field that filters
  // the options, inline help on each option, and System check as a page of
  // Tools › Diagnostics. General holds the app's own preferences; the
  // session section, "This computer" or the host on screen, those of the
  // config the session manages (#384). In a remote session the header
  // takes the host's tint and its title names the host (#618).
  import UIIcon from '../../UIIcon.svelte';
  import { onMount, tick } from 'svelte';
  import { get } from 'svelte/store';
  import { bridge, settingsSaveFailed, bridgeFor, SESSION_VIEWS, reloadFreshness } from '../../bridge';
  import type { SessionView, ViewModeInfo, CloneLayout } from '../../bridge';
  import { activeSession, configStore, prSettings, remoteHost, remoteTextHost, capabilities } from '../../stores';
  import { t } from '../../i18n';
  import { ro, remoteOff } from '../../ro';
  import { unavailableOff, terminalsOff, aiToolsOff } from '../../remotehost';
  import type { ConfigDTO, CredentialFinding } from '../../types';
  import { openExternal } from '../../external';
  import { historyDetail, changeHistoryDetail } from '../../historydetail';
  import type { ThemeChoice } from '../../theme';
  import { PREF_SECTIONS, optionMatches } from '../../prefs';
  import type { PrefGroup, PrefSection } from '../../prefs';
  import PrefOption from './PrefOption.svelte';
  import ChoiceThumbs from './ChoiceThumbs.svelte';
  import type { ThumbChoice } from './ChoiceThumbs.svelte';
  import SystemCheck from './SystemCheck.svelte';
  import FleetRecipe from '../FleetRecipe.svelte';

  // 'options' lists the options; 'systemCheck' shows System check.
  export let page: 'options' | 'systemCheck' = 'options';
  export let onClose: () => void;
  export let onRecipeImported: (cfg: ConfigDTO, added: string[]) => void;
  export let configPath: string;
  export let languageChoice: 'en' | 'es';
  export let themeChoice: ThemeChoice;
  export let fetchInterval: string;
  export let lastFetchTime: string;
  export let autostartSupported: boolean;
  export let autostartOn: boolean;
  export let checkGitignorePref: boolean;
  export let doctorSummary = '';
  export let credentialFindings: CredentialFinding[] = [];
  export let appVersion: string;
  export let openRoots: () => void;
  export let setLanguage: (lang: 'en' | 'es') => Promise<void>;
  export let setTheme: (choice: ThemeChoice) => void;
  export let cloneLayout: CloneLayout;
  export let setCloneLayout: (layout: CloneLayout) => void;
  export let setFetchInterval: (val: string) => void;
  export let toggleAutostart: () => Promise<void>;
  export let setPRBadgesEnabled: (enabled: boolean) => Promise<void>;
  export let setPRIncludeDrafts: (include: boolean) => Promise<void>;
  export let setCheckGitignorePref: (enabled: boolean) => Promise<void>;
  // openTerminals shows the Terminals manager page (#598).
  export let openTerminals: () => void;
  // openAITools shows the AI tools manager page (#610).
  export let openAITools: () => void = () => {};

  $: roots = ($configStore?.global?.roots || []) as string[];

  // ── Freshness (#436): the session on screen's choices, as Go resolved them ──
  $: freshness = $configStore?.freshness;
  async function setFreshnessChoice(save: () => Promise<void>, retry: () => void) {
    const session = get(activeSession);
    try {
      await save();
    } catch (error) {
      settingsSaveFailed(error, retry);
    }
    try { await reloadFreshness(session); } catch (e) { console.error(e); }
  }
  const setMaxFetchAge = (choice: string) => setFreshnessChoice(() => bridge.setMaxFetchAge(choice), () => setMaxFetchAge(choice));
  const setIdleSweep = (choice: string) => setFreshnessChoice(() => bridge.setIdleSweep(choice), () => setIdleSweep(choice));

  // ── Plan before Pull all: On or Off; an older 'auto' reads as Off (#473) ──
  const pullPlanChoices = ['on', 'off'] as const;
  $: pullPlanChoice = $configStore?.global?.show_pull_plan ? 'on' : 'off';
  async function setShowPullPlan(choice: typeof pullPlanChoices[number]) {
    // The session the action started in (#381), captured before any await.
    const session = get(activeSession);
    const api = bridgeFor(session);
    if (choice === pullPlanChoice) return;
    try {
      await api.setShowPullPlan(choice);
      session.configStore.update(cfg => cfg && {
        ...cfg, global: { ...cfg.global, show_pull_plan: choice === 'on' },
      });
    } catch (error) {
      settingsSaveFailed(error, () => setShowPullPlan(choice));
    }
  }

  // ── View of the main window's sessions (#391): only the main window
  // reports one (mode), so only it shows the option. ──
  const viewLabels: Record<SessionView, string> = {
    tabs: 'settings.sessionViewTabs', pill: 'settings.sessionViewPill',
  };
  const viewChoices: ThumbChoice[] = SESSION_VIEWS.map((v) => ({ value: v, label: viewLabels[v], art: v }));
  let view: ViewModeInfo | null = null;
  async function loadViewMode() {
    try { view = await bridge.getViewMode(); } catch (e) { console.error(e); }
  }
  async function setViewMode(mode: string) {
    if (view?.mode === mode) return;
    try {
      await bridge.setViewMode(mode as SessionView);
      await loadViewMode();
    } catch (error) {
      settingsSaveFailed(error, () => setViewMode(mode));
    }
  }
  onMount(loadViewMode);

  // ── Where an opened clone shows (#547) ──
  const cloneLayoutChoices: ThumbChoice[] = [
    { value: 'split', label: 'settings.cloneLayoutSplit', art: 'cloneSplit' },
    { value: 'page', label: 'settings.cloneLayoutPage', art: 'clonePage' },
    { value: 'inline', label: 'settings.cloneLayoutInline', art: 'cloneInline' },
  ];

  // ── Where a version's detail shows in the History (#574) ──
  const historyDetailChoices: ThumbChoice[] = [
    { value: 'right', label: 'settings.historyDetailRight', art: 'detailRight' },
    { value: 'below', label: 'settings.historyDetailBelow', art: 'detailBelow' },
    // Under the list and the History in the split layout (#580).
    { value: 'full', label: 'settings.historyDetailFull', art: 'detailFull' },
  ];

  const themeChoices: ThumbChoice[] = [
    { value: 'system', label: 'theme.system', art: 'system' },
    { value: 'light', label: 'theme.light', art: 'light' },
    { value: 'dark', label: 'theme.dark', art: 'dark' },
  ];

  // ── Search and the index ──
  let query = '';
  let main: HTMLElement;
  let current = 'appearance';

  // available says whether an option applies to this window and session.
  function available(id: string): boolean {
    switch (id) {
      case 'sessionView': return !!view?.mode;
      case 'runAtStartup': return autostartSupported;
      case 'fleetRecipe': return !!$capabilities.recipes;
      case 'includeDrafts': return $prSettings.enabled;
      default: return true;
    }
  }
  let shown: Set<string> = new Set();
  $: {
    // Re-read on each change of the texts, the query or what applies.
    void view; void autostartSupported; void $capabilities; void $prSettings;
    const next = new Set<string>();
    for (const section of PREF_SECTIONS) {
      for (const group of section.groups) {
        for (const opt of group.options) {
          if (available(opt.id) && optionMatches(query, section, group, opt, $t)) next.add(opt.id);
        }
      }
    }
    shown = next;
  }
  const groupShown = (group: PrefGroup, ids: Set<string>) => group.options.some((o) => ids.has(o.id));
  const sectionShown = (section: PrefSection, ids: Set<string>) => section.groups.some((g) => groupShown(g, ids));
  async function goTo(groupId: string) {
    current = groupId;
    page = 'options';
    await tick();
    main?.querySelector(`#prefs-group-${groupId}`)?.scrollIntoView?.({ block: 'start', behavior: 'smooth' });
  }
  async function openSystemCheck() {
    current = 'diagnostics';
    page = 'systemCheck';
    await tick();
    main?.scrollTo?.({ top: 0 });
  }
  $: if (page === 'systemCheck') current = 'diagnostics';

  function onKey(event: KeyboardEvent) {
    if (event.key !== 'Escape') return;
    event.stopPropagation();
    if (query) query = '';
    else if (page === 'systemCheck') page = 'options';
    else onClose();
  }
</script>

<!-- svelte-ignore a11y-no-static-element-interactions -->
<div class="prefs" on:keydown={onKey}>
  <header class="prefs-head" class:remote={!!$remoteTextHost}>
    <button type="button" class="prefs-back" on:click={onClose}><UIIcon name="arrow-left" size={14} inline /> {$t('prefs.back')}</button>
    <h2 class="prefs-title">{$t('prefs.heading')}</h2>
    <input class="prefs-search" type="search" bind:value={query} on:input={() => { page = 'options'; }}
      placeholder={$t('prefs.search')} aria-label={$t('prefs.search')} />
  </header>

  <div class="prefs-body">
    <nav class="prefs-index" aria-label={$t('prefs.index')}>
      <ul>
        {#each PREF_SECTIONS as section (section.id)}
          <li class="index-section" class:index-dim={!sectionShown(section, shown)}>
            <button type="button" class="index-section-btn" on:click={() => goTo(section.groups[0].id)}>{$t(section.title)}</button>
            <ul>
              {#each section.groups as group (group.id)}
                <li>
                  <button type="button" class="index-group-btn" class:index-current={current === group.id}
                    class:index-dim={!groupShown(group, shown)} aria-current={current === group.id ? 'true' : undefined}
                    on:click={() => goTo(group.id)}>{$t(group.title)}</button>
                </li>
              {/each}
            </ul>
          </li>
        {/each}
      </ul>
    </nav>

    <div class="prefs-main" bind:this={main}>
      {#if page === 'systemCheck'}
        <nav class="prefs-crumbs" aria-label={$t('prefs.breadcrumb')}>
          <button type="button" class="crumb" on:click={() => goTo('diagnostics')}>{$t('prefs.title')}</button>
          <span aria-hidden="true">›</span><span>{$t('prefs.section.tools')}</span>
          <span aria-hidden="true">›</span><span>{$t('prefs.group.diagnostics')}</span>
        </nav>
        <SystemCheck bind:doctorSummary bind:credentialFindings />
      {:else}
        {#each PREF_SECTIONS as section (section.id)}
          {#if sectionShown(section, shown)}
            <section class="prefs-section" data-section={section.id} aria-labelledby="prefs-{section.id}">
              <h3 class="prefs-section-title" id="prefs-{section.id}">{$t(section.title)}</h3>
              {#each section.groups as group (group.id)}
                {#if groupShown(group, shown)}
                  <div class="prefs-group" id="prefs-group-{group.id}" role="group" aria-labelledby="prefs-group-title-{group.id}">
                    <h4 class="prefs-group-title" id="prefs-group-title-{group.id}">{$t(group.title)}</h4>
                    {#each group.options.filter((o) => shown.has(o.id)) as opt (opt.id)}
                      {#if opt.id === 'language'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            <button class="seg-btn" aria-pressed={languageChoice === 'en'} on:click={() => setLanguage('en')} translate="no">English</button>
                            <button class="seg-btn" aria-pressed={languageChoice === 'es'} on:click={() => setLanguage('es')} translate="no">Español</button>
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'theme'}
                        <PrefOption option={opt}>
                          <ChoiceThumbs choices={themeChoices} selected={themeChoice} labelledBy="pref-theme-label"
                            onSelect={(v) => setTheme(v === 'light' || v === 'dark' ? v : 'system')} />
                        </PrefOption>
                      {:else if opt.id === 'sessionView' && view}
                        <PrefOption option={opt}>
                          <ChoiceThumbs choices={viewChoices} selected={view.mode} labelledBy="pref-sessionView-label" onSelect={setViewMode} />
                        </PrefOption>
                      {:else if opt.id === 'cloneLayout'}
                        <PrefOption option={opt}>
                          <ChoiceThumbs choices={cloneLayoutChoices} selected={cloneLayout} labelledBy="pref-cloneLayout-label"
                            onSelect={(v) => { if (v === 'split' || v === 'page' || v === 'inline') setCloneLayout(v); }} />
                        </PrefOption>
                      {:else if opt.id === 'historyDetail'}
                        <PrefOption option={opt}>
                          <ChoiceThumbs choices={historyDetailChoices} selected={$historyDetail.place} labelledBy="pref-historyDetail-label"
                            onSelect={(v) => { if (v === 'right' || v === 'below' || v === 'full') changeHistoryDetail({ place: v }); }} />
                        </PrefOption>
                      {:else if opt.id === 'runAtStartup'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            <button use:ro={'setAutostart'} class="seg-btn" aria-pressed={!autostartOn} on:click={() => { if (autostartOn) toggleAutostart(); }}>{$t('common.off')}</button>
                            <button use:ro={'setAutostart'} class="seg-btn" aria-pressed={autostartOn} on:click={() => { if (!autostartOn) toggleAutostart(); }}>{$t('common.on')}</button>
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'configFile'}
                        <PrefOption option={opt}>
                          <button use:remoteOff={unavailableOff($remoteHost)} class="act-btn" on:click={() => bridge.openFileInEditor(configPath)}>{$t('settings.openInEditor')}</button>
                          <code class="pref-value">{configPath}</code>
                        </PrefOption>
                      {:else if opt.id === 'fleetRecipe'}
                        <PrefOption option={opt}>
                          <FleetRecipe {roots} onImported={onRecipeImported} />
                        </PrefOption>
                      {:else if opt.id === 'roots'}
                        <PrefOption option={opt}>
                          <button class="act-btn" on:click={openRoots}>{$t('settings.change')}</button>
                          <code class="pref-value">{roots[0] || $t('settings.notSet')}</code>
                          {#if roots.length > 1}<span class="pref-note">{$t('settings.rootsMore', { n: roots.length - 1 })}</span>{/if}
                        </PrefOption>
                      {:else if opt.id === 'quickCheck'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            {#each freshness?.periodicSyncChoices ?? [] as choice}
                              <button class="seg-btn" aria-pressed={fetchInterval === choice}
                                on:click={() => setFetchInterval(choice)}>{#if choice === 'off'}{$t('common.off')}{:else}<span translate="no">{choice}</span>{/if}</button>
                            {/each}
                          </div>
                          {#if lastFetchTime}<span class="pref-note">{$t('settings.lastFetch', { time: lastFetchTime })}</span>{/if}
                        </PrefOption>
                      {:else if opt.id === 'maxFetchAge'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            {#each freshness?.maxFetchAgeChoices ?? [] as choice}
                              <button class="seg-btn" aria-pressed={freshness?.choices.maxFetchAge === choice}
                                disabled={freshness?.off} on:click={() => setMaxFetchAge(choice)}><span translate="no">{choice}</span></button>
                            {/each}
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'idleSweep'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            {#each freshness?.idleSweepChoices ?? [] as choice}
                              <button class="seg-btn" aria-pressed={freshness?.choices.idleSweep === choice}
                                disabled={freshness?.off} on:click={() => setIdleSweep(choice)}>{$t(choice === 'on' ? 'common.on' : 'common.off')}</button>
                            {/each}
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'pullPlan'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            {#each pullPlanChoices as choice}
                              <button class="seg-btn" aria-pressed={pullPlanChoice === choice}
                                on:click={() => setShowPullPlan(choice)}>{$t(`pullPlan.preference.${choice}`)}</button>
                            {/each}
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'prBadges'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            <button use:ro={'setPRBadgesEnabled'} class="seg-btn" aria-pressed={!$prSettings.enabled} on:click={() => { if ($prSettings.enabled) setPRBadgesEnabled(false); }}>{$t('common.off')}</button>
                            <button use:ro={'setPRBadgesEnabled'} class="seg-btn" aria-pressed={$prSettings.enabled} on:click={() => { if (!$prSettings.enabled) setPRBadgesEnabled(true); }}>{$t('common.on')}</button>
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'includeDrafts'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            <button use:ro={'setPRIncludeDrafts'} class="seg-btn" aria-pressed={!$prSettings.includeDrafts} on:click={() => { if ($prSettings.includeDrafts) setPRIncludeDrafts(false); }}>{$t('common.off')}</button>
                            <button use:ro={'setPRIncludeDrafts'} class="seg-btn" aria-pressed={$prSettings.includeDrafts} on:click={() => { if (!$prSettings.includeDrafts) setPRIncludeDrafts(true); }}>{$t('common.on')}</button>
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'globalGitignore'}
                        <PrefOption option={opt} group>
                          <div class="seg">
                            <button use:ro={'setCheckGlobalGitignore'} class="seg-btn" aria-pressed={!checkGitignorePref} on:click={() => { if (checkGitignorePref) setCheckGitignorePref(false); }}>{$t('common.off')}</button>
                            <button use:ro={'setCheckGlobalGitignore'} class="seg-btn" aria-pressed={checkGitignorePref} on:click={() => { if (!checkGitignorePref) setCheckGitignorePref(true); }}>{$t('common.on')}</button>
                          </div>
                        </PrefOption>
                      {:else if opt.id === 'terminals'}
                        <PrefOption option={opt}>
                          <!-- Terminal profiles belong to this computer: a session
                               that shows a remote host does not edit them (#598). -->
                          <button use:remoteOff={terminalsOff($capabilities)} class="act-btn" on:click={openTerminals}>{$t('settings.manager')}</button>
                        </PrefOption>
                      {:else if opt.id === 'aiTools'}
                        <PrefOption option={opt}>
                          <!-- The AI tool list belongs to this computer: a session
                               that shows a remote host does not edit it (#610). -->
                          <button use:remoteOff={aiToolsOff($capabilities)} class="act-btn" on:click={openAITools}>{$t('settings.manager')}</button>
                        </PrefOption>
                      {:else if opt.id === 'systemCheck'}
                        <PrefOption option={opt}>
                          <button class="act-btn" on:click={openSystemCheck}>{$t('settings.run')}</button>
                          {#if doctorSummary}<span class="pref-note">{doctorSummary}</span>{/if}
                        </PrefOption>
                      {:else if opt.id === 'version'}
                        <PrefOption option={opt}>
                          <code class="pref-value">{appVersion}</code>
                        </PrefOption>
                      {:else if opt.id === 'author'}
                        <PrefOption option={opt}>
                          <span class="pref-value-text" translate="no">Luis Palacios Derqui &mdash; <a href="https://github.com/LuisPalacios/gitbox" on:click|preventDefault={() => openExternal('https://github.com/LuisPalacios/gitbox')}>github.com/LuisPalacios/gitbox</a></span>
                        </PrefOption>
                      {/if}
                    {/each}
                  </div>
                {/if}
              {/each}
            </section>
          {/if}
        {/each}
        {#if shown.size === 0}
          <p class="prefs-empty" role="status">{$t('prefs.noMatch', { query })}</p>
        {/if}
      {/if}
    </div>
  </div>
</div>

<style>
  .prefs { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .prefs-head {
    display: flex; align-items: center; gap: 12px; flex-wrap: wrap;
    padding: 4px 24px 12px; border-bottom: 1px solid var(--border);
  }
  .prefs-back {
    padding: 4px 10px; font: inherit; font-size: 12px; border-radius: 6px; cursor: pointer;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-primary);
  }
  .prefs-back:hover { background: var(--bg-hover); }
  .prefs-title { margin: 0; font-size: 15px; font-weight: 700; color: var(--text-primary); }
  .prefs-search {
    margin-left: auto; width: 240px; max-width: 100%; padding: 5px 10px; font: inherit; font-size: 12px;
    border: 1px solid var(--border-hover); border-radius: 6px; background: var(--bg-base); color: var(--text-primary);
    user-select: text; -webkit-user-select: text;
  }
  .prefs-search:focus { outline: 1px solid var(--text-muted); }
  /* A remote session's header (#618) takes the solid shade of its tint,
     like the band above it, the selected tab and the alias badge (#331):
     the --tint-* colors App.svelte sets on <html>, whose text reads at
     4.5:1. Until the tint arrives the header keeps the neutral look and
     only the title names the host. */
  :global(html[data-remote-tint]) .prefs-head.remote {
    padding-top: 10px; background: var(--tint-chip-bg); border-bottom-color: var(--tint-chip-bg);
  }
  :global(html[data-remote-tint]) .prefs-head.remote .prefs-title { color: var(--tint-chip-fg); }
  :global(html[data-remote-tint]) .prefs-head.remote .prefs-back { color: var(--tint-chip-fg); border-color: var(--tint-chip-fg2); }
  :global(html[data-remote-tint]) .prefs-head.remote .prefs-back:hover { background: var(--tint-chip-hover); }
  :global(html[data-remote-tint]) .prefs-head.remote .prefs-search { border-color: var(--tint-chip-bg); }
  :global(html[data-remote-tint]) .prefs-head.remote .prefs-search:focus { outline-color: var(--tint-chip-fg); }
  .prefs-body { flex: 1; min-height: 0; display: flex; }
  .prefs-index {
    width: 180px; flex-shrink: 0; overflow-y: auto; padding: 12px 8px 12px 16px;
    border-right: 1px solid var(--border);
  }
  .prefs-index ul { list-style: none; margin: 0; padding: 0; }
  .index-section { margin-bottom: 10px; }
  .index-section > ul { margin-top: 2px; }
  .index-section-btn, .index-group-btn {
    display: block; width: 100%; text-align: left; border: none; background: none; cursor: pointer;
    font: inherit; border-radius: 5px; color: var(--text-secondary);
  }
  .index-section-btn { padding: 4px 8px; font-size: 11px; font-weight: 700; letter-spacing: 0.05em; text-transform: uppercase; color: var(--text-muted); }
  .index-group-btn { padding: 4px 8px 4px 16px; font-size: 12px; }
  .index-section-btn:hover, .index-group-btn:hover { background: var(--bg-hover); color: var(--text-primary); }
  .index-current { background: var(--bg-hover); color: var(--text-primary); font-weight: 600; }
  .index-dim { opacity: 0.45; }
  .prefs-main { flex: 1; min-width: 0; overflow-y: auto; padding: 8px 24px 24px; }
  .prefs-section { margin-bottom: 18px; max-width: 900px; }
  .prefs-section-title { margin: 10px 0 4px; font-size: 15px; font-weight: 700; color: var(--text-primary); }
  .prefs-group { margin: 8px 0 4px; padding: 2px 14px; border: 1px solid var(--border); border-radius: 8px; background: var(--bg-card); scroll-margin-top: 8px; }
  .prefs-group-title { margin: 10px 0 2px; font-size: 11px; font-weight: 700; letter-spacing: 0.05em; text-transform: uppercase; color: var(--text-muted); }
  .prefs-crumbs { display: flex; align-items: center; gap: 6px; padding: 8px 0 10px; font-size: 12px; color: var(--text-muted); }
  .crumb { padding: 0; border: none; background: none; font: inherit; color: var(--text-secondary); cursor: pointer; text-decoration: underline; }
  .prefs-empty { margin: 24px 0; font-size: 12px; color: var(--text-muted); }
  .seg { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; }
  .seg-btn {
    padding: 3px 10px; font: inherit; font-size: 12px; border: 1px solid var(--border);
    background: transparent; color: var(--text-secondary); border-radius: 5px; cursor: pointer; transition: all 0.12s;
  }
  .seg-btn:hover:enabled { background: var(--bg-hover); color: var(--text-primary); }
  .seg-btn[aria-pressed="true"] { background: var(--bg-hover); color: var(--text-primary); border-color: var(--text-muted); font-weight: 600; }
  .seg-btn:disabled { opacity: 0.5; cursor: default; }
  .act-btn {
    padding: 3px 12px; font: inherit; font-size: 12px; font-weight: 500; white-space: nowrap; flex-shrink: 0;
    background: rgba(var(--state-accent-rgb), 0.10); border: 1px solid rgba(var(--state-accent-rgb), 0.28);
    color: var(--text-primary); border-radius: 5px; cursor: pointer; transition: background 0.12s, border-color 0.12s;
  }
  .act-btn:hover:enabled { background: rgba(var(--state-accent-rgb), 0.18); border-color: rgba(var(--state-accent-rgb), 0.44); }
  .act-btn:disabled { opacity: 0.7; cursor: progress; }
  .pref-value { font: 12px ui-monospace, Menlo, Consolas, monospace; color: var(--text-secondary); min-width: 0; overflow-wrap: anywhere; }
  .pref-value-text { font-size: 12px; color: var(--text-secondary); }
  .pref-note { font-size: 11px; color: var(--text-muted); font-style: italic; }
  @container content (max-width: 620px) {
    .prefs-index { display: none; }
    .prefs-head, .prefs-main { padding-left: 12px; padding-right: 12px; }
  }
</style>
