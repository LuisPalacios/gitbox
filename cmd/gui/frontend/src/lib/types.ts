import type { AIHarnessEntry as AIHarnessInfo } from './dto.generated';

import type { ErrorInfo } from './explain';

// Types mirroring Go structs from pkg/config and cmd/gui/app.go

export interface GlobalConfig {
  // Clone roots (#149), the default first.
  roots: string[];
  language?: string;
  periodic_sync?: string;
  show_pull_plan?: boolean;
  // GUI colour theme: 'light' or 'dark'; absent follows the OS.
  theme?: string;
  // Where an opened clone shows (#547): 'split' (absent), 'page' or 'inline'.
  clone_layout?: string;
  // The list's share of the split layout (#570); absent means 0.42.
  clone_split?: number;
  // Where the History shows a version's detail and its size (#574, #580).
  history_detail?: { place?: string; width?: number; height?: number; dock?: number };
  collapsed?: CollapsedState;
  editors?: EditorInfo[];
  // v2.1 Terminal Profile model (issue #69). SyncProfiles populates these
  // arrays and the Gear-panel UI edits them directly.
  terminal_apps?: TerminalAppInfo[];
  shells?: ShellInfo[];
  terminal_profiles?: TerminalProfileInfo[];
  ai_harnesses?: AIHarnessInfo[];
}

export interface SSHConfig {
  host: string;
  hostname: string;
  key_type: string;
}

export interface GCMConfig {
  provider: string;
  use_http_path: boolean;
}

export interface Account {
  credential_transition?: { previous_key?: string; rename_to?: string };
  provider: string;
  url: string;
  username: string;
  name: string;
  email: string;
  default_credential_type: string;
  // fetch_concurrency is how many fetches may run at once on the account's
  // server; absent keeps the default.
  fetch_concurrency?: number;
  // harness_profiles maps a catalog harness command (claude, codex, …) to
  // the account's absolute config folder for it (#520).
  harness_profiles?: Record<string, string>;
  ssh?: SSHConfig;
  gcm?: GCMConfig;
}

export interface Repo {
  credential_type?: string;
  name?: string;
  email?: string;
  id_folder?: string;
  clone_folder?: string;
  // Set only when the clone lives in a root other than its source's.
  root?: string;
  container?: boolean;
  workspace?: string;
  workspace_preferred?: string;
}

export interface SourceDTO {
  account: string;
  folder?: string;
  // The root this source clones into; absent means the default root.
  root?: string;
  repos: Record<string, Repo>;
  repoOrder: string[];
}

// One clone root as Settings lists it (#149).
export interface RootDTO {
  path: string;
  isDefault: boolean;
  exists: boolean;
  repos: number;
}

// RemoveRoot's answer: inUse > 0 means nothing changed because that many
// repos still resolve under the root; forgotten lists the repos dropped.
export interface RemoveRootDTO {
  inUse: number;
  forgotten: string[];
}

export interface ConfigDTO {
  revision: number;
  version: number;
  global: GlobalConfig;
  accounts: Record<string, Account>;
  sources: Record<string, SourceDTO>;
  pathConflicts?: { first: string; second: string }[];
  /** The session's freshness, resolved by Go (mirror cmd/gui FreshnessDTO, #436). */
  freshness?: FreshnessDTO;
  /** Per account and harness, a profile folder that is missing or invalid on the host (#520). */
  harnessProfileIssues?: Record<string, Record<string, 'missing' | 'invalid'>>;
  /** Clones ("source/repo") on the host outside their account's folder that can move into it (#635). */
  outsideFolder?: string[];
}


/** A catalog harness that takes a per-account config folder (mirror cmd/gui HarnessProfileTarget). */
export interface HarnessProfileTarget {
  command: string;
  name: string;
  variable: string;
}

/** A session's freshness choices, whether its quick check is off, and the choices Settings offers. Go owns every value. */
export interface FreshnessDTO {
  choices: { periodicSync: string; maxFetchAge: string; idleSweep: string };
  off: boolean;
  periodicSyncChoices: string[];
  maxFetchAgeChoices: string[];
  idleSweepChoices: string[];
}

