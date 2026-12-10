// Account check (#635): any place that offers it (the account ⋯ menu,
// Edit account) names the account here, and the window opens for it.
import { writable } from 'svelte/store';

export const accountCheckFor = writable<string | null>(null);

export function openAccountCheck(accountKey: string) {
  accountCheckFor.set(accountKey);
}
