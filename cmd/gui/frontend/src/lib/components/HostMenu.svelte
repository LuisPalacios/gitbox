<script lang="ts">
  // The + after the session tabs (#474): in tabs view it takes the place of
  // the host switcher. Its menu searches the hosts or takes a typed one,
  // lists the hosts open in this window and the saved ones, connects to an
  // SSH host, opens the connection log of the remote session on screen and
  // the Remote hosts page. An open host shows its tab; a saved one goes
  // through Connect (#388), so Go opens its tab, shows it, or hands the
  // request to the process that owns the host. A typed host that is not
  // saved yet is added by its alias first (sshtarget.ts).
  import { tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { bridge } from '../bridge';
  import type { RemoteResult, RemoteState, RemotesList, SSHHost } from '../bridge';
  import { t } from '../i18n';
  import { errorText } from '../notices';
  import { sessionTabs } from '../session/tabs';
  import { sshTarget } from '../sshtarget';
  import { ariaShortcut } from '../keyboard';
  import SessionLogDrawer from './SessionLogDrawer.svelte';

  /** The connection of the remote session on screen; null for this computer. */
  export let remote: RemoteState | null = null;
  /** The key that opens the menu, ⌘T or Ctrl+T (#460), for its tooltip. */
  export let shortcut = '';

  const tabsContext = sessionTabs();
  $: tabs = $tabsContext;
  $: tabActive = tabs?.active;
  $: tabList = tabs?.sessions;

  let open = false;
  // hosts lists the open and saved hosts; connect lists the hosts of my SSH
  // configuration that are not saved yet.
  let step: 'hosts' | 'connect' = 'hosts';
  let query = '';
  let list: RemotesList = { remotes: [] };
  let suggestions: SSHHost[] = [];
  let message = '';
  let busy = false;
  let root: HTMLDivElement;
  let trigger: HTMLButtonElement;
  let menu: HTMLDivElement;
  let field: HTMLInputElement;
  let logDrawer: SessionLogDrawer;

  $: needle = query.trim().toLowerCase();
  const matches = (alias: string | undefined, text: string) => !text || (alias ?? '').toLowerCase().includes(text);
  // The hosts with a tab open in this window.
  $: openHosts = ($tabList ?? []).filter((s) => s.kind === 'remote' && !s.closed);
  $: openIDs = new Set(openHosts.map((s) => s.id));
  $: shownOpen = openHosts.filter((s) => matches(s.alias, needle));
  // The saved hosts without an open tab here: a closed tab still alive
  // (pill view, #390), a host another window has open, or one not open.
  $: shownSaved = list.remotes.filter((r) => !openIDs.has(`remote:${r.alias}`) && matches(r.alias, needle)).map((r) => {
    const held = ($tabList ?? []).find((s) => s.id === `remote:${r.alias}`);
    return {
      alias: r.alias,
      status: held?.closed ? $t('switcher.closedAlive') : r.open ? $t('hostMenu.openElsewhere') : $t('switcher.notOpen'),
    };
  });
  $: shownSSH = suggestions.filter((h) => matches(h.alias, needle));
  // A typed host that is not one of mine yet can be connected to at once.
  $: typed = query.trim();
  $: known = list.remotes.some((r) => r.alias === typed);
  $: offerTyped = typed !== '' && !known;

  async function toggle() {
    if (open) { close(false); return; }
    message = '';
    query = '';
    step = 'hosts';
    try { list = await bridge.listRemotes(); } catch (e) { message = errorText(e); }
    open = true;
    await tick();
    field?.focus();
  }

  // show opens the menu with its search field focused, as ⌘T / Ctrl+T
  // does (#460); an open menu only takes the focus back to its field.
  export async function show() {
    if (open) { field?.focus(); return; }
    await toggle();
  }

  function close(refocus: boolean) {
    open = false;
    if (refocus) trigger?.focus();
  }

  async function act(call: () => Promise<RemoteResult>) {
    try {
      const res = await call();
      if (res.error) { message = res.hint ? $t(res.hint) : res.error; return; }
      close(false);
    } catch (e) { message = errorText(e); }
  }

  // An open host shows its tab; the window reports a tab that did not show.
  function chooseOpen(id: string) {
    close(false);
    if (tabs) void tabs.open(id);
  }
  const chooseSaved = (alias: string) => act(() => bridge.connectRemote(alias));

  // connectTo connects to a typed or suggested host: it saves the host by
  // its alias first when it is not saved yet, then opens it as a saved one.
  async function connectTo(text: string) {
    message = '';
    const target = sshTarget(text);
    if ('hint' in target) { message = $t(target.hint); return; }
    if (!list.remotes.some((r) => r.alias === target.alias)) {
      busy = true;
      try {
        const res = await bridge.addRemote(target.alias, '');
        if (res.error) { message = res.hint ? $t(res.hint) : res.error; return; }
      } catch (e) { message = errorText(e); return; } finally { busy = false; }
    }
    await chooseSaved(target.alias);
  }

  async function showConnect() {
    step = 'connect';
    message = '';
    try { suggestions = await bridge.listSSHHosts(); } catch (e) { message = errorText(e); }
    await tick();
    field?.focus();
  }

  async function back() {
    step = 'hosts';
    message = '';
    await tick();
    field?.focus();
  }

  function showLog() {
    close(false);
    void logDrawer?.show();
  }

  const manage = () => act(() => bridge.openRemotesWindow());

  // Enter in the field opens the one host it leaves, or connects to the
  // typed one.
  function onFieldKey(e: KeyboardEvent) {
    if (e.key !== 'Enter' || busy) return;
    e.preventDefault();
    if (step === 'hosts' && !offerTyped && shownOpen.length + shownSaved.length === 1) {
      if (shownOpen.length) chooseOpen(shownOpen[0].id);
      else void chooseSaved(shownSaved[0].alias);
      return;
    }
    if (typed) void connectTo(typed);
  }

  function onKey(e: KeyboardEvent) {
    if (!open) return;
    if (e.key === 'Escape') { e.preventDefault(); close(true); return; }
    if (e.key === 'Tab') { close(false); return; }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = [field, ...(menu?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])].filter(Boolean) as HTMLElement[];
    e.preventDefault();
    const at = items.indexOf(document.activeElement as HTMLElement);
    const next = e.key === 'ArrowDown' ? (at + 1) % items.length : (at - 1 + items.length) % items.length;
    items[next].focus();
  }

  function onOutside(e: MouseEvent) {
    if (open && root && !root.contains(e.target as Node)) close(false);
  }