// CollapsedState is the GUI's layout state: folded source keys and
// "source/repo" keys, the sidebar folded to its rail and the last selected
// view. Mirrors config.CollapsedState.
export interface CollapsedState {
  sources?: string[];
  repos?: string[];
  sidebar?: boolean;
  view?: string;
}

export interface StatusResult {
  source: string;
  repo: string;
  account: string;
  path: string;
  state: string;
  ahead: number;
  behind: number;
  modified: number;
  untracked: number;
  conflicts: number;
  problem?: ErrorInfo;
  error?: string;
  branch?: string;
  // Short commit id of a detached HEAD.
  head?: string;
  // The branch follows no branch on the server.
  noUpstream?: boolean;
  isDefault?: boolean;
  checkedAt?: string;
  worktrees?: WorktreeInfo[];
  worktreesOmitted?: number;
}

// One linked worktree of a clone (#521). A missing one's folder is gone;
// changesKnown is false when its local changes were not read. shortPath is
// the path from ~ inside the home folder, for the row to show.
export interface WorktreeInfo {
  path: string;
  shortPath?: string;
  branch?: string;
  detached?: boolean;
  missing?: boolean;
  locked?: boolean;
  changesKnown?: boolean;
  modified?: number;
  untracked?: number;
  conflicts?: number;
}

export interface DiscoverResult {
  fullName: string;
  description: string;
  private: boolean;
  fork: boolean;
  archived: boolean;
}

export interface CredentialStatus {
  status: string;      // overall: ok, warning, offline, error, none, unknown, checking
  message: string;
  primary: string;     // primary credential status (same states as overall)
  problem?: ErrorInfo;
  primaryMsg: string;  // human-readable detail for primary (scrubbed by the backend)
  pat: string;         // companion PAT status
  patMsg: string;      // human-readable detail for PAT
  expiresAt?: string;  // RFC 3339 expiry of the token that passed the API check; absent when unknown
}

export type PullSkipReason = 'dirty' | 'conflict' | 'inProgress' | 'settingsChanged';

// Frontend-only UI state for a single repo row
export interface RepoState {
  statusCheckRevision?: number;
  status: 'clean' | 'dirty' | 'behind' | 'ahead' | 'diverged' | 'conflict' | 'not cloned' | 'no upstream' | 'upstream gone' | 'root offline' | 'error' | 'syncing' | 'cloning' | 'pending' | 'unknown';
  path?: string;
  progress: number;
  behind: number;
  modified: number;
  untracked: number;
  ahead: number;
  error?: string;
  branch?: string;
  head?: string;
  noUpstream?: boolean;
  isDefault?: boolean;
  checkedAt?: string;
  pullSkipped?: PullSkipReason;
  problem?: ErrorInfo;
  failedOperation?: "clone" | "pull" | "fetch";
  repairWarnings?: string[];
  worktrees?: WorktreeInfo[];
  worktreesOmitted?: number;
}

// The History graph (#548), as GetRepoGraph returns it (mirror
// pkg/git/graph.go and graph_layout.go). Go's empty lists arrive as null.
export interface GraphEdge { lane: number; main?: boolean; dashed?: boolean }
export interface GraphRef { name: string; remote?: boolean; current?: boolean; upstream?: boolean; default?: boolean }
export interface GraphRow {
  col: number;
  in: GraphEdge[] | null;
  through: GraphEdge[] | null;
  out: GraphEdge[] | null;
  main?: boolean;
  hash: string;
  parents: string[] | null;
  subject: string;
  author: string;
  time: number;
  refs?: GraphRef[] | null;
  head?: boolean;
  unsaved?: boolean;
  unpublished?: boolean;
  incoming?: boolean;
}
export interface RepoGraph {
  rows: GraphRow[] | null;
  more: boolean;
  capped?: boolean;
  branch?: string;
  detached?: boolean;
  upstream?: string;
  error?: string;
  problem?: ErrorInfo;
}

