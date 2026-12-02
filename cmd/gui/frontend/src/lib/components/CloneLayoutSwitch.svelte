<script lang="ts">
  // The opened clone's mini layout switch (#547): three icons that move the
  // clone beside the list, over it or under its row. It saves the same
  // global.clone_layout as Preferences, so both always agree.
  import { t } from '../i18n';
  import { CLONE_LAYOUTS } from '../bridge';
  import type { CloneLayout } from '../bridge';

  export let layout: CloneLayout;
  export let onSelect: (layout: CloneLayout) => void;

  const labels: Record<CloneLayout, string> = {
    split: 'settings.cloneLayoutSplit', page: 'settings.cloneLayoutPage', inline: 'settings.cloneLayoutInline',
  };

  // Arrow keys move the choice, as in any radio group.
  function onKey(event: KeyboardEvent, index: number) {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = CLONE_LAYOUTS[(index + step + CLONE_LAYOUTS.length) % CLONE_LAYOUTS.length];
    onSelect(next);
  }
</script>

<div class="layout-switch" role="radiogroup" aria-label={$t('detail.layoutSwitch')}>
  {#each CLONE_LAYOUTS as choice, i (choice)}
    <button type="button" role="radio" aria-checked={layout === choice} tabindex={layout === choice ? 0 : -1}
      title={$t(labels[choice])} aria-label={$t(labels[choice])}
      on:click|stopPropagation={() => onSelect(choice)} on:keydown={(e) => onKey(e, i)}>
      <svg viewBox="0 0 16 12" aria-hidden="true">
        <rect class="frame" x="0.75" y="0.75" width="14.5" height="10.5" rx="1.5" />
        {#if choice === 'split'}
          <line class="ink" x1="6.5" y1="1" x2="6.5" y2="11" />
          <line class="ink" x1="2.5" y1="4" x2="5" y2="4" />
          <line class="ink" x1="2.5" y1="6.5" x2="5" y2="6.5" />
          <rect class="fill" x="8" y="2.5" width="5.5" height="7" rx="0.6" />
        {:else if choice === 'page'}
          <rect class="fill" x="2.5" y="2.5" width="11" height="7" rx="0.6" />
        {:else}
          <line class="ink" x1="2.5" y1="3" x2="13.5" y2="3" />
          <rect class="fill" x="3.5" y="4.5" width="10" height="3.5" rx="0.6" />
          <line class="ink" x1="2.5" y1="9.5" x2="13.5" y2="9.5" />
        {/if}
      </svg>
    </button>
  {/each}
</div>

<style>
  .layout-switch {
    flex: none; display: inline-flex; align-items: center; gap: 1px; padding: 2px;
    border: 1px solid var(--border); border-radius: 6px;
  }
  .layout-switch button {
    display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 20px; padding: 0;
    border: none; border-radius: 4px; background: transparent; color: var(--text-muted); cursor: pointer;
  }
  .layout-switch button:hover { color: var(--text-primary); background: var(--bg-hover); }
  .layout-switch button[aria-checked="true"] { color: var(--text-primary); background: var(--bg-hover); }
  .layout-switch button:focus-visible { outline: 2px solid var(--border-hover); outline-offset: 1px; }
  svg { width: 16px; height: 12px; display: block; }
  .frame { fill: none; stroke: currentColor; stroke-width: 1.2; }
  .ink { stroke: currentColor; stroke-width: 1.2; stroke-linecap: round; }
  .fill { fill: currentColor; opacity: 0.55; }
  button[aria-checked="true"] .fill { opacity: 0.9; }
</style>
