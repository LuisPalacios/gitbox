// The History detail's preference as the window shows it (#574). App.svelte
// loads it from the config and registers the saver; the detail's switch,
// its dividers and Preferences change it through changeHistoryDetail, so
// they always agree.
import { getContext, setContext } from 'svelte';
import { readable, writable } from 'svelte/store';
import type { Readable, Writable } from 'svelte/store';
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

// The dock under the list and the History (#580): each dashboard (one per
// session) provides its own, which holds an element only while the split
// layout shows an opened clone beside the list. The History inside reads
// it to place a version's detail across the window's width.
export const DETAIL_DOCK_KEY = Symbol('detailDock');
const DOCK_KEY = DETAIL_DOCK_KEY;
export function provideDetailDock(): Writable<HTMLElement | null> {
  const dock = writable<HTMLElement | null>(null);
  setContext(DOCK_KEY, dock);
  return dock;
}
export function detailDock(): Readable<HTMLElement | null> {
  return getContext<Readable<HTMLElement | null> | undefined>(DOCK_KEY) ?? readable(null);
}
