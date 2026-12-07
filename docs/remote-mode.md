# Remote mode

> For anyone who manages the clones of another computer over SSH: how to connect, what runs where, what Gitbox installs on the host, and how to read a failed connection.

Remote mode manages the clones of another computer, such as a headless server, from GitboxApp on this computer. On the first connection, GitboxApp installs a matching `gitbox-server` on the host by itself: no root, no internet on the host, no listening port. Hosts must run Linux (amd64 or arm64) or macOS on Apple silicon. Windows hosts are not supported.

![GitboxApp runs the system ssh to the host, where gitbox-server joins a daemon that runs git and calls the provider; VS Code Remote-SSH and ssh -t terminals open host folders from this computer. The first connection installs gitbox-server after a SHA-256 check; each connection starts it only when its hash matches. Uninstall deletes only what Gitbox installed.](diagrams/remote-connection.png)

## Before connecting: an alias that needs no prompt

Remote mode runs the system `ssh` with the user's own configuration, `known_hosts`, `ProxyJump` and agent, and never adds `StrictHostKeyChecking`, `UserKnownHostsFile` or `-F`. Gitbox stores only the `Host` alias or host name, optionally as `user@host`.

```text
Host my-server
  HostName my-server.example.org
  User alex
```

`ssh` runs with `BatchMode=yes` and never answers a prompt, so `ssh my-server` must log in without asking anything:

- The key sits in an agent or has no passphrase. Otherwise the login fails with `ssh_auth`.
- The host key is already in `known_hosts`, for every `ProxyJump` hop too. Otherwise it fails with `ssh_hostkey`: run `ssh my-server` once in a terminal and accept the key.
- An agent that asks for approval, such as 1Password, shows the request in its menu bar or tray icon; after 3 seconds the window points there. An unanswered request fails with `ssh_agent` after about a minute, and a login still waiting after 75 seconds stops with `ssh_login`.

## Managing remote hosts

Choose **Manage remote hosts…** in the **+** menu after the tabs, or in the host switcher next to the title. The **Remote hosts** page opens under **This computer** in the main window, also when chosen from a remote session or a standalone remote window. **Back** or **Esc** returns to the dashboard. `GitboxApp --remotes-window` opens the same page at startup. Preferences hold no host list; their **Host {host}** section belongs to the host on screen. In a host's tab, the Preferences header takes the remote window color and its title reads **Preferences of {host}**, so I never mistake them for this computer's.

![The Remote hosts page annotated: Add a host with alias completion and server folder, the host list and its details, Connect, Editor, Remote window color, and the context menu with Uninstall the gitbox server… and Remove from this list.](../assets/annotated-remote.png)

### Adding a host

Type an alias, or pick a suggested line of the SSH configuration, and click **Add**. The list holds the `Host` entries of `~/.ssh/config` and its includes, minus patterns and hosts already added; typing completes inline, and **Tab** or **→** accepts. Fill **Server folder** only when the host's home does not allow programs to run (see [What is installed on the host](#what-is-installed-on-the-host)). Gitbox only reads the SSH configuration and checks the alias with `ssh -G`, which misses an unknown host. The host goes in the `remotes` list of this computer's `gitbox.json`.

### Host actions

Selecting a host shows its system, Gitbox server version and last connection.

