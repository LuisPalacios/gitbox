// The launch of an AI tool from a clone, a worktree or an account (#612).
// A command-line tool runs in the default terminal profile; a desktop app
// opens on the folder when its launch mode on this OS takes one, and
// otherwise opens or comes to the front, and one info notice says the
// folder was not passed. Only a command-line tool runs the GitHub CLI
// check after the launch: Gitbox starts it, so gh in it acts as the active
// account; a desktop app keeps its own environment, so the check says
// nothing about it. Errors reach the caller, which keeps its own failure
// notice.
import { get } from 'svelte/store';
import { bridge } from './bridge';
import { launchWithGitHubCLICheck } from './ghcheck';
import { pushNotice, errorText } from './notices';
import { t } from './i18n';
import { isDesktopApp } from './aitools';
import type { AIHarnessInfo } from './types';

// openAITool opens tool in path, or with path '' in the account's folder.
export async function openAITool(accountKey: string, path: string, tool: AIHarnessInfo): Promise<void> {
  if (!isDesktopApp(tool)) {
    const args = tool.args || [];
    return launchWithGitHubCLICheck(accountKey, () => (path
      ? bridge.openInAIHarness(accountKey, path, tool.command, args)
      : bridge.openAccountInAIHarness(accountKey, tool.command, args)));
  }
  const tr = get(t);
  let folderPassed = true;
  try {
    folderPassed = (await bridge.openInAIDesktopApp(accountKey, path, tool.name)).folderPassed;
  } catch (e) {
    // The Go side refuses with an i18n key, never with a folder or a link.
    const text = errorText(e);
    throw new Error(text.startsWith('aiTools.') ? tr(text) : text);
  }
  if (!folderPassed) {
    pushNotice('info', tr('notice.desktopNoFolder', { name: tool.name }), [tr('notice.desktopNoFolderBody')]);
  }
}