// One version's detail (#574), as GetCommitDetail returns it (mirror
// pkg/git/commit_detail.go and cmd/gui/commit_detail.go).
export interface CommitPerson { name: string; email: string; time: number }
export interface CommitParent { hash: string; subject: string; branch?: string }
export interface VersionFile { path: string; oldPath?: string; kind: string; added: number; removed: number; binary?: boolean }
export interface CommitRef { name: string; remote?: boolean; tag?: boolean }
export interface CommitDetail {
  hash: string;
  subject: string;
  body?: string;
  author: CommitPerson;
  committer: CommitPerson;
  parents: CommitParent[] | null;
  signed?: boolean;
  refs: CommitRef[] | null;
  onHead?: boolean;
  distance: number;
  local?: boolean;
  remote?: boolean;
  files: VersionFile[] | null;
  filesTotal: number;
  added: number;
  removed: number;
  filesUnavailable?: boolean;
}
export interface CommitDetailAnswer {
  detail?: CommitDetail;
  identity?: '' | 'match' | 'mismatch' | 'other';
  expectedName?: string;
  expectedEmail?: string;
  webURL?: string;
  provider?: string;
  error?: string;
  problem?: ErrorInfo;
}

// The History menu (#549): the node it opened on, and each action's state
// as GetGraphActions reports it (mirror cmd/gui/graph_actions.go).
export interface GraphNode { kind: 'commit' | 'local' | 'remote'; name: string; hash: string }
export interface GraphActionState {
  id: string;
  method: string;
  mutating: boolean;
  available: boolean;
  reason?: string;
  count?: number;
  worktree?: string;
  target?: string;
  creates?: boolean;
}
export interface GraphActions { actions: GraphActionState[] | null; error?: string; problem?: ErrorInfo }
// What SwitchBranch did (mirror cmd/gui/graph_actions.go, SwitchResultDTO).
export interface SwitchResult {
  ok: boolean;
  branch?: string;
  previous?: string;
  previousDetached?: boolean;
  created?: boolean;
  files: number;
  blocked?: string;
  count?: number;
  worktree?: string;
  target?: string;
  error?: string;
  problem?: ErrorInfo;
}
// Save version and Publish (#550), as GetCommitPlan, CommitChanges and
// PushBranch return them (mirror cmd/gui/save_publish.go and pkg/git
// commit.go). blocked and publishBlocked name the first refusal, empty when
// the action may run.
export interface CommitFile {
  path: string;
  origPath?: string;
  kind: 'modified' | 'added' | 'deleted' | 'renamed' | 'untracked';
  untracked?: boolean;
  staged?: boolean;
}
export interface CommitCheck { key: string; ok: boolean }
export interface CommitPlan {
  branch: string;
  head: string;
  upstream?: string;
  ahead: number;
  behind: number;
  name: string;
  email: string;
  verified: boolean;
  files: CommitFile[] | null;
  checks: CommitCheck[] | null;
  blocked?: string;
  publishBlocked?: string;
  readOnly?: boolean;
  signed?: boolean;
  error?: string;
  problem?: ErrorInfo;
}
export interface CommitResult { hash?: string; blocked?: string; error?: string; problem?: ErrorInfo }
export interface PushResult {
  pushed: boolean;
  blocked?: string;
  upstream?: string;
  ahead: number;
  behind: number;
  error?: string;
  problem?: ErrorInfo;
}

// Banner states from the global git config checks (App.svelte).
export interface GlobalIdentityWarn { hasName: boolean; hasEmail: boolean; name: string; email: string }
export interface GCMWarn {
  hasHelper: boolean;
  helperValue: string;
  expectedHelper: string;
  hasCredentialStore: boolean;
  credentialStoreValue: string;
  expectedCredentialStore: string;
}
export interface GitignoreWarn { path: string; defaultPath: string; needsAction: boolean; blockPresent: boolean; blockUpToDate: boolean; excludesfileSet: boolean; fileExists: boolean; hasDuplicates: boolean; duplicates?: string[] } // Go omits duplicates when there are none
export interface GitignoreInstalled { backupPath: string; setExcludesfile: boolean; alreadyUpToDate: boolean }
// A newer release, as the update:available event reports it.
export interface UpdateInfo { available: boolean; current: string; latest: string; url: string; selfUpdate: boolean }

