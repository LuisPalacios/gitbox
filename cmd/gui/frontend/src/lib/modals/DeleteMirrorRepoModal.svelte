<script lang="ts">
  // Confirm removing one repo from a mirror group.
  import { fade, slide } from 'svelte/transition';
  import { bridgeFor } from '../bridge';
  import { pushNotice, errorText } from '../notices';
  import { t } from '../i18n';
  import Rich from '../Rich.svelte';
  import { dismiss } from '../dismiss';
  import { activeSession } from '../stores';
  import { get } from 'svelte/store';

  export let deleteMode: boolean;

  let deleteMirrorRepoConfirm: { mirrorKey: string; repoKey: string } | null = null;

  export function ask(mirrorKey: string, repoKey: string) {
    deleteMirrorRepoConfirm = { mirrorKey, repoKey };
  }

  async function confirmDeleteMirrorRepo() {
    // The session the action started in (#381), captured before any await.
    const session = get(activeSession);
    const api = bridgeFor(session);
    if (!deleteMirrorRepoConfirm) return;
    try {
      await api.deleteMirrorRepo(deleteMirrorRepoConfirm.mirrorKey, deleteMirrorRepoConfirm.repoKey);
      session.configStore.set(await api.reloadConfig());
    } catch (e: any) {
      pushNotice('error', $t('notice.mirrorRepoDeleteFailed'), [errorText(e)]);
    }
    deleteMirrorRepoConfirm = null;
    deleteMode = false;
  }
</script>

{#if deleteMirrorRepoConfirm}
  <div class="overlay" use:dismiss={() => deleteMirrorRepoConfirm = null} transition:fade={{ duration: 120 }}>
    <div class="modal modal-confirm" role="dialog" aria-modal="true" transition:slide={{ duration: 180 }}>
      <div class="modal-head"><h3>{$t('mirrorRepo.removeTitle')}</h3></div>
      <div class="modal-body">
        <p class="delete-warning"><Rich key="mirrorRepo.removeConfirm" vars={{ repo: deleteMirrorRepoConfirm.repoKey, mirror: deleteMirrorRepoConfirm.mirrorKey }} /></p>
      </div>
      <div class="modal-foot">
        <button class="btn-cancel" on:click={() => deleteMirrorRepoConfirm = null}>{$t('common.cancel')}</button>
        <button class="btn-danger" on:click={confirmDeleteMirrorRepo}>{$t('common.remove')}</button>
      </div>
    </div>
  </div>
{/if}

<style>

</style>
