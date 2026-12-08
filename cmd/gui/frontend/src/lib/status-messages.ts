import { progress, type Run } from './activity';
import { explain, type ErrorInfo } from './explain';
import type { RemoteState } from './bridge';
import type { Notice } from './notice-list';
import type { CredentialFinding, GCMWarn, GitignoreInstalled, GitignoreWarn, GlobalIdentityWarn } from './types';

export interface StatusAction {
  label: string;
  run: () => void;
  disabled?: boolean;
  title?: string;
  // A UI icon drawn instead of the label; the label stays as its accessible name.
  icon?: string;
}

export interface StatusMessage {
  id: string;
  text: string;
  priority: 'blocking' | 'error' | 'warning' | 'context' | 'work' | 'info';
  tone?: 'error' | 'warning' | 'success' | 'work';
  actions?: StatusAction[];
  details?: string[];
  progress?: { done: number; total: number };
  secondary?: boolean;
  foreground?: boolean;
  ephemeral?: boolean;
  className?: string;
}

type Translate = (key: string, vars?: Record<string, string | number>) => string;

// RepoProblem is a clone whose row shows Error: its key, the name the
// row shows and what the status check or the last operation reported.
export interface RepoProblem {
  key: string;
  name: string;
  problem?: ErrorInfo;
}

// problemTitle is the short cause of a failure: its catalog title, or the
// failure's own text when no code explains it.
export function problemTitle(problem: ErrorInfo | undefined, t: Translate): string {
  const help = explain(problem?.code);
  return help.unknown && problem?.detail ? problem.detail : t(help.titleKey);
}

function problemDetail(p: RepoProblem, t: Translate): string {
  const help = explain(p.problem?.code);
  const body = help.unknown ? p.problem?.detail || t(help.bodyKey) : t(help.bodyKey);
  return `${p.name}: ${problemTitle(p.problem, t)}. ${body}`;
}

const priority = { blocking: 0, error: 1, warning: 2, context: 3, work: 4, info: 5 } as const;

// Keep peers in source order. The summary yields only to a second urgent
// message or to a detail or pending message the user explicitly opens.
export function statusLines(messages: readonly StatusMessage[]) {
  const rank = (message: StatusMessage) => message.foreground ? priority.warning - 0.5 : priority[message.priority];
  const [main, ...rest] = [...messages].sort((a, b) => rank(a) - rank(b));
  const second = rest.find((message) => message.foreground) ?? rest.find((message) => message.secondary);
  return { main, second, pending: rest.filter((message) => message !== second && !message.ephemeral) };
}

interface SessionStatus {
  remoteOffline: boolean;
  remote: boolean;
  remoteState: RemoteState | null;
  reloadError: string;
  networkDown: string[];
  fetching: boolean;
  deleteMode: boolean;
  credentialFindings: CredentialFinding[];
  runs: Array<Run | null>;
  identity: GlobalIdentityWarn | null;
  gcm: GCMWarn | null;
  fixingGCM: boolean;
  gitignore: GitignoreWarn | null;
  installingGitignore: boolean;
  gitignoreInstalled: GitignoreInstalled | null;
  gitignoreError: string;
  notices: Notice[];
  repoProblems: RepoProblem[];
  hint: string;
}

interface SessionActions {
  reconnect: () => void;
  retryFetch: () => void;
  exitDelete: () => void;
  reviewCredentials: () => void;
  fixIdentity: () => void;
  fixGCM: () => void;
  installGitignore: () => void;
  dismissReload: () => void;
  dismissIdentity: () => void;
  dismissGCM: () => void;
  dismissGitignore: () => void;
  dismissGitignoreInstalled: () => void;
  dismissGitignoreError: () => void;
  dismissNotice: (id: number) => void;
  openRepoProblem: (key: string) => void;
}

