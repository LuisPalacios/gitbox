<script module lang="ts">
  import type { CredentialStatus, RepoState, RepoDetailView, EditorInfo, AIHarnessInfo, TerminalProfileInfo } from '../types';

  import type { ErrorActions } from '../explain';
  import type { PRSelection } from '../pr-status';

  // RowProps is what every row shares with its list: App builds it once and
  // each view passes it down unchanged. The detail fields feed RepoTree, the
  // rest RepoRow. Rows never write it back; they call the close callbacks.
  import type { CloneLayout } from '../bridge';

  export interface RowProps {
    deleteMode: boolean;
    folderDeleteFailures: Record<string, string>;
    fetchingRepos: Record<string, boolean>;
    collapsedRepos: Set<string>;
    // Containers ("source/repo") whose root holds several .code-workspace
    // files and no pick yet.
    workspaceChoices: Set<string>;
    revealLabel: string;
    configEditors: EditorInfo[];
    configProfiles: TerminalProfileInfo[];
    configAIHarnesses: AIHarnessInfo[];
    actionMenuRepo: string | null;
    openPRPopover: string | null;
    expandedRepo: string | null;
    repoDetail: RepoDetailView | null;
    detailLoading: boolean;
    // Where an opened clone shows (#547): beside the list, on its own page,
    // or under its row; the opened clone's mini switch changes it.
    cloneLayout: CloneLayout;
    setCloneLayout: (layout: CloneLayout) => void;
    repoActions: (source: string, name: string, state: RepoState, forDetail: boolean, credentialStatus?: string) => ErrorActions;
    credentialStatuses: Record<string, CredentialStatus>;
    fixProofCredential: (account: string) => void;
    activateRepoRow: (sourceKey: string, repoName: string, status: string) => void;
    askDelete: (sourceKey: string, repoKey: string, status: string, removeFolder?: boolean) => void;
    syncRepo: (sourceKey: string, repoKey: string) => void;
    cloneRepo: (sourceKey: string, repoKey: string) => void;
    fetchRepo: (sourceKey: string, repoKey: string) => void;
    toggleActionMenu: (repoKey: string) => void;
    closeActionMenu: () => void;
    togglePRPopover: (selection: PRSelection) => void;
    sweepBranches: (sourceKey: string, repoKey: string) => void;
    toggleContainer: (sourceKey: string, repoName: string) => Promise<void>;
    rescanContainer: () => Promise<void>;
    chooseWorkspace: (sourceKey: string, repoName: string) => Promise<void>;
    findWorkspaceFolder: (path: string) => Promise<void>;
    toggleRepoCollapsed: (repoKey: string, descendants: string[]) => void;
    isContainerRepo: (sourceKey: string, repoName: string) => boolean;
    showAccountView: (accountKey: string) => void;
  }
</script>

