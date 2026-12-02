// The Git terms toggle of the clone page (#548): on, every plain label shows
// its Git term and commits show their hash. One store, so the History tab
// and the save and publish panels always agree. The choice is a per-viewer
// convenience kept in the browser's storage; it starts on.
import { writable } from 'svelte/store';

const KEY = 'gitbox.gitTerms';

// The page's storage. Node's own localStorage global is left alone: tests
// run outside a browser.
function storage(): Storage | undefined {
  return typeof window === 'undefined' ? undefined : window.localStorage;
}

function saved(): boolean {
  try {
    return storage()?.getItem(KEY) !== 'off';
  } catch {
    return true;
  }
}

export const gitTerms = writable<boolean>(saved());

gitTerms.subscribe((on) => {
  try {
    storage()?.setItem(KEY, on ? 'on' : 'off');
  } catch {
    // Storage can be blocked; the toggle still works for this window.
  }
});
