// hint: a short hover help as a light card (#569), for the controls of a
// clone row. Unlike tooltip.ts it carries an optional monospace line (a Git
// command or a symbol key) and describes its element for screen readers.
//
// The card lives in document.body from mount, hidden, so aria-describedby
// always points at it. It shows after HINT_DELAY_MS of hover, or on keyboard
// focus, and any leave cancels the wait: sweeping the pointer across rows
// shows nothing. It takes no pointer events and holds text and UI icons
// only.
//
import { ui } from 'virtual:icons';

// Usage:
//   <button use:hint={{ text: $t('repo.pullTip'), code: 'git pull --ff-only' }}>

export const HINT_DELAY_MS = 350;

// The Git command behind every Pull button (the clone row's and the History
// tab's), shown verbatim in their hover help.
export const PULL_COMMAND = 'git pull --ff-only';

export interface HintParam {
  text: string;
  // A dimmed monospace line under the text.
  code?: string;
  // A dimmed key line under the text: each entry is a UI icon (or a plain
  // ASCII mark) and the word it stands for, such as the branch pill's
  // symbols.
  keys?: HintKey[];
}

export interface HintKey { icon?: string; mark?: string; text: string }

let nextID = 0;

function fill(card: HTMLElement, param: HintParam) {
  const text = document.createElement('span');
  text.className = 'gitbox-hint-text';
  text.textContent = param.text;
  const parts: HTMLElement[] = [text];
  if (param.code) {
    const code = document.createElement('span');
    code.className = 'gitbox-hint-code';
    code.setAttribute('translate', 'no');
    code.textContent = param.code;
    parts.push(code);
  }
  if (param.keys?.length) {
    const line = document.createElement('span');
    line.className = 'gitbox-hint-keys';
    for (const key of param.keys) {
      const item = document.createElement('span');
      item.className = 'gitbox-hint-key';
      const mark = document.createElement('span');
      mark.className = 'gitbox-hint-mark';
      mark.setAttribute('aria-hidden', 'true');
      // Build-time SVG from assets/svg/ui/, never user text.
      if (key.icon) { mark.dataset.icon = key.icon; mark.innerHTML = ui[key.icon] || ''; }
      else mark.textContent = key.mark ?? '';
      const word = document.createElement('span');
      word.textContent = key.text;
      item.append(mark, word);
      line.append(item);
    }
    parts.push(line);
  }
  card.replaceChildren(...parts);
}

// Below the element, left-aligned, kept inside the window; above it when
// there is no room below.
function place(card: HTMLElement, anchor: HTMLElement) {
  const pad = 8;
  const rect = anchor.getBoundingClientRect();
  card.style.maxWidth = `${Math.min(340, window.innerWidth - 2 * pad)}px`;
  card.style.left = `${Math.round(rect.left)}px`;
  card.style.top = `${Math.round(rect.bottom + 6)}px`;
  const box = card.getBoundingClientRect();
  if (box.bottom > window.innerHeight - pad) card.style.top = `${Math.round(rect.top - box.height - 6)}px`;
  if (box.right > window.innerWidth - pad) card.style.left = `${Math.round(window.innerWidth - pad - box.width)}px`;
  if (parseFloat(card.style.left) < pad) card.style.left = `${pad}px`;
}

function focusVisible(node: HTMLElement): boolean {
  try {
    return node.matches(':focus-visible');
  } catch {
    return true;
  }
}

export function hint(node: HTMLElement, param: HintParam) {
  let current = param;
  let timer: ReturnType<typeof setTimeout> | null = null;
  const card = document.createElement('div');
  card.id = `gitbox-hint-${++nextID}`;
  card.className = 'gitbox-hint';
  card.setAttribute('role', 'tooltip');
  card.hidden = true;
  fill(card, current);
  document.body.appendChild(card);
  node.setAttribute('aria-describedby', card.id);

  function show() {
    timer = null;
    // A control blocked on a read-only host explains itself in the status
    // bar (ro.ts); its help would only cover that.
    if (!current.text || !node.isConnected || node.classList.contains('ro-off')) return;
    card.hidden = false;
    place(card, node);
  }

  function hide() {
    if (timer !== null) clearTimeout(timer);
    timer = null;
    card.hidden = true;
  }

  function wait() {
    hide();
    timer = setTimeout(show, HINT_DELAY_MS);
  }

  const onFocus = () => { if (focusVisible(node)) wait(); };
  const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') hide(); };

  node.addEventListener('mouseenter', wait);
  node.addEventListener('mouseleave', hide);
  node.addEventListener('focus', onFocus);
  node.addEventListener('blur', hide);
  node.addEventListener('pointerdown', hide);
  node.addEventListener('keydown', onKey);
  window.addEventListener('scroll', hide, true);
  window.addEventListener('resize', hide);

  return {
    update(next: HintParam) {
      current = next;
      fill(card, next);
      if (!next.text) hide();
    },
    destroy() {
      hide();
      node.removeEventListener('mouseenter', wait);
      node.removeEventListener('mouseleave', hide);
      node.removeEventListener('focus', onFocus);
      node.removeEventListener('blur', hide);
      node.removeEventListener('pointerdown', hide);
      node.removeEventListener('keydown', onKey);
      window.removeEventListener('scroll', hide, true);
      window.removeEventListener('resize', hide);
      node.removeAttribute('aria-describedby');
      card.remove();
    },
  };
}
