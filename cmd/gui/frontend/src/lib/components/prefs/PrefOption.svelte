<script lang="ts">
  // One option of the Preferences page (#475): its label, its control, and
  // a help button that opens a plain-language explanation inline below it.
  import { slide } from 'svelte/transition';
  import { t } from '../../i18n';
  import type { PrefOption } from '../../prefs';

  export let option: PrefOption;
  // Set when the control is a group of buttons rather than one field, so
  // the label names the group for assistive technology.
  export let group = false;

  let open = false;
  $: labelId = `pref-${option.id}-label`;
  $: helpId = `pref-${option.id}-help`;
</script>

<div class="pref-option" data-option={option.id} role={group ? 'group' : undefined} aria-labelledby={group ? labelId : undefined}>
  <div class="pref-row">
    <div class="pref-label">
      <span id={labelId}>{$t(option.label)}</span>
      <button type="button" class="pref-help-btn" aria-expanded={open} aria-controls={helpId}
        aria-label={$t('prefs.helpFor', { name: $t(option.label) })} on:click={() => (open = !open)}>?</button>
    </div>
    <div class="pref-control"><slot /></div>
  </div>
  {#if open}
    <p class="pref-help" id={helpId} transition:slide={{ duration: 120 }}>{$t(option.help, option.helpVars)}</p>
  {/if}
  <slot name="below" />
</div>

<style>
  .pref-option { padding: 10px 0; border-top: 1px solid var(--border); }
  .pref-option:first-child { border-top: none; }
  .pref-row { display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
  .pref-label { display: flex; align-items: center; gap: 6px; width: 190px; flex-shrink: 0; font-size: 13px; font-weight: 600; color: var(--text-primary); }
  .pref-control { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 12px; }
  .pref-help-btn {
    width: 16px; height: 16px; padding: 0; flex-shrink: 0; border-radius: 50%;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-muted);
    font-size: 10px; font-weight: 700; line-height: 1; cursor: pointer;
  }
  .pref-help-btn:hover, .pref-help-btn[aria-expanded="true"] { color: var(--text-primary); background: var(--bg-hover); }
  .pref-help-btn:focus-visible { outline: 1px solid var(--border-hover); outline-offset: 1px; }
  .pref-help {
    margin: 8px 0 0 0; padding: 8px 10px; max-width: 620px; border-radius: 6px;
    background: var(--bg-hover); color: var(--text-secondary); font-size: 12px; line-height: 1.5;
  }
  @container content (max-width: 620px) { .pref-label { width: 100%; } }
</style>