// Display-safe evidence from the host that owns the clone.
export interface ProofOverride { scope: string; key: string; value: string }

export interface ProofSetting {
  key: string;
  value: string;
  source: string;
  conflicts: ProofOverride[];
}

export interface IdentityProof {
  account: string;
  server: string;
  username: string;
  nameSource: string;
  emailSource: string;
  originURL: string;
  helperChain: string[];
  credentialFile?: string;
  overrides: ProofOverride[];
  // One effective Git value each, with the scope it comes from and the
  // overrides that break it (#476).
  settings: ProofSetting[];
  lastVerified?: string;
  verdict: string;
  reason?: string;
}

// Frontend-only view of one clone's detail panel (GetRepoDetail).
export interface RepoDetailView {
  branch: string;
  ahead: number;
  behind: number;
  changed: { kind: string; path: string }[];
  untracked: string[];
  incoming: { hash: string; author: string; subject: string }[];
  incomingError?: string;
  incomingProblem?: ErrorInfo;
  problem?: ErrorInfo;
  error?: string;
  upstreamGone?: boolean;
  upstreamError?: string;
}

// A clone found under a root that the config doesn't track (#149).
export interface OrphanRepoDTO {
  path: string;
  relPath: string;
  remoteURL: string;
  repoKey: string;
  matchedAccount: string;
  // Why it waits for me: 'host-only' | 'ambiguous' | 'unknown-host' | 'no-remote' | 'already-tracked' | 'worktree'.
  reason: string;
  // Accounts it could go to, best first.
  candidates?: string[];
  nested: boolean;
  workspaceRoot?: string;
  // The server of the remote, for adding a missing account.
  host?: string;
  // The clone a worktree row belongs to, when known.
  mainClone?: string;
  // Where an already-tracked repository lives.
  trackedPath?: string;
}

export interface RepairDTO {
  source: string;
  repo: string;
  fixed?: string[];
  warnings?: string[];
}

// One reconcile pass: what it adopted and re-linked, and what needs me.
export interface ReconcileDTO {
  repairs?: RepairDTO[];
  skippedFolders?: number;
  // Which folders the scans skipped and why, grouped (#406).
  skippedScans?: SkippedScanDTO[];
  adopted: number;
  relinked: number;
  skipped?: { path: string; reason: string }[];
  background?: boolean;
  unmatched: OrphanRepoDTO[];
  ignored: OrphanRepoDTO[];
  workspacesChanged: boolean;
  workspaceChoices: WorkspaceChoiceDTO[];
  placeholders: WorkspaceFolderDTO[];
  workspaceMembers: string[];
  workspaceUnknown?: string[] | null;
  workspaceDiagnostics?: WorkspaceDiagnosticDTO[];
  // Tracked clones git never finished (#295); their folders are left alone.
  incomplete?: IncompleteCloneDTO[] | null;
  error?: string;
}

// The folders one scan skipped for one cause: below its depth limit, or
// unreadable. Folders are relative to under, the first ones of count.
export interface SkippedScanDTO {
  kind: 'root' | 'container' | 'workspace' | string;
  under: string;
  depth: number;
  unreadable: boolean;
  count: number;
  folders: string[];
}

export interface IncompleteCloneDTO {
  source: string;
  repo: string;
  path: string;
}

// A container whose root holds several .code-workspace files and no pick.
export interface WorkspaceChoiceDTO {
  source: string;
  repo: string;
  files: string[];
}

// A missing or external folder in a container's workspace.
export interface WorkspaceFolderDTO {
  parent: string;
  name: string;
  path: string;
  outsidePath?: string;
}

export interface WorkspaceDiagnosticDTO {
  parent: string;
  file: string;
  problem: string;
}

export interface AccountDeletionImpactDTO {
  account: string;
  sources: string[];
  repo_count: number;
  clone_count: number;
}

// What renaming an account does to its folder (#634).
export interface AccountRenamePlanDTO {
  follows: boolean;
  moves: { from: string; to: string }[];
  target: string;
  clones: number;
  conflict: '' | 'exists' | 'otherVolume' | 'unavailable';
}

