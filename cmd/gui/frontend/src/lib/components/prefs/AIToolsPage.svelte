<script lang="ts">
  // The AI tools manager (#610): every AI tool Gitbox knows on this
  // computer, a page of the content view opened from Preferences › AI tools,
  // like the Terminals manager (#598). It lists the detected tools, the ones
  // no longer installed and the user's own, and sets the default, hides and
  // shows any tool, adds, edits and deletes the user's tools, and re-detects.
  // Each action saves the whole list through saveAIHarnesses (#608), which
  // keeps one default and never overwrites other config changes (#240).
  // Detected tools can be hidden but not deleted or edited: the sync owns
  // them. The fields the user does not edit, `missing` among them, pass
  // through as received; the next sync corrects `missing`.

  import type { AIHarnessInfo } from '../../types';
  import { bridge } from '../../bridge';
  import { errorText } from '../../notice-list';
  import BrandIcon, { harnessLogo } from '../../BrandIcon.svelte';
  import UIIcon from '../../UIIcon.svelte';
  import { t, type Vars } from '../../i18n';

  // kind is optional: absent is a command-line tool, 'desktop' a desktop app
  // (#611). The page groups by it, so desktop apps fit without a redesign.
  type AITool = AIHarnessInfo & { kind?: string };

  export let tools: AITool[] = [];
  export let onSave: (tools: AITool[]) => Promise<void>;
  // onRedetected hands the re-detected list to the window's config store.
  export let onRedetected: (tools: AITool[]) => void = () => {};
  export let onBack: () => void;

  let busy = false;
  // Status line after an action: a catalog key plus its placeholders, so it
  // follows a language change while it is visible.
  let statusKey = '';
  let statusVars: Vars = {};

  const copy = (list: AITool[]): AITool[] => (list || []).map(h => ({ ...h, ...(h.args ? { args: [...h.args] } : {}) }));

  let draft: AITool[] = [];
  $: draft = copy(tools);

  $: cliTools = draft.filter(h => h.kind !== 'desktop');
  $: desktopTools = draft.filter(h => h.kind === 'desktop');
  $: hasDefault = draft.some(h => h.default);

  // The inline editor and the add row: name, command and the arguments,
  // one per line, so an argument with spaces keeps them.
  type Form = { name: string; command: string; args: string };
  let editing: string | null = null;
  let editForm: Form = { name: '', command: '', args: '' };
  let addForm: Form | null = null;

  const argLines = (text: string): string[] => text.split('\n').map(a => a.trim()).filter(a => a !== '');
  const formReady = (f: Form | null) => !!f && !!f.name.trim() && !!f.command.trim();

  async function setDefault(name: string) {
    draft = draft.map(h => ({ ...h, default: h.name === name }));
    await persist('aiTools.page.defaultUpdated');
  }

  async function clearDefault() {
    draft = draft.map(h => ({ ...h, default: false }));
    await persist('aiTools.page.defaultCleared');
  }

  async function toggleHidden(name: string) {
    draft = draft.map(h => h.name === name ? { ...h, hidden: !h.hidden } : h);
    await persist('aiTools.page.visibilityUpdated');
  }

  function startEdit(h: AITool) {
    addForm = null;
    editing = h.name;
    editForm = { name: h.name, command: h.command, args: (h.args || []).join('\n') };
  }

  async function saveEdit() {
    if (editing === null || !formReady(editForm)) return;
    const was = editing;
    const args = argLines(editForm.args);
    draft = draft.map(h => {
      if (h.name !== was) return h;
      const next: AITool = { ...h, name: editForm.name.trim(), command: editForm.command.trim() };
      if (args.length) next.args = args; else delete next.args;
      return next;
    });
    editing = null;
    await persist('aiTools.page.toolUpdated');
  }

  function startAdd() {
    editing = null;
    addForm = { name: '', command: '', args: '' };
  }

  async function saveAdd() {
    if (!addForm || !formReady(addForm)) return;
    const args = argLines(addForm.args);
    const fresh: AITool = { name: addForm.name.trim(), command: addForm.command.trim(), source: 'user' };
    if (args.length) fresh.args = args;
    draft = [...draft, fresh];
    addForm = null;
    await persist('aiTools.page.toolAdded');
  }

  async function deleteTool(h: AITool) {
    if (h.source !== 'user') return;
    draft = draft.filter(x => x.name !== h.name);
    await persist('aiTools.page.toolDeleted');
  }

  // failure shows a refusal key from the Go side (aiTools.*) in the
  // window's language, and any other error inside the action's message.
  function failure(e: unknown, key: string) {
    const text = errorText(e);
    if (text.startsWith('aiTools.')) {
      statusKey = text;
      statusVars = {};
    } else {
      statusKey = key;
      statusVars = { error: text };
    }
  }

  async function persist(labelKey: string) {
    if (busy) return;
    busy = true;
    statusKey = '';
    try {
      await onSave(draft);
      statusKey = labelKey;
      statusVars = {};
    } catch (e) {
      // A refused save changed nothing: show the list as it is.
      draft = copy(tools);
      failure(e, 'aiTools.page.saveFailed');
    } finally {
      busy = false;
    }
  }

  async function redetect() {
    if (busy) return;
    busy = true;
    statusKey = '';
    try {
      const list = await bridge.redetectAIHarnesses();
      onRedetected(list || []);
      draft = copy(list || []);
      statusKey = 'aiTools.page.redetected';
      statusVars = {};
    } catch (e) {
      failure(e, 'aiTools.page.redetectFailed');
    } finally {
      busy = false;
    }
  }

  function focusOnMount(node: HTMLElement) {
    node.focus();
  }

  // Escape leaves an open edit or add row first, then the page.
  function onKey(event: KeyboardEvent) {
    if (event.key !== 'Escape') return;
    event.stopPropagation();
    if (addForm) addForm = null;
    else if (editing !== null) editing = null;
    else onBack();
  }

  function statusOf(h: AITool): { key: string; tone: string } {
    if (h.missing) return { key: 'aiTools.page.missing', tone: 'missing' };
    if (h.source === 'user') return { key: 'aiTools.page.user', tone: 'user' };
    return { key: 'aiTools.page.detected', tone: 'detected' };
  }
