// The limited remote action (#240, #294). use:ro follows the active session's
// capabilities, and use:remoteOff follows the host's available launchers.
// The bridge refuses the same actions. Both show the reason in the status bar
// when the user points to or focuses a blocked control.

import { get, readonly, writable } from 'svelte/store';
import { capabilities as sessionCapabilities } from './stores';
import { activeSession } from './session/active';
import { t } from './i18n';
import { offTip, type RemoteOff } from './remotehost';
import { anyBlocked, LOCAL_CAPABILITIES, type Capabilities } from './readonly';
import type { CallName } from './bridge';

type Hint = { owner: HTMLElement; text: string };
const hint = writable('');
let hovered: Hint | null = null;
let focused: Hint | null = null;

export const blockedActionHint = readonly(hint);

activeSession.subscribe(() => {
  hovered = focused = null;
  hint.set('');
});

export type RoCalls = CallName | readonly CallName[];

// blockedControl keeps the control keyboard reachable. The accessible
// description is available to assistive technology even before the status
// bar updates, and the original tooltip returns when the action is enabled.
function blockedControl(node: HTMLElement) {
  let message = '';
  let savedTitle: string | null = null;
  let savedDescription: string | null = null;
  let savedDisabled: string | null = null;
  let pointerInside = false;
  let observer: MutationObserver | undefined;

  function stripTitle() {
    const title = node.getAttribute('title');
    if (title === null) return;
    savedTitle = title;
    node.removeAttribute('title');
  }
  const restore = (name: string, value: string | null) => {
    if (value === null) node.removeAttribute(name);
    else node.setAttribute(name, value);
  };
  function updateHint() {
    const visible = !!message && node.isConnected && !node.closest('.inactive');
    if (visible && pointerInside) hovered = { owner: node, text: message };
    else if (hovered?.owner === node) hovered = null;
    if (visible && node === node.ownerDocument.activeElement) focused = { owner: node, text: message };
    else if (focused?.owner === node) focused = null;
    hint.set(hovered?.text ?? focused?.text ?? '');
  }
  const enter = () => { pointerInside = true; updateHint(); };
  const leave = () => { pointerInside = false; updateHint(); };
  const block = (event: Event) => {
    if (!message) return;
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  const blockKey = (event: KeyboardEvent) => {
    if (event.key === 'Enter' || event.key === ' ') block(event);
  };
  const blur = () => {
    if (focused?.owner !== node) return;
    focused = null;
    hint.set(hovered?.text ?? '');
  };
  node.addEventListener('click', block, true);
  node.addEventListener('keydown', blockKey, true);

  function setMessage(next: string) {
    if (next === message) return;
    if (next && !message) {
      savedTitle = node.getAttribute('title');
      savedDescription = node.getAttribute('aria-description');
      savedDisabled = node.getAttribute('aria-disabled');
      stripTitle();
      // The label of a control can change while it stays blocked.
      observer = new MutationObserver(stripTitle);
      observer.observe(node, { attributes: true, attributeFilter: ['title'] });
      pointerInside = node.matches(':hover');
      node.addEventListener('pointerenter', enter);
      node.addEventListener('pointerleave', leave);
      node.addEventListener('focus', updateHint);
      node.addEventListener('blur', blur);
    } else if (!next) {
      stripTitle();
      observer?.disconnect();
      observer = undefined;
      pointerInside = false;
      node.removeEventListener('pointerenter', enter);
      node.removeEventListener('pointerleave', leave);
      node.removeEventListener('focus', updateHint);
      node.removeEventListener('blur', blur);
      restore('title', savedTitle);
      restore('aria-description', savedDescription);
      restore('aria-disabled', savedDisabled);
    }
    message = next;
    node.classList.toggle('ro-off', !!message);
    if (message) {
      node.setAttribute('aria-description', message);
      node.setAttribute('aria-disabled', 'true');
    }
    updateHint();
  }

  return {
    setMessage,
    destroy() {
      setMessage('');
      node.removeEventListener('click', block, true);
      node.removeEventListener('keydown', blockKey, true);
    },
  };
}

export function ro(node: HTMLElement, calls: RoCalls) {
  let names = calls;
  let caps: Readonly<Capabilities> = LOCAL_CAPABILITIES;
  const control = blockedControl(node);
  const refresh = () => control.setMessage(anyBlocked(names, caps) ? get(t)('remote.readOnlyTip') : '');
  const offStore = sessionCapabilities.subscribe((next) => { caps = next; refresh(); });
  const offLang = t.subscribe(refresh);
  return {
    update(next: RoCalls) { names = next; refresh(); },
    destroy() { offStore(); offLang(); control.destroy(); },
  };
}

export function remoteOff(node: HTMLElement, reason: RemoteOff) {
  let current = reason;
  const control = blockedControl(node);
  const refresh = () => control.setMessage(current ? get(t)(offTip(current)) : '');
  const offLang = t.subscribe(refresh);
  return {
    update(next: RemoteOff) { current = next; refresh(); },
    destroy() { offLang(); control.destroy(); },
  };
}