</script>

<svelte:window on:mousedown={onOutside} />

<div class="host-menu" bind:this={root} on:keydown={onKey} role="presentation">
  <button bind:this={trigger} type="button" class="add" title={shortcut ? $t('hostMenu.addTip', { key: shortcut }) : $t('hostMenu.add')}
    aria-label={$t('hostMenu.add')} aria-keyshortcuts={shortcut ? ariaShortcut(shortcut) : undefined}
    aria-haspopup="menu" aria-expanded={open} on:click={toggle}>
    <svg viewBox="0 0 12 12" aria-hidden="true"><path d="M6 2v8M2 6h8" /></svg>
  </button>

  {#if open}
    <div class="menu" role="menu" aria-label={$t('hostMenu.add')} bind:this={menu} transition:fade={{ duration: 90 }}>
      <input bind:this={field} bind:value={query} class="field" type="text" spellcheck="false" autocomplete="off"
        placeholder={$t(step === 'hosts' ? 'hostMenu.search' : 'hostMenu.connectPlaceholder')}
        aria-label={$t(step === 'hosts' ? 'hostMenu.search' : 'hostMenu.connectPlaceholder')} on:keydown={onFieldKey} />
      {#if offerTyped}
        <button class="item typed" role="menuitem" disabled={busy} on:click={() => connectTo(typed)}>
          <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8h9M9 4.5L12.5 8 9 11.5" /></svg>
          <span class="two"><span class="name">{$t('hostMenu.connectTo', { host: typed })}</span></span>
        </button>
      {/if}

      {#if step === 'hosts'}
        <div class="list">
        {#if shownOpen.length}
          <div class="heading">{$t('hostMenu.open')}</div>
          {#each shownOpen as s (s.id)}
            {@const current = $tabActive === s.id}
            <button class="item" class:current role="menuitem" data-host={s.alias} on:click={() => (current ? close(true) : chooseOpen(s.id))}>
              <svg class="glyph host" viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="2.5" width="12" height="4.5" rx="1" /><rect x="2" y="9" width="12" height="4.5" rx="1" /></svg>
              <span class="two"><span class="name mono" translate="no">{s.alias}</span><small>{current ? $t('switcher.currentTab') : $t(`remote.state.${s.state || 'connecting'}`)}</small></span>
              {#if current}<svg class="check" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8.5l3 3 7-7" /></svg>
              {:else}<span class="live state-{s.state || 'connecting'}" aria-hidden="true"></span>{/if}
            </button>
          {/each}
        {/if}
        <div class="heading">{$t('hostMenu.saved')}</div>
        {#each shownSaved as h (h.alias)}
          <button class="item" role="menuitem" data-host={h.alias} on:click={() => chooseSaved(h.alias)}>
            <svg class="glyph host" viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="2.5" width="12" height="4.5" rx="1" /><rect x="2" y="9" width="12" height="4.5" rx="1" /></svg>
            <span class="two"><span class="name mono" translate="no">{h.alias}</span><small>{h.status}</small></span>
          </button>
        {:else}
          <div class="none">{$t(needle ? 'hostMenu.noMatch' : list.remotes.length ? 'hostMenu.allOpen' : 'switcher.none')}</div>
        {/each}
        </div>
        <div class="sep" role="separator"></div>
        <button class="item quiet" role="menuitem" on:click={showConnect}>
          <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true"><path d="M8 3v10M3 8h10" /></svg>
          <span class="two"><span class="name">{$t('hostMenu.connect')}</span></span>
        </button>
        {#if remote}
          <button class="item quiet" role="menuitem" on:click={showLog}>
            <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 3.5h10M3 6.5h10M3 9.5h7M3 12.5h5" /></svg>
            <span class="two"><span class="name">{$t('switcher.showLog')}</span></span>
          </button>
        {/if}
        <button class="item quiet" role="menuitem" on:click={manage}>
          <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true"><path d="M2.5 4h11M2.5 8h11M2.5 12h11" /><circle cx="5.5" cy="4" r="1.4" /><circle cx="10.5" cy="8" r="1.4" /><circle cx="7" cy="12" r="1.4" /></svg>
          <span class="two"><span class="name">{$t('switcher.manage')}</span></span>
        </button>
      {:else}
        <div class="list">
        <div class="heading">{$t('hostMenu.sshHeading')}</div>
        {#each shownSSH as h (h.alias)}
          <button class="item" role="menuitem" data-host={h.alias} disabled={busy} on:click={() => connectTo(h.alias)}>
            <svg class="glyph host" viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="2.5" width="12" height="4.5" rx="1" /><rect x="2" y="9" width="12" height="4.5" rx="1" /></svg>
            <span class="two"><span class="name mono" translate="no">{h.alias}</span>{#if h.names.length > 1}<small translate="no">{h.names.slice(1).join(' ')}</small>{/if}</span>
          </button>
        {:else}
          <div class="none">{$t(needle ? 'hostMenu.noMatch' : 'hostMenu.sshNone')}</div>
        {/each}
        </div>
        <div class="sep" role="separator"></div>
        <button class="item quiet" role="menuitem" on:click={back}>
          <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true"><path d="M10 3.5L5.5 8l4.5 4.5" /></svg>
          <span class="two"><span class="name">{$t('hostMenu.back')}</span></span>
        </button>
      {/if}
      {#if message}<p class="msg" role="alert">{message}</p>{/if}
    </div>
  {/if}
</div>

<SessionLogDrawer bind:this={logDrawer} remote={!!remote} />

<style>
  .host-menu { position: relative; flex: none; align-self: flex-end; margin: 0 0 5px 2px; }
  .add {
    display: inline-flex; align-items: center; justify-content: center; width: 26px; height: 26px; padding: 0;
    border: none; border-radius: 7px; background: none; color: var(--text-muted); cursor: pointer;
    transition: background 0.12s, color 0.12s;
  }
  .add:hover, .add[aria-expanded="true"] { background: var(--tab-hover); color: var(--text-primary); }
  .add:focus-visible, .item:focus-visible, .field:focus-visible { outline: 1px solid var(--border-hover); outline-offset: 1px; }
  .add svg { width: 11px; height: 11px; fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; }
  .menu {
    position: absolute; top: calc(100% + 6px); left: 0; z-index: 50; width: 300px; box-sizing: border-box; padding: 6px;
    display: flex; flex-direction: column; gap: 1px; background: var(--bg-card); border: 1px solid var(--border-hover);
    border-radius: 10px; box-shadow: 0 18px 40px rgba(0, 0, 0, 0.35);
    /* A long host list never outgrows the window: the field and the
       actions stay put and only the list scrolls, without scrolling the
       page behind it. */
    max-height: calc(100vh - var(--frame-top, 0px) - 20px); overflow: hidden;
  }
  .list {
    flex: 1 1 auto; min-height: 0; overflow-y: auto; overscroll-behavior: contain;
    display: flex; flex-direction: column; gap: 1px;
  }
  .field, .item.quiet, .sep, .msg, .typed { flex: none; }
  .field {
    margin: 2px 2px 6px; padding: 6px 9px; border: 1px solid var(--border); border-radius: 7px;
    background: var(--bg-base); color: var(--text-primary); font: inherit; font-size: 12px;
  }
  .field::placeholder { color: var(--text-muted); }
  .heading { font-size: 10px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.08em; color: var(--text-muted); padding: 8px 10px 6px; }
  .item {
    display: flex; align-items: center; gap: 10px; padding: 7px 10px; border: none; border-radius: 7px;
    background: none; color: var(--text-primary); font: inherit; font-size: 13px; text-align: left; cursor: pointer;
  }
  .item:hover:not(:disabled), .item:focus-visible { background: var(--bg-hover); }
  .item:disabled { opacity: 0.5; cursor: default; }
  .item.current { background: var(--bg-hover); }
  .item.quiet { color: var(--text-secondary); }
  .glyph { width: 14px; height: 14px; flex: none; fill: none; stroke: var(--text-secondary); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  .glyph.host { stroke: var(--text-workspace); }
  .glyph circle { fill: var(--bg-card); }
  .two { display: flex; flex-direction: column; flex: 1; min-width: 0; line-height: 1.3; }
  .name { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .quiet .name, .typed .name { font-weight: 400; }
  .mono { font-family: 'JetBrains Mono', ui-monospace, Menlo, Consolas, monospace; font-size: 12px; }
  .two small { font-size: 11px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .check { width: 14px; height: 14px; flex: none; fill: none; stroke: var(--state-success); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .live { width: 8px; height: 8px; border-radius: 50%; flex: none; background: var(--state-accent); }
  .live.state-connected { background: var(--state-success); box-shadow: 0 0 0 3px rgba(var(--state-success-rgb), 0.18); }
  .live.state-failed, .live.state-disconnected { background: var(--alert); }
  .none { padding: 6px 10px; font-size: 12px; color: var(--text-muted); }
  .sep { height: 1px; background: var(--border); margin: 5px 4px; }
  .msg { margin: 4px 10px; font-size: 11px; color: var(--alert); line-height: 1.4; }
</style>
