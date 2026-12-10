<script lang="ts">
  // LauncherMenu — the shared ⋯ menu of repo rows and account headers. A flat
  // list in sections, no submenus (issue #138). Handlers come in as props, so
  // the menu stays dumb and has no bridge dependency.
  //
  //   Open               web page (browserLabel) and folder (revealLabel)
  //   Open with          every AI harness, editor and terminal profile (the
  //                      default profile and the Preferred ones), each with
  //                      its logo; the one the row's launch button uses is
  //                      tagged "default"
  //   Maintenance        repo menu: sweep, container toggle,
  //                      re-scan (shown when their handlers are passed)
  //   Account            account menu: Find, New and extraItems
  //   Stop showing this project / Delete clone folder

  import { onMount } from 'svelte';
  import type { EditorInfo, AIHarnessInfo, TerminalProfileInfo } from './types';
  import BrandIcon, { terminalLogo, harnessLogo, editorLogo } from './BrandIcon.svelte';
  import UIIcon from './UIIcon.svelte';
  import { t } from './i18n';
  import { ro, remoteOff } from './ro';
  import type { CallName } from './bridge';
  import { remoteHost } from './stores';
  import { editorOff, unavailableOff } from './remotehost';

  export let kind: 'repo' | 'account' = 'repo';
  export let editors: EditorInfo[] = [];
  // profiles is the v2.1 Profile list; the menu's terminal section reads
  // from it.
  export let profiles: TerminalProfileInfo[] = [];
  export let aiHarnesses: AIHarnessInfo[] = [];
  // revealLabel is the OS-aware string for the folder action: "Reveal in
  // Explorer" on Windows, "Reveal in Finder" on macOS, "Reveal in files"
  // on Linux. Falls back to a generic phrasing so missing wiring still
  // renders something coherent.
  export let revealLabel: string = '';
  $: revealText = revealLabel || $t('launcher.revealDefault');

  // onOpenBrowser is absent on a linked worktree's menu (#521), which has
  // no provider page of its own; the item then does not show.
  export let onOpenBrowser: (() => void) | null = null;
  export let onOpenFolder: (() => void) | null;
  // onCopyPath copies the folder's full path (#580); shown only when
  // provided, which the rows do while the folder is on disk.
  export let onCopyPath: (() => void) | null = null;
  export let onOpenApp: (command: string) => void;
  // onOpenProfile is the v2.1 launch handler — receives the Profile id and
  // routes through bridge.openProfile / bridge.openAccountProfile in the
  // App.svelte glue.
  export let onOpenProfile: (profileID: string) => void = () => {};
  export let onOpenAIHarness: (harness: AIHarnessInfo) => void;
  export let onSweep: (() => void) | null = null;
  // onToggleContainer marks/unmarks a repo as a multi-repo container. Shown
  // only on the repo kebab when provided; isContainer drives the label.
  export let onToggleContainer: (() => void) | null = null;
  export let isContainer: boolean = false;
  // onRescanContainer re-runs the nested-clone scan for a container repo. Shown
  // only when the repo is already a container.
  export let onRescanContainer: (() => void) | null = null;
  // onChooseWorkspace picks which .code-workspace file at a container's root
  // it opens with. Shown only when provided.
  export let onChooseWorkspace: (() => void) | null = null;
  // onTidy moves a clone outside its account's folder into it (#635). Shown
  // only for such a clone.
  export let onTidy: (() => void) | null = null;
  // onFind / onCreate are the account card's Find and New actions (issue
  // #123), repeated on the account kebab so they stay reachable while the
  // cards panel is collapsed. *Enabled gates the click; *DisabledReason is
  // the tooltip.
  export let onFind: (() => void) | null = null;
  export let findEnabled: boolean = true;
  export let findDisabledReason: string = '';
  export let onCreate: (() => void) | null = null;
  export let createEnabled: boolean = true;
  export let createDisabledReason: string = '';
  export let onDelete: (() => void) | null = null;
  export let onDeleteFolder: (() => void) | null = null;
  // Extra account actions after Find and New (Edit account, Change
  // credential or Reconnect). icon names a UI icon; ro names the bridge
  // calls the action ends in (lib/ro.ts).
  export let extraItems: { label: string; icon: string; onClick: () => void; ro: readonly CallName[]; title?: string }[] = [];

  // Root element of the dropdown, used to measure and place it.
  let rootEl: HTMLDivElement | undefined;

  const VIEWPORT_PADDING = 8;
  const TRIGGER_GAP = 4;

  // The menu is position: fixed and placed in viewport coordinates, so the
  // scrolling repo list (overflow-y: auto) can't clip it. It anchors to the
  // .action-menu-container that holds its ⋯ button.
  function positionMenu(el: HTMLElement | undefined) {
    if (!el) return;
    const trigger = el.parentElement?.closest('.action-menu-container');
    if (!trigger) return;
    // Reset the size cap so measurement reflects the menu's natural height.
    el.style.maxHeight = '';
    el.style.overflowY = '';

    const r = trigger.getBoundingClientRect();
    const vh = window.innerHeight;
    const vw = window.innerWidth;
    const w = el.offsetWidth;
    const h = el.offsetHeight;

    // Horizontal: right edge on the trigger's right edge. Repo rows share a
    // column of ⋯ buttons, so the repo menu slides off that column (right
    // edge on the trigger's left edge) and a neighbouring ⋯ stays clickable.
    // Clamp inside the viewport either way.
    const anchorRight = kind === 'repo' ? r.left : r.right;
    const left = Math.max(VIEWPORT_PADDING, Math.min(anchorRight - w, vw - VIEWPORT_PADDING - w));

    // Vertical: below the trigger when it fits, else above it, else slid up
    // just enough to fit. If even the viewport is too short, cap the height
    // and scroll inside.
    const below = r.bottom + TRIGGER_GAP;
    const above = r.top - TRIGGER_GAP - h;
    let top: number;
    if (below + h <= vh - VIEWPORT_PADDING) {
      top = below;
    } else if (above >= VIEWPORT_PADDING) {
      top = above;
    } else {
      top = Math.max(VIEWPORT_PADDING, vh - VIEWPORT_PADDING - h);
      if (h > vh - 2 * VIEWPORT_PADDING) {
        el.style.maxHeight = `${vh - 2 * VIEWPORT_PADDING}px`;
        el.style.overflowY = 'auto';
      }
    }

    el.style.left = `${Math.round(left)}px`;
    el.style.top = `${Math.round(top)}px`;
  }

  // Re-place the menu every frame while it is open: the list scrolls, the
  // window resizes, and rows re-sort under it when their status changes.
  onMount(() => {
    let frame = 0;
    const follow = () => { positionMenu(rootEl); frame = requestAnimationFrame(follow); };
    follow();
    return () => cancelAnimationFrame(frame);
  });

  // The menu lists the default profile plus the Preferred ones (Settings →
  // Terminals → Manager); hidden profiles stay out.
  $: visibleProfiles = (profiles || []).filter(p => !p.hidden);
  $: defaultProfile = visibleProfiles.find(p => p.default) || visibleProfiles[0] || null;
  $: menuProfiles = visibleProfiles.filter(p => p === defaultProfile || p.preferred);
  $: hasOpenWith = aiHarnesses.length > 0 || editors.length > 0 || menuProfiles.length > 0;
  $: hasMaintenance = kind === 'repo' && (!!onSweep || !!onToggleContainer || !!onChooseWorkspace || !!onTidy || (isContainer && !!onRescanContainer));
  $: hasAccountActions = kind === 'account' && (!!onFind || !!onCreate || extraItems.length > 0);

  // Browser action label is kind-aware: repo kebab navigates to the repo
  // page on the provider; account kebab navigates to the account profile.
  $: browserLabel = kind === 'account' ? $t('launcher.navigateAccount') : $t('launcher.navigateRepo');
