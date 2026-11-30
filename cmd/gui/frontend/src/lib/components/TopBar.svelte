<script lang="ts">
  // The logo bar (#474): the sidebar button, logo, the host switcher (#330)
  // outside tabs view, the action buttons and the gear, which opens the
  // Preferences page in place of the clones (#475). Every
  // session shares its place at the top of the window; the session tabs
  // sit below it. bare keeps only the logo and the title, over the screens
  // without a dashboard. The status counts live in the footer.
  import { onMount } from 'svelte';
  import { accounts, summary } from '../stores';
  import { t } from '../i18n';
  import UIIcon from '../UIIcon.svelte';
  import Logo from '../Logo.svelte';
  import { ro } from '../ro';
  import { sessionTabs } from '../session/tabs';
  import type { RemoteState } from '../bridge';

  /** Only the logo and the title: onboarding, a config error, the connection card. */
  export let bare = false;
  /** A remote session after a disconnect (#240): the actions stay off under the banner. */
  export let dimmed = false;
  export let syncing = false;
  export let fetchingAll = false;
  // A cold start is checking the status again (#360): the rows may still
  // show the last launch's.
  export let refreshing = false;
  export let themeChoice: 'system' | 'light' | 'dark' = 'system';
  export let deleteMode = false;
  export let showSettings = false;
  export let pullPlanBusy = false;
  export let syncAll: () => Promise<void> = async () => {};
  export let runFetchAll: () => Promise<void> = async () => {};
  export let cycleTheme: () => void = () => {};
  // The sidebar button: folds the sidebar to its rail and back (⌘B / Ctrl+B).
  export let rail = false;
  export let sidebarShortcut = '';
  export let toggleSidebar: () => void = () => {};
  // remote is the state of a remote window's connection (#240); null in a
  // local window.
  export let remote: RemoteState | null = null;
  // The host switcher (#330) shows outside tabs view: in pill view, where
  // it is the pill (#390), and in a window without tabs. In tabs view the
  // tabs and their + menu take its place (#474). It loads in a chunk of
  // its own, so the main bundle does not carry it or the connection log.
  const tabsContext = sessionTabs();
  $: pillStore = $tabsContext?.pill;
  $: tabbed = !!$tabsContext && !$pillStore;
  let HostSwitcher: typeof import('./HostSwitcher.svelte').default | null = null;
  // In pill view the bare bar over the connection card has no switcher:
  // this drawer shows a log request Go made for the host while it is not
  // connected (#461). Once connected, the switcher's own drawer takes it.
  let CardLog: typeof import('./SessionLogDrawer.svelte').default | null = null;
  $: cardLog = bare && !!$pillStore && !!remote && remote.state !== 'connected';
  onMount(() => {
    import('./HostSwitcher.svelte').then((m) => (HostSwitcher = m.default)).catch((e) => console.error(e));
    import('./SessionLogDrawer.svelte').then((m) => (CardLog = m.default)).catch((e) => console.error(e));
  });

  $: sideTip = $t(rail ? 'nav.expand' : 'nav.collapse', { key: sidebarShortcut });
</script>

<header class="topbar" class:bare class:dimmed>
  <!-- The logo is the sidebar button. -->
  <div class="brand">
    {#if bare}
      <span class="logo-btn"><Logo class="logo-svg" /></span>
    {:else}
      <button class="logo-btn" on:click={toggleSidebar} aria-expanded={!rail} aria-label={sideTip} title={sideTip}><Logo class="logo-svg" /></button>
    {/if}
    <span class="title" translate="no">GitBox</span>
    {#if HostSwitcher && !bare && !tabbed}<svelte:component this={HostSwitcher} state={remote} />{/if}
    {#if CardLog && cardLog}<svelte:component this={CardLog} remote />{/if}
  </div>
  {#if !bare}
  <div class="topbar-actions">
    {#if refreshing}
      <span class="refreshing" role="status" title={$t('top.refreshingTip')}>{$t('top.refreshing')}</span>
    {/if}
    <button class="icon-btn" use:ro={'pullAll'} on:click={syncAll}
      disabled={syncing || pullPlanBusy || ($summary.update === 0 && $summary.online === 0)}
      title={syncing ? $t('top.pulling') : $t('top.pullAll')}>
      <span class="icon-spin" class:spinning={syncing}><UIIcon name="pull" /></span>
    </button>
    <button class="icon-btn" on:click={runFetchAll} disabled={fetchingAll}
      title={fetchingAll ? $t('top.fetching') : $t('top.fetchAll')}>
      <span class="icon-spin" class:spinning={fetchingAll}><UIIcon name="fetch" /></span>
    </button>
    <button class="icon-btn" use:ro={['stopTrackingRepo']} class:delete-active={deleteMode} on:click={() => deleteMode = !deleteMode} disabled={Object.keys($accounts).length === 0} title={deleteMode ? $t('top.exitDeleteMode') : $t('top.deleteMode')}><UIIcon name="trash" /></button>
    <button class="icon-btn" on:click={cycleTheme} title={$t('top.themeTip', { name: $t(`theme.${themeChoice}`) })}><UIIcon name={themeChoice === 'light' || themeChoice === 'dark' ? `theme-${themeChoice}` : 'theme-system'} /></button>
    <button class="icon-btn" on:click={() => showSettings = !showSettings} title={$t('top.settings')} aria-label={$t('top.settings')} aria-pressed={showSettings} class:active-gear={showSettings}><UIIcon name="gear" /></button>
  </div>
  {/if}
</header>

<style>
  /* The 38px logo button is centred on the 52px sidebar rail (7px + 19px),
     and the bar is as tall as the macOS title bar it replaces (#474). */
  .topbar {
    display: flex; align-items: center; gap: 16px; height: var(--logo-h, 52px); box-sizing: border-box;
    padding: 0 24px 0 16px;
  }
  /* A remote session after a disconnect (#240): the bar stays, inert. */
  .topbar.dimmed { opacity: 0.45; pointer-events: none; filter: grayscale(0.6); transition: opacity 0.2s; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .brand { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .logo-btn {
    flex: none; width: 38px; height: 38px; padding: 0; border: none; border-radius: 8px; background: none;
    display: inline-flex; align-items: center; justify-content: center; cursor: pointer; transition: background 0.12s;
  }
  span.logo-btn { cursor: default; }
  button.logo-btn:hover { background: var(--bg-hover); }
  .logo-btn:focus-visible { outline: 1px solid var(--border-hover); outline-offset: 1px; }
  .brand :global(.logo-svg) { width: 32px; height: 32px; }
  .title { font-size: 20px; font-weight: 700; letter-spacing: -0.3px; }
  .topbar-actions { display: flex; align-items: center; gap: 6px; margin-left: auto; }
  .icon-spin { display: inline-flex; align-items: center; }
  /* The cold-start mark (#360): a quiet pulse in the spinner's colour. */
  .refreshing {
    margin-right: 4px; font-size: 11px; font-weight: 600; color: var(--spin-color);
    animation: refresh-pulse 1.6s ease-in-out infinite; white-space: nowrap;
  }
  @keyframes refresh-pulse { 50% { opacity: 0.45; } }
  @media (prefers-reduced-motion: reduce) { .refreshing { animation: none; } }
  .spinning { animation: spin 0.8s linear infinite; color: var(--spin-color) !important; stroke: var(--spin-color); stroke-width: 2.5; font-weight: 900; }
  .active-gear { color: var(--text-primary) !important; }
  /* ── Delete mode ── */
  .delete-active { color: var(--alert) !important; }
</style>
