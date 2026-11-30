<script lang="ts">
  // Delete mode (#476): while the top bar's trash toggle is on, this strip
  // at the top of the card says what the small ✕ buttons do and offers a
  // way out. Every ✕ still opens its confirmation.
  import { t } from '../i18n';
  import Rich from '../Rich.svelte';

  export let deleteMode: boolean;
  export let onExit: () => void;
</script>

{#if deleteMode}
  <div class="delete-mode-banner" role="status">
    <span class="delete-mode-msg"><Rich key="deleteMode.banner" /></span>
    <button type="button" class="delete-mode-exit" on:click={onExit}>{$t('deleteMode.exit')}</button>
  </div>
{/if}

<style>
  .delete-mode-banner {
    display: flex; align-items: center; flex-wrap: wrap; gap: 6px 10px;
    padding: 7px 12px; font-size: 12px; line-height: 1.35; color: var(--text-primary);
    background: rgba(var(--alert-rgb), 0.1); border-bottom: 1px solid rgba(var(--alert-rgb), 0.35);
  }
  .delete-mode-msg { flex: 1 1 200px; min-width: 0; }
  .delete-mode-msg :global(strong) { color: var(--alert); }
  .delete-mode-exit {
    padding: 3px 12px; border: 1px solid var(--alert); border-radius: 6px; background: transparent;
    color: var(--alert); font-size: 12px; font-weight: 600; cursor: pointer; white-space: nowrap;
  }
  .delete-mode-exit:hover { background: var(--alert); color: #fff; }
  .delete-mode-exit:focus-visible { outline: 1px solid var(--alert); outline-offset: 1px; }
</style>
