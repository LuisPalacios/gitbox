<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { summary, mirrorSummary, themeStore } from '../stores';
  import { statusColor } from '../status';
  import { t } from '../i18n';
  import { statusLines, type StatusMessage } from '../status-messages';

  export let messages: StatusMessage[] = [];

  let footer: HTMLElement;
  let returnFocus: HTMLElement | null = null;
  let reviewing: { id: string; kind: 'pending' | 'detail'; page: number; fromQueue?: boolean } | null = null;
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: ({ main, second, pending } = statusLines(messages));
  $: reviewed = reviewing && (reviewing.kind === 'pending' ? pending : messages).find(({ id }) => id === reviewing?.id);
  $: if (reviewing && !reviewed) void back();
  $: details = reviewed?.details ?? [];
  $: page = reviewing ? Math.min(reviewing.page, Math.max(0, details.length - 1)) : 0;

  onMount(() => {
    const node = footer;
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || !reviewing) return;
      event.preventDefault();
      event.stopPropagation();
      void back();
    };
    node.addEventListener('keydown', escape);
    return () => node.removeEventListener('keydown', escape);
  });

  async function review(id: string, kind: 'detail' | 'pending', fromQueue = false, opener?: HTMLButtonElement) {
    if (!reviewing) returnFocus = opener ?? null;
    reviewing = { id, kind, page: 0, fromQueue };
    await tick();
    footer.querySelector<HTMLButtonElement>('[data-status-back]')?.focus();
  }

  async function back() {
    if (reviewing?.fromQueue && pending.some(({ id }) => id === reviewing?.id)) {
      await review(reviewing.id, 'pending');
      return;
    }
    reviewing = null;
    await tick();
    if (returnFocus?.isConnected) returnFocus.focus();
    returnFocus = null;
  }

  function next() {
    if (!reviewing) return;
    if (reviewing.kind === 'pending') {
      const index = pending.findIndex(({ id }) => id === reviewing?.id);
      const message = pending[(index + 1) % pending.length];
      if (message) reviewing = { ...reviewing, id: message.id };
    } else if (details.length > 1) {
      reviewing = { ...reviewing, page: (page + 1) % details.length };
    }
  }

  function copy(text: string) {
    void navigator.clipboard?.writeText(text).catch(console.error);
  }
</script>

