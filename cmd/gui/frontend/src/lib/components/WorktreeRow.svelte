<script lang="ts">
  // One linked worktree under its clone (#521): its folder, branch and
  // local changes, with the clone's launchers opening in its folder as the
  // clone's account. A worktree whose folder is gone shows its path only.
  import { fade } from 'svelte/transition';
  import { bridge } from '../bridge';
  import { launchWithGitHubCLICheck } from '../ghcheck';
  import { pushNotice, errorText } from '../notices';
  import { copyPath } from '../copypath';
  import { remoteHost, themeStore } from '../stores';
  import { statusColor } from '../status';
  import { t } from '../i18n';
  import { remoteOff } from '../ro';
  import { editorOff } from '../remotehost';
  import { quickAITool } from '../aitools';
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
  // The hover help holds what a narrow list hides: the folder, the branch
  // and the state in words.
  $: branchWord = w.detached ? $t('worktree.detached') : w.branch || '';
  $: stateWord = row.state === 'changes' ? $t('worktree.changes') : row.state === 'unknown' ? $t('worktree.unknown') : $t('worktree.clean');
  $: tip = row.state === 'missing' ? $t('worktree.missingTip') : [$t('worktree.tip', { path: w.path }), branchWord, w.locked ? $t('worktree.locked') : '', stateWord].filter(Boolean).join(' · ');
  // A coding agent's worktree (#597) always steps back, as a calm row does.
  $: calm = (fadeHealthy && row.state === 'clean') || !!row.agent;
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: quickHarness = quickAITool(configAIHarnesses);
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

<div class="worktree-row" class:missing={row.state === 'missing'} class:calm class:agent={!!row.agent}
  class:menu-open={actionMenuRepo === menuKey} style="--depth: {depth}" title={tip}>
  <span class="glyph" aria-hidden="true">⎇</span>
  <!-- The folder sits under the name, from ~ inside the home folder, so it
       never takes room from the row and stays at every width. A coding
       agent's worktree (#601) carries a small AI pill after its name. -->
  <span class="names">
    <span class="name-line">
      <span class="name">{row.name}</span>
      {#if row.agent}<span class="ai-pill" title={$t('worktree.agentTip', { name: row.agent })}>{$t('worktree.agentPill')}</span>{/if}
    </span>
    <span class="path" translate="no">{w.shortPath || w.path}</span>
  </span>
  {#if w.detached}
    <span class="branch-badge detached"><span class="long">{$t('worktree.detached')}</span><span class="short" translate="no">HEAD</span></span>
  {:else if w.branch}
    <span class="branch-badge" translate="no">{w.branch}</span>
  {/if}
  {#if w.locked}<span class="tag" title={$t('worktree.lockedTip')}>{$t('worktree.locked')}</span>{/if}
  {#if row.state === 'missing'}
    <span class="words gone" style="color: {sc('error')}">{$t('worktree.missing')}</span>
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
              onCopyPath={w.path ? () => { closeActionMenu(); void copyPath(w.path); } : null}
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
    position: relative; display: flex; align-items: center; gap: 8px; min-height: 34px;
    padding: 2px 6px 2px calc(6px + var(--depth) * var(--indent)); border-radius: 6px; cursor: default;
  }
  .worktree-row:hover { background: var(--bg-row-hover); }
  .worktree-row::before {
    content: ''; position: absolute; left: 14px; top: 0; bottom: 0;
    border-left: 2px solid var(--border); opacity: 0.6;
  }
  .glyph { flex: none; width: 18px; text-align: center; font-size: 13px; color: var(--text-muted); }
  /* The name takes the room left, as a clone's does; the path under it
     adds no width (width 0, stretched to the column) and ends in an
     ellipsis when the name's column is narrower. */
  .names { flex: 1 1 0; min-width: 3rem; display: flex; flex-direction: column; justify-content: center; line-height: 1.3; }
  .name-line { display: flex; align-items: center; gap: 5px; min-width: 0; }
  .name { flex: 0 1 auto; min-width: 0; font-size: 12.5px; color: var(--text-repo); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* A coding agent's worktree (#601) takes a quiet brown that no state
     uses, and a light pill that says AI; its hover help names the agent. */
  .worktree-row.agent .name, .worktree-row.agent .glyph { color: var(--agent-tone); }
  .ai-pill {
    flex: none; padding: 0 5px; border-radius: 7px; cursor: help;
    background: rgba(var(--agent-tone-rgb), 0.16); color: var(--agent-tone);
    font-size: 9px; font-weight: 700; letter-spacing: 0.04em; line-height: 14px;
  }
  .path { width: 0; min-width: 100%; font-size: 10.5px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .missing .name { color: var(--text-muted); text-decoration: line-through; }
  .branch-badge { font-size: 10px; padding: 1px 5px; border-radius: 3px; background: var(--bg-hover); color: var(--text-muted); white-space: nowrap; flex: none; }
  .branch-badge.detached { color: var(--state-danger); }
  .branch-badge .short { display: none; }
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
  /* Same fade as a calm clone row, so the launchers look alike, and lifted
     the same way while the row's ⋯ menu is open (#600). */
  .worktree-row.calm > :not(.names) { opacity: 0.75; }
  .worktree-row.calm:hover > *, .worktree-row.calm:focus-within > *, .worktree-row.calm.menu-open > * { opacity: 1; }
  @container content (max-width: 620px) {
    .worktree-row { gap: 4px; --indent: 12px; }
    /* As in a clone row: the words give way before the launchers, and a
       calm worktree drops its "no local changes". */
    .branch-badge, .tag, .words { min-width: 0; flex-shrink: 1; overflow: hidden; text-overflow: ellipsis; }
    .worktree-row.calm .words.muted { display: none; }
  }
  /* A worktree follows the clone rows' stages (#569, lib/compact.ts), step
     for step, and its hover help keeps what each step hides. The path
     stays on its own line. Stage 1: the launchers tighten. Stage 2: the
     state's words go and the counts (✎ ? ⚡) stay. Stage 3: the branch
     goes, as the clone's segment drops its own; a detached HEAD keeps a
     short mark. At the squeeze (stage 5) the gaps close, the icon buttons
     narrow to 24px and the indent tightens, so both rows stay in line. */
  :global(.compact-rows.c1) .launch-group { gap: 1px; }
  :global(.compact-rows.c2) .words:not(.gone) { display: none; }
  :global(.compact-rows.c3) .branch-badge:not(.detached) { display: none; }
  :global(.compact-rows.c3) .branch-badge .long { display: none; }
  :global(.compact-rows.c3) .branch-badge .short { display: inline; }
  :global(.compact-rows.c3) .tag { display: none; }
  :global(.compact-rows.c5) .worktree-row { gap: 3px; --indent: 8px; padding-right: 3px; }
  :global(.compact-rows.c5) .launch-group { gap: 0; }
  :global(.compact-rows.c5) .launch-group .icon-btn, :global(.compact-rows.c5) .fetch-slot { width: 24px; }
</style>
