<script lang="ts">
  // One linked worktree under its clone (#521): its folder, branch and
  // local changes, with the clone's launchers opening in its folder as the
  // clone's account. A worktree whose folder is gone shows its path only.
  import { fade } from 'svelte/transition';
  import { bridge } from '../bridge';
  import { launchWithGitHubCLICheck } from '../ghcheck';
  import { pushNotice, errorText } from '../notices';
  import { remoteHost, themeStore } from '../stores';
  import { statusColor } from '../status';
  import { t } from '../i18n';
  import { remoteOff } from '../ro';
  import { editorOff } from '../remotehost';
  import LauncherMenu from '../LauncherMenu.svelte';
  import BrandIcon, { terminalLogo, harnessLogo, editorLogo } from '../BrandIcon.svelte';
  import UIIcon from '../UIIcon.svelte';
  import type { WorktreeRow } from '../repo-tree';
  import type { AIHarnessInfo, EditorInfo, TerminalProfileInfo } from '../types';

  export let row: WorktreeRow;
  export let depth: number;
  // The parent clone's account: its harness profile and the gh check.
  export let accountKey: string;
  // The ⋯ menu's key, unique among the list's rows.
  export let menuKey: string;
  export let deleteMode = false;
  export let revealLabel: string;
  export let configEditors: EditorInfo[];
  export let configProfiles: TerminalProfileInfo[];
  export let configAIHarnesses: AIHarnessInfo[];
  export let actionMenuRepo: string | null;
  export let toggleActionMenu: (key: string) => void;
  export let closeActionMenu: () => void;
  // Fade a clean worktree as RepoRow fades a calm clone (#544).
  export let fadeHealthy = false;

  $: w = row.worktree;
  $: calm = fadeHealthy && row.state === 'clean';
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: quickHarness = configAIHarnesses[0] || null;
  $: quickEditor = configEditors[0] || null;
  $: quickProfile = (() => {
    const visible = configProfiles.filter((p) => !p.hidden);
    return visible.find((p) => p.default) || visible[0] || null;
  })();

  async function openFolder() {
    closeActionMenu();
    try { await bridge.openInExplorer(w.path); }
    catch (e) { pushNotice('error', revealLabel, [errorText(e)]); }
  }

  async function openApp(command: string) {
    closeActionMenu();
    try { await bridge.openInApp(w.path, command); }
    catch (e) { pushNotice('error', $t('notice.openEditor'), [errorText(e)]); }
  }

  async function openProfile(profileID: string) {
    closeActionMenu();
    const path = w.path;
    try { await launchWithGitHubCLICheck(accountKey, () => bridge.openProfile(path, profileID)); }
    catch (e) { pushNotice('error', $t('notice.openTerminalFailed'), [errorText(e)]); }
  }

  async function openHarness(harness: AIHarnessInfo) {
    closeActionMenu();
    const path = w.path;
    try { await launchWithGitHubCLICheck(accountKey, () => bridge.openInAIHarness(accountKey, path, harness.command, harness.args || [])); }
    catch (e) { pushNotice('error', $t('notice.openFailed', { name: harness.name }), [errorText(e)]); }
  }
</script>

