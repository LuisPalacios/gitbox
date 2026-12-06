import type { SourceDTO, WorktreeInfo } from './types';

export interface RepoRow {
  key: string;
  sourceKey: string;
  repoName: string;
  depth: number;
  childCount: number;
  descendants: string[];
  // How many of the row's children are placeholders.
  placeholders: number;
  // Set on a placeholder row: a folder the parent container's workspace
  // file lists that is not cloned yet.
  placeholder?: Placeholder;
}

// A missing or external folder in a container's .code-workspace; path
// is relative to the container.
export interface Placeholder { name: string; path: string; outsidePath?: string }

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

// Clone keys ("source/org/repo") in alphabetical order of the name a row
// shows (the last segment), ignoring case; the full key breaks ties.
export function compareRepoKeys(a: string, b: string): number {
  const name = (key: string) => key.slice(key.lastIndexOf('/') + 1);
  return collator.compare(name(a), name(b)) || collator.compare(a, b);
}

// I keep ownership in each row even when a clone lives under another source's container.
// Siblings, at every depth, sort alphabetically (compareRepoKeys). A
// container's placeholders (keyed by its "source/repo") follow its clones,
// in workspace file order.
export function repoTreeRows(sources: Record<string, SourceDTO>, nesting: Record<string, string>, collapsed: Set<string>, placeholders: Record<string, Placeholder[]> = {}): Record<string, RepoRow[]> {
  const refs = new Map<string, { sourceKey: string; repoName: string }>();
  for (const [sourceKey, source] of Object.entries(sources)) {
    const order = [...new Set([...(source.repoOrder || []), ...Object.keys(source.repos)])];
    for (const repoName of order) {
      if (source.repos[repoName]) refs.set(`${sourceKey}/${repoName}`, { sourceKey, repoName });
    }
  }
  const parents = new Map<string, string>();
  for (const key of refs.keys()) {
    const parent = nesting[key];
    if (parent && parent !== key && refs.has(parent)) parents.set(key, parent);
  }
  // I break malformed cycles before walking, so every clone has exactly one row.
  for (const key of refs.keys()) {
    const seen = new Set([key]);
    let parent = parents.get(key);
    while (parent) {
      if (seen.has(parent)) { parents.delete(key); break; }
      seen.add(parent);
      parent = parents.get(parent);
    }
  }
  const children = new Map<string, string[]>();
  for (const key of refs.keys()) {
    const parent = parents.get(key);
    if (parent) children.set(parent, [...(children.get(parent) || []), key]);
  }
  const descendantsOf = (key: string): string[] => (children.get(key) || []).flatMap(child => [child, ...descendantsOf(child)]);
  const ordered = (keys: string[]): string[] => [...keys].sort(compareRepoKeys);
  const rows: Record<string, RepoRow[]> = Object.fromEntries(Object.keys(sources).map(key => [key, []]));
  const walk = (key: string, source: string, depth: number) => {
    const ref = refs.get(key)!;
    const waiting = placeholders[key] || [];
    rows[source].push({ key, ...ref, depth, childCount: (children.get(key) || []).length + waiting.length, descendants: descendantsOf(key), placeholders: waiting.length });
    if (collapsed.has(key)) return;
    for (const child of ordered(children.get(key) || [])) walk(child, source, depth + 1);
    for (const p of waiting) {
      rows[source].push({ key: `${key}#${p.path}`, sourceKey: ref.sourceKey, repoName: p.name, depth: depth + 1, childCount: 0, descendants: [], placeholders: 0, placeholder: p });
    }
  };
  for (const key of ordered([...refs.keys()].filter(key => !parents.has(key)))) walk(key, refs.get(key)!.sourceKey, 0);
  return rows;
}

// One account's share of a Needs attention group, with how many clones it holds.
export interface AccountRows { sourceKey: string; rows: RepoRow[]; count: number }

