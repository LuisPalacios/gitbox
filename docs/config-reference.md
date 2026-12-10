# Configuration reference

> For people who read or hand-edit `gitbox.json`: where it lives, how versions migrate, how Gitbox saves it and what each key means.

Gitbox writes this file itself. Hand edits suit bulk changes and recovery; Gitbox reloads the file when its window regains focus. [`json/gitbox.jsonc`](../json/gitbox.jsonc) is a complete commented example, and [`json/gitbox.schema.json`](../json/gitbox.schema.json) is its JSON Schema.

## Location

The file lives at `~/.config/gitbox/gitbox.json` on macOS, Windows and Linux, or at `$XDG_CONFIG_HOME/gitbox/gitbox.json` when that variable is set. Add a `$schema` member for validation and autocompletion in editors that read JSON Schema:

```json
{
  "$schema": "https://raw.githubusercontent.com/LuisPalacios/gitbox/main/json/gitbox.schema.json",
  "version": 6
}
```

Top-level members: `$schema` (optional), `version`, `global`, `accounts` and `sources`. The file holds no secret; [credentials.md](credentials.md) says where secrets live.

## The model

![Config model, version 6: Global holds roots, credential defaults and preferences. Accounts (who) feed sources (what), each source holds repos keyed org/repo that inherit identity and credential type, and the clone path is root / source folder / org folder / clone folder.](diagrams/config-model.png)

An account is one identity on a server. A source groups what to clone from one account, and one account can feed several sources. Repos inherit `default_credential_type`, `name` and `email` from their account unless they set their own.

## Versions and migration

The current format is version 6. Gitbox reads versions 2 to 6, migrates older files in memory and writes version 6 on the next save, after a backup:

- v3 → v4 turns `global.folder` and `global.extra_folders` into `global.roots`, in that order, so no clone moves.
- v4 → v5 drops the old `workspaces` section; the next disk scan fills `repo.workspace`.
- v5 → v6 drops a retired section. Anything it set up on a provider keeps running there.

Any other version is an error, so an older build refuses a newer file. Going back to an older build needs a backup from before the upgrade. Gitbox drops retired keys such as `experimental_remote` and converts the legacy `terminals` list. Additive changes never bump the version.

Gitbox keeps unknown members of `global`, accounts, sources and repos, and writes them back unchanged. They have no effect. Builds released before this rule drop them on save.

## Backups and safe saves

Before every real save, Gitbox copies the file to a dated backup in the same folder, such as `gitbox-20260401-143025.json`. It keeps the 10 most recent. Backups in the same second get a `-1` to `-9` suffix. Past ten, Gitbox warns and skips the backup, but still saves. Saves that only change the window position, folded layout or theme take no backup. The recovery screen restores any backup (see [customizing.md](customizing.md)).

Each save syncs a temporary file and renames it over the live one, keeping its permissions. Limits:

- Go does not guarantee an atomic rename on Windows; Unix filesystems rename atomically.
- Antivirus locks and network shares can block the replacement.
- A power loss can still lose the folder entry.
- Filesystems without hard links skip the backup with a warning and still save.

Several Gitbox processes can write the file. Each takes `gitbox.json.lock` and merges preference and layout changes. A change to accounts, sources or repos that clashes with another reloads the file. Gitbox then reports that the change was not saved.

## Clone paths

A clone lives three levels below a clone root:

```text
~/git/                      <- a root in global.roots
  github-alexdev/           <- source key, or source.folder
    alexdev/                <- org part of "alexdev/blog", or repo.id_folder
      blog/                 <- repo part, or repo.clone_folder
```

The root is `repo.root`, else `source.root`, else the first of `global.roots`. `repo.id_folder` is always relative. An absolute `repo.clone_folder`, starting with `/` or `~`, replaces the whole path. One starting with `../` does too, relative to the root.

Renaming an account renames its source's folder on disk when the folder carries the account key: `folder` is empty or equals the key. Gitbox then updates the paths it keeps under that folder, such as `root`, an absolute `clone_folder` and `global.ignored_clones`, and repairs the clones' linked worktrees. A source with its own `folder` keeps it. Changing a source's root or the default root pins existing clones to their root, so none moves. Clones outside this layout carry an absolute `clone_folder`. Gitbox compares paths with each filesystem's case rules and refuses a colliding destination.

