import type { Vars } from './i18n';
import type { StatusMessage, StatusAction } from './status-messages';
import type { Account, PRSummaryDTO } from './types';

export interface PRSelection {
  key: string;
  accountKey: string;
  repoName: string;
  kind: 'authored' | 'review';
}

type PRAccount = Pick<Account, 'provider' | 'url'>;
type Translate = (key: string, vars?: Vars) => string;
type PRActions = { open: (url: string) => void; next: (page: number) => void; close: () => void };
const providerBases: Partial<Record<string, string>> = { github: 'https://github.com', gitlab: 'https://gitlab.com' };

function providerPRsURL(account: PRAccount | undefined, repo: string): string {
  if (!account || !repo) return '';
  const { provider, url } = account;
  const base = url.replace(/\/+$/, '') || providerBases[provider];
  if (!base) return '';
  switch (provider) {
    case 'gitlab': return `${base}/${repo}/-/merge_requests`;
    case 'github':
    case 'gitea':
    case 'forgejo': return `${base}/${repo}/pulls`;
    default: return '';
  }
}

// Review the selected badge's PRs one at a time in the first status line.
export function prStatus(
  selection: PRSelection | null, summary: PRSummaryDTO, account: PRAccount | undefined,
  page: number, t: Translate, actions: PRActions,
): StatusMessage | null {
  if (!selection) return null;
  const prs = selection.kind === 'authored' ? summary.authored : summary.reviewRequested;
  if (!prs.length) return null;
  const index = Math.max(0, page) % prs.length;
  const pr = prs[index];
  const providerURL = providerPRsURL(account, selection.repoName);
  const buttons: StatusAction[] = [{ label: `#${pr.number} ↗`, title: pr.title, run: () => actions.open(pr.url) }];
  if (prs.length > 1) buttons.push({ label: t('pr.next'), run: () => actions.next((index + 1) % prs.length) });
  if (providerURL) buttons.push({ label: `${t('pr.provider')} ↗`, title: t('pr.openAllProvider'), run: () => actions.open(providerURL) });
  buttons.push({ label: t('notice.dismiss'), run: actions.close });

  const title = t(selection.kind === 'authored' ? 'pr.authored' : 'pr.review');
  const text = [
    `${title} ${index + 1}/${prs.length}`,
    selection.repoName,
    `#${pr.number} ${pr.title}${pr.isDraft ? ` (${t('pr.draft')})` : ''}`,
    summary.partial ? t('pr.partial') : '',
  ].filter(Boolean).join(' · ');
  return { id: 'pr-status', className: 'pr-status', text, priority: 'context', actions: buttons };
}
