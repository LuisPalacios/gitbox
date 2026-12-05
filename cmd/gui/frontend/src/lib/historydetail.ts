// The History detail's preference as the window shows it (#574). App.svelte
// loads it from the config and registers the saver; the detail's switch,
// its dividers and Preferences change it through changeHistoryDetail, so
// they always agree.
import { writable } from 'svelte/store';
import { DETAIL_DEFAULTS } from './versiondetail';
import type { HistoryDetailPref } from './versiondetail';

export const historyDetail = writable<HistoryDetailPref>({ ...DETAIL_DEFAULTS });

let saver: ((pref: HistoryDetailPref) => void) | null = null;
export function setHistoryDetailSaver(save: ((pref: HistoryDetailPref) => void) | null) { saver = save; }

export function changeHistoryDetail(update: Partial<HistoryDetailPref>) {
  let next: HistoryDetailPref = DETAIL_DEFAULTS;
  historyDetail.update((pref) => (next = { ...pref, ...update }));
  saver?.(next);
}
