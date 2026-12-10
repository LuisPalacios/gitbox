<script lang="ts" context="module">
  // One finding of the check: what it says and the one action that fixes it.
  type Level = 'bad' | 'warn' | 'ok' | 'info';
  interface Finding {
    id: string;
    level: Level;
    icon: string;
    color?: string;
    text: string;
    code?: string;
    tail?: string;
    action?: { label: string; run: () => void };
  }
  const ORDER: Record<Level, number> = { bad: 0, warn: 1, ok: 2, info: 3 };
</script>

<script lang="ts">
  // The Check section of an account's page (#635): one list of what works
  // and what needs me, problems first, each with the one action that fixes
  // it. Clones outside the account folder open Tidy up as a panel under
  // their row. Nothing changes until I choose an action.
  import { get } from 'svelte/store';
  import UIIcon from '../../UIIcon.svelte';
  import TidyPanel from './TidyPanel.svelte';
  import { bridgeFor } from '../../bridge';
  import { accounts, activeSession, configStore, sources, themeStore } from '../../stores';
  import { accountHealth, canDiscoverWith, statusColor } from '../../status';
  import type { AccountHealth, HealthFix } from '../../status';
  import { CALM_RANK } from '../../presentation';
  import { t } from '../../i18n';
  import { ro } from '../../ro';
  import type { Account, AccountCheckDTO, CredentialStatus } from '../../types';

  export let accountKey: string;
  export let credStatuses: Record<string, CredentialStatus>;
  export let rankOf: (key: string) => number;
  export let retryCredential: (accountKey: string) => void;
  export let fixCredential: (accountKey: string, fix: HealthFix) => void;
  export let reloadFromDisk: () => Promise<void>;
  // The account's clone list, and its Settings section.
  export let onShowClones: (accountKey: string) => void;
  export let onSettings: () => void;
  // A request to open Tidy up, narrowed to some clones ("source/repo");
  // n tells a new request from the one already shown.
  export let tidyRequest: { repos: string[]; n: number } | null = null;
  export let loading = false;

  const session = get(activeSession);
  let data: AccountCheckDTO | null = null;
  let error = '';
  let loadedFor = '';
  let seenRevision: number | undefined;

  async function load(key: string) {
    loading = true;
    error = '';
    try {
      const result = await bridgeFor(session).accountCheck(key);
      if (accountKey === key) data = result;
    } catch (e: any) {
      if (accountKey === key) error = e?.message || String(e);
    } finally {
      loading = false;
    }
  }

  $: if (accountKey !== loadedFor) {
    loadedFor = accountKey;
    data = null;
    seenRevision = get(configStore)?.revision;
    void load(accountKey);
  }

  // A saved config, a tidy-up for example, reads the locations again.
  $: if ($configStore && $configStore.revision !== seenRevision) {
    seenRevision = $configStore.revision;
    void load(accountKey);
  }

  export function checkAgain() {
    retryCredential(accountKey);
    void load(accountKey);
  }

  // Tidy up: open, the clones it lists and a key that remounts the panel.
  let tidyOpen = false;
  let tidyRepos: string[] = [];
  let tidyKey = 0;
  let tidyBusy = false;
  let seenTidy = 0;
  $: if (tidyRequest && tidyRequest.n !== seenTidy) {
    seenTidy = tidyRequest.n;
    openTidy(tidyRequest.repos);
  }
  function openTidy(repos: string[] = []) {
    tidyRepos = repos;
    tidyOpen = true;
    tidyKey++;
  }

  $: acct = $accounts[accountKey];
  $: cred = credStatuses[accountKey] || ({ status: 'unknown' } as CredentialStatus);
  $: health = accountHealth(cred.status, cred.expiresAt);
  $: sc = (s: string) => statusColor(s, $themeStore);
  $: keys = Object.entries($sources)
    .filter(([, s]) => s.account === accountKey)
    .flatMap(([sk, s]) => Object.keys(s.repos).map((r) => `${sk}/${r}`));
  $: needing = keys.filter((k) => rankOf(k) < CALM_RANK).length;

  $: findings = collect($t, health, cred, acct, data, needing, keys.length, tidyOpen, error, sc);

  function collect(tr: (key: string, vars?: Record<string, string | number>) => string, h: AccountHealth, c: CredentialStatus, a: Account | undefined, d: AccountCheckDTO | null,
    need: number, total: number, tidyShown: boolean, err: string, color: (s: string) => string): Finding[] {
    const list: Finding[] = [];
    const credLevel: Level = h.level === 'ok' ? 'ok' : h.level === 'warn' ? 'warn' : h.level === 'pending' ? 'info' : 'bad';
    const expires = c.expiresAt ? tr('health.expiresOn', { date: new Date(c.expiresAt).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }) }) : '';
    list.push({
      id: 'credential', level: credLevel, icon: h.icon, color: color(h.color),
      text: `${tr('check.credential', { type: a?.default_credential_type || 'gcm' })}: ${tr(h.key, h.vars)}${expires ? ` · ${expires}` : ''}`,
      action: h.fix ? { label: tr(h.fixKey), run: () => fixCredential(accountKey, h.fix) } : undefined,
    });
    // The API needs a working credential: a broken one says it already.
    if (canDiscoverWith(c.status)) list.push({ id: 'api', level: 'ok', icon: 'check', text: tr('check.api.ok') });
    if (a?.name && a?.email) list.push({ id: 'identity', level: 'ok', icon: 'check', text: `${tr('check.identity')}: `, code: `${a.name} <${a.email}>` });
    else list.push({ id: 'identity', level: 'warn', icon: 'warning', text: tr('check.identity.missing'), action: { label: tr('accountPage.settings'), run: onSettings } });
    if (need > 0) {
      list.push({ id: 'clones', level: 'warn', icon: 'warning', text: tr(need === 1 ? 'check.clones.need.one' : 'check.clones.need', { n: need }),
        action: { label: tr('check.clones.show'), run: () => onShowClones(accountKey) } });
    } else {
      list.push({ id: 'clones', level: 'ok', icon: 'check', text: tr(total === 0 ? 'check.clones.none' : total === 1 ? 'check.clones.ok.one' : 'check.clones.ok', { n: total }) });
    }
    if (!d) {
      list.push({ id: 'locations', level: 'info', icon: 'folder', text: tr(err ? 'check.unavailable' : 'check.loading') });
    } else {
      for (const f of d.folders) {
        if (f.exists) list.push({ id: 'folder', level: 'ok', icon: 'check', text: `${tr('check.folder')}: `, code: f.path });
        else list.push({ id: 'folder', level: 'info', icon: 'folder', text: `${tr('check.folder')}: `, code: f.path, tail: ` · ${tr('check.folder.missing')}` });
      }
      const away = d.outside + d.blocked;
      if (away > 0 || tidyShown) {
        // The clones that can move, then the ones that can't now; Tidy up
        // says why. The row keeps its place while its panel is open, even
        // once every clone moved in.
        let text = tr('check.inPlace');
        if (d.outside > 0) {
          text = tr(d.outside === 1 ? 'check.outside.one' : 'check.outside', { n: d.outside });
          if (d.blocked > 0) text += ` · ${tr(d.blocked === 1 ? 'check.blocked.more.one' : 'check.blocked.more', { n: d.blocked })}`;
        } else if (d.blocked > 0) {
          text = tr(d.blocked === 1 ? 'check.blocked.one' : 'check.blocked', { n: d.blocked });
        }
        list.push({
          id: 'outside', level: away > 0 || tidyShown ? 'warn' : 'ok', icon: away > 0 ? 'folder' : 'check', text,
          action: away > 0 && !tidyShown ? { label: tr('tidy.action'), run: () => openTidy() } : undefined,
        });
      }
      if (d.inside > 0) list.push({ id: 'inside', level: 'ok', icon: 'check', text: tr(d.inside === 1 ? 'check.inside.one' : 'check.inside', { n: d.inside }) });
      if (d.stay > 0) list.push({ id: 'stay', level: 'info', icon: 'container', text: tr(d.stay === 1 ? 'check.stay.one' : 'check.stay', { n: d.stay }) });
      if (d.missing > 0) list.push({ id: 'missing', level: 'info', icon: 'status-dashed', text: tr(d.missing === 1 ? 'check.missing.one' : 'check.missing', { n: d.missing }) });
    }
    return list.map((f, i) => ({ f, i })).sort((x, y) => ORDER[x.f.level] - ORDER[y.f.level] || x.i - y.i).map(({ f }) => f);
  }
