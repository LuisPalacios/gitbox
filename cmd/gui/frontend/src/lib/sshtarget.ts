// The host the + menu of the tabs connects to when I type one (#474). A
// remote is saved by what I type, so the text must be an alias as
// pkg/config.ValidRemoteAlias accepts it: an ssh_config alias or a host name
// of letters, digits, dot, underscore and hyphen, optionally after one user
// and an @ (#485), at most 64 in all, and neither part starting with a
// hyphen. ssh resolves the host and logs in as that user. Anything else gets
// a hint instead. It has no runtime imports, so sshtarget.test.mjs can load
// it alone.

const ALIAS = /^(?:[A-Za-z0-9._][A-Za-z0-9._-]*@)?[A-Za-z0-9._][A-Za-z0-9._-]*$/;
const MAX_ALIAS = 64;

/** What the typed text connects to: the alias to add and open, or the reason it cannot. */
export type SSHTarget = { alias: string } | { hint: 'hostMenu.aliasHint' };

/** sshTarget reads the text typed in the + menu as a host to connect to. */
export function sshTarget(text: string): SSHTarget {
  const alias = text.trim();
  return alias.length <= MAX_ALIAS && ALIAS.test(alias) && !alias.startsWith('-') ? { alias } : { hint: 'hostMenu.aliasHint' };
}
