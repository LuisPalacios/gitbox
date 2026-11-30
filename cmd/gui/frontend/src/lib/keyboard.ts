// Keyboard activation: an Enter/Space handler for clickable elements that
// aren't buttons (role="button"). Ignores keys bubbling up from controls
// inside them.
export function onActivateKey(fn: () => void) {
  return (e: KeyboardEvent) => {
    if ((e.key === 'Enter' || e.key === ' ') && e.target === e.currentTarget) {
      e.preventDefault();
      fn();
    }
  };
}

/**
 * commandKey is true for a window shortcut: ⌘ on macOS (mac) and Ctrl
 * elsewhere, without Alt or Shift.
 */
export function commandKey(e: KeyboardEvent, mac: boolean): boolean {
  if (e.altKey || e.shiftKey) return false;
  return mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
}

/** typingIn is true when the key comes from a field that takes text. */
export function typingIn(target: EventTarget | null): boolean {
  return target instanceof Element && !!target.closest('input, textarea, select, [contenteditable="true"]');
}

/**
 * dialogOnScreen is true while the session on screen has a dialog open. A
 * session in the background keeps its dialogs mounted inside an
 * `.inactive` shell (#387), and those do not count.
 */
export function dialogOnScreen(doc: Document): boolean {
  return [...doc.querySelectorAll('[aria-modal="true"]')].some((el) => !el.closest('.inactive'));
}

/** shortcutLabel names a window shortcut as the system shows it: ⌘T or Ctrl+T. */
export function shortcutLabel(mac: boolean, key: string): string {
  return mac ? `⌘${key}` : `Ctrl+${key}`;
}

/** ariaShortcut is shortcutLabel in the form of aria-keyshortcuts: Meta+T or Control+T. */
export function ariaShortcut(label: string): string {
  return label.replace(/^⌘/, 'Meta+').replace(/^Ctrl\+/, 'Control+');
}
