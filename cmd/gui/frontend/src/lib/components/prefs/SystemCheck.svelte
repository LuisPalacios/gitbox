<script lang="ts">
  // System check (#475): a page of Preferences › Tools › Diagnostics. It
  // probes the external tools gitbox uses and the credential storage
  // permissions, and shows the background checks and the startup timing.
  // Every opening runs the check again; Check again repeats it. Export
  // diagnostics… shows the exact JSON before saving it.
  import UIIcon from '../../UIIcon.svelte';
  import { onMount } from 'svelte';
  import { slide } from 'svelte/transition';
  import { bridge } from '../../bridge';
  import type { DoctorReport } from '../../bridge';
  import type { CredentialFinding } from '../../types';
  import { t } from '../../i18n';
  import { capabilities } from '../../stores';

  // One-line result, shown next to System check on the options page.
  export let doctorSummary = '';
  export let credentialFindings: CredentialFinding[] = [];

  const stages = ['decode', 'mount', 'snapshot', 'firstRow', 'firstStatus', 'fullStatus', 'firstRemote'];
  let tasks: Awaited<ReturnType<typeof bridge.getScheduledTasks>> = [];
  let timing: Record<string, number> = {};
  let report: DoctorReport | null = null;
  let loading = false;
  let failed = false;
  // A newer run, or leaving the export, makes an older answer stale.
  let generation = 0;

  let exporting = false;
  let preparing = false;
  let saving = false;
  let saved = false;
  let bundleJson = '';
  let exportError: 'doctor.diagnostics.previewError' | 'doctor.diagnostics.saveError' | null = null;

  export async function run() {
    const mine = ++generation;
    exporting = false;
    saving = false;
    loading = true;
    failed = false;
    try {
      const [next, snapshot, marks] = await Promise.all([
        bridge.doctorRun(),
        bridge.getScheduledTasks(),
        bridge.getStartupTiming(),
      ]);
      if (mine !== generation) return;
      report = next;
      tasks = snapshot || [];
      timing = marks || {};
      credentialFindings = next.credentialFindings || [];
    } catch (e) {
      console.error(e);
      if (mine === generation) failed = true;
    } finally {
      if (mine === generation) loading = false;
    }
  }
  onMount(run);

  // Follows the language, so the options page re-reads after a switch.
  $: if (report) doctorSummary = report.allOk ? $t('doctor.allPresent') : $t('doctor.attentionRequired');

  async function openExport() {
    const mine = ++generation;
    exporting = true;
    preparing = true;
    saved = false;
    bundleJson = '';
    exportError = null;
    try {
      const doc = await bridge.previewDiagnostics();
      if (mine === generation) bundleJson = doc;
    } catch {
      if (mine === generation) exportError = 'doctor.diagnostics.previewError';
    } finally {
      if (mine === generation) preparing = false;
    }
  }

  async function save() {
    const mine = generation;
    saving = true;
    saved = false;
    exportError = null;
    try {
      const ok = await bridge.exportDiagnostics(bundleJson);
      if (mine === generation) saved = ok;
    } catch {
      if (mine === generation) exportError = 'doctor.diagnostics.saveError';
    } finally {
      if (mine === generation) saving = false;
    }
  }

  function closeExport() {
    generation++;
    exporting = false;
    preparing = false;
  }

  $: shownStages = stages.filter((stage) => stage in timing);
  $: slowest = Math.max(1, ...shownStages.map((stage) => timing[stage]));
  $: found = report?.tools.filter((tool) => tool.found).length ?? 0;
</script>