{#snippet line(message: StatusMessage | undefined, first: boolean, browsing = false)}
  <div class="status-line {message?.className ?? ''}" data-tone={message?.tone} data-status-position={first ? 'primary' : 'secondary'} id={message?.id}>
    <span class="status-text" role={message ? 'status' : undefined}>
      {#if browsing && message}<span class="position">{pending.indexOf(message) + 1}/{pending.length} · </span>{/if}{message?.text ?? ''}
    </span>
    {#if message?.progress}
      {@const { done, total } = message.progress}
      <progress aria-label={message.text} value={done} max={total}></progress><span class="position">{done}/{total}</span>
    {/if}
    <div class="status-actions">
      {#each message?.actions ?? [] as action (action.title ?? action.label)}
        <button type="button" class="status-btn" aria-label={action.title ?? action.label} disabled={action.disabled} on:click={action.run}>{action.label}</button>
      {/each}
      {#if message?.details?.length}
        <button type="button" class="status-btn" aria-expanded={reviewing?.kind === 'detail' && reviewing.id === message.id} on:click={(e) => review(message.id, 'detail', browsing, e.currentTarget)}>{$t('status.details')}</button>
      {/if}
      {#if first && pending.length}
        <button type="button" class="status-btn" hidden={!!reviewing} on:click={(e) => review(pending[0].id, 'pending', false, e.currentTarget)}>
          {$t(pending.length === 1 ? 'status.pending.one' : 'status.pending', { n: pending.length })}
        </button>
      {/if}
      {#if browsing}
        {#if pending.length > 1}<button type="button" class="status-btn" on:click={next}>{$t('status.next')}</button>{/if}
        <button type="button" class="status-btn" data-status-back on:click={back}>{$t('status.back')}</button>
      {/if}
    </div>
  </div>
{/snippet}

<footer class="status-footer" aria-label={$t('status.area')} style:--status-success={sc('clean')} bind:this={footer}>
  {@render line(main, true)}
  {#if reviewing?.kind === 'detail' && details.length}
    <div class="status-line status-detail" data-status-position="secondary">
      <span class="status-text" role="status">{#if details.length > 1}<span class="position">{page + 1}/{details.length} · </span>{/if}{details[page]}</span>
      <div class="status-actions">
        <button type="button" class="status-btn" on:click={() => copy(details[page])}>{$t('status.copy')}</button>
        {#if details.length > 1}<button type="button" class="status-btn" on:click={next}>{$t('status.next')}</button>{/if}
        <button type="button" class="status-btn" data-status-back on:click={back}>{$t('status.back')}</button>
      </div>
    </div>
  {:else if reviewing?.kind === 'pending' && reviewed}
    {@render line(reviewed, false, true)}
  {:else if second}
    {@render line(second, false)}
  {:else}
    <div class="status-line" data-status-position="secondary">
      <div class="status-summary" data-status-summary>
        <span style:color={sc('clean')}>{$t('footer.upToDate', { n: $summary.saved })}</span>
        {#if $summary.syncing > 0}<span style:color={sc('syncing')}>{$t('footer.syncing', { n: $summary.syncing })}</span>{/if}
        {#if $summary.update > 0}<span style:color={sc('behind')}>{$t('footer.behind', { n: $summary.update })}</span>{/if}
        {#if $summary.ahead > 0}<span style:color={sc('ahead')}>{$t('footer.ahead', { n: $summary.ahead })}</span>{/if}
        {#if $summary.wip > 0}<span style:color={sc('dirty')}>{$t('footer.localChanges', { n: $summary.wip })}</span>{/if}
        {#if $summary.online > 0}<span style:color={sc('not cloned')}>{$t('footer.notCloned', { n: $summary.online })}</span>{/if}
        {#if $summary.help > 0}<span style:color={sc('error')}>{$t('footer.needAttention', { n: $summary.help })}</span>{/if}
        {#if $mirrorSummary.total > 0}<span style:color={sc($mirrorSummary.error > 0 ? 'error' : 'clean')}>{$t('footer.mirrors', { active: $mirrorSummary.active, total: $mirrorSummary.total })}</span>{/if}
      </div>
    </div>
  {/if}
</footer>

<style>
  .status-footer {
    position: relative; z-index: 20; flex: none; background: var(--bg-base);
    border-top: 1px solid var(--border); font-size: 12px; color: var(--text-primary);
  }
  .status-line {
    box-sizing: border-box; height: 30px; padding: 0 12px;
    display: flex; align-items: center; gap: 7px; min-width: 0;
  }
  .status-line + .status-line { border-top: 1px solid var(--border); }
  .status-line[data-tone='error'] { color: var(--alert); background: rgba(var(--alert-rgb), 0.1); }
  .status-line[data-tone='warning'] { background: var(--acct-warn-bg); }
  .status-line[data-tone='work'] { background: var(--activity-bg); }
  .status-line[data-tone='success'] { color: var(--status-success); }
  .status-text, .status-summary { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .status-detail .status-text, .status-summary { overflow-x: auto; scrollbar-width: none; }
  .status-detail .status-text::-webkit-scrollbar, .status-summary::-webkit-scrollbar { display: none; }
  .status-detail .status-text { user-select: text; }
  .status-summary span + span::before { content: ' · '; margin: 0 3px; color: var(--text-muted); }
  .position { color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  progress { width: clamp(24px, 12vw, 160px); height: 5px; }
  .status-actions { display: flex; gap: 4px; align-items: center; margin-left: auto; }
  .status-actions:empty { display: none; }
  .status-btn {
    flex: none; min-height: 22px; white-space: nowrap; color: var(--text-primary);
    background: var(--bg-card); border: 1px solid var(--border); border-radius: 4px;
    padding: 1px 5px; cursor: pointer; font: inherit;
  }
  .status-btn:hover:not(:disabled) { background: var(--hover); }
  .status-btn:disabled { opacity: 0.5; cursor: default; }
  @media (max-width: 460px) { .status-line { padding-inline: 5px; gap: 4px; } .status-btn { padding-inline: 3px; } }
</style>