**Tidy up…** moves a clone outside its account's folder to `<root>/<folder>/<org>/<repo>` under the clone's root, then removes its `clone_folder` and `id_folder`, and a `root` that names its source's own root. A `root` that names another root stays, since the clone moves inside it. Gitbox also updates the paths it keeps inside the moved clone, like after a rename.

## Global keys

| Key | Meaning |
| --- | --- |
| `roots` | Required. Clone roots; the first is the default. Supports `~`. |
| `nested_scan_depth` | Levels scanned inside a container. Default 1. |
| `ignored_clones` | Found clones chosen not to track, as absolute paths. |
| `language` | `en` or `es`. Default English. |
| `periodic_sync` | Quick check interval: `off`, `1m`, `5m` (default), `15m`, `30m`. `off` stops every automatic network check. An empty or unknown value reads as `5m`. |
| `show_pull_plan` | Show the plan before **Pull all**. Default off. |
| `theme` | `light` or `dark`. Absent follows the system. |
| `window.x`, `.y`, `.width`, `.height` | Window geometry, at least 640 × 480. Saved automatically. |
| `collapsed.sources`, `.repos` | Folded account groups and parent clones (`<source>/<repo>`). Entries for deleted or renamed ones drop on save. |
| `collapsed.sidebar` | Sidebar folded to its icon rail. |
| `collapsed.view` | Last view: `attention` (default), `all` or `account:<key>`. |
| `session_view` | `tabs` (default) or `pill`. The legacy `windows` opens tabs. |
| `clone_layout` | Where an opened clone shows: `split` (default, beside the list), `page` (over the list) or `inline` (under its row). |
| `clone_split` | The list's share of the width in the split layout, from `0.15` to `0.85`, saved when I move the divider. Absent means `0.42`; a value out of range reads as `0.42`. |
| `history_detail` | Where the History shows a version's detail, and its sizes: `place` is `right`, `below` or `full` (under both the list and the History in the split layout, below the graph in the other layouts), `width` is the detail's width beside the graph (`300` to `4000` px), `height` is the graph's height above the detail (`120` to `4000` px), and `dock` is the detail's height under the list and the History (`200` to `4000` px). Saved by the detail's switch, its dividers and Preferences. Absent values mean `right`, `380`, `232` and `320`; a value out of range reads as its default. |
| `open_sessions.hosts`, `.active` | Host tabs the main window reopens at launch: aliases in tab order, and the one on screen (absent for **This computer**). Saved at quit; absent with no host open. |
| `check_global_gitignore` | Check the global gitignore at startup. Default `true`. |
| `pr_badges_enabled` | Show pull request badges. Default `true`. |
| `pr_include_drafts` | Count draft pull requests. Default `true`. |
| `remote_tint` | Remote session colour: `#3b82f6` (default), `#14b8a6`, `#8b5cf6`, `#f59e0b`, `#f43f5e` or `#22c55e`. |
| `credential_ssh.ssh_folder` | SSH folder. Default `~/.ssh`. |
| `credential_gcm.helper` | GCM helper, usually `manager`. |
| `credential_gcm.credential_store` | `keychain`, `wincredman` or `secretservice`. |
| `credential_token` | Present when tokens are available. Empty. |
| `editors[].name`, `.command` | Extra editors: menu name and command. |
| `terminals[]` | Legacy list, converted on load, never written. |
| `terminal_apps[].id`, `.name`, `.command` | Detected terminal: id, name, path. |
| `terminal_apps[].args_template` | Arguments with `{path}`, `{command}`, `{shell_command}`, `{shell_args}`. |
| `shells[].id`, `.name`, `.command`, `.args` | Detected shell, one `wsl-<distro>` per WSL distro. |
| `terminal_profiles[].id`, `.name` | Profile id and menu name. |
| `terminal_profiles[].terminal`, `.shell` | Terminal and shell ids; an empty shell means the login shell. |
| `terminal_profiles[].args` | Arguments replacing the terminal's template. |
| `terminal_profiles[].default` | The profile the row's terminal button runs. |
| `terminal_profiles[].preferred` | Listed under **Open with**. |
| `terminal_profiles[].hidden` | Hidden from menus; the only way to drop a detected profile. |
| `terminal_profiles[].source` | Internal. Only `user` profiles can be deleted. |
| `ai_harnesses[].name`, `.command`, `.args` | AI command-line tools for **Open with**. |
| `ai_harnesses[].source` | Internal: `detected` or `user`. |
| `ai_harnesses[].missing` | Binary not found; hidden until it returns. |
| `ai_harnesses[].default` | The AI harness the row's harness button and the menus' first entry open. At most one; with none, the first visible installed harness. |
| `ai_harnesses[].hidden` | Hidden from rows and menus but kept in the config. |
| `ai_harnesses[].kind` | Absent for a command-line tool; `desktop` for an AI desktop app detected from the catalog's desktop table. Its `command` records where the app was found. A detected entry with a desktop app's name and no `kind`, which a Gitbox older than v2.23.0 writes when it saves, gets `desktop` back on the next detection. Desktop apps reach the rows and menus of a local window and open with their catalog launch mode ([AI desktop apps](customizing.md#ai-desktop-apps)). |
| `local`, `remotes[]` | Session settings and remote hosts (below). |

[customizing.md](customizing.md) explains editors, terminal profiles and AI harness actions.

## Session keys

`global.local` holds this computer's session settings, and each `global.remotes[]` entry holds one remote session's. An absent value falls back to the general key or the default.

| Key | Meaning |
| --- | --- |
| `periodic_sync` | This session's quick check interval. |
| `max_fetch_age` | `1h`, `6h`, `12h` or `24h` (default): an older fetch triggers a full fetch. |
| `idle_sweep` | `on` (default) or `off`: fetch clones one at a time while Gitbox is idle. |
| `show_pull_plan` | `on`, `off` or `auto` (older builds; reads as off). |
| `sidebar_collapsed` | Sidebar folded in this session. |
| `window.x`, `.y`, `.width`, `.height` | This session's window geometry. Saved automatically. |

A remote entry also has:

| Key | Meaning |
| --- | --- |
| `alias` | Required and unique, at most 64 characters. An `ssh_config` `Host` alias or host name, optionally `user@host`. |
| `server_dir` | Install folder of `gitbox-server`, absolute or `~/…`, for `noexec` homes. |
| `editor` | Remote-capable editor command. Empty means automatic. |
| `server_os`, `server_arch`, `server_version`, `last_connected` | Reported by the last connection. Saved automatically. |

[remote-mode.md](remote-mode.md) explains remote hosts.

## Account keys

`accounts` maps a key such as `github-alexdev` to an account.

| Key | Meaning |
| --- | --- |
| `provider` | Required. `github`, `gitlab`, `gitea`, `forgejo`, `bitbucket` or `generic`. |
| `url` | Required. Scheme and host, no path. |
| `username` | Required. Username on the server. For Bitbucket, the workspace that discovery lists. |
| `name`, `email` | Required. Default Git identity of its clones. |
| `default_credential_type` | `gcm`, `ssh` or `token`. |
| `fetch_concurrency` | Fetches at once against its server, 1 to 8, default 2. Accounts on one server share it; the smallest wins. Eight transfers run at most overall. |
| `harness_profiles` | Harness command to an absolute folder for its config folder variable, such as `"claude": "/Users/me/.claude-work"`. Never in recipes. See [Customizing](customizing.md#per-account-harness-folders). |
| `ssh.host` | SSH `Host` alias used in clone URLs. |
| `ssh.hostname` | Real SSH server. Derived from `url` when absent. |
| `ssh.key_type` | `ed25519` (recommended) or `rsa`. |
| `gcm.provider` | Sign-in hint: `github`, `gitlab`, `bitbucket` or `generic`. |
| `gcm.useHttpPath` | One credential per repository path. |
| `credential_transition` | Internal pending cleanup: `previous_key`, `rename_to`, `previous_type`, `staged_id`, `managed_ssh`. Identifiers only. Do not edit. |

## Source keys

`sources` maps a source key, the default first-level folder, to a source.

| Key | Meaning |
| --- | --- |
| `account` | Required. The account key. |
| `folder` | First-level folder instead of the key. |
| `root` | Its clone root. Default: the first root. |
| `repos` | Required. Repos keyed `org/repo`. |

## Repo keys

| Key | Meaning |
| --- | --- |
| `credential_type` | `gcm`, `ssh` or `token`, overriding the account. |
| `name`, `email` | Identity overrides. |
| `id_folder` | Second-level folder instead of the org. |
| `clone_folder` | Third-level folder instead of the repo name. |
| `root` | Clone root when it differs from the source's. |
| `fetch_all_remotes` | Fetch every remote, not only `origin`. |
| `container` | Multi-repo container with nested clones inside. |
| `workspace` | The container's `.code-workspace` file, kept in step with disk. |
| `workspace_preferred` | The file picked among several. |