<script lang="ts">
  // One clone of the repo list: status shape and name on the left; on the
  // right one block of PR badges, the status segment (or the state's
  // words), Pull or Clone, and the launchers, fetch and ⋯ (#569).
  import { tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { bridge } from '../bridge';
  import { openRepoExternal } from '../external';
  import { launchWithGitHubCLICheck } from '../ghcheck';
  import { pushNotice, errorText } from '../notices';
  import { copyPath } from '../copypath';
  import { repoStates, prSettings, prsByAccount, lookupPRSummary, sources, accounts, workspaceMembers, workspaceUnknown, workspaceDiagnostics, themeStore } from '../stores';
  import { statusColor, rowGlyph } from '../status';
  import { segmentOf, type Segment } from '../segment';
  import { hint, PULL_COMMAND, type HintParam } from '../hint';
  import { derivePresentation, CALM_RANK } from '../presentation';
  import { t } from '../i18n';
  import { ro, remoteOff } from '../ro';
  import { remoteHost } from '../stores';
  import { editorOff } from '../remotehost';
  import { onActivateKey } from '../keyboard';
  import LauncherMenu from '../LauncherMenu.svelte';
  import BrandIcon, { terminalLogo, harnessLogo, editorLogo, providerLogo } from '../BrandIcon.svelte';
  import UIIcon from '../UIIcon.svelte';

  // The row's group, its own source (another account's for a nested clone
  // shown under its container) and its place in the tree.
  export let sourceKey: string;
  export let rowSourceKey: string;
  export let repoName: string;
  export let depth: number;
  export let childCount: number;
  export let descendants: string[];
  // How many of the children are not-yet-cloned workspace folders.
  export let placeholders = 0;
  export let rowAccountKey: string;
  export let repoKey: string;
  export let isContainer: boolean;
  export let state: RepoState;
  export let rowOpensDetail: boolean;
  // The clone shown on its page or beside the list (#547).
  export let open = false;
  // Views without the account groups name the row's account, and a nested
  // clone shown away from its container names that parent.
  export let showAccount = false;
  export let parentLabel = '';
  // Healthy rows fade until hovered, so problems stand out; the view sets
  // it only when some row in it needs me.
  export let fadeHealthy = false;
  // The linked worktrees coding agents created for this clone (#597): the
  // list hides them under a small mark that says how many, and a click on
  // it shows them under the row. Zero hides the mark.
  export let agentWorktrees = 0;
  export let agentWorktreesShown = false;
  export let onToggleAgentWorktrees: () => void = () => {};
  // Shared with the whole list (RowProps; the detail fields go to RepoTree).
  export let deleteMode: boolean;
  export let folderDeleteFailures: Record<string, string> = {};
  export let fetchingRepos: Record<string, boolean>;
  export let collapsedRepos: Set<string>;
  export let workspaceChoices: Set<string>;
  export let revealLabel: string;
  export let configEditors: EditorInfo[];
  export let configProfiles: TerminalProfileInfo[];
  export let configAIHarnesses: AIHarnessInfo[];
  export let actionMenuRepo: string | null;
  export let openPRPopover: string | null;
  export let activateRepoRow: (sourceKey: string, repoName: string, status: string) => void;
  export let askDelete: (sourceKey: string, repoKey: string, status: string, removeFolder?: boolean) => void;
  export let syncRepo: (sourceKey: string, repoKey: string) => void;
  export let cloneRepo: (sourceKey: string, repoKey: string) => void;
  export let fetchRepo: (sourceKey: string, repoKey: string) => void;
  export let toggleActionMenu: (repoKey: string) => void;
  export let closeActionMenu: () => void;
  export let togglePRPopover: (selection: PRSelection) => void;
  export let sweepBranches: (sourceKey: string, repoKey: string) => void;
  export let toggleContainer: (sourceKey: string, repoName: string) => Promise<void>;
  export let rescanContainer: () => Promise<void>;
  export let chooseWorkspace: (sourceKey: string, repoName: string) => Promise<void>;
  export let toggleRepoCollapsed: (repoKey: string, descendants: string[]) => void;
  export let isContainerRepo: (sourceKey: string, repoName: string) => boolean;
  export let showAccountView: (accountKey: string) => void;

  $: sc = (s: string) => statusColor(s, $themeStore);
  $: presentation = derivePresentation(state);
  $: busy = presentation.stale || !!fetchingRepos[repoKey];
  // Nested clones below a folded parent, and how many of them need me.
  $: belowNeed = descendants.filter((d) => derivePresentation($repoStates[d]).attention < CALM_RANK).length;
  // The .code-workspace file a container opens with, and whether I still
  // have to pick one among several.
  $: wsFile = $sources[rowSourceKey]?.repos[repoName]?.workspace || '';
  $: wsPending = workspaceChoices.has(repoKey);
  $: wsStale = $workspaceUnknown.has(repoKey);
  $: wsIssue = $workspaceDiagnostics[repoKey];
  // A container with a workspace file and the clones that file lists show
  // their names in the workspace colour: what VS Code opens.
  $: inWorkspace = (isContainer && !!wsFile) || $workspaceMembers.has(repoKey);
  // A folded parent hiding clones that need me stays at full strength.
  $: calm = fadeHealthy && !busy && presentation.attention === CALM_RANK && presentation.kind === 'saved' && !(belowNeed > 0 && collapsedRepos.has(repoKey));

  // requireRepoPath returns the row's local clone path, or shows the
  // "clone first" notice and returns null. Path-based kebab actions used
  // to return silently when the path was missing (#79); a row cloned
  // in-session has none until clone:done or the next status refresh.
  function requireRepoPath(repoKey: string, title: string): string | null {
    const p = $repoStates[repoKey]?.path;
    if (!p) pushNotice('info', title, [$t('launcher.cloneFirst')]);
    return p ?? null;
  }

  async function openRepoInExplorer(repoKey: string) {
    const path = requireRepoPath(repoKey, revealLabel);
    if (path) await bridge.openInExplorer(path);
    closeActionMenu();
  }

  // Copy path (#580) puts the clone's full path on the clipboard: on a
  // remote session, the path on that host.
  async function copyRepoPath(repoKey: string) {
    closeActionMenu();
    const path = requireRepoPath(repoKey, $t('launcher.copyPath'));
    if (path) await copyPath(path);
  }

  // A container with a workspace file opens it in VS Code-family editors,
  // which understand .code-workspace; other editors get the folder.
  async function openRepoInApp(repoKey: string, command: string) {
    const path = requireRepoPath(repoKey, $t('notice.openEditor'));
    if (path) await bridge.openInApp(wsFile && opensCodeWorkspace(command) ? joinPath(path, wsFile) : path, command);
    closeActionMenu();
  }

  // opensCodeWorkspace reports whether an editor command is VS Code or a
  // fork of it, matched on the executable's base name.
  function opensCodeWorkspace(command: string): boolean {
    const base = (command.split(/[\\/]/).pop() || '').toLowerCase().replace(/\.(exe|cmd|bat)$/, '');
    return ['code', 'code-insiders', 'codium', 'vscodium', 'cursor', 'windsurf'].includes(base);
  }

  function joinPath(dir: string, file: string): string {
    return dir + (dir.includes('\\') && !dir.includes('/') ? '\\' : '/') + file;
  }

  // openRepoProfile is the v2.1 launcher entry point — resolves the repo's
  // working directory then asks the Go side to expand the profile's
  // template via pkg/launch.ResolveArgs and spawn the terminal.
  async function openRepoProfile(repoKey: string, profileID: string) {
    const path = requireRepoPath(repoKey, $t('notice.openTerminal'));
    if (path) {
      try { await launchWithGitHubCLICheck(rowAccountKey, () => bridge.openProfile(path, profileID)); }
      catch (e) { pushNotice('error', $t('notice.openTerminalFailed'), [errorText(e)]); }
    }
    closeActionMenu();
  }

  async function openRepoInAIHarness(repoKey: string, harness: AIHarnessInfo) {
    const state = $repoStates[repoKey];
    if (!state?.path) {
      pushNotice('info', $t('launcher.openWith', { name: harness.name }), [$t('launcher.cloneFirst')]);
      closeActionMenu();
      return;
    }
    try {
      const path = state.path;
      await launchWithGitHubCLICheck(rowAccountKey, () => bridge.openInAIHarness(rowAccountKey, path, harness.command, harness.args || []));
    } catch (e) {
      pushNotice('error', $t('notice.openFailed', { name: harness.name }), [errorText(e)]);
    }
    closeActionMenu();
  }

  // The URL is resolved on the Go side from the authoritative config
  // (git.RepoWebURL), so a stale frontend store can't turn this into a
  // silent no-op; lookup failures surface in a notice (#79). The link opens
  // through the funnel (external.ts).
  async function openRepoInBrowser(sourceKey: string, repoName: string) {
    await openRepoExternal(sourceKey, repoName);
    closeActionMenu();
  }

  async function showPRs(kind: PRSelection['kind'], event: MouseEvent) {
    const key = `${repoKey}|${kind}`;
    const opened = openPRPopover !== key;
    // The panel opens under the badge clicked.
    const r = (event.currentTarget as HTMLElement | null)?.getBoundingClientRect();
    const anchor = r ? { left: r.left, right: r.right, top: r.top, bottom: r.bottom } : undefined;
    togglePRPopover({ key, accountKey: rowAccountKey, repoName, kind, anchor });
    if (opened && event.detail === 0) {
      await tick();
      document.querySelector<HTMLElement>('#pr-status button')?.focus();
    }
  }

  // Why the last pull skipped this clone, if it did.
  function skipTip(state: RepoState, tr: typeof $t): string {
    switch (state.pullSkipped) {
      case 'dirty': return tr('pull.skipDirty');
      case 'conflict': return tr('pull.skipConflict');
      case 'inProgress': return tr('pull.skipInProgress');
      case 'settingsChanged': return tr('pull.skipSettingsChanged');
    }
    return '';
  }

  // The status segment (#569) and its hover help: the branch, what differs
  // from origin in plain words, why a pull skipped it, and a key of only
  // the symbols it shows.
  $: seg = segmentOf(state);
  $: provider = providerLogo($accounts[rowAccountKey]?.provider || '');
  $: segHint = seg ? segmentHint(seg, state, $t) : { text: '' };
  function segmentHint(seg: Segment, state: RepoState, tr: typeof $t): HintParam {
    const parts = [seg.name || tr('repo.detached')];
    if (seg.detached) parts.push(tr('status.detached'));
    if (seg.word || (state.status === 'no upstream' && !seg.detached)) parts.push(tr(presentation.labelKey, presentation.vars));
    // A dirty branch without upstream reports "dirty": still name the case.
    else if (state.noUpstream && !seg.detached) parts.push(tr(state.isDefault === false ? 'repo.localBranch' : 'repo.noUpstream'));
    if (seg.behind > 0) parts.push(tr('row.seg.behind', { n: seg.behind }));
    if (seg.ahead > 0) parts.push(tr('row.seg.ahead', { n: seg.ahead }));
    if (seg.sync) parts.push(tr('row.seg.upToDate'));
    if (seg.modified > 0) parts.push(tr('row.seg.changed', { n: seg.modified }));
    if (seg.untracked > 0) parts.push(tr('row.seg.untracked', { n: seg.untracked }));
    const skipped = skipTip(state, tr);
    return {
      text: parts.join(' · ') + (skipped ? '\n' + skipped : ''),
      code: seg.symbols.map((s) => tr(`row.segKey.${s}`)).join('  '),
    };
  }
  // The words' tooltip splits local changes into changed and untracked files.
  function labelTip(state: RepoState): string {
    const skipped = skipTip(state, $t);
    if (skipped) return skipped;
    if (state.status === 'dirty') return $t('status.changesTip', { m: state.modified || 0, u: state.untracked || 0 });
    return '';
  }
  // Every cloned row carries three icon-only launchers:
  // the first AI harness, the first editor, and the default terminal profile
  // (same defaults as the ⋯ menu). Each picks a brand logo by name, or a
  // generic icon.
  $: quickHarness = configAIHarnesses[0] || null;
  $: quickEditor = configEditors[0] || null;
  $: quickProfile = (() => {
    const visible = configProfiles.filter((p) => !p.hidden);
    return visible.find((p) => p.default) || visible[0] || null;
  })();
</script>

<!-- The status in the glossary words, with its dimmed note. -->
{#snippet words()}
  <span class="status-text" style="color: {sc(presentation.colour)}" title={labelTip(state) || $t(presentation.labelKey, presentation.vars)}>{$t(presentation.labelKey, presentation.vars)}{#if presentation.note}<span class="safe-note">&nbsp;{$t(presentation.note)}</span>{/if}</span>
{/snippet}

<!-- After the name: the account pill, the parent tag and a folded parent's
     count of clones below. -->
{#snippet rowTags()}
  {#if showAccount}<button class="acct-pill" title={$t('nav.openAccount', { name: rowAccountKey })} on:click|stopPropagation={() => showAccountView(rowAccountKey)}>{rowAccountKey}</button>{/if}
  {#if parentLabel}<span class="container-badge" title={parentLabel}>{$t('repo.inParent', { name: parentLabel.split('/').pop() || parentLabel })}</span>{/if}
  {#if childCount > 0 && collapsedRepos.has(repoKey)}
    <span class="collapse-summary collapse-summary-row">
      {$t('collapse.below', { n: descendants.length + placeholders })}{#if belowNeed > 0}{' · '}<span style="color:{sc('dirty')}">{$t(belowNeed === 1 ? 'collapse.needYouOne' : 'collapse.needYou', { n: belowNeed })}</span>{/if}
    </span>
  {/if}
{/snippet}

<!-- The clone's name, with name-based folding when it has no details. -->
{#snippet nameText()}
  {#if childCount > 0 && !rowOpensDetail}
    <span class="repo-name" class:ws-member={inWorkspace}><span class="repo-name-toggle" role="button" tabindex="-1"
      title={collapsedRepos.has(repoKey) ? $t('collapse.expand') : $t('collapse.collapse')}
      on:click={(e) => { e.stopPropagation(); toggleRepoCollapsed(repoKey, descendants); }}
      on:keydown={onActivateKey(() => toggleRepoCollapsed(repoKey, descendants))}>{repoName}</span></span>
  {:else}
    <span class="repo-name" class:ws-member={inWorkspace}>{repoName}</span>
  {/if}
{/snippet}

<!-- The mark of the agents' hidden worktrees (#597), right after the name
     so it reads as part of the clone, not as one of its actions. -->
{#snippet agentMark()}
  {@const agentTip = $t(agentWorktreesShown ? (agentWorktrees === 1 ? 'worktree.agentHideOne' : 'worktree.agentHide') : (agentWorktrees === 1 ? 'worktree.agentShowOne' : 'worktree.agentShow'), { n: agentWorktrees })}
  <button class="agent-worktrees" class:shown={agentWorktreesShown} aria-pressed={agentWorktreesShown} title={agentTip} aria-label={agentTip}
    on:click|stopPropagation={onToggleAgentWorktrees} on:keydown|stopPropagation><span aria-hidden="true">⎇</span>{agentWorktrees}</button>
{/snippet}

<!-- A parent clone shows its fold chevron in the dot's place, so its name
     stays in line with its siblings'; the status words still say how it is. -->
{#snippet foldChevron()}
  {@const repoCollapsed = collapsedRepos.has(repoKey)}
  <button class="collapse-chevron-btn" class:collapsed={repoCollapsed}
    aria-expanded={!repoCollapsed}
    aria-label="{repoCollapsed ? $t('collapse.expand') : $t('collapse.collapse')} {repoName}"
    title={repoCollapsed ? $t('collapse.expand') : $t('collapse.collapse')}
    on:click|stopPropagation={() => toggleRepoCollapsed(repoKey, descendants)}
    on:keydown|stopPropagation><UIIcon name="chevron" /></button>
{/snippet}

<!-- The launchers, fetch and ⋯ as one evenly spaced group. Each launcher
     shows its tool's logo, or a generic icon. -->
{#snippet launchGroup(repoKey: string)}
  <span class="launch-group">
    {#if quickHarness}
      {@const h = quickHarness}
      <button class="icon-btn btn-launch" title={$t('launcher.openWith', { name: h.name })} aria-label={$t('launcher.openWith', { name: h.name })}
        on:click|stopPropagation={() => openRepoInAIHarness(repoKey, h)}><BrandIcon name={harnessLogo(h)} /></button>
    {/if}
    {#if quickEditor}
      {@const ed = quickEditor}
      <button use:remoteOff={editorOff(ed.command, $remoteHost)} class="icon-btn btn-launch" title={$t('launcher.openWith', { name: ed.name })} aria-label={$t('launcher.openWith', { name: ed.name })}
        on:click|stopPropagation={() => openRepoInApp(repoKey, ed.command)}><BrandIcon name={editorLogo(ed)} /></button>
    {/if}
    {#if quickProfile}
      {@const pr = quickProfile}
      <button class="icon-btn btn-launch" title={$t('launcher.openWith', { name: pr.name })} aria-label={$t('launcher.openWith', { name: pr.name })}
        on:click|stopPropagation={() => openRepoProfile(repoKey, pr.id)}><BrandIcon name={terminalLogo(pr.terminal, pr.shell)} /></button>
    {/if}
    <button class="icon-btn btn-fetch" on:click|stopPropagation={() => fetchRepo(rowSourceKey, repoName)} title={$t('repo.fetchOrigin')} aria-label={$t('repo.fetchOrigin')} disabled={!!fetchingRepos[repoKey]}><span class="icon-spin" class:spinning={fetchingRepos[repoKey]}><UIIcon name="fetch" /></span></button>
    <div class="action-menu-container">
      <button class="icon-btn btn-kebab" on:click|stopPropagation={() => toggleActionMenu(repoKey)} title={$t('repo.actions')} aria-label={$t('repo.actions')} aria-haspopup="menu"><UIIcon name="dots" /></button>
      {#if actionMenuRepo === repoKey}
        <div transition:fade={{ duration: 80 }}>
          <LauncherMenu
            kind="repo"
            editors={configEditors}
            profiles={configProfiles}
            aiHarnesses={configAIHarnesses}
            {revealLabel}
            onOpenBrowser={() => openRepoInBrowser(rowSourceKey, repoName)}
            onOpenFolder={() => openRepoInExplorer(repoKey)}
            onCopyPath={state.path ? () => copyRepoPath(repoKey) : null}
            onOpenApp={(cmd) => openRepoInApp(repoKey, cmd)}
            onOpenProfile={(id) => openRepoProfile(repoKey, id)}
            onOpenAIHarness={(h) => openRepoInAIHarness(repoKey, h)}
            onSweep={() => sweepBranches(rowSourceKey, repoName)}
            isContainer={isContainerRepo(rowSourceKey, repoName)}
            onToggleContainer={wsFile || wsPending ? null : () => { closeActionMenu(); toggleContainer(rowSourceKey, repoName); }}
            onRescanContainer={() => { closeActionMenu(); rescanContainer(); }}
            onChooseWorkspace={wsFile || wsPending ? () => { closeActionMenu(); chooseWorkspace(rowSourceKey, repoName); } : null}
            onDelete={() => { closeActionMenu(); askDelete(rowSourceKey, repoName, state.status); }}
            onDeleteFolder={() => { closeActionMenu(); askDelete(rowSourceKey, repoName, state.status, true); }}
          />
        </div>
      {/if}
    </div>
  </span>
{/snippet}

<!-- The status segment, like a shell prompt: (mark branch ↑a ↓b ≡ ✎ ~m ?u),
     in one colour. Clicking it opens the clone, as the row does. A narrow
     list drops the parentheses, mark and branch, then keeps one glyph
     (.seg-glyph); the hover help always holds the whole state. -->
{#snippet segment(seg: Segment)}
  <button type="button" class="seg" class:seg-bare={seg.symbols.length === 0} style="color: {sc(seg.colour)}" use:hint={segHint}>
    <span class="seg-paren" aria-hidden="true">(</span>
    {#if seg.upstream}
      {#if provider}<span class="seg-mark"><BrandIcon name={provider} size={12} /></span>{:else}<span class="seg-mark" aria-hidden="true">☁&#xFE0E;</span>{/if}
    {/if}
    <span class="seg-branch" translate="no">{seg.label || $t('repo.detached')}</span>
    {#if seg.ahead > 0}<span class="seg-count">↑{seg.ahead}</span>{/if}
    {#if seg.behind > 0}<span class="seg-count">↓{seg.behind}</span>{/if}
    {#if seg.sync}<span class="seg-count">≡</span>{/if}
    {#if seg.modified + seg.untracked > 0}
      <span class="seg-count seg-work"><span aria-hidden="true">✎</span>{#if seg.modified > 0}<span><span class="seg-tilde">~</span>{seg.modified}</span>{/if}{#if seg.untracked > 0}<span>?{seg.untracked}</span>{/if}</span>
    {/if}
    <span class="seg-glyph">{seg.glyph}</span>
    <span class="seg-paren" aria-hidden="true">)</span>
  </button>
{/snippet}

<!-- Both PR counts: authored and review requests. -->
{#snippet prBadges()}
  {#if !deleteMode && $prSettings.enabled}
    {@const prSummary = lookupPRSummary($prsByAccount, rowAccountKey, repoName)}
    {#if prSummary.authored.length > 0}
      <div class="pr-badge-wrap">
        <button type="button" class="pr-badge pr-badge-authored"
          aria-expanded={openPRPopover === `${repoKey}|authored`}
          aria-controls={openPRPopover === `${repoKey}|authored` ? 'pr-status' : undefined}
          on:click|stopPropagation={(e) => showPRs('authored', e)}
          use:hint={{ text: $t('row.prAuthored', { n: prSummary.authored.length }) }}>
          &#128221;<span class="pr-count">{prSummary.authored.length}</span>
        </button>
      </div>
    {/if}
    {#if prSummary.reviewRequested.length > 0}
      <div class="pr-badge-wrap">
        <button type="button" class="pr-badge pr-badge-review"
          aria-expanded={openPRPopover === `${repoKey}|review`}
          aria-controls={openPRPopover === `${repoKey}|review` ? 'pr-status' : undefined}
          on:click|stopPropagation={(e) => showPRs('review', e)}
          use:hint={{ text: $t('row.prReview', { n: prSummary.reviewRequested.length }) }}>
          &#128064;<span class="pr-count">{prSummary.reviewRequested.length}</span>
        </button>
      </div>
    {/if}
  {/if}
{/snippet}

{#snippet containerIcon()}
  {@const tip = wsFile ? $t('row.containerWsTip', { file: wsFile }) : $t('row.containerTip')}
  {@const issue = wsIssue?.problem === 'too large' ? $t('row.workspaceTooLarge') : wsIssue?.problem === 'invalid' ? $t('row.workspaceInvalid') : wsIssue || wsStale ? $t('row.workspaceStale') : ''}
  {@const label = issue ? `${tip} · ${issue}` : tip}
  <span class="container-icon" class:workspace-stale={!!issue} title={label} aria-label={label} role="img">📁</span>
{/snippet}

<div class="repo-row" class:repo-row-clickable={rowOpensDetail}
  class:repo-row-nested={depth > 0} class:calm class:repo-row-open={open}
  data-repo-key={repoKey} aria-current={open ? 'true' : undefined}
  style="--depth: {depth}"
  role="button"
  tabindex={rowOpensDetail ? 0 : -1}
  aria-disabled={!rowOpensDetail}
  on:click={() => activateRepoRow(rowSourceKey, repoName, state.status)}
  on:keydown={onActivateKey(() => activateRepoRow(rowSourceKey, repoName, state.status))}>
  {#if folderDeleteFailures[repoKey]}
    <span class="folder-delete-failure" title={folderDeleteFailures[repoKey]}>{$t('deleteClone.failed')}</span>
  {/if}
  {#if rowSourceKey !== sourceKey && !showAccount}<span class="container-badge" title={rowSourceKey}>{rowAccountKey}</span>{/if}
  {#if childCount > 0}{@render foldChevron()}{:else}<span class="dot" class:spinning={busy} style="color: {sc(presentation.colour)}">{rowGlyph(state.status, busy)}</span>{/if}
  <!-- With a mark, the name and the mark share the name's room: the name
       keeps its text first and the mark follows it. -->
  {#if agentWorktrees > 0}<span class="name-cell">{@render nameText()}{@render agentMark()}</span>{:else}{@render nameText()}{/if}
  {@render rowTags()}
  {#if isContainer}
    {@render containerIcon()}
    {#if wsPending}
      <button use:ro={'setRepoWorkspace'} class="choose-workspace-badge"
              on:click|stopPropagation={() => chooseWorkspace(rowSourceKey, repoName)}
              title={$t('row.chooseWorkspaceTip')}>{$t('row.chooseWorkspace')}</button>
    {/if}
  {/if}
  <!-- Everything right of the name: one block at the right edge, with no
       empty slots; the name gives way first when the list is narrow. -->
  <div class="row-end">
    {#if state.status === 'syncing' || state.status === 'cloning'}
      <div class="progress-track">
        <div class="progress-fill" style="width:{state.progress}%; background:{sc(state.status)}"></div>
      </div>
      <span class="progress-pct" style="color:{sc(state.status)}">{state.progress}%</span>
    {:else}
      {#if state.status === 'unknown' || state.status === 'pending'}
        <span class="status-pending">{$t(presentation.labelKey)}</span>
      {:else}
        {@render prBadges()}
        {#if seg}{@render segment(seg)}{/if}
        {#if !seg || seg.word}{@render words()}{/if}
        {#if presentation.primaryAction === 'update'}
          <!-- A narrow list shows only the arrow; the name and help stay. -->
          <button use:ro={'pullRepo'} use:hint={{ text: $t('repo.pullTip'), code: PULL_COMMAND }} class="btn-action btn-pull" aria-label={$t('repo.pull')}
            on:click|stopPropagation={() => syncRepo(rowSourceKey, repoName)}><span class="pull-icon"><UIIcon name="pull" size={15} /></span><span class="pull-text">{$t('repo.pull')}</span></button>
        {:else if presentation.primaryAction === 'clone'}
          <button use:ro={'cloneRepo'} class="btn-action" on:click|stopPropagation={() => cloneRepo(rowSourceKey, repoName)}>{$t('repo.clone')}</button>
        {/if}
      {/if}
      {#if !deleteMode && state.status !== 'not cloned' && state.status !== 'root offline'}
        {@render launchGroup(repoKey)}
      {/if}
    {/if}
    <!-- Delete mode (#476): the same small ✕ ends every account and clone row. -->
    {#if deleteMode}
      <button use:ro={'stopTrackingRepo'} class="icon-btn icon-btn-danger btn-delete-x" on:click|stopPropagation={() => askDelete(rowSourceKey, repoName, state.status)} title={$t('row.stopTracking', { name: repoName })} aria-label={$t('row.stopTracking', { name: repoName })}><UIIcon name="x" /></button>
    {/if}
  </div>
</div>
{#if state.repairWarnings?.length}
  <div class="repair-warning" style:margin-left={depth * 16 + 20 + 'px'}>
    <div>
      <strong>{$t('attention.repairFailed')}</strong>
      <ul>{#each state.repairWarnings as warning}<li>{warning}</li>{/each}</ul>
    </div>
    <button use:ro={'fetchRepo'} class="text-btn" disabled={busy || state.status === 'root offline'}
      on:click={() => fetchRepo(rowSourceKey, repoName)}>{$t('attention.retryRepair')}</button>
  </div>
{/if}

<style>
  .folder-delete-failure { color: var(--state-danger); font-size: 11px; }
  .repair-warning { display: flex; align-items: flex-start; gap: 12px; padding: 2px 6px 8px; font-size: 12px; color: var(--text-primary); }
  .repair-warning ul { margin: 3px 0 0; padding-left: 16px; overflow-wrap: anywhere; }
  .repair-warning button { margin-left: auto; flex: none; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .spinning { animation: spin 0.8s linear infinite; color: var(--spin-color) !important; stroke: var(--spin-color); stroke-width: 2.5; font-weight: 900; }
  /* The tree guide drops from the top-level dot's centre (padding 6 + half
     the 18px dot, minus half the 2px line). */
  .repo-row-nested::before {
    content: ''; position: absolute; left: 14px; top: 0; bottom: 0;
    border-left: 2px solid var(--border); opacity: 0.6;
  }
  /* A container shows only its folder icon; the tooltip says what it is (#148). */
  .container-icon { flex: none; font-size: 13px; line-height: 1; margin-left: 4px; cursor: default; }
  .container-badge {
    font-size: 10px; color: var(--text-secondary); border: 1px solid var(--border);
    border-radius: 4px; padding: 0 5px; margin-left: 6px; white-space: nowrap;
    flex: 0 0 auto;
  }
  /* Actionable hint on a container whose root holds several workspace files
     and no pick: clicking it opens the picker. */
  .choose-workspace-badge {
    font-size: 10px; color: var(--state-accent);
    border: 1px solid var(--state-accent); background: transparent;
    border-radius: 4px; padding: 0 5px; margin-left: 6px; white-space: nowrap;
    flex: 0 0 auto; cursor: pointer; line-height: 1.6;
  }
  .choose-workspace-badge:hover {
    background: var(--fill-accent); color: #fff;
  }
  /* The fold chevron takes the dot's 18px column. */
  .collapse-chevron-btn {
    flex: none; width: 18px; height: 22px; padding: 0; border: none; border-radius: 5px; background: none;
    display: inline-flex; align-items: center; justify-content: center;
    color: var(--text-muted); cursor: pointer; transition: transform 0.12s, color 0.12s;
  }
  .collapse-chevron-btn:hover { color: var(--text-primary); }
  .collapse-chevron-btn.collapsed { transform: rotate(-90deg); }
  .collapse-summary { flex: 0 0 auto; font-size: 11px; font-weight: normal; opacity: 0.8; }
  .collapse-summary-row { margin-left: 6px; }
  .repo-name-toggle { cursor: pointer; }
  .repo-name-toggle:hover { text-decoration: underline; }
  /* Each level indents by --indent; --row-pad is where the dot starts. Rows
     use 28px icon buttons (same 18px art) so the list reads a touch denser. */
  .repo-row {
    --indent: 16px; --row-pad: calc(6px + var(--depth, 0) * var(--indent)); --icon-btn: 28px;
    position: relative; display: flex; align-items: center; gap: 8px; min-height: 34px;
    padding: 3px 6px 3px var(--row-pad); border-radius: 6px; transition: background 0.1s;
  }
  .repo-row:hover { background: var(--bg-row-hover); }
  .dot { font-size: 14px; flex-shrink: 0; width: 18px; text-align: center; }
  /* The name takes the room left. The right block compacts in stages as
     the list narrows (below), so the name keeps its text; only the longest
     names lose a few characters, as a last resort. */
  .repo-name { font-size: 13px; color: var(--text-repo); flex: 1 1 0; min-width: 4rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* The right block: badges, segment or words, Pull or Clone, launchers.
     Only the segment and the words may shrink. */
  .row-end { margin-left: auto; display: flex; align-items: center; gap: 6px; flex: 0 1 auto; min-width: 0; white-space: nowrap; }
  .row-end > * { flex: none; }
  .row-end > .seg { flex: 0 1 auto; }
  /* The status segment, a monospace pill in one colour. */
  .seg {
    display: inline-flex; align-items: center; gap: 4px; min-width: 0; overflow: hidden;
    padding: 1px 7px; border: none; border-radius: 10px; background: var(--bg-hover);
    font-family: 'JetBrains Mono', ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
    font-size: 11px; font-weight: 600; line-height: 1.5; white-space: nowrap; cursor: inherit;
  }
  .seg > * { flex: none; }
  .seg-paren { margin: 0 -2px; }
  .seg-mark { display: inline-flex; align-items: center; }
  .seg-branch { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .seg-work { display: inline-flex; align-items: center; gap: 3px; }
  .seg-glyph, .pull-icon { display: none; }
  .pull-icon { align-items: center; }
  .workspace-stale { opacity: 0.5; }
  .repo-name.ws-member { color: var(--text-workspace); font-weight: 500; }
  .progress-track { width: 110px; height: 4px; background: var(--ring-bg); border-radius: 2px; overflow: hidden; flex-shrink: 0; }
  .progress-fill { height: 100%; border-radius: 2px; transition: width 0.12s ease-out; }
  .progress-pct { font-size: 11px; width: 32px; text-align: right; flex-shrink: 0; font-weight: 600; }
  .status-text { font-size: 12px; white-space: nowrap; font-weight: 600; display: inline-flex; align-items: center; }
  .safe-note { color: var(--text-muted); font-weight: 500; }
  .acct-pill {
    flex: none; padding: 0 6px; border: 1px solid var(--border); border-radius: 5px; background: none;
    font-size: 10.5px; color: var(--text-muted); white-space: nowrap; cursor: pointer; line-height: 1.5;
  }
  .acct-pill:hover { color: var(--text-primary); border-color: var(--border-hover); }
  /* The name and the agents' mark (#597): the cell takes the name's room,
     and the name inside it gives way before the mark does. */
  .name-cell { flex: 1 1 0; display: flex; align-items: center; gap: 6px; }
  .name-cell > .repo-name { flex: 0 1 auto; }
  /* The mark itself: a pill like the PR badges, in a faint tint of the
     attention tone (something to look at, nothing wrong), dashed as
     temporary as the worktrees are; solid while they show. */
  .agent-worktrees {
    flex: none; display: inline-flex; align-items: center; gap: 2px; padding: 0 6px;
    border: 1px dashed rgba(var(--state-attention-rgb), 0.35); border-radius: 10px;
    background: rgba(var(--state-attention-rgb), 0.07); color: rgba(var(--state-attention-rgb), 0.85);
    font-size: 10.5px; font-weight: 600; line-height: 1.5; white-space: nowrap; cursor: pointer;
    transition: background 0.1s, border-color 0.1s, color 0.1s;
  }
  .agent-worktrees:hover { background: rgba(var(--state-attention-rgb), 0.14); color: var(--state-attention); }
  .agent-worktrees.shown { border-style: solid; background: rgba(var(--state-attention-rgb), 0.12); }
  /* Healthy rows step back until hovered or focused, so problems stand
     out: their status and launchers fade, never the name, which stays as
     crisp as the open clone's (#580). */
  .repo-row.calm > :not(.repo-name):not(.name-cell), .repo-row.calm .agent-worktrees { opacity: 0.75; }
  .repo-row.calm:hover > *, .repo-row.calm:focus-within > *,
  .repo-row.calm:hover .agent-worktrees, .repo-row.calm:focus-within .agent-worktrees { opacity: 1; }
  .btn-action {
    display: inline-flex; align-items: center; gap: 4px;
    padding: 3px 10px; background: transparent; border: 1px solid var(--border);
    color: var(--text-secondary); border-radius: 5px; cursor: pointer;
    font-size: 11px; font-weight: 500; flex-shrink: 0;
    /* Colours only: a stage change must not animate the size it measures. */
    transition: background 0.15s, color 0.15s, border-color 0.15s;
  }
  .btn-action:hover { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }
  .btn-fetch:disabled { opacity: 1; }
  .icon-spin { display: inline-flex; align-items: center; }
  /* AI, editor, terminal, fetch and ⋯: one group, evenly spaced. */
  .launch-group { display: inline-flex; align-items: center; gap: 2px; flex-shrink: 0; }
  .btn-launch { color: var(--text-secondary); }
  .action-menu-container { position: relative; }
  .status-pending { font-size: 12px; font-weight: 600; color: var(--text-muted); }
  /* PR indicators (issue #29) */
  .pr-badge-wrap { display: inline-flex; align-items: center; }
  .pr-badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 11px;
    font-weight: 600;
    padding: 1px 6px;
    border-radius: 10px;
    border: 1px solid transparent;
    background: var(--bg-hover);
    color: var(--text-secondary);
    cursor: pointer;
    white-space: nowrap;
    transition: background 0.1s, border-color 0.1s, color 0.1s;
  }
  .pr-badge:hover { background: var(--bg-row-hover); color: var(--text-primary); }
  /* The authored badge stands a little forward of the review one's tint. */
  .pr-badge-authored { color: var(--text-primary); border-color: var(--border); }
  .pr-badge-review {
    color: var(--state-danger);
    border-color: rgba(var(--state-danger-rgb), 0.4);
    background: var(--pr-review-bg);
  }
  .pr-badge-review:hover {
    background: var(--pr-review-bg-hover);
    color: var(--state-danger);
  }
  /* ── Repo detail panel ── */
  .repo-row-clickable { cursor: pointer; }
  .repo-row-clickable:hover { background: var(--bg-row-hover); }
  /* After ↑ or ↓ the open row alone stands out until the mouse moves. */
  :global(.key-nav) .repo-row-clickable:not(.repo-row-open):hover { background: transparent; }
  /* The open clone keeps its marker while the keyboard is in another
     panel; the row with the keyboard shows it solid. */
  .repo-row-open, .repo-row-open:hover { background: var(--bg-hover); outline: 2px solid var(--marker-soft); outline-offset: -2px; }
  .repo-row:focus { outline: 2px solid var(--marker); outline-offset: -2px; }
  /* ── Narrow lists ── */
  /* The notes repeat what the status and button tooltips say, and a healthy
     row's green dot already says "up to date". */
  @container content (max-width: 620px) {
    .repo-row { gap: 4px; --indent: 12px; }
    .safe-note { display: none; }
    .repo-row.calm .status-text { display: none; }
    .row-end > .status-text, .container-badge { min-width: 0; flex-shrink: 1; overflow: hidden; text-overflow: ellipsis; }
  }
  /* Just-in-time compaction (lib/compact.ts): when the right block is about
     to touch a clone's name, the list takes the next stage, c1 to c5, every
     row alike. The classes add up, so a later stage keeps the earlier ones.
     The five launchers always stay, and every hover help keeps the full
     state. Stage 1 tightens the spacing. */
  :global(.compact-rows.c1) .row-end { gap: 4px; }
  :global(.compact-rows.c1) .launch-group { gap: 1px; }
  :global(.compact-rows.c1) .seg { padding: 1px 5px; }
  /* Stage 2: the PR badges keep their emoji and Pull its arrow; the counts
     and the word move into their hover help. */
  :global(.compact-rows.c2) .pr-count, :global(.compact-rows.c2) .pull-text { display: none; }
  :global(.compact-rows.c2) .pr-badge { padding: 1px 4px; }
  :global(.compact-rows.c2) .pull-icon { display: inline-flex; }
  :global(.compact-rows.c2) .btn-pull { padding: 3px 5px; }
  /* Stage 3: the segment keeps its coloured symbols and counts; the branch
     and the mark stay in its hover help. A segment with no symbols keeps
     its state glyph. */
  :global(.compact-rows.c3) .seg-paren, :global(.compact-rows.c3) .seg-mark,
  :global(.compact-rows.c3) .seg-branch, :global(.compact-rows.c3) .seg-tilde { display: none; }
  :global(.compact-rows.c3) .seg-bare .seg-glyph { display: inline; }
  /* Stage 4: one coloured glyph for the state. */
  :global(.compact-rows.c4) .seg > * { display: none; }
  :global(.compact-rows.c4) .seg > .seg-glyph { display: inline; }
  :global(.compact-rows.c4) .seg { padding: 1px 4px; }
  :global(.compact-rows.c4) .row-end > .seg { flex: none; }
  /* Stage 5, the squeeze: the gaps close, the icon buttons narrow from 28
     to 24px around the same 18px art, the indent tightens and the account
     pill gives way. Past it the longest name loses a little text, and the
     list stops narrowing at --list-min. */
  :global(.compact-rows.c5) .repo-row { gap: 3px; --indent: 8px; padding-right: 3px; }
  :global(.compact-rows.c5) .row-end { gap: 1px; }
  :global(.compact-rows.c5) .launch-group { gap: 0; }
  :global(.compact-rows.c5) .launch-group .icon-btn { width: 24px; }
  :global(.compact-rows.c5) .pr-badge { padding: 1px 2px; }
  :global(.compact-rows.c5) .btn-pull { padding: 3px 3px; }
  :global(.compact-rows.c5) .seg { padding: 1px 3px; }
  :global(.compact-rows.c5) .acct-pill { max-width: 6rem; overflow: hidden; text-overflow: ellipsis; }
</style>
