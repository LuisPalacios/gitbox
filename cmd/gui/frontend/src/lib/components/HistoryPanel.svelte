<script lang="ts">
  // The History tab's next step (#548): one line above the graph that names
  // the step that fits the clone's state and where it happens, so the graph
  // keeps the whole width. The save and publish panels grow from it later.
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
</aside>

<style>
  .history-panel {
    flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 10px;
    padding: 7px 12px; border: 1px solid var(--border); border-radius: 10px; background: var(--bg-card);
  }
  .panel-label { flex: none; font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted); }
  .panel-step { min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 10px; row-gap: 2px; }
  .panel-title { margin: 0; font-size: 14px; font-weight: 650; color: var(--text-primary); display: inline-flex; align-items: baseline; gap: 6px; white-space: nowrap; }
  .panel-body { font-size: 13px; line-height: 1.4; color: var(--text-secondary); }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; font-weight: 500; color: var(--text-muted); }
</style>