</script>

<!-- svelte-ignore a11y-no-static-element-interactions -->
<div class="tp-page at-page" on:keydown={onKey}>
  <header class="tp-head">
    <button type="button" class="tp-back" on:click={onBack}><UIIcon name="arrow-left" size={14} inline /> {$t('prefs.title')}</button>
    <h2 class="tp-title">{$t('aiTools.page.title')}</h2>
  </header>
  <div class="tp-toolbar">
    <button class="tp-btn at-redetect" type="button" on:click={redetect} disabled={busy}>{$t('aiTools.page.redetect')}</button>
    <button class="tp-btn at-add" type="button" on:click={startAdd} disabled={busy || !!addForm}>{$t('aiTools.page.add')}</button>
    <button class="tp-btn tp-btn-ghost at-clear" type="button" on:click={clearDefault} disabled={busy || !hasDefault} title={$t('aiTools.page.clearDefaultTip')}>{$t('aiTools.page.clearDefault')}</button>
    {#if statusKey}
      <span class="tp-status" role="status">{$t(statusKey, statusVars)}</span>
    {/if}
  </div>
  <div class="tp-body">
    <!-- Two sections, always both (#627): the command-line harnesses, where
         the user's own tools go, and the desktop apps of the catalog. -->
    {#each [{ id: 'cli', title: 'aiTools.page.cli', empty: 'aiTools.page.empty', list: cliTools }, { id: 'desktop', title: 'aiTools.page.desktop', empty: 'aiTools.page.desktopEmpty', list: desktopTools }] as group (group.id)}
      <h4 class="tp-h4" class:tp-h4-first={group.id === 'cli'} data-heading={group.id}>{$t(group.title)}</h4>
      {#if group.list.length === 0 && !(group.id === 'cli' && addForm)}
        <p class="tp-empty" data-empty={group.id}>{$t(group.empty)}</p>
      {:else}
        <table class="tp-table" data-group={group.id}>
          <thead>
            <tr>
              <th class="tp-th-icon" title={$t('aiTools.page.defaultTip')} aria-label={$t('aiTools.page.defaultTip')}><span class="tp-th-glyph"><UIIcon name="status-dot" size={12} /></span></th>
              <th>{$t('aiTools.page.colName')}</th>
              <th>{$t('aiTools.page.colCommand')}</th>
              <th>{$t('aiTools.page.colArgs')}</th>
              <th>{$t('aiTools.page.colStatus')}</th>
              <th class="tp-th-icon" title={$t('aiTools.page.hiddenTip')} aria-label={$t('aiTools.page.hiddenTip')}><span class="tp-th-glyph"><UIIcon name="eye" size={16} /></span></th>
              <th class="tp-th-actions">{$t('aiTools.page.colActions')}</th>
            </tr>
          </thead>
          <tbody>
            {#each group.list as h (h.name)}
              {@const st = statusOf(h)}
              <tr class:tp-row-hidden={h.hidden} class:at-row-missing={h.missing} data-tool={h.name}>
                <td class="tp-td-icon">
                  <input type="radio" name="at-default" checked={!!h.default} disabled={busy} on:change={() => setDefault(h.name)} aria-label={$t('aiTools.page.defaultTip')} />
                </td>
                {#if editing === h.name}
                  <td><input class="tp-input at-name" bind:value={editForm.name} placeholder={$t('aiTools.page.name')} use:focusOnMount /></td>
                  <td><input class="tp-input tp-mono at-command" bind:value={editForm.command} placeholder={$t('aiTools.page.command')} /></td>
                  <td><textarea class="tp-input tp-mono at-args" rows="2" bind:value={editForm.args} placeholder={$t('aiTools.page.args')}></textarea></td>
                  <td><span class="at-chip at-{st.tone}">{$t(st.key)}</span></td>
                  <td class="tp-td-icon">—</td>
                  <td class="tp-actions">
                    <button class="tp-btn tp-btn-small at-save" type="button" disabled={busy || !formReady(editForm)} on:click={saveEdit}>{$t('common.save')}</button>
                    <button class="tp-btn tp-btn-small tp-btn-ghost" type="button" disabled={busy} on:click={() => { editing = null; }}>{$t('common.cancel')}</button>
                  </td>
                {:else}
                  <td><span class="tp-named"><BrandIcon name={harnessLogo(h)} size={22} />{h.name}</span></td>
                  <td class="tp-mono">{h.command}</td>
                  <td class="tp-mono tp-cell-dim"><span class="at-args-list">{#each h.args || [] as arg}<span class="at-arg">{arg}</span>{/each}</span></td>
                  <td><span class="at-chip at-{st.tone}">{$t(st.key)}</span></td>
                  <td class="tp-td-icon">
                    <button class="tp-icon-btn at-hide" type="button" disabled={busy} on:click={() => toggleHidden(h.name)} title={$t('aiTools.page.toggleHidden')} aria-label={$t('aiTools.page.toggleHidden')} aria-pressed={!h.hidden}><UIIcon name={h.hidden ? 'eye-off' : 'eye'} size={16} /></button>
                  </td>
                  <td class="tp-actions">
                    {#if h.source === 'user'}
                      <button class="tp-icon-btn at-edit" type="button" disabled={busy} on:click={() => startEdit(h)} title={$t('aiTools.page.edit')} aria-label={$t('aiTools.page.edit')}><UIIcon name="pencil" size={16} /></button>
                      <button class="tp-icon-btn tp-icon-danger at-delete" type="button" disabled={busy} on:click={() => deleteTool(h)} title={$t('common.delete')} aria-label={$t('common.delete')}><UIIcon name="trash" size={16} /></button>
                    {/if}
                  </td>
                {/if}
              </tr>
            {/each}
            {#if group.id === 'cli' && addForm}
              <tr class="tp-row-add">
                <td class="tp-td-icon">—</td>
                <td><input class="tp-input at-name" bind:value={addForm.name} placeholder={$t('aiTools.page.name')} use:focusOnMount /></td>
                <td><input class="tp-input tp-mono at-command" bind:value={addForm.command} placeholder={$t('aiTools.page.command')} /></td>
                <td><textarea class="tp-input tp-mono at-args" rows="2" bind:value={addForm.args} placeholder={$t('aiTools.page.args')}></textarea></td>
                <td><span class="at-chip at-user">{$t('aiTools.page.user')}</span></td>
                <td class="tp-td-icon">—</td>
                <td class="tp-actions">
                  <button class="tp-btn tp-btn-small at-save" type="button" disabled={busy || !formReady(addForm)} on:click={saveAdd}>{$t('common.add')}</button>
                  <button class="tp-btn tp-btn-small tp-btn-ghost" type="button" disabled={busy} on:click={() => { addForm = null; }}>{$t('common.cancel')}</button>
                </td>
              </tr>
            {/if}
          </tbody>
        </table>
      {/if}
    {/each}
    <p class="at-note">{$t('aiTools.page.accountFolders')}</p>
  </div>
</div>

<style>
  /* The same frame as the Terminals manager (#598): a fixed header and
     toolbar over a body that scrolls on its own. */
  .tp-page { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .tp-head {
    flex: 0 0 auto;
    display: flex; align-items: center; gap: 12px; flex-wrap: wrap;
    padding: 4px 24px 12px; border-bottom: 1px solid var(--border);
  }
  .tp-back {
    padding: 4px 10px; font: inherit; font-size: 12px; border-radius: 6px; cursor: pointer;
    border: 1px solid var(--border-hover); background: transparent; color: var(--text-primary);
  }
  .tp-back:hover { background: var(--bg-hover); }
  .tp-title { margin: 0; font-size: 15px; font-weight: 700; color: var(--text-primary); }
  .tp-body { overflow-y: auto; padding: 12px 24px 16px; flex: 1 1 auto; min-height: 0; }
  .tp-toolbar {
    flex: 0 0 auto;
    display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
    padding: 10px 24px; border-bottom: 1px solid var(--border);
  }
  .tp-status { font-size: 11px; color: var(--text-dim); margin-left: 4px; }
  .tp-h4 {
    font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em;
    color: var(--text-dim); margin: 16px 0 4px; font-weight: 600;
  }
  .tp-h4-first { margin-top: 4px; }
  .tp-empty { font-size: 12px; color: var(--text-dim); margin: 4px 0 8px; }
  .tp-table { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tp-table thead th {
    text-align: left; color: var(--text-dim); font-weight: 500;
    border-bottom: 1px solid var(--border); padding: 4px 6px;
  }
  .tp-table tbody td {
    padding: 6px 6px; border-bottom: 1px solid var(--border);
    color: var(--text-secondary); vertical-align: middle;
  }
  .tp-table tbody tr:hover { background: var(--bg-hover); }
  .tp-mono { font-family: 'SF Mono', 'Cascadia Code', 'Consolas', monospace; font-size: 11px; }
  .tp-cell-dim { color: var(--text-dim); }
  .tp-named { display: inline-flex; align-items: center; gap: 8px; }
  .tp-row-hidden { opacity: 0.5; }
  .tp-row-add td { background: var(--bg-card); }
  .tp-th-actions { width: 1%; white-space: nowrap; }
  .tp-th-icon, .tp-td-icon {
    text-align: center; width: 1%; white-space: nowrap;
    padding-left: 4px; padding-right: 4px; font-size: 14px;
  }
  .tp-td-icon input[type="radio"], .tp-td-icon .tp-icon-btn { margin: 0; vertical-align: middle; }
  .tp-td-icon .tp-icon-btn { padding-left: 0; padding-right: 0; }
  .tp-th-glyph { display: inline-flex; vertical-align: middle; }
  .tp-actions { white-space: nowrap; display: flex; align-items: center; gap: 4px; }
  .tp-btn {
    background: var(--bg-card); border: 1px solid var(--border); color: var(--text-secondary);
    padding: 4px 10px; font-size: 11px; border-radius: 4px; cursor: pointer;
    transition: background 0.1s, color 0.1s;
  }
  .tp-btn:hover:not(:disabled) { background: var(--bg-hover); color: var(--text-primary); }
  .tp-btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .tp-btn-small { padding: 2px 8px; font-size: 10px; }
  .tp-btn-ghost { background: transparent; }
  .tp-icon-btn {
    background: transparent; border: 0; color: var(--text-dim); cursor: pointer;
    font-size: 14px; padding: 2px 4px; border-radius: 3px; line-height: 1;
    display: inline-flex; align-items: center; justify-content: center;
  }
  .tp-icon-btn:hover:not(:disabled) { background: var(--bg-hover); color: var(--text-primary); }
  .tp-icon-btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .tp-icon-btn.tp-icon-danger:hover:not(:disabled) { color: var(--state-danger); }
  .tp-input {
    background: var(--bg-card); border: 1px solid var(--border); color: var(--text-primary);
    border-radius: 3px; padding: 2px 6px; font-size: 11px; width: 100%; box-sizing: border-box;
  }
  .tp-input:focus { outline: 1px solid var(--accent); }
  textarea.tp-input { resize: vertical; min-height: 34px; }

  /* What is only on this page: the arguments as separate tokens, so one
     with spaces reads as one, and the status chip of each tool. */
  .at-args-list { display: inline-flex; flex-wrap: wrap; gap: 4px; }
  .at-arg {
    padding: 0 5px; border: 1px solid var(--border); border-radius: 3px;
    white-space: pre; color: var(--text-secondary);
  }
  .at-row-missing .tp-named { color: var(--text-dim); }
  .at-chip {
    display: inline-block; padding: 1px 7px; border-radius: 999px; font-size: 10px;
    font-weight: 600; letter-spacing: 0.02em; white-space: nowrap; border: 1px solid var(--border);
  }
  .at-detected { color: var(--text-secondary); }
  .at-user { color: var(--accent); border-color: var(--accent); }
  .at-missing { color: var(--text-dim); border-style: dashed; }
  .at-note { font-size: 11px; color: var(--text-dim); margin: 16px 0 0; }
</style>