// I split one Needs attention group (#148) by account, alphabetically, each
// as a tree built from the group's clones only: a container nests the clones
// beside it, and a clone whose container sits in another group stays on top.
export function groupTreeRows(keys: string[], sources: Record<string, SourceDTO>, nesting: Record<string, string>, collapsed: Set<string>): AccountRows[] {
  const picked: Record<string, SourceDTO> = {};
  for (const key of keys) {
    const slash = key.indexOf('/');
    const sourceKey = key.slice(0, slash), repoName = key.slice(slash + 1);
    const source = sources[sourceKey];
    if (!source?.repos[repoName]) continue;
    (picked[sourceKey] ??= { ...source, repos: {} }).repos[repoName] = source.repos[repoName];
  }
  const tree = repoTreeRows(picked, nesting, collapsed);
  return Object.keys(tree).filter(sourceKey => tree[sourceKey].length > 0).sort(collator.compare)
    .map(sourceKey => ({ sourceKey, rows: tree[sourceKey], count: new Set(tree[sourceKey].flatMap(row => [row.key, ...row.descendants])).size }));
}

// The folders where coding agents put the worktrees they create (#597), as
// consecutive path segments in lower case, and the agent's product name.
// A worktree is an agent's when one of these sits above its own folder.
export const AGENT_WORKTREE_FOLDERS: readonly { segments: readonly string[]; agent: string }[] = [
  { segments: ['.claude', 'worktrees'], agent: 'Claude Code' },
  { segments: ['.codex', 'worktrees'], agent: 'Codex' },
  { segments: ['.cursor', 'worktrees'], agent: 'Cursor' },
  { segments: ['.gemini', 'worktrees'], agent: 'Gemini CLI' },
  { segments: ['conductor', 'workspaces'], agent: 'Conductor' },
  { segments: ['.superset', 'worktrees'], agent: 'Superset' },
  { segments: ['.claude-squad', 'worktrees'], agent: 'Claude Squad' },
  { segments: ['.vibe-kanban-workspaces'], agent: 'Vibe Kanban' },
];

// The coding agent whose worktree folder holds path, or '' for any other
// worktree. Either separator and any case match, so a Windows host's path
// in remote mode reads the same.
export function agentOf(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean).map((p) => p.toLowerCase());
  for (const { segments, agent } of AGENT_WORKTREE_FOLDERS) {
    // The worktree's own folder comes after the agent's folder.
    for (let i = 0; i + segments.length < parts.length; i++) {
      if (segments.every((seg, j) => parts[i + j] === seg)) return agent;
    }
  }
  return '';
}

// One linked worktree under its clone (#521): the folder's last segment as
// its name, and what the row says about it. agent names the coding agent
// that created it (#597), empty for the user's own.
export interface WorktreeRow {
  name: string;
  worktree: WorktreeInfo;
  agent: string;
  // 'missing': its folder is gone; 'changes': local changes; 'clean': none;
  // 'unknown': its changes were not read.
  state: 'missing' | 'changes' | 'clean' | 'unknown';
}

// The folder name at the end of a path, for either separator.
export function folderName(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] || path;
}

// A clone's worktree rows: the user's own first and the coding agents'
// last (#601), each alphabetically by folder name, then by path.
export function worktreeRows(worktrees: WorktreeInfo[] | undefined): WorktreeRow[] {
  return (worktrees || [])
    .map((worktree) => {
      const changes = (worktree.modified || 0) + (worktree.untracked || 0) + (worktree.conflicts || 0);
      const state: WorktreeRow['state'] = worktree.missing ? 'missing' : !worktree.changesKnown ? 'unknown' : changes > 0 ? 'changes' : 'clean';
      return { name: folderName(worktree.path), worktree, agent: agentOf(worktree.path), state };
    })
    .sort((a, b) => Number(!!a.agent) - Number(!!b.agent) || collator.compare(a.name, b.name) || collator.compare(a.worktree.path, b.worktree.path));
}
