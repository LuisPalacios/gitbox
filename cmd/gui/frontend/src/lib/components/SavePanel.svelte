<script lang="ts">
  // Save version (#550): the selected files as a new version (git commit),
  // under the account's identity, on the happy path only. Go decides; a
  // refusal shows a lock and one sentence, never red, and hands anything
  // off the happy path to the terminal. Compact inside the History strip,
  // full on the Changes tab.
  import UIIcon from '../UIIcon.svelte';
  import { onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { fade, slide } from 'svelte/transition';
  import { bridgeFor } from '../bridge';
  import { activeSession } from '../stores';
  import { t } from '../i18n';
  import { gitTerms } from '../gitterms';
  import { ro } from '../ro';
  import { caughtIssue, errorInfo } from '../explain';
  import type { ErrorActions, ErrorInfo } from '../explain';
  import { prefersReducedMotion } from '../graph';
  import {
    SAVE_TERMS, defaultSelection, isSaveShortcut, keepSelection, planFiles, saveBlock, selectedPaths, shortHash,
  } from '../save';
  import ErrorExplanation from './ErrorExplanation.svelte';
  import type { CommitFile, CommitPlan } from '../types';

  export let source: string;
  export let repo: string;
  export let plan: CommitPlan | null;
  export let compact = false;
  export let actions: ErrorActions = {};
  export let accountKey: string | undefined = undefined;
  // reload reads the plan again: after a save, or a refusal that means the
  // clone moved under the panel.
  export let reload: () => void = () => {};

  const own = bridgeFor(get(activeSession));
  const reduced = prefersReducedMotion();
  const motion = (node: Element) => (reduced ? fade(node, { duration: 120 }) : slide(node, { duration: 160 }));
  const shortcutKey = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform ?? '') ? '⌘↩' : 'Ctrl+Enter';

  let message = '';
  let picked = new Set<string>();
  let known = new Set<string>();
  let saving = false;
  let saved = '';
  let refusal = '';
  let issue: ErrorInfo | null = null;
  let alive = true;
  onDestroy(() => { alive = false; });

  $: files = planFiles(plan);
  // A fresh plan keeps my picks; a file new to the list starts at its default.
  $: adopt(files);
  function adopt(list: CommitFile[]) {
    picked = known.size === 0 ? defaultSelection(list) : keepSelection(list, picked, known);
    known = new Set(list.map((f) => f.path));
  }
  $: block = saveBlock(plan, picked.size, message);
  // The plan's own refusal explains itself; nothing picked and no message
  // wait quietly until I try to save.
  $: shownBlock = refusal || plan?.blocked || '';
  $: checks = plan?.checks ?? [];

  function toggle(path: string) {
    const next = new Set(picked);
    if (next.has(path)) next.delete(path); else next.add(path);
    picked = next;
    refusal = '';
  }

  function pickAll(on: boolean) {
    picked = on ? new Set(files.map((f) => f.path)) : new Set();
    refusal = '';
  }

  async function save() {
    if (saving || !plan) return;
    issue = null;
    saved = '';
    if (block) { refusal = block; return; }
    refusal = '';
    saving = true;
    try {
      const result = await own.commitChanges(source, repo, message, selectedPaths(files, picked), plan.head);
      if (!alive) return;
      if (result.hash) {
        saved = result.hash;
        message = '';
        known = new Set();
        reload();
      } else if (result.blocked) {
        refusal = result.blocked;
        if (result.blocked === 'changedSincePlan' || result.blocked === 'selectionChanged') reload();
      } else if (result.error || result.problem) {
        issue = errorInfo(result.problem, result.error);
      }
    } catch (e) {
      if (alive) issue = caughtIssue(e);
    } finally {
      if (alive) saving = false;
    }
  }

  function onKey(event: KeyboardEvent) {
    if (!isSaveShortcut(event)) return;
    event.preventDefault();
    void save();
  }

  function kindMark(kind: string): string {
    return kind === 'deleted' ? '−' : kind === 'added' || kind === 'untracked' ? '+' : kind === 'renamed' ? '→' : '~';
  }