</script>

<div class="action-dropdown launcher-menu" role="menu" bind:this={rootEl}>
  {#if onOpenBrowser || onOpenFolder || onCopyPath}<div class="lm-sec">{$t('menu.open')}</div>{/if}
  {#if onOpenBrowser}
    <button class="action-item" role="menuitem" on:click|stopPropagation={onOpenBrowser} title={browserLabel}>
      <span class="lm-icon"><UIIcon name="external" /></span> {browserLabel}
    </button>
  {/if}
  {#if onOpenFolder}
    <button use:remoteOff={unavailableOff($remoteHost)} class="action-item" role="menuitem" on:click|stopPropagation={onOpenFolder} title={revealText}>
      <span class="lm-icon"><UIIcon name="folder" /></span> {revealText}
    </button>
  {/if}
  {#if onCopyPath}
    <button class="action-item" role="menuitem" on:click|stopPropagation={onCopyPath} title={$t('launcher.copyPathTip')}>
      <span class="lm-icon"><UIIcon name="copy" /></span> {$t('launcher.copyPath')}
    </button>
  {/if}

  {#if hasOpenWith}
    <div class="lm-sec">{$t('menu.openWith')}</div>
    {#each aiHarnesses as harness, i}
      <button class="action-item" role="menuitem" on:click|stopPropagation={() => onOpenAIHarness(harness)} title={harness.name}>
        <span class="lm-icon lm-icon-brand"><BrandIcon name={harnessLogo(harness)} /></span> {harness.name}
        {#if i === 0}<span class="lm-tag">{$t('menu.default')}</span>{/if}
      </button>
    {/each}
    {#each editors as editor, i}
      <button use:remoteOff={editorOff(editor.command, $remoteHost)} class="action-item" role="menuitem" on:click|stopPropagation={() => onOpenApp(editor.command)} title={editor.name}>
        <span class="lm-icon lm-icon-brand"><BrandIcon name={editorLogo(editor)} /></span> {editor.name}
        {#if i === 0}<span class="lm-tag">{$t('menu.default')}</span>{/if}
      </button>
    {/each}
    {#each menuProfiles as profile}
      <button class="action-item" role="menuitem" on:click|stopPropagation={() => onOpenProfile(profile.id)} title={profile.name}>
        <span class="lm-icon lm-icon-brand"><BrandIcon name={terminalLogo(profile.terminal, profile.shell)} /></span> {profile.name}
        {#if profile === defaultProfile}<span class="lm-tag">{$t('menu.default')}</span>{/if}
      </button>
    {/each}
  {/if}

  {#if hasMaintenance}
    <div class="lm-sec">{$t('menu.maintenance')}</div>
    {#if onSweep}
      <button class="action-item" role="menuitem" on:click|stopPropagation={onSweep}>
        <span class="lm-icon"><UIIcon name="sweep" /></span> {$t('launcher.sweep')}
      </button>
    {/if}
    {#if onToggleContainer}
      <button use:ro={'setRepoContainer'} class="action-item" role="menuitem" on:click|stopPropagation={onToggleContainer}
        title={$t('launcher.containerTip')}>
        <span class="lm-icon"><UIIcon name="container" /></span>
        {isContainer ? $t('launcher.unmarkContainer') : $t('launcher.markContainer')}
      </button>
    {/if}
    {#if onChooseWorkspace}
      <button use:ro={'setRepoWorkspace'} class="action-item" role="menuitem" on:click|stopPropagation={onChooseWorkspace}
        title={$t('launcher.chooseWorkspaceTip')}>
        <span class="lm-icon"><UIIcon name="workspace" /></span> {$t('launcher.chooseWorkspace')}
      </button>
    {/if}
    {#if onTidy}
      <button use:ro={'tidyClones'} class="action-item" role="menuitem" data-tidy-menu on:click|stopPropagation={onTidy}
        title={$t('tidy.menuTip')}>
        <span class="lm-icon"><UIIcon name="folder" /></span> {$t('tidy.menu')}
      </button>
    {/if}
    {#if isContainer && onRescanContainer}
      <button use:ro={'reconcile'} class="action-item" role="menuitem" on:click|stopPropagation={onRescanContainer}
        title={$t('launcher.rescanTip')}>
        <span class="lm-icon"><UIIcon name="fetch" /></span> {$t('launcher.rescan')}
      </button>
    {/if}
  {/if}

  {#if hasAccountActions}
    <div class="lm-sec">{$t('menu.account')}</div>
    {#if onFind}
      <button class="action-item" class:lm-disabled={!findEnabled} role="menuitem" disabled={!findEnabled}
        on:click|stopPropagation={onFind}
        title={findEnabled ? $t('launcher.findTip') : findDisabledReason}>
        <span class="lm-icon"><UIIcon name="search" /></span> {$t('account.findProjects')}…
      </button>
    {/if}
    {#if onCreate}
      <button use:ro={'createNewRepo'} class="action-item" class:lm-disabled={!createEnabled} role="menuitem" disabled={!createEnabled}
        on:click|stopPropagation={onCreate}
        title={createEnabled ? $t('launcher.createTip') : createDisabledReason}>
        <span class="lm-icon"><UIIcon name="plus" /></span> {$t('account.createRepo')}…
      </button>
    {/if}
    {#each extraItems as item}
      <button use:ro={item.ro} class="action-item" role="menuitem" on:click|stopPropagation={item.onClick} title={item.title || item.label}>
        <span class="lm-icon"><UIIcon name={item.icon} /></span> {item.label}
      </button>
    {/each}
  {/if}

  {#if kind === 'repo' && onDelete}
    <hr class="lm-sep" />
    <button use:ro={'stopTrackingRepo'} class="action-item" role="menuitem" on:click|stopPropagation={onDelete}>
      <span class="lm-icon"><UIIcon name="x" /></span> {$t('deleteClone.stop')}
    </button>
    {#if onDeleteFolder}
      <button use:ro={'deleteRepoFolder'} class="action-item lm-danger" role="menuitem" on:click|stopPropagation={onDeleteFolder}>
        <span class="lm-icon"><UIIcon name="trash" /></span> {$t('menu.delete')}
      </button>
    {/if}
  {/if}
</div>

<style>
  /* The menu is fixed so scrolling ancestors can't clip it.
     positionMenu() sets top/left in viewport coordinates. */
  .action-dropdown {
    position: fixed;
    top: 0;
    left: 0;
    min-width: 240px;
    max-width: 340px;
    padding: 5px;
    background: var(--bg-card);
    border: 1px solid var(--border-hover);
    border-radius: 9px;
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.25);
    z-index: 100;
    display: flex;
    flex-direction: column;
    /* Safety net: on very small viewports, scroll inside the menu instead
       of clipping below the fold. */
    max-height: calc(100vh - 16px);
    overflow-y: auto;
  }

  .lm-sec {
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--text-muted);
    padding: 7px 9px 3px;
  }

  .action-item {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    padding: 6px 9px;
    border: none;
    border-radius: 6px;
    background: transparent;
    color: var(--text-secondary);
    text-align: left;
    font-size: 12px;
    cursor: pointer;
    transition: background 0.1s;
    white-space: nowrap;
  }

  .action-item:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .lm-sep {
    border: 0;
    border-top: 1px solid var(--border);
    margin: 4px 2px;
  }

  .lm-icon {
    width: var(--icon);
    height: var(--icon);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-muted);
    flex: 0 0 auto;
  }

  /* Brand logos: the dark-theme single-colour version follows the item's
     text colour, hover included. */
  .lm-icon-brand {
    color: inherit;
  }

  /* The launcher the row's own button uses. */
  .lm-tag {
    margin-left: auto;
    padding-left: 12px;
    font-size: 10px;
    color: var(--text-muted);
  }

  .lm-danger,
  .lm-danger .lm-icon,
  .lm-danger:hover {
    color: var(--alert);
  }

  .lm-disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .lm-disabled:hover {
    background: transparent;
  }
</style>
