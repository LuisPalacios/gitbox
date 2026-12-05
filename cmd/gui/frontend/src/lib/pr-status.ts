import type { Account, PRSummaryDTO } from './types';

// The badge's rectangle on screen, so the panel opens under it.
export interface PRAnchor {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

export interface PRSelection {
  key: string;
  accountKey: string;
  repoName: string;
  kind: 'authored' | 'review';
  anchor?: PRAnchor;
}

export interface PRPanelItem {
  number: number;
  title: string;
  url: string;
  draft: boolean;
}

// What the panel under a PR badge lists: the badge's kind and clone, its
// pull requests, the provider's page with all of them, and whether the
// list may be incomplete.
export interface PRPanel {
  kind: PRSelection['kind'];
  repoName: string;
  items: PRPanelItem[];
  providerURL: string;
  partial: boolean;
}

type PRAccount = Pick<Account, 'provider' | 'url'>;
const providerBases: Partial<Record<string, string>> = { github: 'https://github.com', gitlab: 'https://gitlab.com' };

export function providerPRsURL(account: PRAccount | undefined, repo: string): string {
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

// prPanelOf returns what the selected badge's panel lists, or null when
// nothing is selected or the badge has no pull requests left.
export function prPanelOf(selection: PRSelection | null, summary: PRSummaryDTO, account: PRAccount | undefined): PRPanel | null {
  if (!selection) return null;
  const prs = selection.kind === 'authored' ? summary.authored : summary.reviewRequested;
  if (!prs.length) return null;
  return {
    kind: selection.kind,
    repoName: selection.repoName,
    items: prs.map((pr) => ({ number: pr.number, title: pr.title, url: pr.url, draft: !!pr.isDraft })),
    providerURL: providerPRsURL(account, selection.repoName),
    partial: !!summary.partial,
  };
}