<section class="syscheck" aria-labelledby="syscheck-title">
  <header class="sc-head">
    <div class="sc-titles">
      <h3 id="syscheck-title">{$t('settings.systemCheck')}</h3>
      <p class="sc-sub">{$t('prefs.systemCheck.sub')}</p>
    </div>
    <div class="sc-actions">
      {#if $capabilities.diagnostics}
        <button type="button" class="sc-btn" on:click={openExport} disabled={loading || preparing}>{$t('doctor.diagnostics.export')}</button>
      {/if}
      <button type="button" class="sc-btn sc-btn-primary" on:click={run} disabled={loading}>{$t('prefs.systemCheck.again')}</button>
    </div>
  </header>

  {#if exporting}
    <div class="sc-export" transition:slide={{ duration: 150 }}>
      <h4>{$t('doctor.diagnostics.title')}</h4>
      <p class="sc-text">{$t('doctor.diagnostics.description')}</p>
      {#if preparing}<p class="sc-text sc-muted" role="status">{$t('doctor.diagnostics.preparing')}</p>{/if}
      {#if bundleJson}
        <textarea class="sc-json" readonly value={bundleJson} aria-label={$t('doctor.diagnostics.title')}></textarea>
      {/if}
      {#if exportError}<p class="sc-text sc-err" role="alert">{$t(exportError)}</p>{/if}
      {#if saved}<p class="sc-text sc-ok" role="status">{$t('doctor.diagnostics.saved')}</p>{/if}
      <div class="sc-export-actions">
        <button type="button" class="sc-btn" on:click={closeExport} disabled={saving}>{$t('common.cancel')}</button>
        <button type="button" class="sc-btn sc-btn-primary" on:click={save} disabled={!bundleJson || saving}>{$t('doctor.diagnostics.save')}</button>
      </div>
    </div>
  {/if}

  {#if loading && !report}
    <p class="sc-text sc-muted" role="status">{$t('doctor.probing')}</p>
  {:else if failed && !report}
    <p class="sc-text sc-err" role="alert">{$t('prefs.systemCheck.failed')}</p>
  {:else if report}
    <div class="sc-tiles" aria-busy={loading}>
      <div class="sc-tile" class:tile-err={report.missingReq > 0}>
        <span class="tile-value">{found}/{report.tools.length}</span>
        <span class="tile-label">{$t('prefs.systemCheck.toolsFound')}</span>
        <span class="tile-note">
          {#if report.missingReq > 0}{$t(report.missingReq === 1 ? 'doctor.missingReqOne' : 'doctor.missingReqN', { n: report.missingReq })}
          {:else if report.missingOpt > 0}{$t(report.missingOpt === 1 ? 'doctor.missingOptOne' : 'doctor.missingOptN', { n: report.missingOpt })}
          {:else}{$t('prefs.systemCheck.toolsOk')}{/if}
        </span>
      </div>
      <div class="sc-tile" class:tile-err={credentialFindings.length > 0}>
        <span class="tile-value">{credentialFindings.length}</span>
        <span class="tile-label">{$t('credentialAudit.title')}</span>
        <span class="tile-note">{credentialFindings.length === 0 ? $t('credentialAudit.ok') : $t('doctor.attentionRequired')}</span>
      </div>
      <div class="sc-tile">
        <span class="tile-value">{tasks.length}</span>
        <span class="tile-label">{$t('schedule.heading')}</span>
        <span class="tile-note">{$t('prefs.systemCheck.running', { n: tasks.filter((task) => task.inFlight).length })}</span>
      </div>
    </div>

    {#if credentialFindings.length}
      <h4>{$t('credentialAudit.title')}</h4>
      <ul class="sc-rows">
        {#each credentialFindings as finding}
          <li class="sc-row row-err">
            <span class="sc-state state-err"><UIIcon name="x" size={12} /></span>
            <span class="sc-name">{$t(`credentialAudit.problem.${finding.problem}`)}</span>
            <code class="sc-path">{finding.path}</code>
            <span class="sc-detail">{$t(`credentialAudit.hint.${finding.hint}`)}</span>
          </li>
        {/each}
      </ul>
    {/if}

    {#if shownStages.length}
      <h4>{$t('doctor.startup')}</h4>
      <ul class="sc-bars">
        {#each shownStages as stage}
          <li class="sc-bar-row">
            <span class="sc-bar-label">{$t(`doctor.timing.${stage}`)}</span>
            <span class="sc-bar-track"><span class="sc-bar" style="width: {Math.max(1, (timing[stage] / slowest) * 100)}%"></span></span>
            <span class="sc-bar-value">{$t('doctor.milliseconds', { n: timing[stage] })}</span>
          </li>
        {/each}
      </ul>
    {/if}

    {#if tasks.length}
      <h4>{$t('schedule.heading')}</h4>
      <ul class="sc-rows">
        {#each tasks as task (task.name)}
          <li class="sc-row">
            <span class="sc-state" class:state-ok={task.lastResult === 'ok'} aria-hidden="true">{#if !task.inFlight && task.lastResult === 'ok'}<UIIcon name="check" size={12} />{:else}{task.inFlight ? '…' : '·'}{/if}</span>
            <span class="sc-name">{$t(`schedule.${task.name}`)}</span>
            <span class="sc-detail">{task.inFlight ? $t('schedule.running') : $t(`schedule.${task.lastResult || 'pending'}`)}</span>
            {#if task.nextAt}<span class="sc-meta">{$t('schedule.next', { time: new Date(task.nextAt).toLocaleTimeString() })}</span>{/if}
          </li>
        {/each}
      </ul>
    {/if}

    <h4>{$t('credentialAudit.tools')}</h4>
    <ul class="sc-rows">
      {#each report.tools as tool}
        <li class="sc-row" class:row-err={!tool.found && tool.required}>
          <span class="sc-state" class:state-ok={tool.found} class:state-err={!tool.found && tool.required} aria-hidden="true">{#if tool.found}<UIIcon name="check" size={12} />{:else if tool.required}<UIIcon name="x" size={12} />{:else}·{/if}</span>
          <span class="sc-name">{tool.displayName}</span>
          {#if tool.required}<span class="sc-tag">{$t('doctor.required')}</span>{/if}
          {#if tool.found}
            {#if tool.version}<span class="sc-meta">{tool.version}</span>{/if}
            <code class="sc-path">{tool.path}</code>
          {:else}
            <span class="sc-detail">{tool.purpose}</span>
            {#if tool.required && tool.requiredFor}<span class="sc-detail">{$t('doctor.needed', { what: tool.requiredFor })}</span>{/if}
            {#if tool.installHint}<span class="sc-detail">{$t('doctor.install')} <code>{tool.installHint}</code></span>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  /* One type scale: 15px title, 13px names and values, 12px text, 11px
     notes and labels. */
  .syscheck { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--text-secondary); }
  .sc-head { display: flex; align-items: flex-start; gap: 12px; flex-wrap: wrap; padding-bottom: 6px; }
  .sc-titles { flex: 1; min-width: 200px; }
  h3 { margin: 0; font-size: 15px; font-weight: 700; color: var(--text-primary); }
  h4 { margin: 14px 0 6px; font-size: 11px; font-weight: 700; letter-spacing: 0.05em; text-transform: uppercase; color: var(--text-muted); }
  .sc-sub, .sc-text { margin: 2px 0 0; font-size: 12px; line-height: 1.5; }
  .sc-muted { color: var(--text-muted); }
  .sc-ok { color: var(--ring-accent); font-weight: 600; }
  .sc-err { color: var(--alert); font-weight: 600; }
  .sc-actions, .sc-export-actions { display: flex; gap: 6px; }
  .sc-export-actions { justify-content: flex-end; margin-top: 8px; }
  .sc-btn {
    padding: 4px 12px; font: inherit; font-size: 12px; border-radius: 6px; cursor: pointer; white-space: nowrap;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-primary);
  }
  .sc-btn:hover:enabled { background: var(--bg-hover); }
  .sc-btn-primary { background: var(--bg-hover); }
  .sc-btn:disabled { opacity: 0.55; cursor: default; }
  .sc-export { padding: 10px 12px; border: 1px solid var(--border); border-radius: 8px; background: var(--bg-card); }
  .sc-export h4 { margin-top: 0; }
  .sc-json {
    box-sizing: border-box; width: 100%; height: 34vh; min-height: 200px; margin-top: 8px; padding: 10px;
    border: 1px solid var(--border); border-radius: 6px; background: var(--bg-base); color: var(--text-primary);
    font: 12px/1.45 ui-monospace, Menlo, Consolas, monospace; white-space: pre; resize: vertical;
  }
  .sc-tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 8px; margin-top: 6px; }
  .sc-tile {
    display: flex; flex-direction: column; gap: 2px; padding: 10px 12px; border-radius: 8px;
    border: 1px solid var(--border); background: var(--bg-card);
  }
  .tile-err { border-color: var(--alert); background: rgba(var(--alert-rgb), 0.06); }
  .tile-value { font-size: 15px; font-weight: 700; color: var(--text-primary); font-variant-numeric: tabular-nums; }
  .tile-label { font-size: 12px; font-weight: 600; color: var(--text-primary); }
  .tile-note { font-size: 11px; color: var(--text-muted); }
  ul { list-style: none; margin: 0; padding: 0; }
  .sc-rows { display: flex; flex-direction: column; border: 1px solid var(--border); border-radius: 8px; background: var(--bg-card); }
  .sc-row { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; padding: 6px 10px; border-top: 1px solid var(--border); }
  .sc-row:first-child { border-top: none; }
  .row-err { background: rgba(var(--alert-rgb), 0.06); }
  .sc-state { width: 12px; flex-shrink: 0; display: inline-flex; justify-content: center; font-size: 12px; font-weight: 800; color: var(--text-muted); }
  .state-ok { color: var(--ring-accent); }
  .state-err { color: var(--alert); }
  .sc-name { font-size: 13px; font-weight: 600; color: var(--text-primary); }
  .sc-tag {
    font-size: 11px; padding: 0 5px; border-radius: 3px; background: var(--bg-hover); color: var(--text-muted);
  }
  .sc-meta { font-size: 11px; color: var(--text-muted); font-variant-numeric: tabular-nums; }
  .sc-detail { font-size: 12px; color: var(--text-muted); }
  .sc-path, .sc-detail code {
    font: 11px ui-monospace, Menlo, Consolas, monospace; color: var(--text-dim);
    min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1 1 160px;
  }
  .sc-detail code { flex: none; padding: 0 4px; border-radius: 3px; background: var(--bg-hover); color: var(--text-primary); }
  .sc-bars { display: flex; flex-direction: column; gap: 4px; }
  .sc-bar-row { display: grid; grid-template-columns: minmax(120px, 210px) 1fr 64px; align-items: center; gap: 10px; }
  .sc-bar-label { font-size: 12px; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sc-bar-track { height: 8px; border-radius: 4px; background: var(--bg-hover); overflow: hidden; }
  .sc-bar { display: block; height: 100%; border-radius: 4px; background: var(--logo-light); }
  .sc-bar-value { font-size: 11px; color: var(--text-muted); text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