</script>

<ul class="findings" data-account-check>
  {#each findings as f, i (f.id + i)}
    <li class="finding {f.level}" data-check-row={f.id} data-level={f.level}>
      <span class="mark" style={f.color ? `color: ${f.color}` : undefined}><UIIcon name={f.icon} size={14} /></span>
      <span class="text">{f.text}{#if f.code}<code translate="no"><bdi dir="ltr">{f.code}</bdi></code>{/if}{f.tail ?? ''}</span>
      <!-- Each action names the calls it ends in, for a read-only session. -->
      {#if f.action && f.id === 'credential'}
        <button use:ro={'credentialStoreToken'} class="text-btn act" data-check-action={f.id} on:click={f.action.run}>{f.action.label}</button>
      {:else if f.action && f.id === 'identity'}
        <button use:ro={['updateAccount', 'renameAccount']} class="text-btn act" data-check-action={f.id} on:click={f.action.run}>{f.action.label}</button>
      {:else if f.action && f.id === 'outside'}
        <button use:ro={'tidyClones'} class="text-btn act" data-check-action={f.id} on:click={f.action.run}>{f.action.label}</button>
      {:else if f.action}
        <button class="text-btn act" data-check-action={f.id} on:click={f.action.run}>{f.action.label}</button>
      {/if}
    </li>
    {#if f.id === 'outside' && tidyOpen}
      {#key tidyKey}
        <li class="panel">
          <TidyPanel {accountKey} repos={tidyRepos} {reloadFromDisk} bind:busy={tidyBusy} onClose={() => { tidyOpen = false; }} />
        </li>
      {/key}
    {/if}
  {/each}
</ul>
{#if error}<p class="check-bad">{error}</p>{/if}

<style>
  .findings { list-style: none; margin: 0; padding: 0; max-width: 820px; display: flex; flex-direction: column; gap: 2px; }
  .finding { display: flex; gap: 8px; align-items: center; min-height: 30px; padding: 4px 10px; border-radius: 6px; font-size: 13px; color: var(--text-primary); }
  .finding.bad { background: var(--acct-bad-bg); }
  .finding.warn { background: var(--acct-warn-bg); }
  .finding.info { color: var(--text-secondary); }
  .mark { flex: none; display: inline-flex; color: var(--text-muted); }
  .finding.ok .mark { color: var(--state-success); }
  .finding.ok .mark :global(svg path) { stroke-width: 3; }
  .finding.warn .mark { color: var(--state-attention); }
  .text { min-width: 0; overflow-wrap: anywhere; }
  .text code { font-size: 12px; }
  .act { margin-left: auto; flex: none; }
  .panel { list-style: none; }
  .check-bad { font-size: 12px; color: var(--state-danger); }
</style>
