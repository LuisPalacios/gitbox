<script lang="ts">
  // The History tab's side panel (#548): the one next step that fits the
  // clone's state. The save and publish panels fill it in later work; for
  // now it explains each state and where the step happens.
  import { fade, fly } from 'svelte/transition';
  import { t } from '../i18n';
  import { gitTerms } from '../gitterms';
  import { GIT_TERMS, prefersReducedMotion } from '../graph';
  import type { Step } from '../graph';

  export let step: Step;

  const reduced = prefersReducedMotion();
  const enter = (node: Element) => (reduced ? fade(node, { duration: 120 }) : fly(node, { y: 4, duration: 200 }));
</script>

<aside class="history-panel" aria-live="polite">
  <div class="panel-label">{$t('history.next')}</div>
  {#key step.key}
    <div class="panel-step" class:calm={step.key === 'upToDate'} in:enter>
      <h3 class="panel-title">
        {$t(`history.step.${step.key}.title`)}
        {#if $gitTerms}<span class="git-term" translate="no">{GIT_TERMS[step.key]}</span>{/if}
      </h3>
      <p class="panel-body">{$t(`history.step.${step.key}.body`, { n: step.count })}</p>
    </div>
  {/key}
</aside>

<style>
  .history-panel {
    align-self: start; padding: 14px 16px; border: 1px solid var(--border); border-radius: 12px;
    background: var(--bg-card); min-width: 0;
  }
  .panel-label { font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted); margin-bottom: 6px; }
  .panel-title { margin: 0 0 6px; font-size: 15px; font-weight: 650; color: var(--text-primary); display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px; }
  .panel-body { margin: 0; font-size: 13px; line-height: 1.45; color: var(--text-secondary); }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; font-weight: 500; color: var(--text-muted); }
</style>
