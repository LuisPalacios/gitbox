<script lang="ts">
  import UIIcon from '../UIIcon.svelte';
  // Only merged branches can be deleted from this preview.
  import { fade, slide } from 'svelte/transition';
  import { bridge, bridgeFor } from '../bridge';
  import { pushNotice } from '../notices';
  import { t } from '../i18n';
  import { ro } from '../ro';
  import { activeSession } from '../stores';
  import { get } from 'svelte/store';
  import { dismiss } from '../dismiss';

  export let closeActionMenu: () => void;

  let sweepModal: { sourceKey: string; repoKey: string; preview: Awaited<ReturnType<typeof bridge.previewSweep>>; merged: string[]; gone: string[]; squashed: string[]; terminal?: () => void; } | null = null;
  let sweepBusy = false;

  export async function sweepBranches(sourceKey: string, repoKey: string, terminal?: () => void) {
    closeActionMenu();
    const preview = await bridge.previewSweep(sourceKey, repoKey);
    if (preview.error) {
      pushNotice('error', $t('notice.sweepFailed'), [preview.error]);
      return;
    }
    const merged = preview.merged || [];
    const gone = preview.gone || [];
    const squashed = preview.squashed || [];
    if (merged.length === 0 && gone.length === 0 && squashed.length === 0) {
      pushNotice('info', $t('notice.sweepNone'), [repoKey]);
      return;
    }
    sweepModal = { sourceKey, repoKey, preview, merged, gone, squashed, terminal };
  }

  $: sweepTotal = sweepModal?.merged.length ?? 0;
  $: manual = !!(sweepModal?.gone.length || sweepModal?.squashed.length);

  async function confirmSweepAction() {
    // The session the action started in (#381), captured before any await.
    const session = get(activeSession);
    const api = bridgeFor(session);
    const selection = sweepModal;
    if (!selection?.preview.id || sweepBusy) return;
    sweepBusy = true;
    const result = await api.confirmSweep(selection.sourceKey, selection.repoKey, selection.preview)
      .finally(() => { sweepBusy = false; });
    if (sweepModal === selection) sweepModal = manual ? { ...selection, merged: [] } : null;
    if (result.error) {
      pushNotice('error', $t('notice.sweepFailed'), [result.error]);
    }
    if (result.skipped?.length) {
      pushNotice('info', $t('notice.sweepSkipped'), [result.skipped.join(', ')]);
    }
    if (result.deleted?.length > 0) {
      pushNotice('success', $t('notice.swept'), [$t(result.deleted.length === 1 ? 'notice.sweptOne' : 'notice.sweptN', { n: result.deleted.length }), result.deleted.join(', ')]);
    }
    api.getAllStatus().then(results => { session.applyStatusResults(results); });
  }
</script>

{#if sweepModal}
  <div class="overlay" use:dismiss={() => sweepModal = null} transition:fade={{ duration: 120 }}>
    <div class="modal modal-sweep" role="dialog" aria-modal="true" transition:slide={{ duration: 180 }}>
      <div class="modal-head modal-head-sweep">
        <h3>{$t('sweep.title')}</h3>
        <button class="btn-x" on:click={() => sweepModal = null} aria-label={$t('common.close')} title={$t('common.close')}><UIIcon name="x" size={16} /></button>
      </div>
      <div class="modal-body">
        <p class="sweep-repo-name">{$t('sweep.clone', { repo: sweepModal.repoKey })}</p>
        {#if manual}<p class="sweep-explain">{$t('sweep.manual')}</p>{/if}
        {#if sweepModal.gone.length > 0}
          <div class="sweep-group">
            <span class="sweep-label sweep-label-gone">{$t('sweep.gone', { n: sweepModal.gone.length })}</span>
            <span class="sweep-hint">{$t('sweep.goneHint')}</span>
            <ul class="sweep-list">{#each sweepModal.gone as b}<li>{b}</li>{/each}</ul>
          </div>
        {/if}
        {#if sweepModal.merged.length > 0}
          <div class="sweep-group">
            <span class="sweep-label sweep-label-merged">{$t('sweep.merged', { n: sweepModal.merged.length })}</span>
            <span class="sweep-hint">{$t('sweep.mergedHint')}</span>
            <ul class="sweep-list">{#each sweepModal.merged as b}<li>{b}</li>{/each}</ul>
          </div>
        {/if}
        {#if sweepModal.squashed.length > 0}
          <div class="sweep-group">
            <span class="sweep-label sweep-label-squashed">{$t('sweep.squashed', { n: sweepModal.squashed.length })}</span>
            <span class="sweep-hint">{$t('sweep.squashedHint')}</span>
            <ul class="sweep-list">{#each sweepModal.squashed as b}<li>{b}</li>{/each}</ul>
          </div>
        {/if}
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" on:click={() => sweepModal = null}>{$t(sweepTotal ? 'common.cancel' : 'common.close')}</button>
        {#if manual && sweepModal.terminal}
          <button class="btn-cancel" on:click={sweepModal.terminal}>{$t('notice.openTerminal')}</button>
        {/if}
        {#if sweepTotal > 0}
          <button use:ro={'confirmSweep'} class="btn-sweep-confirm" on:click={confirmSweepAction} disabled={sweepBusy || !sweepModal.preview.id}>
            {sweepBusy ? $t('sweep.sweeping') : $t(sweepTotal === 1 ? 'sweep.deleteOne' : 'sweep.deleteN', { n: sweepTotal })}
          </button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  /* ── Sweep modal ── */
  .modal-sweep { width: 420px; }
  .modal-head-sweep { border-bottom-color: rgba(var(--state-attention-rgb), 0.27); }
  .modal-head-sweep h3 { color: var(--state-attention); }
  .sweep-repo-name { font-size: 13px; font-weight: 600; color: var(--text-primary); margin: 0 0 8px; }
  .sweep-explain { font-size: 12px; color: var(--text-secondary); margin: 0 0 12px; line-height: 1.5; }
  .sweep-group { margin-bottom: 10px; }
  .sweep-label { font-size: 12px; font-weight: 600; display: block; margin-bottom: 2px; }
  .sweep-label-merged { color: var(--state-success); }
  .sweep-label-gone { color: var(--state-attention); }
  .sweep-label-squashed { color: var(--state-done); }
  .sweep-hint { font-size: 11px; color: var(--text-muted); display: block; margin-bottom: 4px; }
  .sweep-list {
    margin: 0; padding: 0 0 0 16px; font-size: 12px; color: var(--state-danger);
    list-style: disc; max-height: 120px; overflow-y: auto;
  }
  .sweep-list li { margin: 1px 0; }
  .btn-sweep-confirm {
    padding: 6px 12px; background: var(--fill-attention); border: none; color: #fff;
    border-radius: 6px; cursor: pointer; font-size: 12px; font-weight: 600;
  }
  .btn-sweep-confirm:hover:not(:disabled) { filter: brightness(1.12); }
  .btn-sweep-confirm:disabled { opacity: 0.5; cursor: default; }
</style>
