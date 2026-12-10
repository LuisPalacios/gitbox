<script lang="ts">
  import type { CredentialStepReport } from './types';
  import { t } from './i18n';

  export let report: CredentialStepReport;
  const stepKey: Record<string, string> = {
    prepare: 'cred.step.prepare',
    reserve: 'cred.step.reserve',
    verify: 'cred.step.verify',
    move: 'cred.step.move',
    save: 'cred.step.save',
    activate: 'cred.step.activate',
    reconfigure: 'cred.step.reconfigure',
    retire: 'cred.step.retire',
    finish: 'cred.step.finish',
  };
  // The fixed codes of the account folder step (pkg/ops FolderExists, …).
  const moveReason: Record<string, string> = {
    exists: 'cred.step.move.exists',
    otherVolume: 'cred.step.move.otherVolume',
    unavailable: 'cred.step.move.unavailable',
    inUse: 'cred.step.move.inUse',
    worktrees: 'cred.step.move.worktrees',
  };
  // tr is the current $t, passed in so a language change redraws the list.
  function detail(step: { name: string; err?: string }, tr: (key: string) => string): string {
    if (step.err === 'offline') return ' · ' + tr('cred.step.offline');
    if (step.name === 'move' && step.err && moveReason[step.err]) return ' · ' + tr(moveReason[step.err]);
    return '';
  }
</script>

{#if report.steps.some(step => !step.ok)}
  <ul class="form-error" aria-live="polite">
    {#each report.steps.filter(step => !step.ok) as step}
      <li>{$t(stepKey[step.name] || 'cred.transitionFailed')}{step.repo ? ' · ' + step.repo : ''}{detail(step, $t)}</li>
    {/each}
  </ul>
{/if}
