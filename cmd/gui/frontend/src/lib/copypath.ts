// copyPath puts a folder's full path on the clipboard and says so in the
// status bar (#580), for the Copy path entry of a clone's or a worktree's
// Actions menu. A clipboard the webview refuses reads as a failure notice.
import { get } from 'svelte/store';
import { t } from './i18n';
import { pushNotice, errorText } from './notices';

export async function copyPath(path: string): Promise<boolean> {
  const tr = get(t);
  try {
    await navigator.clipboard.writeText(path);
    pushNotice('success', tr('launcher.pathCopied'), [path]);
    return true;
  } catch (e) {
    pushNotice('error', tr('launcher.copyPathFailed'), [errorText(e)]);
    return false;
  }
}