</script>

<section class="save" class:compact aria-label={$t('save.title')} transition:motion>
  {#if !plan}
    <p class="note">{$t('save.loading')}</p>
  {:else}
    <div class="identity" title={$t('save.identityTip')}>
      <span class="identity-label">{$t('save.savedAs')}</span>
      <span class="identity-who" translate="no">{plan.name} <span class="identity-email">&lt;{plan.email}&gt;</span></span>
      {#if plan.verified}
        <span class="badge ok"><UIIcon name="check" size={11} inline /> {$t('save.identityOk')}</span>
      {:else}
        <span class="badge wait"><svg class="lock" viewBox="0 0 12 14" aria-hidden="true"><rect x="1.5" y="6" width="9" height="7" rx="1.5" /><path d="M3.5 6V4.2a2.5 2.5 0 0 1 5 0V6" /></svg> {$t('save.identityBad')}</span>
      {/if}
      {#if plan.signed}<span class="badge ok">{$t('save.signed')}</span>{/if}
    </div>

    {#if files.length === 0}
      <p class="note">{$t('save.nothing')}</p>
    {:else}
      <div class="files-head">
        <span class="section">{$t('save.files')}</span>
        <span class="count">{$t('save.filesCount', { n: picked.size, total: files.length })}</span>
        <button type="button" class="link" on:click={() => pickAll(picked.size < files.length)}>
          {picked.size < files.length ? $t('save.all') : $t('save.none')}
        </button>
      </div>
      <ul class="files">
        {#each files as file (file.path)}
          <li>
            <label class="file">
              <input type="checkbox" checked={picked.has(file.path)} on:change={() => toggle(file.path)} disabled={saving} />
              <span class="mark" class:added={file.kind === 'added' || file.untracked} class:deleted={file.kind === 'deleted'} aria-hidden="true">{kindMark(file.kind)}</span>
              <span class="path" translate="no">{file.path}</span>
              {#if file.origPath}<span class="was" translate="no">{$t('save.renamedFrom', { path: file.origPath })}</span>{/if}
              {#if file.untracked}<span class="tag">{$t('save.new')}{#if $gitTerms}<span class="git-term inline" translate="no">{SAVE_TERMS.untracked}</span>{/if}</span>{/if}
            </label>
          </li>
        {/each}
      </ul>

      <label class="message">
        <span class="section">{$t('save.message')}</span>
        <textarea bind:value={message} rows={compact ? 2 : 4} placeholder={$t('save.messagePlaceholder')} maxlength="65536"
          on:keydown={onKey} on:input={() => { if (refusal === 'emptyMessage') refusal = ''; }} disabled={saving}></textarea>
      </label>
    {/if}

    {#if !compact && checks.length > 0}
      <ul class="checks" aria-label={$t('save.checks')}>
        {#each checks as check (check.key)}
          <li class:ok={check.ok}>
            {#if check.ok}<UIIcon name="check" size={12} inline />{:else}<svg class="lock" viewBox="0 0 12 14" aria-hidden="true"><rect x="1.5" y="6" width="9" height="7" rx="1.5" /><path d="M3.5 6V4.2a2.5 2.5 0 0 1 5 0V6" /></svg>{/if} {$t(`save.check.${check.key}`)}
          </li>
        {/each}
      </ul>
    {/if}

    {#if shownBlock}
      <p class="blocked" role="status" in:motion><svg class="lock" viewBox="0 0 12 14" aria-hidden="true"><rect x="1.5" y="6" width="9" height="7" rx="1.5" /><path d="M3.5 6V4.2a2.5 2.5 0 0 1 5 0V6" /></svg> {$t(`save.blocked.${shownBlock}`)}</p>
    {/if}
    {#if issue}
      <ErrorExplanation info={issue} {accountKey} {actions} />
    {/if}
    {#if saved}
      <p class="done" role="status" in:motion>
        {#if $gitTerms}{$t('save.savedHash', { hash: shortHash(saved) })}{:else}{$t('save.saved')}{/if}
      </p>
    {/if}

    {#if files.length > 0}
      <div class="actions">
        <button type="button" class="primary" use:ro={'commitChanges'} on:click={save}
          disabled={saving || !!plan.blocked || plan.readOnly}>
          {saving ? $t('save.saving') : $t('save.button')}
          {#if $gitTerms}<span class="git-term" translate="no">{SAVE_TERMS.save}</span>{/if}
        </button>
        <span class="hint">{$t('save.shortcut', { key: shortcutKey })}</span>
      </div>
    {/if}
  {/if}
</section>

<style>
  .save { display: flex; flex-direction: column; gap: 8px; min-width: 0; font-size: 13px; }
  .save.compact { gap: 6px; }
  .note { margin: 0; font-size: 12px; color: var(--text-muted); }
  .identity { display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px 8px; min-width: 0; }
  .identity-label { font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted); }
  .identity-who { color: var(--text-primary); font-weight: 600; overflow-wrap: anywhere; }
  .identity-email { color: var(--text-secondary); font-weight: 400; }
  .badge { font-size: 11px; line-height: 16px; padding: 0 7px; border-radius: 999px; border: 1px solid var(--border); color: var(--text-secondary); white-space: nowrap; }
  .badge.ok { color: var(--text-primary); }
  .badge.wait { color: var(--text-muted); }
  .section { font-size: 11px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--text-muted); }
  .files-head { display: flex; align-items: baseline; gap: 10px; }
  .count { font-size: 12px; color: var(--text-secondary); font-variant-numeric: tabular-nums; }
  .link { margin-left: auto; font: inherit; font-size: 12px; background: none; border: none; padding: 0; color: var(--text-secondary); cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }
  .link:hover { color: var(--text-primary); }
  .files { list-style: none; margin: 0; padding: 0; max-height: 220px; overflow-y: auto; }
  .compact .files { max-height: 132px; }
  .file { display: flex; align-items: center; gap: 7px; padding: 2px 0; min-width: 0; cursor: pointer; }
  .mark { width: 12px; text-align: center; font-weight: 700; color: var(--text-secondary); flex: none; }
  .mark.added { color: var(--state-success); }
  .mark.deleted { color: var(--text-muted); }
  .path { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 12px; color: var(--text-repo); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .was { font-size: 11px; color: var(--text-muted); white-space: nowrap; }
  .tag { font-size: 11px; color: var(--text-muted); white-space: nowrap; }
  .git-term { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 11px; font-weight: 500; color: var(--text-muted); }
  .git-term.inline { margin-left: 5px; }
  .message { display: flex; flex-direction: column; gap: 4px; }
  textarea {
    font: inherit; font-size: 13px; resize: vertical; min-height: 2.6em; padding: 6px 8px; border-radius: 8px;
    border: 1px solid var(--border); background: var(--bg-base); color: var(--text-primary);
  }
  textarea:focus { outline: none; border-color: var(--border-hover); }
  .checks { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 12px; color: var(--text-muted); }
  .checks li.ok { color: var(--text-secondary); }
  /* A refusal is a calm sentence with a lock, never an alarm. */
  .blocked { margin: 0; font-size: 12.5px; color: var(--text-secondary); display: flex; gap: 6px; align-items: baseline; }
  .lock { width: 10px; height: 12px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.4; opacity: 0.8; }
  .done { margin: 0; font-size: 12.5px; color: var(--text-primary); }
  .actions { display: flex; align-items: center; gap: 10px; }
  .primary {
    font: inherit; font-size: 12.5px; font-weight: 600; padding: 5px 14px; border-radius: 10px; cursor: pointer;
    border: 1px solid var(--border-hover); background: var(--bg-hover); color: var(--text-primary);
    display: inline-flex; align-items: baseline; gap: 6px;
  }
  .primary:hover:not(:disabled) { background: var(--bg-row-hover); }
  .primary:disabled { cursor: default; opacity: 0.55; }
  .hint { font-size: 11px; color: var(--text-muted); }
</style>