<div class="worktree-row" class:missing={row.state === 'missing'} class:calm style="--depth: {depth}"
  title={row.state === 'missing' ? $t('worktree.missingTip') : $t('worktree.tip', { path: w.path })}>
  <span class="glyph" aria-hidden="true">⎇</span>
  <span class="name">{row.name}</span>
  <span class="path" translate="no">{w.path}</span>
  {#if w.detached}
    <span class="branch-badge detached">{$t('worktree.detached')}</span>
  {:else if w.branch}
    <span class="branch-badge" translate="no">{w.branch}</span>
  {/if}
  {#if w.locked}<span class="tag" title={$t('worktree.lockedTip')}>{$t('worktree.locked')}</span>{/if}
  {#if row.state === 'missing'}
    <span class="words" style="color: {sc('error')}">{$t('worktree.missing')}</span>
  {:else if row.state === 'changes'}
    <span class="words" style="color: {sc('dirty')}" title={$t('status.changesTip', { m: w.modified || 0, u: w.untracked || 0 })}>{$t('worktree.changes')}</span>
    {#if w.modified}<span class="sbadge" style="color: {sc('dirty')}">✎{w.modified}</span>{/if}
    {#if w.untracked}<span class="sbadge" style="color: {sc('not cloned')}">?{w.untracked}</span>{/if}
    {#if w.conflicts}<span class="sbadge" style="color: {sc('conflict')}">⚡{w.conflicts}</span>{/if}
  {:else if row.state === 'unknown'}
    <span class="words muted" title={$t('worktree.unknownTip')}>{$t('worktree.unknown')}</span>
  {:else}
    <span class="words muted">{$t('worktree.clean')}</span>
  {/if}
  {#if row.state !== 'missing' && !deleteMode}
    <span class="launch-group">
      {#if quickHarness}
        {@const h = quickHarness}
        <button class="icon-btn btn-launch" title={$t('launcher.openWith', { name: h.name })} aria-label={$t('launcher.openWith', { name: h.name })}
          on:click|stopPropagation={() => openHarness(h)}><BrandIcon name={harnessLogo(h)} /></button>
      {/if}
      {#if quickEditor}
        {@const ed = quickEditor}
        <button use:remoteOff={editorOff(ed.command, $remoteHost)} class="icon-btn btn-launch" title={$t('launcher.openWith', { name: ed.name })} aria-label={$t('launcher.openWith', { name: ed.name })}
          on:click|stopPropagation={() => openApp(ed.command)}><BrandIcon name={editorLogo(ed)} /></button>
      {/if}
      {#if quickProfile}
        {@const pr = quickProfile}
        <button class="icon-btn btn-launch" title={$t('launcher.openWith', { name: pr.name })} aria-label={$t('launcher.openWith', { name: pr.name })}
          on:click|stopPropagation={() => openProfile(pr.id)}><BrandIcon name={terminalLogo(pr.terminal, pr.shell)} /></button>
      {/if}
      <!-- The clone row's refresh column, kept empty so the launchers line up (#544). -->
      <span class="fetch-slot" aria-hidden="true"></span>
      <div class="action-menu-container">
        <button class="icon-btn btn-kebab" on:click|stopPropagation={() => toggleActionMenu(menuKey)} title={$t('worktree.actions')} aria-label={$t('worktree.actions')} aria-haspopup="menu"><UIIcon name="dots" /></button>
        {#if actionMenuRepo === menuKey}
          <div transition:fade={{ duration: 80 }}>
            <LauncherMenu
              kind="repo"
              editors={configEditors}
              profiles={configProfiles}
              aiHarnesses={configAIHarnesses}
              {revealLabel}
              onOpenFolder={openFolder}
              onOpenApp={openApp}
              onOpenProfile={openProfile}
              onOpenAIHarness={openHarness}
            />
          </div>
        {/if}
      </div>
    </span>
  {/if}
</div>

<style>
  /* Same indent and tree guide as RepoRow, so the tree keeps its shape. */
  .worktree-row {
    --indent: 16px; --icon-btn: 28px;
    position: relative; display: flex; align-items: center; gap: 8px; min-height: 30px;
    padding: 2px 6px 2px calc(6px + var(--depth) * var(--indent)); border-radius: 6px; cursor: default;
  }
  .worktree-row:hover { background: var(--bg-row-hover); }
  .worktree-row::before {
    content: ''; position: absolute; left: 14px; top: 0; bottom: 0;
    border-left: 2px solid var(--border); opacity: 0.6;
  }
  .glyph { flex: none; width: 18px; text-align: center; font-size: 13px; color: var(--text-muted); }
  .name { font-size: 12.5px; color: var(--text-repo); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 3rem; }
  .path { flex: 1; min-width: 0; font-size: 11px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .missing .name { color: var(--text-muted); text-decoration: line-through; }
  .branch-badge { font-size: 10px; padding: 1px 5px; border-radius: 3px; background: var(--bg-hover); color: var(--text-dim); white-space: nowrap; flex: none; }
  .branch-badge.detached { color: var(--status-error, #D81E5B); }
  .tag { font-size: 10px; color: var(--text-secondary); border: 1px solid var(--border); border-radius: 4px; padding: 0 5px; white-space: nowrap; flex: none; }
  .words { font-size: 12px; font-weight: 600; white-space: nowrap; flex: none; }
  .words.muted { color: var(--text-muted); font-weight: 500; }
  .sbadge { font-size: 11px; font-weight: 600; white-space: nowrap; flex: none; }
  /* The clone row's launcher group (#569): AI, editor, terminal, the empty
     refresh column and ⋯, evenly spaced. */
  .launch-group { display: inline-flex; align-items: center; gap: 2px; flex-shrink: 0; margin-left: auto; }
  .btn-launch { color: var(--text-secondary); }
  .fetch-slot { flex: none; width: var(--icon-btn); }
  .action-menu-container { position: relative; }
  /* Same fade as a calm clone row, so the launchers look alike. */
  .worktree-row.calm { opacity: 0.75; }
  .worktree-row.calm:hover, .worktree-row.calm:focus-within { opacity: 1; }
  @container content (max-width: 620px) {
    .worktree-row { gap: 4px; --indent: 12px; }
    .path { display: none; }
    .name { flex: 1; }
    /* As in a clone row: the words give way before the launchers, and a
       calm worktree drops its "no local changes". */
    .branch-badge, .tag, .words { min-width: 0; flex-shrink: 1; overflow: hidden; text-overflow: ellipsis; }
    .worktree-row.calm .words.muted { display: none; }
  }
  /* The launchers follow the clone rows' stages (#569, lib/compact.ts):
     tighter at stage 1, and at the squeeze (stage 5) the gaps close, the
     icon buttons narrow to 24px and the indent tightens, so both rows stay
     in line. */
  :global(.compact-rows.c1) .launch-group { gap: 1px; }
  :global(.compact-rows.c5) .worktree-row { gap: 3px; --indent: 8px; padding-right: 3px; }
  :global(.compact-rows.c5) .launch-group { gap: 0; }
  :global(.compact-rows.c5) .launch-group .icon-btn, :global(.compact-rows.c5) .fetch-slot { width: 24px; }
</style>
