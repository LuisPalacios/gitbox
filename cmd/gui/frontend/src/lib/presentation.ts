// The dashboard uses the same classification for words, actions and counts.
// Account credential health and the age of a network check are independent.
export const ATTENTION_GROUPS = ['help', 'local', 'behind', 'notCloned'] as const;
export const CALM_RANK = ATTENTION_GROUPS.length;

type Kind = 'saved' | 'wip' | 'unpushed' | 'update' | 'online' | 'offline' | 'help' | 'checking' | 'busy';
type Action = 'update' | 'open' | 'fix' | 'clone' | 'none';

interface State {
  status: string;
  repairWarnings?: string[];
  isDefault?: boolean;
  branch?: string;
  ahead?: number;
  behind?: number;
  modified?: number;
  untracked?: number;
}

interface Rule {
  kind: Kind;
  attention: number;
  labelKey: string;
  colour?: string;
  badges?: boolean;
}

const rules: Record<string, Rule> = {
  clean:           { kind: 'saved',    attention: CALM_RANK, labelKey: 'status.upToDate' },
  dirty:           { kind: 'wip',      attention: 1, labelKey: 'status.localChanges' },
  ahead:           { kind: 'unpushed', attention: 1, labelKey: 'status.ahead' },
  behind:          { kind: 'update',   attention: 2, labelKey: 'status.behind' },
  diverged:        { kind: 'help',     attention: 0, labelKey: 'status.diverged', badges: true },
  conflict:        { kind: 'help',     attention: 0, labelKey: 'status.conflict', badges: true },
  error:           { kind: 'help',     attention: 0, labelKey: 'status.error' },
  'upstream gone': { kind: 'help',     attention: 0, labelKey: 'status.upstreamGone' },
  'not cloned':    { kind: 'online',   attention: 3, labelKey: 'status.notCloned' },
  'no upstream':   { kind: 'unpushed', attention: 1, labelKey: 'repo.noUpstream' },
  'root offline':  { kind: 'offline',  attention: CALM_RANK, labelKey: 'status.rootOffline' },
  syncing:         { kind: 'busy',     attention: 2, labelKey: 'status.checking', colour: 'not cloned' },
  cloning:         { kind: 'busy',     attention: 3, labelKey: 'status.checking', colour: 'not cloned' },
  fetching:        { kind: 'busy',     attention: CALM_RANK, labelKey: 'status.checking', colour: 'not cloned' },
  pending:         { kind: 'busy',     attention: 2, labelKey: 'status.checking', colour: 'not cloned' },
  unknown:         { kind: 'checking', attention: CALM_RANK, labelKey: 'status.checking', colour: 'not cloned' },
};
const localBranch: Rule = { kind: 'saved', attention: CALM_RANK, labelKey: 'repo.localBranch', colour: 'clean' };
// A detached HEAD names a commit, not a branch, so it has no default to wait
// for: it settles as local work, like a default branch with no upstream (#528).
const detached: Rule = { kind: 'unpushed', attention: 1, labelKey: 'status.detached', colour: 'no upstream' };
const fallback: Rule = { kind: 'help', attention: CALM_RANK, labelKey: 'status.checking', colour: 'not cloned' };

const actions: Record<Kind, Action> = {
  saved: 'open',
  wip: 'open',
  unpushed: 'open',
  update: 'update',
  online: 'clone',
  offline: 'none',
  help: 'fix',
  checking: 'none',
  busy: 'none',
};

export interface Presentation {
  kind: Kind;
  attention: number;
  primaryAction: Action;
  stale: boolean;
  labelKey: string;
  colour: string;
  badges: boolean;
  vars?: Record<string, number>;
  note?: string;
}

function ruleFor(state: State): Rule {
  if (state.status === 'no upstream') {
    if (state.branch === '(detached)') return detached;
    if (state.isDefault === undefined) return rules.unknown;
    if (!state.isDefault) return localBranch;
  }
  return Object.hasOwn(rules, state.status) ? rules[state.status] : fallback;
}

export function derivePresentation(state: State = { status: 'unknown' }): Presentation {
  const rule = ruleFor(state);
  const { kind, attention } = rule;
  const presentation: Presentation = {
    kind, attention: state.repairWarnings?.length ? 0 : attention, primaryAction: actions[kind], stale: kind === 'checking',
    labelKey: rule.labelKey,
    colour: rule.colour ?? state.status,
    badges: !!rule.badges,
  };
  if (kind === 'wip') {
    const changes = { n: (state.modified ?? 0) + (state.untracked ?? 0) };
    const one = changes.n === 1;
    presentation.labelKey = one ? 'status.localChange' : rule.labelKey;
    presentation.note = one ? 'status.protectedOne' : 'status.protected';
    presentation.vars = changes;
  } else if (state.status === 'ahead') {
    presentation.vars = { n: state.ahead ?? 0 };
  } else if (state.status === 'behind') {
    presentation.vars = { n: state.behind ?? 0 };
  }
  return presentation;
}