export function sessionStatus(s: SessionStatus, t: Translate, a: SessionActions): StatusMessage[] {
  const messages: StatusMessage[] = [];
  const dismiss = (run: () => void): StatusAction => ({ label: t('notice.dismiss'), icon: 'x', title: t('notice.dismiss'), run });
  const state = s.remoteState;
  if (s.remoteOffline && state) {
    const working = state.state === 'connecting' || state.state === 'installing';
    const text = state.state === 'connected' ? t('status.sshSyncing', { alias: state.alias })
      : working ? t('status.sshConnecting', { alias: state.alias }) : t('remote.offline', { alias: state.alias });
    const attempt = working && state.attempt ? t('status.sshAttempt', { attempt: state.attempt, total: state.attempts ?? state.attempt }) : '';
    const waiting = working && state.waiting ? t(`status.sshWaiting.${state.waiting}`) : '';
    messages.push({ id: 'ssh', className: 'remote-offline-banner', priority: 'blocking', tone: working || state.state === 'connected' ? 'work' : 'error',
      text: [text, attempt, waiting].filter(Boolean).join(' · '),
      details: working && state.waiting ? [t(`remote.waiting.${state.waiting}`)] : state.detail ? [state.detail] : [],
      actions: state.state === 'connected' ? [] : [{ label: t('remote.reconnect'), run: a.reconnect, disabled: working }],
    });
  }
  if (s.reloadError) messages.push({ id: 'config-reload', className: 'reload-error-banner', priority: 'error', tone: 'error', secondary: true,
    text: t('reloadError.label'), details: [s.reloadError, t(s.remote ? 'reloadError.hintRemote' : 'reloadError.hint')], actions: [dismiss(a.dismissReload)],
  });
  if (s.networkDown.length) messages.push({ id: 'network', className: 'offline-banner', priority: 'error', tone: 'warning', secondary: true,
    text: `${t('offline.title')} · ${s.networkDown.join(', ')}`,
    details: [t('offline.message', { hosts: s.networkDown.join(', ') })],
    actions: [{ label: t(s.fetching ? 'offline.retrying' : 'offline.retry'), run: a.retryFetch, disabled: s.fetching || s.remoteOffline }],
  });
  if (s.deleteMode) messages.push({ id: 'delete-mode', className: 'delete-mode-banner', priority: 'warning', tone: 'warning', secondary: true,
    text: t('status.deleteMode'), actions: [{ label: t('deleteMode.exit'), run: a.exitDelete }],
  });
  if (s.credentialFindings.some((finding) => finding.exposed)) messages.push({ id: 'credential-permissions', className: 'credential-warning', priority: 'warning', tone: 'warning', secondary: true,
    text: t('status.credentialPermissions'), details: [t('credentialAudit.banner')], actions: [{ label: t('credentialAudit.review'), run: a.reviewCredentials, disabled: s.remoteOffline }],
  });
  if (s.identity) {
    const { hasName, hasEmail, name, email } = s.identity;
    messages.push({ id: 'global-identity', className: 'identity-warn', priority: 'warning', tone: 'warning',
      text: t('status.globalIdentity'), details: [t(hasName && hasEmail ? 'banner.identityBoth' : hasName ? 'banner.identityName' : 'banner.identityEmail', { name, email })],
      actions: [{ label: t('common.remove'), run: a.fixIdentity, disabled: s.remoteOffline }, dismiss(a.dismissIdentity)],
    });
  }
  if (s.gcm) {
    const gcm = s.gcm;
    const details = [
      !gcm.hasHelper ? t('banner.gcmHelperUnset') : gcm.helperValue !== gcm.expectedHelper ? t('banner.gcmHelperWrong', { value: gcm.helperValue, expected: gcm.expectedHelper }) : '',
      !gcm.hasCredentialStore ? t('banner.gcmStoreUnset') : gcm.credentialStoreValue !== gcm.expectedCredentialStore ? t('banner.gcmStoreWrong', { value: gcm.credentialStoreValue, expected: gcm.expectedCredentialStore }) : '',
    ].filter(Boolean);
    messages.push({ id: 'global-gcm', className: 'identity-warn', priority: 'warning', tone: 'warning', text: t('status.globalGCM'), details,
      actions: [{ label: t(s.fixingGCM ? 'banner.fixing' : 'banner.configure'), run: a.fixGCM, disabled: s.fixingGCM || s.remoteOffline }, dismiss(a.dismissGCM)],
    });
  }
  if (s.gitignore) {
    const { fileExists, blockPresent, blockUpToDate, hasDuplicates, duplicates = [], path } = s.gitignore;
    const key = !fileExists ? 'banner.gitignoreMissing' : !blockPresent ? 'banner.gitignoreNoBlock' : !blockUpToDate ? 'banner.gitignoreOutdated'
      : hasDuplicates ? duplicates.length === 1 ? 'banner.gitignoreDuplicatesOne' : 'banner.gitignoreDuplicates' : 'banner.excludesUnset';
    const list = duplicates.slice(0, 5).join(', ') + (duplicates.length > 5 ? ', …' : '');
    messages.push({ id: 'global-gitignore', className: 'identity-warn', priority: 'warning', tone: 'warning', text: t('status.globalGitignore'),
      details: [t(key, { path, list, n: duplicates.length })],
      actions: [{ label: t(s.installingGitignore ? 'banner.installing' : 'banner.install'), run: a.installGitignore, disabled: s.installingGitignore || s.remoteOffline }, dismiss(a.dismissGitignore)],
    });
  }
  if (s.gitignoreError) messages.push({ id: 'global-gitignore-error', className: 'identity-warn', priority: 'error', tone: 'error', secondary: true,
    text: t('status.gitignoreFailed'), details: [s.gitignoreError], actions: [dismiss(a.dismissGitignoreError)],
  });
  if (s.gitignoreInstalled && !s.gitignore) {
    const { alreadyUpToDate, setExcludesfile, backupPath } = s.gitignoreInstalled;
    messages.push({ id: 'global-gitignore-done', priority: 'info', tone: 'success',
      text: t(alreadyUpToDate && !setExcludesfile ? 'banner.gitignoreUpToDate' : 'banner.gitignoreInstalled'),
      details: [backupPath ? t('banner.backupSaved', { path: backupPath }) : '', setExcludesfile ? t('banner.excludesSet') : ''].filter(Boolean),
      actions: [dismiss(a.dismissGitignoreInstalled)],
    });
  }
  for (const run of s.runs) {
    if (!run?.keys.length) continue;
    const n = run.keys.length;
    const clones = run.clones.size;
    const pulls = n - clones;
    const text = run.kind === 'fetch' ? t(run.accounts === 1 ? 'activity.fetchingOne' : 'activity.fetching', { n, m: run.accounts })
      : !clones ? t('activity.pulling', { n: pulls }) : !pulls ? t('activity.cloning', { n: clones }) : t('activity.pullingCloning', { n: pulls, m: clones });
    messages.push({ id: run.kind, className: 'activity', priority: 'work', tone: 'work', progress: progress(run),
      text: run.account ? t('activity.inAccount', { account: run.account, text }) : text,
    });
  }
  for (const notice of s.notices) {
    const error = notice.kind === 'error';
    const warning = notice.kind === 'warning';
    const [first, ...rest] = notice.lines;
    messages.push({ id: `notice-${notice.id}`, className: error ? 'notice notice-error' : warning ? 'notice notice-warning' : 'notice',
      priority: error ? 'error' : warning ? 'warning' : 'info',
      tone: error ? 'error' : warning ? 'warning' : notice.kind === 'success' ? 'success' : undefined, secondary: error || warning,
      text: first ? `${notice.title} · ${first}` : notice.title,
      details: first && (error || warning || rest.length) ? notice.lines : undefined,
      actions: [
        ...(notice.retry ? [{ label: t('notice.retry'), run: () => { a.dismissNotice(notice.id); notice.retry?.(); }, disabled: s.remoteOffline }] : []),
        ...(notice.action ? [{ label: notice.action.label, run: () => { a.dismissNotice(notice.id); notice.action?.run(); }, disabled: s.remoteOffline }] : []),
        dismiss(() => a.dismissNotice(notice.id)),
      ],
    });
  }
  // A clone in error stays in the status area, highlighted, until it is
  // fixed: the row alone says Error, this says why (#629).
  if (s.repoProblems.length) {
    const [one] = s.repoProblems;
    const single = s.repoProblems.length === 1;
    messages.push({ id: 'repo-problems', className: 'repo-problem', priority: 'error', tone: 'error', secondary: true,
      text: single ? t('status.repoProblem', { name: one.name, problem: problemTitle(one.problem, t) }) : t('status.repoProblems', { n: s.repoProblems.length }),
      details: s.repoProblems.map((p) => problemDetail(p, t)),
      actions: single ? [{ label: t('status.showClone'), run: () => a.openRepoProblem(one.key) }] : [],
    });
  }
  if (s.hint) messages.push({ id: 'blocked-action', className: 'blocked-action-hint', priority: 'context', ephemeral: true, text: s.hint });
  return messages;
}
