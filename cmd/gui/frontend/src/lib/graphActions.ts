// The History graph's action registry (#549). Go owns what an action
// applies to and whether it can run (cmd/gui/graph_actions.go,
// GetGraphActions); this file owns how each action looks and what it does
// in the window. GraphMenu and HistoryGraph know only MenuEntry and
// Outcome, so a new action joins the menu with a Go registry row and a
// registerGraphAction call here, without changes to either component.
// It has no runtime imports, so graphActions.test.mjs can load it alone.
import type { Bridge, CallName } from './bridge';
import type { GraphActionState, GraphNode } from './types';

type Translate = (key: string, vars?: Record<string, string | number>) => string;

// What an action did: a sentence for the status bar, with an optional way
// back, a refusal sentence, or a failure for the error explanation.
export interface Done {
  text: string;
  undoLabel?: string;
  undo?: () => Promise<Outcome>;
}
export interface Outcome {
  done?: Done;
  refused?: string;
  failure?: { problem?: { code?: string; detail?: string }; error?: string };
}

export interface ActionContext {
  bridge: Bridge;
  source: string;
  repo: string;
  node: GraphNode;
  state: GraphActionState;
  t: Translate;
}

export interface GraphActionDef {
  id: string;
  // call is the bridge call the action ends in: use:ro and the bridge's
  // guard name it.
  call: CallName;
  label: (node: GraphNode, state: GraphActionState, t: Translate) => string;
  gitTerm: (node: GraphNode, state: GraphActionState) => string;
  // note is a second line under an available entry.
  note?: (node: GraphNode, state: GraphActionState, t: Translate) => string;
  run: (ctx: ActionContext) => Promise<Outcome>;
}

const registry = new Map<string, GraphActionDef>();

// registerGraphAction adds an action's presentation and returns the
// function that removes it.
export function registerGraphAction(def: GraphActionDef): () => void {
  registry.set(def.id, def);
  return () => {
    if (registry.get(def.id) === def) registry.delete(def.id);
  };
}

export function graphActionDef(id: string): GraphActionDef | undefined {
  return registry.get(id);
}

export interface MenuEntry {
  id: string;
  label: string;
  gitTerm: string;
  note: string;
  available: boolean;
  // reason is the sentence of an unavailable entry.
  reason: string;
  call: CallName;
  state: GraphActionState;
}

// reasonText is the one sentence that says why an action cannot run.
export function reasonText(state: Pick<GraphActionState, 'reason' | 'count' | 'worktree' | 'target'>, t: Translate): string {
  const key = `history.reason.${state.reason ?? ''}`;
  const folder = state.worktree ? state.worktree.split(/[\\/]/).filter(Boolean).pop() ?? state.worktree : '';
  const text = t(key, { n: state.count ?? 0, folder, path: state.worktree ?? '', branch: state.target ?? '' });
  return text === key ? t('history.reason.unknown') : text;
}

// menuEntries builds a node's menu from what Go reported, in Go's order.
// An id with no presentation here is left out. blocked says whether the
// session refuses a call (readonly.ts); a mutating entry it refuses is
// locked with the read-only sentence.
export function menuEntries(states: GraphActionState[] | null | undefined, node: GraphNode, blocked: (call: CallName) => boolean, t: Translate): MenuEntry[] {
  const out: MenuEntry[] = [];
  for (const state of states ?? []) {
    const def = registry.get(state.id);
    if (!def) continue;
    const refused = state.mutating && blocked(def.call);
    const available = state.available && !refused;
    out.push({
      id: state.id,
      label: def.label(node, state, t),
      gitTerm: def.gitTerm(node, state),
      note: available && def.note ? def.note(node, state, t) : '',
      available,
      reason: available ? '' : refused ? t('remote.readOnlyTip') : reasonText(state, t),
      call: def.call,
      state,
    });
  }
  return out;
}

// The switch action: a branch's menu switches the clone to it, a commit's
// explains that switching needs a branch.
export const switchAction: GraphActionDef = {
  id: 'switch',
  call: 'switchBranch',
  label: (node, _state, t) => t(node.kind === 'commit' ? 'history.action.switchVersion' : 'history.action.switch'),
  gitTerm: (node, state) => (node.kind === 'remote' && state.creates ? 'switch --track' : 'switch'),
  note: (node, state, t) => (state.creates ? t('history.action.switchCreates', { branch: state.target ?? '', remote: node.name }) : ''),
  run: (ctx) => runSwitch(ctx.bridge, ctx.source, ctx.repo, ctx.node.name, ctx.node.kind === 'remote', ctx.t),
};

async function runSwitch(bridge: Bridge, source: string, repo: string, name: string, remote: boolean, t: Translate): Promise<Outcome> {
  const result = await bridge.switchBranch(source, repo, name, remote);
  if (result.blocked) return { refused: reasonText({ reason: result.blocked, count: result.count, worktree: result.worktree, target: result.target }, t) };
  if (!result.ok) return { failure: { problem: result.problem, error: result.error || t('history.reason.unknown') } };
  const back = result.previous && !result.previousDetached && result.previous !== result.branch ? result.previous : '';
  const text = t(result.created ? 'history.switchedNew' : 'history.switched', { branch: result.branch ?? name, n: result.files ?? 0 });
  return {
    done: {
      text,
      undoLabel: back ? t('history.goBack') : undefined,
      undo: back ? () => runSwitch(bridge, source, repo, back, false, t) : undefined,
    },
  };
}

registerGraphAction(switchAction);
