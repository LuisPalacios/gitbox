// The host the + menu of the tabs connects to when I type one (#474). A
// remote is saved by its ssh_config alias, so the text must be an alias as
// pkg/remote.ValidAlias accepts it: letters, digits, dot, underscore and
// hyphen, at most 64, not starting with a hyphen. A host name passes the
// same rule, and ssh resolves it. Anything else, such as user@host, gets a
// hint instead. It has no runtime imports, so sshtarget.test.mjs can load
// it alone.

const ALIAS = /^[A-Za-z0-9._-]{1,64}$/;

/** What the typed text connects to: the alias to add and open, or the reason it cannot. */
export type SSHTarget = { alias: string } | { hint: 'hostMenu.aliasHint' };

/** sshTarget reads the text typed in the + menu as a host to connect to. */
export function sshTarget(text: string): SSHTarget {
  const alias = text.trim();
  return ALIAS.test(alias) && !alias.startsWith('-') ? { alias } : { hint: 'hostMenu.aliasHint' };
}
