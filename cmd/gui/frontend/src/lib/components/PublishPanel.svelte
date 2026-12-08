<script lang="ts">
  // Publish (#550): a plain push of the current branch (git push), on the
  // happy path only. It only adds versions: Go fetches first and refuses a
  // branch that moved on the server, so nothing is ever overwritten. A
  // first publish asks before it creates the branch on the server. Inline
  // in the History strip, and on the Changes tab.
  import UIIcon from '../UIIcon.svelte';
  import { onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { fade, fly } from 'svelte/transition';
  import { bridgeFor } from '../bridge';
  import { activeSession } from '../stores';
  import { t } from '../i18n';
  import { gitTerms } from '../gitterms';
  import { ro } from '../ro';
  import { hint, PULL_COMMAND } from '../hint';
  import { caughtIssue, errorInfo } from '../explain';
  import type { ErrorActions, ErrorInfo } from '../explain';
  import { prefersReducedMotion } from '../graph';
  import { SAVE_TERMS, publishMode, upstreamName } from '../save';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import type { CommitPlan } from '../types';

  export let source: string;
  export let repo: string;
  export let plan: CommitPlan | null;
  export let compact = false;
  export let actions: ErrorActions = {};
  export let accountKey: string | undefined = undefined;
  // onPull brings in updates: the row's Pull, fast-forward only.
  export let onPull: (() => void) | undefined = undefined;
  export let reload: () => void = () => {};

  const own = bridgeFor(get(activeSession));
  const reduced = prefersReducedMotion();
  const enter = (node: Element) => (reduced ? fade(node, { duration: 120 }) : fly(node, { y: 4, duration: 180 }));

  let confirming = false;
  let publishing = false;
  let sent = false;
  let done = '';
  let refusal = '';
  let issue: ErrorInfo | null = null;
  let alive = true;
  onDestroy(() => { alive = false; });

  $: mode = publishMode(plan);
  $: upstream = upstreamName(plan);
  $: reason = refusal || (mode === 'blocked' ? plan?.publishBlocked ?? '' : '');
  $: terminal = actions.terminal;

  function start() {
    if (publishing || !plan) return;
    issue = null;
    done = '';
    refusal = '';
    if (mode === 'confirm') { confirming = true; return; }
    if (mode === 'push') void publish(false);
  }

  async function publish(setUpstream: boolean) {
    confirming = false;
    publishing = true;
    sent = true;
    try {
      const result = await own.pushBranch(source, repo, setUpstream);
      if (!alive) return;
      if (result.pushed) {
        done = result.upstream || upstream;
        reload();
      } else if (result.blocked) {
        refusal = result.blocked;
        reload();
      } else if (result.error || result.problem) {
        issue = errorInfo(result.problem, result.error);
        if (result.behind > 0) reload();
      }
    } catch (e) {
      if (alive) issue = caughtIssue(e);
    } finally {
      if (alive) { publishing = false; sent = false; }
    }
  }
</script>

<section class="publish" class:compact aria-label={$t('publish.button')}>
  {#if plan}
    <div class="publish-line">
      {#if mode === 'bringIn' && onPull}
        <!-- The row's Pull, with its label and hover help (#569). -->
        <button type="button" class="action" use:ro={'pullRepo'} use:hint={{ text: $t('repo.pullTip'), code: PULL_COMMAND }}
          on:click={onPull} disabled={plan.readOnly}>{$t('repo.pull')}</button>
        {#if !compact}<span class="sub">{$t('publish.bringInBody', { n: plan.behind })}</span>{/if}
      {:else if mode !== 'bringIn'}
        <button type="button" class="action publish-button" class:sent use:ro={'pushBranch'} on:click={start}
          title={compact ? $t('publish.safe') : undefined}
          disabled={publishing || mode === 'blocked' || confirming}>
          <span class="label">{publishing ? $t('publish.publishing') : $t('publish.button')}</span>
          {#if $gitTerms}<span class="git-term" translate="no">{SAVE_TERMS.publish}</span>{/if}
        </button>
        <!-- The cloud the versions go to: a ghost on hover, filled while they travel. -->
        <span class="ghost" class:sent aria-hidden="true">
          <span class="dot"></span>
          <svg class="cloud" viewBox="0 0 16 11"><path d="M4.5 10h7.3a3.2 3.2 0 0 0 .4-6.4A4.3 4.3 0 0 0 4 4.4 2.8 2.8 0 0 0 4.5 10z" /></svg>
        </span>
        <span class="sub" translate="no">{$t('publish.to', { upstream })}</span>
        {#if !compact && plan.ahead > 0}<span class="sub">{$t('publish.count', { n: plan.ahead })}{#if $gitTerms}<span class="git-term inline" translate="no">{SAVE_TERMS.ahead}</span>{/if}</span>{/if}
      {/if}
    </div>

    {#if confirming}
      <div class="confirm wide" role="group" aria-label={$t('publish.confirm', { branch: plan.branch })} in:enter>
        <strong translate="no">{$t('publish.confirm', { branch: plan.branch })}</strong>
        <span class="sub">{$t('publish.confirmBody', { upstream })}{#if $gitTerms}<span class="git-term inline" translate="no">{SAVE_TERMS.setUpstream}</span>{/if}</span>
        <span class="confirm-actions">
          <button type="button" class="action" use:ro={'pushBranch'} on:click={() => publish(true)}>{$t('publish.confirmYes')}</button>
          <button type="button" class="quiet" on:click={() => { confirming = false; }}>{$t('publish.cancel')}</button>
        </span>
      </div>
    {/if}
    {#if reason}
      <p class="blocked wide" role="status" in:enter>
        <svg class="lock" viewBox="0 0 12 14" aria-hidden="true"><rect x="1.5" y="6" width="9" height="7" rx="1.5" /><path d="M3.5 6V4.2a2.5 2.5 0 0 1 5 0V6" /></svg>
        <span>{$t(`publish.blocked.${reason}`)}</span>
        {#if reason === 'diverged' && terminal}
          <button type="button" class="quiet" on:click={terminal}>{$t('publish.terminal')}</button>
        {/if}
      </p>
    {/if}
    {#if issue}
      <div class="wide"><ErrorExplanation info={issue} {accountKey} {actions} /></div>
    {/if}
    {#if done}
      <p class="done wide" role="status" in:enter><UIIcon name="check" size={13} inline /> <span translate="no">{$t('publish.done', { upstream: done })}</span></p>
    {/if}
    {#if !compact}
      <p class="safe">{$t('publish.safe')}</p>
    {/if}
  {/if}
</section>

<style>
  .publish { display: flex; flex-direction: column; gap: 6px; min-width: 0; font-size: 13px; }
  /* In the History strip the panel's parts join the strip's own line: the
     button stays on it, and anything it has to say wraps below, full width. */
  .publish.compact { display: contents; }
  .compact .publish-line { flex: 0 1 auto; margin-left: auto; }
  .compact .publish-line .sub { min-width: 0; overflow-wrap: anywhere; }
  .compact .wide { flex: 1 0 100%; }
  .publish-line { display: inline-flex; align-items: center; gap: 8px; min-width: 0; flex-wrap: wrap; }
  .action {
    font: inherit; font-size: 12.5px; font-weight: 600; padding: 4px 12px; border-radius: 10px; cursor: pointer;
    border: 1px solid var(--border-hover); background: var(--bg-hover); color: var(--text-primary);
    display: inline-flex; align-items: baseline; gap: 6px; white-space: nowrap;
  }
  .action:hover:not(:disabled) { background: var(--bg-row-hover); }
  .action:disabled { cursor: default; opacity: 0.55; }
  .quiet {
    font: inherit; font-size: 12px; padding: 3px 10px; border-radius: 10px; cursor: pointer;
    border: 1px solid var(--border); background: transparent; color: var(--text-secondary);
  }
  .quiet:hover { color: var(--text-primary); border-color: var(--border-hover); }
  .sub { font-size: 12px; color: var(--text-secondary); }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; font-weight: 500; color: var(--text-muted); }
  .git-term.inline { margin-left: 5px; }

  /* The ghost cloud: it shows where Publish sends the versions. Hovering
     the button draws it; a publish slides a version into it. */
  .ghost { position: relative; display: inline-flex; align-items: center; width: 30px; height: 14px; color: var(--text-muted); }
  .cloud { position: absolute; right: 0; width: 16px; height: 11px; fill: none; stroke: currentColor; stroke-width: 1.4; stroke-dasharray: 2 2; opacity: 0.35; transition: opacity 160ms ease, stroke-dasharray 160ms ease; }
  .dot { position: absolute; left: 0; top: 50%; width: 6px; height: 6px; margin-top: -3px; border-radius: 50%; background: currentColor; opacity: 0; }
  .publish-button:hover:not(:disabled) + .ghost .cloud,
  .publish-button:focus-visible + .ghost .cloud,
  .ghost.sent .cloud { opacity: 1; stroke-dasharray: none; }
  .ghost.sent .dot { animation: travel 700ms ease-in-out infinite; }
  @keyframes travel { 0% { opacity: 0; transform: translateX(0); } 30% { opacity: 1; } 100% { opacity: 0; transform: translateX(18px); } }
  @keyframes pulse { 0%, 100% { opacity: 0.3; } 50% { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) {
    .cloud { transition: opacity 120ms ease; }
    .ghost.sent .dot { animation: pulse 1200ms ease-in-out infinite; transform: translateX(9px); }
  }

  .confirm { display: flex; flex-direction: column; gap: 4px; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--border); background: var(--bg-base); }
  .confirm strong { font-size: 13px; color: var(--text-primary); }
  .confirm-actions { display: inline-flex; gap: 8px; margin-top: 4px; }
  /* A refusal is a calm sentence with a lock, never an alarm. */
  .blocked { margin: 0; font-size: 12.5px; color: var(--text-secondary); display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  /* The lock stays beside its first words; the button wraps first. */
  .blocked > span { flex: 1 1 0; min-width: min(10em, calc(100% - 16px)); }
  .lock { width: 10px; height: 12px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.4; opacity: 0.8; }
  .done { margin: 0; font-size: 12.5px; color: var(--text-primary); }
  .safe { margin: 0; font-size: 11.5px; color: var(--text-muted); }
</style>