- **Connect** opens the host's session; **Go to session** shows it when it is already open.
- **Connection log** brings the open host to the front with its log.
- **Editor** picks the editor for this host (see [Editors](#editors)).
- Right-click, the menu key or **Shift+F10** opens the context menu: **Connect** or **Go to session**, **Connection log**, **Uninstall the gitbox server…** and **Remove from this list**. **⌘-click** (**Ctrl-click** on Windows and Linux) and **Shift-click** select several hosts, and the menu then acts on all of them.

### Remote window color

**Remote window color** tints the sidebar, the band over the content, the selected tab, the alias badge and the Preferences header of every remote session. Pick blue (the default), teal, violet, amber, rose or green, or **Reset to blue**. Open sessions change within a second, without reconnecting. The color stays on this computer as `remote_tint`.

## Connecting

**Connect** opens the host as a session of the main window. The **+** menu also connects: its field searches saved hosts or takes an alias, a host name or `user@host`, and **Connect to {host}** saves it as typed. A value starting with `-` or holding two `@` asks for a `Host` entry instead. **Connect to an SSH host…** lists `Host` entries not added yet.

`GitboxApp --remote <alias>` opens a standalone window titled `gitbox · <alias>`. A host is open in one place at a time: choosing a host another window has brings that window forward.

The session reads **Connecting to {alias}…**, and the first time **Installing gitbox on {alias}…**, with **Disconnect** and **Show log**.

## Tabs and the session pill

**Preferences → General → Appearance → Sessions** picks **Tabs** (the default) or **Pill**, applied at once without a reload.

- **Tabs**: **This computer** comes first, one tab per host after it, and the **+** last. Each tab shows how many clones need attention. ⌘1 to ⌘8 (Ctrl elsewhere) pick a tab, ⌘9 the last, ⌘T opens the **+** menu, ⌘W disconnects the host on screen. Arrow keys, **Home** and **End** move between tabs; dragging or **Shift+←**/**Shift+→** reorders hosts. The shortcuts do nothing in a text field or dialog. A host tab's ✕ disconnects it.
- **Pill**: the switcher next to the title names the session on screen and counts the others, such as **+2**. Its menu marks sessions **On screen**, **Not open** or **Closed, still connected**. **Close this session** returns to **This computer** and keeps the host connected for 10 minutes, so choosing it again brings it back as it was.
- **Both**: each session keeps its own dialogs and status, and hidden ones keep checking. A window holds eight sessions; at the limit, the oldest closed-but-connected one ends, or Gitbox asks to close one.
- **After a restart**: the main window reopens the hosts it had open at the last quit, in the same order; closed sessions stay closed. **This computer** shows at once while the hosts connect in the background, the one that was on screen first. Once that host connects, the window switches to it, unless another tab was chosen meanwhile. If it fails, the window stays on **This computer** and the host's tab shows the failure. A host removed from the list, or open in a window of its own, is skipped. A `--remote` window neither saves nor reopens hosts.

## What a remote window can do

A remote session is the full window, fed by the host. A host without `gitbox.json` opens onboarding as **Set up gitbox on {host}**; nothing is written there until a folder is chosen, so disconnecting before leaves the host unchanged. Its account step connects with a token only (**Continue with a token**), because browser sign-in cannot keep passwords on a remote host.

Almost all the work runs on the host. That covers the status and its list of linked worktrees, **Fetch all**, **Fetch**, periodic checks, details and pull request badges. It also covers **Find projects**, credential checks, **System check**, clone, pull, delete clone and create repository. The sweep, reconcile and adoption run there too. So does every change to the host's `gitbox.json`: accounts, roots, scan depth, ignored clones, host settings, its Git config fixes, repair and backup restore. Token and SSH credentials are set up there, and GCM is refused (see [Remote hosts](credentials.md#remote-hosts)). Texts name the host, such as **Delete clone folder on {host}…**. A launch from a linked worktree's row opens in that worktree's folder on the host.

A few things stay disabled. Autostart reads _Not available in a remote window_. **Reveal in Finder** or **Reveal in Explorer**, the account folder and the config's **Open in Editor** read _Not available for remote hosts_. Language, theme, sidebar and window size stay preferences of this computer, shared by all its windows.

### Typing a folder of the host

Onboarding and **Clone roots** show a text field instead of a folder dialog. Type a host path such as `~/git`; 300 ms later the host says what it resolves to, that it will be created, or that it cannot be used. The host rejects anything that is not absolute after `~`, or holds control characters, with `remote_path_invalid`.

### When another window saved first

Several windows, and a GitboxApp on the host, can save the host's `gitbox.json`. A save never overwrites a newer change: it fails with _Settings changed on disk. Your last change was not saved. Try again._ and shows the file as it is. The file is replaced in one step, never half-written. A change repeated after a drop applies once, or fails with _That already exists_ or _That no longer exists_.

### What the window trusts

Everything the host sends is untrusted. `https` links open in this computer's browser, `http` links after a dialog shows the full address, and other schemes are refused. Names and paths show as text and never run. A window takes at most 10,000 repositories and 1,000 accounts; a red **!** on the switcher marks a cut list, which the log names.

## Reconnecting

A dead `ssh`, a closed lid or three missed heartbeats 10 seconds apart drop the link. The window keeps its last state, dimmed and inert, and tries again after 2, 5 and 10 seconds. A new connection must reach the same server build. When the host's daemon kept every missed event, the window keeps its rows and work in flight; otherwise it reloads everything. Either way the status bar says Gitbox is reading the clones, and actions return once that finishes. When all attempts fail, the status bar offers **Connect**, and no background check runs meanwhile.

### When the connection drops during a long action

Clone, pull and **Fetch all** run in the host's daemon. Closing the window, **Disconnect** or a drop only detaches the window: the work goes on. After reconnecting, the window gets what finished meanwhile. A request still in flight is asked again by its id, so the host answers with the first result instead of running it twice. An interrupted **Fetch all** reports in the status bar.

Without the daemon, a drop stops the work. A stopped clone may leave its folder; the next reconcile reports it and Gitbox never deletes it. A stopped pull leaves the clone as it was or fast-forwarded.

## Opening the host's folders

Editors, terminals and AI harnesses on this computer open host folders the way VS Code Remote-SSH does. The folder must be absolute, at most 4,096 bytes, with no NUL, CR or LF, or the action fails with `not_available_remote_path`. The alias always comes from this computer's list.

### Editors

VS Code and VS Code Insiders open host folders and workspace files with `code --remote ssh-remote+<alias> <folder>`, through the Remote-SSH extension. Other editors show dimmed with _This editor can't open folders on remote hosts_. With an editor chosen for the host instead of **Auto**, the others are dimmed too, and the choice is saved as `editor` in the host's entry. An uninstalled choice shows as not installed. On Windows, `code` is a batch file, so a folder with `%`, `!`, `^`, `&`, `|`, `<`, `>` or `"` fails.

### Terminals

The profiles are this computer's: a host's tab or window keeps **Preferences → Tools → Terminals → Manager** off, and the **This computer** tab edits them. A terminal profile opens a local terminal that runs:

```text
ssh -t -- my-server 'cd -- '\''/srv/my repo'\'' && exec "$SHELL" -l'
```

The `cd` is quoted for the host's login shell, fish included. On a host without a UTF-8 locale, fish shows non-ASCII letters of the folder name garbled in its prompt and `pwd`, but the terminal is in the right folder. Gitbox adds no `ssh` option, so a passphrase or host key prompt shows in the terminal. On macOS, Terminal and iTerm run it through the login shell, and a profile that cannot run a command, such as `open -a Warp`, is refused. On Linux the terminal runs `ssh` directly. On Windows, WezTerm or Alacritty with default arguments run `ssh` directly; every other profile, Windows Terminal included, starts `ssh.exe` in a new console.

### AI harnesses

A harness detected on the host runs there, in the folder, in a terminal of the default profile. Only catalog harnesses run, with no arguments; anything else fails with `harness_not_allowed`.

A [harness folder](customizing.md#per-account-harness-folders) comes from the account in the host's `gitbox.json` and must be an absolute folder of the host. The variable name comes from this computer's catalog, never from the host.

[AI desktop apps](customizing.md#ai-desktop-apps) run only on this computer. A remote window lists none of them, neither the host's nor this computer's, and a call that tries to start one fails with `not_available_remote`.

## What is installed on the host

Everything lives in the server root: the host's `server_dir`, or `~/.gitbox-server`.

```text
<root>/<build>/gitbox-server       the server, mode 0700
<root>/<build>/in-use.<client id>  one per connected session
<root>/<build>/state/              daemon socket, pid, lock and events log (0700)
<root>/<build>/daemon.fallback     why the last session ran without the daemon
<root>/.gc.lock/                   garbage-collection lock
<root>/logs/<build>.log[.1..3]     server log, rotated at 1 MiB
```

`<build>` is version, commit and pinned hash. Folders are `0700`; nothing goes to `/tmp`. A `server_dir` that is the home or the root folder fails with `server_dir_unsafe`.

The install needs twice the server's size free, checks the upload's SHA-256 before it runs, and test-runs it. On a home mounted `noexec`, the test fails: set **Server folder** to a folder that allows programs to run. Every start checks the hash again. A file with the wrong hash never runs; **Reinstall server** deletes that build and installs it again. Old builds, stale uploads and their logs clean themselves up.

### The daemon

One daemon per user and build keeps work running between connections. It runs fetch-all and pull request refreshes at the last window's interval, without touching any working tree. It keeps results for 10 minutes and its last 1,000 events, never a token. Its socket is `0600`, it checks each peer's user id, and it opens no TCP port. It exits after 24 hours with no window and nothing running. To stop it by hand:

```bash
kill $(cat ~/.gitbox-server/<build>/state/daemon.pid)
```

On a Linux host with `KillUserProcesses=yes`, logging out ends it; `loginctl enable-linger` keeps it. When it cannot start, the session runs without it. The log then says _the host serves this session without the daemon (…): work stops if the link drops_, and **Run doctor** shows why.

### Uninstalling

**Uninstall the gitbox server…** stops the daemons and deletes only what Gitbox put in the server root, asking again when another session still uses it. Repositories and the host's `gitbox.json` stay, and the host shows **Not installed** until the next connection. With several hosts selected, it goes one by one; a login still waiting after 75 seconds fails that host and moves on. **Remove from this list** forgets the host, its editor and server folder on this computer, keeps open sessions, and changes nothing on the host.

## Reading the connection log

**Show log** opens the last 2,000 lines: steps with exit codes and durations, install decisions, `ssh` and server stderr, and the daemon's state. **Copy log** copies it. **Run doctor** checks the host: server build, git version, config path and whether that folder allows writing and running programs. It also checks credentials, whether each clone root is readable and why not, and the daemon. Lines are scrubbed: no token or password.

## Error codes

The window shows a sentence; the log shows the code.

| Code | Meaning and fix |
| --- | --- |
| `ssh_missing` | No `ssh` here. Install OpenSSH. |
| `ssh_auth` | Login needed a prompt. Load the key in an agent or drop its passphrase. |
| `ssh_agent` | The agent did not sign, often an unapproved 1Password request. Retry and approve in time. |
| `ssh_login` | No login within 75 seconds. Approve the agent's request and retry. |
| `ssh_hostkey` | Host key unknown or changed. Run `ssh <alias>` once in a terminal. |
| `ssh_config` | `ssh` cannot read the alias's configuration. Fix it. |
| `ssh_failed`, `ssh_timeout` | Another `ssh` failure, such as an unknown host or no answer. See the log. |
| `banner_overflow` | The login shell printed over 1 MiB. Quiet its startup files for non-interactive sessions. |
| `unsupported_os` | Not Linux or macOS. Windows hosts are not supported. |
| `unsupported_arch` | Not amd64 or arm64. |
| `unsupported_intel_mac` | An Intel Mac. Only Apple silicon works. |
| `server_target_missing`, `server_build_mismatch`, `unstamped_build` | This GitboxApp lacks a matching server. Use a release build. |
| `hash_mismatch` | The installed server does not match and did not run. Use **Reinstall server**. |
| `version_mismatch` | Another server build answered. Connect again. |
| `disk_full` | Less than twice the server's size is free. |
| `no_hash_tool` | The host lacks `shasum`, `sha256sum` and `openssl`. |
| `noexec` | Programs cannot run in the server folder. Set **Server folder**. |
| `server_dir_unsafe` | The server folder is the home or root. Pick one of its own. |
| `server_crashed` | The server stopped. The log shows its last lines. |
| `not_connected` | The session is not connected. |
| `not_implemented_remote`, `read_only` | The action has no remote side. |
| `not_available_remote` | No remote equivalent, such as the file manager. |
| `not_available_remote_path` | The folder is invalid or unsafe to pass on. |
| `remote_path_invalid` | Not an absolute host path, or holds a control character. |
| `remote_editor_unsupported` | This editor cannot open host folders. |
| `remote_editor_not_chosen` | Not the editor chosen for this host. |
| `harness_not_allowed` | Not a catalog harness, or has arguments. |
| `gcm_unsupported_remote` | GCM does not work on hosts. Use a [token](credentials.md#remote-hosts). |
| `unknown_alias` | No saved host has that name. |
| `window_closed` | The action needs the host open. Open it first. |
| `tint_unsupported` | Not one of the six remote colors. |

## macOS hosts

- **Remote Login**: turn it on in **System Settings → General → Sharing → Remote Login**; a restricted list admits the `com.apple.access_ssh` group.
- **Quiet `~/.zshenv`**: zsh reads it, not `~/.zshrc`, for SSH commands, and its output counts as banner (`banner_overflow`).
- **Git**: the server prefers Homebrew git (`/opt/homebrew/bin/git`) over Apple's; **Run doctor** shows which answered.
- **Credentials**: the login keychain stays locked over SSH, so GCM is refused. Token and SSH accounts work.
- **Protected folders**: macOS keeps SSH sessions out of `~/Documents`, `~/Desktop`, `~/Downloads` and iCloud Drive, so a clone root there fails with `Operation not permitted`. Move the root, for example to `~/git`. Giving `/usr/libexec/sshd-keygen-wrapper` Full Disk Access also works, but opens those folders to every SSH login.
- **No Gatekeeper prompt**: the server arrives over SSH unquarantined, with the ad-hoc signature Apple silicon needs.

## SSH connections on each client OS

On macOS and Linux, GitboxApp reuses one SSH connection for its commands. It uses the user's own control master for the alias, or its own, with the socket in the Gitbox config folder, kept 10 minutes. A reconnect then needs no new signature, so an approving agent asks once. After a lost link, GitboxApp ends its own control master before it connects again, so the attempt opens a new connection instead of waiting on the lost one. That reconnect signs in again, and an approving agent may ask once more. GitboxApp never ends the user's own control master. Windows OpenSSH has no control master, so each command signs in: two per connection, a few more during an install.
