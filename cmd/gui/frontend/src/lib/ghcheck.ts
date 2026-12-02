// The GitHub CLI check after a launch (#520). A terminal or AI harness
// opened from a clone acts as the clone's account for Git, but gh keeps one
// active account per host. After the launch has started, the window asks
// the host that holds the clone which account gh is active as, and shows a
// warning that stays until dismissed when it is another one, with the
// command that switches it. The launch never waits for the check, and a
// failed check shows nothing.
import { get } from 'svelte/store';
import { bridgeFor } from './bridge';
import { t } from './i18n';
import { activeSession } from './session/active';
import type { StoreBundle } from './session/bundle';
import type { GitHubCLICheck } from './types';

// switchCommand is the command the warning offers. Gitbox never runs it.
export function switchCommand(check: GitHubCLICheck): string {
  return `gh auth switch --hostname ${check.host} --user ${check.username}`;
}

// launchWithGitHubCLICheck runs launch, then checks gh for accountKey in
// the session that was active when the launch started. It rethrows the
// launch's error, so callers keep their own error notice.
export async function launchWithGitHubCLICheck(accountKey: string | undefined | null, launch: () => Promise<void>): Promise<void> {
  const session = get(activeSession);
  await launch();
  if (accountKey) void warnIfGitHubCLIMismatch(session, accountKey);
}

// warnIfGitHubCLIMismatch asks session's host and pushes the warning.
export async function warnIfGitHubCLIMismatch(session: StoreBundle, accountKey: string): Promise<void> {
  let check: GitHubCLICheck;
  try {
    check = await bridgeFor(session).checkGitHubCLIAccount(accountKey);
  } catch {
    return;
  }
  if (!check?.mismatch || !check.host || !check.active || !check.username) return;
  const tr = get(t);
  session.pushNotice('warning', tr('notice.ghMismatch', { active: check.active }), [
    tr('notice.ghMismatchBody', { host: check.host, active: check.active, username: check.username }),
    switchCommand(check),
  ]);
}
