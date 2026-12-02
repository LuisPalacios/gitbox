// Save version and Publish (#550): the plan both panels start from, read
// once per host component and again whenever the clone's status moves.
// A read that ends after a newer one started is dropped.
import { writable, type Readable } from 'svelte/store';
import { caughtIssue, errorInfo } from './explain';
import type { ErrorInfo } from './explain';
import type { CommitPlan } from './types';

export interface PlanView {
  plan: CommitPlan | null;
  problem: ErrorInfo | null;
  loading: boolean;
}

export interface PlanLoader extends Readable<PlanView> {
  load: () => Promise<void>;
  stop: () => void;
}

// PULL_CONTEXT carries the clone's Pull (fast-forward only) from the
// clone's panel to the save and publish panels inside it.
export const PULL_CONTEXT = 'gitbox.clonePull';

export function planLoader(read: () => Promise<CommitPlan>): PlanLoader {
  const view = writable<PlanView>({ plan: null, problem: null, loading: false });
  let request = 0;
  async function load() {
    const id = ++request;
    view.update((v) => ({ ...v, loading: true }));
    try {
      const plan = await read();
      if (id !== request) return;
      // A plan that could not be read whole offers nothing to act on.
      const failed = !!(plan.error || plan.problem);
      view.set({ plan: failed ? null : plan, problem: failed ? errorInfo(plan.problem, plan.error) : null, loading: false });
    } catch (e) {
      if (id === request) view.set({ plan: null, problem: caughtIssue(e), loading: false });
    }
  }
  return { subscribe: view.subscribe, load, stop: () => { request++; } };
}
