// Save version and Publish (#550): the pure helpers of the save and
// publish panels. Go decides what may run (cmd/gui/save_publish.go,
// pkg/git commit.go and push.go); this file only shapes what the panels
// show and send. It has no runtime imports, so save.test.mjs loads it alone.
import type { CommitFile, CommitPlan } from './types';

// SAVE_TERMS are the Git words beside the plain labels while Git terms is
// on. They are Git's own vocabulary, the same in every language.
export const SAVE_TERMS = {
  save: 'commit',
  publish: 'push',
  bringIn: 'pull --ff-only',
  ahead: 'ahead',
  behind: 'behind',
  upstream: 'upstream',
  setUpstream: 'push --set-upstream',
  untracked: 'untracked',
  staged: 'staged',
} as const;

// StripAction is the one control the History strip offers for a step.
export type StripAction = 'save' | 'publish' | 'bringIn' | '';

// stripAction picks the strip's control: unsaved work is saved, versions
// only here are published, incoming versions are brought in. Every other
// step keeps its sentence alone.
export function stripAction(step: string): StripAction {
  switch (step) {
    case 'unsaved': return 'save';
    case 'unpublished':
    case 'noUpstream': return 'publish';
    case 'incoming': return 'bringIn';
    default: return '';
  }
}

// planFiles turns Go's null list into an empty one.
export function planFiles(plan: CommitPlan | null): CommitFile[] {
  return plan?.files ?? [];
}

// defaultSelection checks every tracked change and leaves new files
// unchecked: a new file joins a version only when I pick it.
export function defaultSelection(files: CommitFile[]): Set<string> {
  return new Set(files.filter((f) => !f.untracked).map((f) => f.path));
}

// keepSelection carries my picks over a fresh plan: a path I had picked
// stays picked, a path I had left out stays out, and a change that is new
// to the list starts at its default.
export function keepSelection(files: CommitFile[], before: Set<string>, known: Set<string>): Set<string> {
  const next = new Set<string>();
  for (const f of files) {
    if (known.has(f.path) ? before.has(f.path) : !f.untracked) next.add(f.path);
  }
  return next;
}

// selectedPaths is what a save sends, in the plan's order: each change by
// the path it has now. Go adds a rename's old path itself, so the version
// records the move whole.
export function selectedPaths(files: CommitFile[], picked: Set<string>): string[] {
  return files.filter((f) => picked.has(f.path)).map((f) => f.path);
}

// saveBlock is the first reason the Save version button waits, in the
// order Go checks them: the plan's own refusal, then nothing picked, then
// no message. Empty when it may run.
export function saveBlock(plan: CommitPlan | null, picked: number, message: string): string {
  if (!plan) return '';
  if (plan.blocked) return plan.blocked;
  if (picked === 0) return 'nothingSelected';
  if (message.trim() === '') return 'emptyMessage';
  return '';
}

// PublishMode is what the Publish control does now: push, ask before
// creating the branch on the server, offer Bring in updates, or explain
// why it waits.
export type PublishMode = 'push' | 'confirm' | 'bringIn' | 'blocked';

export function publishMode(plan: CommitPlan | null): PublishMode {
  if (!plan) return 'blocked';
  const reason = plan.publishBlocked ?? '';
  if (reason === '') return 'push';
  if (reason === 'needsUpstream') return 'confirm';
  if (reason === 'nothingToPublish' && plan.behind > 0) return 'bringIn';
  return 'blocked';
}

// isSaveShortcut is Cmd+Enter on macOS and Ctrl+Enter elsewhere; either
// works everywhere, as in most editors.
export function isSaveShortcut(event: Pick<KeyboardEvent, 'key' | 'metaKey' | 'ctrlKey' | 'isComposing'>): boolean {
  return event.key === 'Enter' && (event.metaKey || event.ctrlKey) && !event.isComposing;
}

// shortHash is the hash Git shows by default.
export function shortHash(hash: string | undefined): string {
  return (hash ?? '').slice(0, 7);
}

// upstreamName is the server branch a publish reaches: the upstream it
// follows, or the one a first publish creates.
export function upstreamName(plan: Pick<CommitPlan, 'branch' | 'upstream'> | null): string {
  if (!plan) return '';
  return plan.upstream || `origin/${plan.branch}`;
}
