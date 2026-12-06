// Theme helpers. Status colours, shapes and status kinds live in
// lib/status.ts; this module keeps the credential colour and provider data.

import { tone } from './palette';

export function credColor(status: string, theme: string): string {
  if (status === 'none') return tone('accent', theme);
  if (status === 'unknown') return tone('muted', theme);
  return tone(status === 'ok' ? 'success' : status === 'warning' ? 'severe' : 'danger', theme);
}

export type ThemeChoice = 'system' | 'light' | 'dark';

// The saved global.theme as a choice; anything but light or dark (absent
// included) follows the OS.
export function themeChoiceOf(saved: string | undefined): ThemeChoice {
  return saved === 'light' || saved === 'dark' ? saved : 'system';
}

// Default server URL per provider; Gitea and Forgejo are self-hosted, so
// they have none and the user types it.
export const providerURLs: Record<string, string> = {
  github: 'https://github.com',
  gitlab: 'https://gitlab.com',
  gitea: '',
  forgejo: '',
  bitbucket: 'https://bitbucket.org',
};

// accountPrefill turns the server of an unmatched clone's remote into the
// start of a new account: a known provider and its URL, or the server's
// https URL. An SSH alias (no dot) says nothing about the server, so it
// prefills nothing; a port belongs to the remote's protocol and is dropped.
export function accountPrefill(host: string | undefined): { provider?: string; url?: string } {
  const name = (host || '').trim().toLowerCase().replace(/:\d+$/, '');
  if (!name || (!name.includes('.') && name !== 'localhost')) return {};
  for (const [provider, url] of Object.entries(providerURLs)) {
    if (url && new URL(url).hostname === name) return { provider, url };
  }
  return { url: `https://${name}` };
}

// Account names in the account groups take their provider's brand colour
// (the logo's main hue), darker in the light theme and lighter in the dark
// one so it reads on the card. An unknown provider keeps the text colour.
const providerColors: Record<string, [light: string, dark: string]> = {
  github: ['#4a56b0', '#8f9cf0'],
  gitlab: ['#c4501a', '#fc8a4f'],
  gitea: ['#4d7c1f', '#8bc34a'],
  forgejo: ['#b91c1c', '#f0605a'],
  bitbucket: ['#0052cc', '#4c9aff'],
};

export function providerColor(p: string | undefined, theme: string): string {
  const c = p ? providerColors[p] : undefined;
  return c ? c[theme === 'light' ? 0 : 1] : '';
}

export function providerLabel(p: string): string {
  const map: Record<string, string> = {
    github: 'GitHub', forgejo: 'Forgejo', gitea: 'Gitea',
    gitlab: 'GitLab', bitbucket: 'Bitbucket',
  };
  return map[p] || p;
}
