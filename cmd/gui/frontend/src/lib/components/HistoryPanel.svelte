<script lang="ts">
  // The History tab's next step (#548): one line above the graph that names
  // the step that fits the clone's state, so the graph keeps the whole
  // width. Since #550 the line also offers the step itself: Save version
  // opens the save panel inside the strip, which pushes the graph down and
  // never narrows it; Publish runs inline, toward its cloud; Pull is the
  // row's Pull, with the same label and hover help (#569). Closed, the
  // strip stays one line.
  import { getContext, onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { fade, fly } from 'svelte/transition';
  import { t } from '../i18n';
  import { gitTerms } from '../gitterms';
  import { bridgeFor } from '../bridge';
  import { activeSession } from '../stores';
  import { ro } from '../ro';
  import { hint, PULL_COMMAND } from '../hint';
  import { GIT_TERMS, prefersReducedMotion } from '../graph';
  import type { Step } from '../graph';
  import { SAVE_TERMS, stripAction } from '../save';
  import { PULL_CONTEXT, planLoader } from '../saveplan';
  import type { ErrorActions } from '../explain';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import SavePanel from './SavePanel.svelte';
  import PublishPanel from './PublishPanel.svelte';
  import type { RepoState } from '../types';

  export let step: Step;
  export let source = '';
  export let repo = '';
  export let state: RepoState | undefined = undefined;
  export let actions: ErrorActions = {};

  const onPull = getContext<(() => void) | undefined>(PULL_CONTEXT);
  const own = bridgeFor(get(activeSession));
  const plan = planLoader(() => own.getCommitPlan(source, repo));
  onDestroy(plan.stop);

  const reduced = prefersReducedMotion();
  const enter = (node: Element) => (reduced ? fade(node, { duration: 120 }) : fly(node, { y: 4, duration: 200 }));

  let saveOpen = false;
  $: action = source && repo ? stripAction(step.key) : '';
  // Save and Publish read the plan first, again whenever the status moves.
  $: wanted = action === 'save' || action === 'publish';
  $: signature = [step.key, step.count, state?.status, state?.ahead, state?.behind, state?.modified, state?.untracked, state?.branch].join('|');
  $: if (wanted) void reloadFor(signature);
  $: if (action !== 'save') saveOpen = false;

  async function reloadFor(_signature: string) { await plan.load(); }
  // The History's unsaved changes row opens the save panel (#574).
  export function openSave() { if (action === 'save') saveOpen = true; }
  const reload = () => { void plan.load(); };
</script>

<aside class="history-panel" class:open={saveOpen} aria-live="polite">
  <div class="strip">
    <span class="panel-label">{$t('history.next')}</span>
    {#key step.key}
      <span class="panel-step" in:enter>
        <h3 class="panel-title">
          {$t(`history.step.${step.key}.title`)}
          {#if $gitTerms}<span class="git-term" translate="no">{GIT_TERMS[step.key]}</span>{/if}
        </h3>
        <span class="panel-body">{$t(`history.step.${step.key}.body`, { n: step.count })}</span>
      </span>
    {/key}
    {#if action === 'save'}
      <button type="button" class="strip-action" use:ro={'commitChanges'} aria-expanded={saveOpen}
        on:click={() => { saveOpen = !saveOpen; }}>
        {saveOpen ? $t('save.close') : $t('save.open')}
        {#if $gitTerms}<span class="git-term" translate="no">{SAVE_TERMS.save}</span>{/if}
      </button>
    {:else if action === 'publish'}
      <PublishPanel compact {source} {repo} plan={$plan.plan} {actions} {onPull} {reload} />
    {:else if action === 'bringIn' && onPull}
      <button type="button" class="strip-action" use:ro={'pullRepo'} use:hint={{ text: $t('repo.pullTip'), code: PULL_COMMAND }}
        on:click={onPull}>{$t('repo.pull')}</button>
    {/if}
    {#if wanted && $plan.problem}
      <div class="wide"><ErrorExplanation info={$plan.problem} {actions} /></div>
    {/if}
  </div>
  {#if saveOpen}
    <div class="drawer">
      <SavePanel compact {source} {repo} plan={$plan.plan} {actions} {reload} />
    </div>
  {/if}
</aside>

<style>
  /* Narrow windows wrap the strip instead of overlapping it: the step keeps
     a readable width and pushes the action to the next line, the Git terms
     switch drops below the panel, and every text wraps inside its own box. */
  .history-panel {
    flex: 1 1 18em; min-width: 0; display: flex; flex-direction: column; gap: 8px;
    padding: 7px 12px; border: 1px solid var(--border); border-radius: 10px; background: var(--bg-card);
  }
  .strip { min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 10px; }
  .panel-label { flex: none; font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted); }
  .panel-step { flex: 1 1 14em; min-width: min(14em, 100%); display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 10px; row-gap: 2px; }
  .panel-title { margin: 0; min-width: 0; font-size: 14px; font-weight: 650; color: var(--text-primary); display: inline-flex; flex-wrap: wrap; align-items: baseline; column-gap: 6px; overflow-wrap: break-word; }
  .panel-body { min-width: 0; font-size: 13px; line-height: 1.4; color: var(--text-secondary); overflow-wrap: break-word; }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; font-weight: 500; color: var(--text-muted); }
  .strip-action {
    flex: none; margin-left: auto; font: inherit; font-size: 12.5px; font-weight: 600; padding: 3px 12px; border-radius: 10px;
    border: 1px solid var(--border-hover); background: var(--bg-hover); color: var(--text-primary); cursor: pointer;
    display: inline-flex; align-items: baseline; gap: 6px; white-space: nowrap;
  }
  .strip-action:hover { background: var(--bg-row-hover); }
  .wide { flex: 1 0 100%; }
  .drawer { border-top: 1px solid var(--border); padding-top: 8px; }
</style>