// Why a clone cannot move: the destination exists, it lies on another
// volume, it cannot be inspected, or Git work still uses it (#635).
export type FolderCode = 'exists' | 'otherVolume' | 'unavailable' | 'inUse' | 'failed' | 'worktrees';

// Where an account's clones live, for Account check (#635).
export interface AccountCheckDTO {
  folders: { path: string; exists: boolean }[];
  inside: number;
  outside: number;
  blocked: number;
  stay: number;
  missing: number;
}

// One clone outside its account's folder, as Tidy up lists it (#635).
export interface CloneTidyDTO {
  source: string;
  repo: string;
  from: string;
  to: string;
  reason?: FolderCode;
}

// What tidying one clone did: no code when it moved, 'worktrees' when it
// moved but some linked worktrees were not reconnected.
export interface CloneTidyResult {
  source: string;
  repo: string;
  code?: FolderCode;
}

export interface ConfigRepairResult {
  success: boolean;
  error?: string;
  repairs?: string[];
}

export interface ConfigBackupInfo {
  path: string;
  filename: string;
  timestamp: string;
  size_bytes: number;
}

export interface EditorInfo {
  id: string;
  name: string;
  command: string;
}

// ── v2.1 Terminal Profile model (issue #69) ──
//
// A Profile pairs a TerminalApp (Windows Terminal, WezTerm, gnome-terminal,
// Terminal.app, …) with a Shell (cmd, pwsh, git-bash, per-distro WSL, bash,
// zsh, fish, …). The Settings → Terminals Manager edits these
// arrays; the per-row launcher renders the Default profile as its primary
// action and the Preferred profiles in a "Profiles ▸" submenu.

export interface TerminalAppInfo {
  id: string;
  name: string;
  command: string;
  args_template: string[];
}

export interface ShellInfo {
  id: string;
  name: string;
  command: string;
  args: string[];
}

export interface TerminalProfileInfo {
  id: string;
  name: string;
  terminal: string;        // → TerminalAppInfo.id; "" for bare-shell fallback Profiles
  shell: string;           // → ShellInfo.id; "" means the terminal default (login shell on mac/Linux)
  args: string[];          // optional override of TerminalApp.args_template
  default: boolean;
  preferred: boolean;
  hidden: boolean;
  // source is internal — gates the delete-vs-hide UX rule (only "user" is
  // deletable) but is NEVER displayed in the Manager. Values:
  // "detected" | "wt-profile" | "wezterm-launchmenu" | "migrated" | "user".
  source: string;
}

export type { AIHarnessEntry as AIHarnessInfo } from './dto.generated';

// ── PR / review indicators (issue #29) ──

export interface PullRequestDTO {
  number: number;
  title: string;
  url: string;
  author: string;
  updated: string;    // RFC3339, empty when unknown
  isDraft: boolean;
  repoFull: string;
}

export interface PRSummaryDTO {
  authored: PullRequestDTO[];
  reviewRequested: PullRequestDTO[];
  partial?: boolean;
}

export interface PRSettingsDTO {
  enabled: boolean;
  includeDrafts: boolean;
}

export interface PRAccountUpdateDTO {
  accountKey: string;
  byRepo: Record<string, PRSummaryDTO>; // repoFull (lowercase) -> summary
  error?: string;
}

export interface CredentialFinding {
  path: string;
  problem: string;
  hint: string;
  exposed: boolean;
}

export interface StartupSnapshot {
  eventWatermark: number;
  credentialFindings: CredentialFinding[];
  config: ConfigDTO;
  nesting: Record<string, string>;
  configPath: string;
  appVersion: string;
  // os is the machine that shows the window, serverOS the host whose data
  // it shows (#240); the same in a local window.
  os: string;
  serverOS: string;
  serverVersion?: string;
  remoteAlias?: string;
  // The local session's status from its last launch, when fresh (#360).
  statusResume?: { savedAt: string; rows: StatusResult[] };
}

export interface CredentialStepReport {
  ok: boolean;
  steps: { name: string; ok: boolean; err?: string; repo?: string }[];
  sshPublicKey?: string;
  sshAddURL?: string;
  sshVerified?: boolean;
}
