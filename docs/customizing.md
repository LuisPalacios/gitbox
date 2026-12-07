# Customizing Gitbox

> For everyday users: every preference, the system check, clone roots, editors, terminals, AI harnesses, containers, fleet recipes, updates and config recovery.

[Using Gitbox](gui-guide.md) covers the window and daily work. This guide covers what to change and fix around it. Every key named here is described in [Configuration reference](config-reference.md).

## Preferences

![The Preferences page with the section index, the search field and the Appearance options, from Language to Version detail](../assets/screenshot-preferences.png)

The gear icon opens **Preferences** in place of the current view; **Back**, the gear or **Esc** returns. The index jumps to each section, **Search preferences** filters options by name and meaning, and each **?** button explains its option.

**General** applies to the whole app and every session:

- **Appearance → Language**: English or Español. It applies at once.
- **Appearance → Theme**: System, Light or Dark.
- **Appearance → Sessions**: **Tabs** (default) or **Pill**, how the main window switches between computers ([Remote mode](remote-mode.md)).
- **Startup → Run at startup**: opens Gitbox at login on macOS (a launch agent) and Windows (the user's `Run` registry key). Linux reports it as unsupported.

**This computer** belongs to the session on screen. In a host's tab it reads **Host** and the alias, and its options belong to that host.

- **Configuration → Config**: the path to `gitbox.json`, with **Open in Editor**.
- **Configuration → Fleet recipe**: **Export recipe** and **Import recipe** (see [Fleet recipes](#fleet-recipes)).
- **Clones → Clone roots**: the clone roots, the default first, with **Change** (see [Clone roots](#clone-roots)).
- **Updates → Quick check**: Off, 1m, 5m, 15m or 30m.
- **Updates → Maximum fetch age**: 1h, 6h, 12h or 24h.
- **Updates → Idle sweep**: On or Off.
- **Updates → Show plan before Pull all**: On or Off (Off by default).
- **Pull requests → PR / reviews**: badges for open pull requests and review requests, plus **Include drafts** to count drafts.
- **Global Git → Global gitignore**: the startup check of the global gitignore (see [Global Git warnings](#global-git-warnings)).

The **Updates** settings are per session; a session that never set them uses the general value or the default. [Using Gitbox](gui-guide.md#automatic-checks) explains each check.

**Tools** holds **Terminals → Manager** (see [Terminal profiles](#terminal-profiles)), **AI tools → Manager** (see [The AI tools manager](#the-ai-tools-manager)) and **Diagnostics → System check**, whose **Run** opens the [System check](#system-check) and shows the last result beside the button.

**About** shows the **Version** and the **Author**, with a link to the GitHub repository.

## System check

**Preferences → Tools → Diagnostics → System check** opens a page that runs the check each time it opens. **Check again** repeats it. The page shows:

- Summary tiles for the tools found, the credential permission findings and the background checks.
- **Credential file permissions**: each finding with its path, problem and suggested action.
- **Startup timing**: one bar per startup stage, in milliseconds.
- **Background checks**: each scheduled check with its last result, whether it runs now and its next time.
- **External tools**: `git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add`, and `wsl` on Windows, each with its path and version, or its purpose and an install command when missing. Tools the config needs show as required.

The status bar's **Review permissions** opens this page after the startup [permission audit](credentials.md#credential-file-permissions) finds exposure.

Choosing GCM without Git Credential Manager installed shows its install command in the account and credential screens.

On Windows, Gitbox never runs the `C:\Windows\System32\wsl.exe` stub, which asks to install WSL when it is missing. It reads the distributions from the registry, so `wsl` appears only when one is installed.

### Exporting diagnostics

In a local window, **Export diagnostics…** shows the exact JSON first; **Save JSON…** writes it to a file to attach to a bug report. The file describes the shape of the setup without identifying data:

- Accounts, hosts, sources, clones and roots appear as placeholders such as `account-1`, `host-1`, `repo-1` and `root-1`, numbered within the file and never derived from the real names.
- Each placeholder keeps its provider, credential type, flags and last status.
- Settings that are choices from a list, such as the theme or the quick check interval, keep their value. Paths, URLs, host names, names and commands appear only as a count or as present.
- Versions, recent operation codes and timings, queue depth and startup timings complete it.

The export refuses to write a file that still holds text that looks private. That covers a URL, an email address, an absolute path or a token.

## Clone roots

A clone root is a folder that holds clones at `<root>/<account>/<org|user>/<repo>`, such as `~/00.git`. New accounts clone into the default root.

Open **Preferences → This computer → Clones** and click **Change** next to **Clone roots**. Each root shows how many repositories it holds, the default carries a **Default** badge, and a missing root reads **Not found on disk**.

- **+ Add root…** adds a folder and creates it when missing.
- **Make default** sends new accounts to this root. Existing accounts stay where they are and no clone moves.
- **✕** removes a root. When clones live under it, Gitbox asks to forget them with **Forget and remove**; their files stay on disk.
- **Nested scan depth** sets how many levels below a container Gitbox looks for nested clones (default 1).

With two or more roots, a row's **Clone**, **Add & Pull** and the first projects of a new account ask where to go. The account's root comes first, and the account remembers it. **Pull all** never asks.

Gitbox compares clone paths the way each file system does: Windows ignores case, macOS asks the volume and Linux checks the folder. It refuses to place, adopt or relink a clone into a folder that is inaccessible or already used. When two existing entries resolve to the same folder, **Needs attention** lists both; correct the wrong entry, and Gitbox keeps both records until then.

## Editors

Gitbox detects VS Code and Zed on the `PATH` at startup and saves them in `global.editors` with their full paths. Add any other editor there by hand with its `name` and `command`. Cursor and other agentic IDEs appear among the [AI harnesses](#ai-harnesses), not the editors.

The first entry of `global.editors` is the row's editor button; reorder that array in `gitbox.json` to change it, and the **Open with** menu follows the same order. The row's harness button is the AI harness marked `default` in `global.ai_harnesses`, or the first visible installed one when none is; the background sync restores the catalog order of that array, so reordering it changes nothing.

## Terminal profiles

At startup Gitbox detects the installed terminal apps and shells and pairs them into launchable profiles:

- **Windows**: Windows Terminal, WezTerm, Alacritty, Tabby, ConEmu, Hyper, Mintty and ZOC, with PowerShell 7, PowerShell 5, Command Prompt, Git Bash and one WSL shell per installed distribution. Each profile pairs a terminal with a shell, such as `Windows Terminal — PowerShell 7`.
- **macOS**: iTerm2, Terminal, Warp, Kitty, Ghostty, WezTerm and Alacritty. A profile is the terminal alone and runs the login shell (Zsh, Bash, Fish or Dash).
- **Linux**: GNOME Terminal, Konsole, Terminator, Foot, Alacritty, Kitty, Tilda, Guake and xterm. A profile is the terminal alone and runs the login shell (Bash, Zsh, Fish, Ksh or Dash).

On Windows, profiles that open a bare shell without a terminal app (`pwsh.exe`, `powershell.exe`, `cmd.exe`, `wsl.exe`) are hidden by default. When no modern terminal is installed, they show instead, and the Manager suggests **Install Windows Terminal for the best experience.**

### The Terminals Manager

**Preferences → Tools → Terminals → Manager** opens the profile editor as a page in place of Preferences. **Preferences** at the top of the page, or Escape, goes back. The page lists the detected terminals and shells and the profiles. For each profile:

- Mark it **Default** (the row's terminal button), **Preferred** (listed under **Open with**) or **Hidden**.
- Edit its name, terminal and shell, add profiles with **+ Add profile**, or delete the added ones. On macOS and Linux the shell defaults to **(login shell)**; on Windows a shell is required.
- Click **Re-detect** to pick up new terminals, shells or WezTerm entries without restarting.

Each change saves at once, and the row buttons, the **Open with** menus and the AI harness launches use it right away. Re-detection keeps flags, renames, edited arguments and added profiles. To pass extra flags, edit the profile's `args` in `global.terminal_profiles`.

Terminal profiles belong to this computer. In a remote host's tab or window, **Manager** stays off and says so: edit the profiles from the **This computer** tab.

### Windows Terminal and WezTerm profiles

When a profile matches, these two terminals open through their own config, keeping its font, colours and startup settings. Edits apply at the next launch.

- **Windows Terminal**: Gitbox reads `settings.json` from the Store install (`%LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\`), then Preview, then the unpackaged install (`%LOCALAPPDATA%\Microsoft\Windows Terminal\`). A matching profile opens as a new tab in the most recent window, so a saved window layout never spawns a second window. Hidden profiles and profiles from a disabled source never match.
- **WezTerm**: Gitbox reads the first `wezterm.lua` found at `$WEZTERM_CONFIG_FILE`, `$XDG_CONFIG_HOME/wezterm/wezterm.lua`, `~/.config/wezterm/wezterm.lua` or `~/.wezterm.lua`. On every OS, each entry of `config.launch_menu` becomes a profile and runs that entry's own `args`. Entries kept in a custom variable stay invisible: add `config.launch_menu = profiles` at the end of `wezterm.lua` to expose them. Lua picker callbacks, such as a per-entry `color_scheme`, do not run, because they fire only from WezTerm's own launcher.

To make a profile match, name it like the Gitbox shell: `PowerShell 7`, or the WSL distribution such as `Ubuntu-24.04`. Gitbox also accepts close names: `pwsh` or `PowerShell Core` for PowerShell 7, `Windows PowerShell` for PowerShell 5, `Command Prompt` for `cmd`, and `Git Bash`. Without a match, Gitbox uses the terminal's generic launch arguments.

## AI harnesses

AI command-line harnesses (Claude Code, Codex, Antigravity, Aider, Cursor Agent, OpenCode and others) need a terminal. Each one Gitbox finds appears under **Open with** in the clone and account ⋯ menus, and the default one, or the first visible one when none is default, is the row's harness button.

A harness opens in the default terminal profile, inside that profile's shell, in the clone's folder. The shell's startup files and `PATH` apply (`nvm` and `npm` on macOS and Linux, Git Bash on Windows), and the shell stays open when the harness exits. To run harnesses in another terminal, mark a different profile **Default**.

On macOS, Terminal and iTerm2 run the harness through AppleScript, so the first run may ask for Automation permission. Warp, Kitty, Ghostty and Alacritty cannot run a command at launch on macOS: as the default profile they show an error naming the profile. Mark iTerm2, Terminal or WezTerm as **Default** instead.

Gitbox looks for harnesses two seconds after launch, every ten minutes and on focus (at most once a minute). Besides `PATH`, it searches `~/.local/bin`, the Homebrew prefixes on macOS, and per-tool folders such as `%LOCALAPPDATA%\agy\bin` for Antigravity on Windows. Each harness lands in `global.ai_harnesses` with a `name`, a `command` and optional `args`, such as `["--model", "sonnet-4.6"]`. An uninstalled harness disappears from the menu but stays in the config, so reinstalling it brings back its `args`. Gitbox never rewrites entries added by hand.

### The AI tools manager

**Preferences → Tools → AI tools → Manager** opens the list of this computer's AI harnesses as a page in place of Preferences. **Preferences** at the top of the page, or Escape, goes back. The page groups the harnesses into command-line tools and desktop apps, and marks each one **Detected**, **Not installed** or **Added by you**. For each harness:

- Mark it as the default (the row's harness button), or choose **No default** so the first visible installed harness takes the button.
- Hide it from the rows and the **Open with** menus, or show it again. A detected harness can be hidden but not deleted.
- Add a harness with **+ Add tool**: a name, a command or full path, and its arguments, one per line, so an argument with spaces stays whole. Edit or delete the harnesses I added.
- Click **Re-detect** to look for harnesses at once, without waiting for the next check.

Each change saves at once, and the row buttons and the **Open with** menus use it right away. A save keeps any change another window made meanwhile to accounts, clone roots or other preferences. Re-detection keeps the default and hidden flags and the added harnesses.

AI harnesses belong to this computer. In a remote host's tab or window, **Manager** stays off and says so: change them from the **This computer** tab. To give a harness its own folder for each account, see [Per-account harness folders](#per-account-harness-folders).

### AI desktop apps

Gitbox also detects the AI desktop apps of its catalog, such as Claude Desktop and ChatGPT with Codex. A desktop app opens from the row button, the **Open with** menus and the account menu like a command-line harness, and it can be the default. It never runs in a terminal. The catalog gives each app a launch mode per operating system:

- Folder: the app opens on the clone, worktree or account folder. ChatGPT on Windows works this way.
- Open: the app opens, or comes to the front when it is already running, and a short notice says the folder was not passed. I choose the folder inside the app. Claude Desktop on every system and ChatGPT on macOS work this way.

On Windows Gitbox starts the app through its package entry with `explorer.exe`, on macOS with `open`, and on Linux with `gtk-launch`, or `gio launch` on the detected `.desktop` file when `gtk-launch` is missing. A failed launch shows the usual failure notice. Per-account harness folders do not apply to desktop apps, and the GitHub CLI check does not run after the launch: the app keeps its own environment. Desktop apps run only on this computer: a remote host's tab or window does not list them.

### Per-account harness folders

Claude Code, Codex, GitHub Copilot CLI and Mistral Vibe keep their login, settings and history in a folder that a variable can move: `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME` and `VIBE_HOME`. To keep one login per account, open **Edit account → AI harness folders** and give a harness an absolute folder, such as `/Users/me/.claude-work`. When that harness opens from the account's clones or folder, Gitbox sets the variable to the folder for that harness. Without a folder the harness starts with the environment unchanged.

The editor refuses a relative path or a file. A folder that does not exist yet is saved and flagged in the editor and on the account card. The harness still gets it: some harnesses create it, others report it. A value that is not absolute, from a hand edit, blocks that harness until it is fixed. On Windows, a Command Prompt shell inside a terminal app such as Windows Terminal refuses some folders. That covers a folder with a character special to it, such as `%`, `&`, `(` or `;`, or with doubled spaces. A PowerShell or Git Bash profile carries it. The folders are paths, never secrets, belong to this computer and stay out of fleet recipes. The key is [`harness_profiles`](config-reference.md#account-keys).

## GitHub CLI account

A clone commits and pushes as its account, but the GitHub CLI (`gh`) keeps one active account per host for every folder. After a terminal profile or an AI harness opens on a clone or folder of a GitHub account, Gitbox reads the active account with `gh config get --host <host> user`. When it is another account, the launch still opens, and a warning in the status bar names it. **Details** shows `gh auth switch --hostname <host> --user <username>` with **Copy**, and the warning stays until you dismiss it. Gitbox never runs that command or any `gh auth` command, and never reads or stores a `gh` token. Nothing shows when `gh` is missing, has no login for the host, or already acts as the account in any letter case.

`GH_TOKEN` and `GITHUB_TOKEN` override the active account inside `gh`, and the check does not see them, so with either set its warning may not match what `gh` does.

The active account changes for every terminal and agent session at once whenever one of them runs `gh auth switch`. An agent that works on a clone of another account can bring the warning back that way. To act as one account for a single command without changing the active one, I give that command the account's token: `GH_TOKEN="$(gh auth token --hostname <host> --user <username>)" gh pr create`. The token lives only in that command's environment, and the active account that the warning reads stays as it was.

## VS Code workspaces and multi-repo containers

A multi-repo container is a clone that holds other clones in its working tree, for example a project whose `.code-workspace` file ties several clones together. Gitbox never creates, edits or deletes `.code-workspace` files.

### Workspace files

A clone with a `.code-workspace` file at its root becomes a container by itself, recorded in `repo.workspace`. With two or more files, the row shows **choose workspace** until one is picked. **Choose workspace…** in the ⋯ menu changes it, and Gitbox remembers it in `repo.workspace_preferred`. Gitbox forgets a preferred file after two successful reads find it missing. When it cannot read the root, it keeps the last known workspace and dims the 📁 icon. Hover it for details. Workspace detection runs at startup, on focus, after **Fetch all** and when the roots change. A container keeps its mark when its file disappears.

On a container with a workspace file, VS Code and its forks open the `.code-workspace` file. Those forks are VS Code Insiders, VSCodium, Cursor and Windsurf. Other editors open the folder.

### Clones below a container

Clones inside a container show indented below it. Gitbox looks down to the nested scan depth below the container and below each workspace folder inside it. Nested clones join their own account in place with an absolute `clone_folder` and never move.

A workspace folder inside the container that is not on disk yet shows as a dimmed **not cloned** row. A link that leads outside the container shows a dimmed **Outside the container** row. **Find on disk** looks for clones there to adopt one by one. Workspace folders outside the container stay under their own account. Gitbox reads up to 1 MiB per workspace file. Hover the workspace icon when reading fails. The container, the clones its workspace lists and their not-cloned folders show their names in blue.

### Containers without a workspace file

The ⋯ menu holds three entries under **Maintenance**. **Mark as multi-repo container** turns any clone into a container. **Unmark as multi-repo container** turns it back. **Re-scan for nested clones** looks again. A container with a workspace file has no **Unmark as multi-repo container** entry. Clones found outside the standard layout `<root>/<account>/<org|user>/<repo>` are added where they are, with an absolute `clone_folder`.

## Fleet recipes

A fleet recipe moves accounts and projects to another computer. In the main window, open **Preferences → This computer → Configuration → Fleet recipe → Export recipe** and review the JSON before saving. The recipe carries provider servers, usernames, credential types, tracked projects and logical root slots. It leaves out local account keys, Git author identities, credentials and absolute clone folders.

On the other computer, set up the clone roots and choose **Import recipe**. Map each slot to a root and enter each new account's Git author name and email. Review the table, then choose **Apply recipe**. Resolve collisions first. Gitbox only adds entries and keeps existing ones. Recipes from earlier builds may list extra definitions that Gitbox ignores. Then use **Fix credential** on each new account and download the projects.

## Updates and rollback

Gitbox checks for updates at launch and every six hours. When a newer version is out, an amber pill appears next to the title. Click it to install in place. Gitbox verifies the release signature and checksum and refuses an update that fails either check ([Releasing](releasing.md) explains the signature). It replaces what is installed next to the app, the whole `GitboxApp.app` bundle on macOS, and restarts. If the new version cannot start itself, the pill offers **Quit**; start the app again. The ✕ hides the pill until the next launch.

When the updater talks to GitHub, it may send a `GITHUB_TOKEN` from the environment. It sends it only over HTTPS to GitHub's own hosts, and drops it on any redirect elsewhere. Extraction refuses unsafe paths, links, more than 2,000 entries or 512 MiB.

On Windows, when the install folder needs administrator rights, Windows asks for approval. A helper checks the signature, the tag, the checksum and that the release is newer. It waits up to 60 seconds for Gitbox to close, then replaces `GitboxApp.exe` and nothing else.

The Linux AppImage only notifies: the pill opens the release page, and the new AppImage replaces the old file by hand.

### Rolling back

Gitbox keeps the previous version beside the new one. When the first launch after an update is cut short, the next launch offers **Roll back** to restore the old one. Once the new one works, **Keep this version** keeps it. The backup lasts up to seven days and is checked before restoring.

If the new app cannot start on Windows, recover by hand:

1. Close Gitbox.
2. Open `GitboxApp.exe.update-state.json` in the install folder and note the backup name in its `old` field.
3. Move the new `GitboxApp.exe` aside, if present, and rename the backup to `GitboxApp.exe`.
4. Before updating again, move any leftover `GitboxApp.exe.new` and `GitboxApp.exe.update-state.json` out of the folder.

Keep the moved files until the app starts.

## Global Git warnings

Gitbox checks the global Git config at startup and shows problems in the status bar.

- **Global identity.** A global `user.name` or `user.email` in `~/.gitconfig` can override the identity Gitbox sets per clone. **Remove** clears them, or **✕** dismisses the warning.
- **Credential Manager.** When an account uses GCM, Gitbox checks the global `credential.helper` and `credential.credentialStore`. **Configure** fixes both. [Credentials](credentials.md) explains the values per OS.
- **Global gitignore.** The warning appears when `~/.gitignore_global` is missing, its recommended block is old, its managed patterns repeat outside the block, or `core.excludesfile` is unset. **Install** writes a block of OS clutter patterns (`.DS_Store`, `Thumbs.db`, `*~` and more) and of the local-only files of AI harnesses between Gitbox markers, points `core.excludesfile` at the file and saves a timestamped `.bak-YYYYMMDD-HHMMSS` copy, keeping the last three. Lines and `!` negations outside the block survive, and copies of managed patterns outside it are removed. **Global gitignore** in Preferences turns only the startup check on or off (`global.check_global_gitignore`); **Install** always works.

  The harness patterns are `**/.claude/settings.local.json`, `CLAUDE.local.md` and `**/.claude/worktrees/` for Claude Code, `.aider.chat.history.md`, `.aider.input.history` and `.aider.tags.cache.v*/` for Aider, and `**/.factory/settings.local.json` for Droid. Shared harness files, such as `.claude/settings.json` or `AGENTS.md`, are not ignored. A block installed before these patterns reads as old until **Install** runs again.

## Config recovery

Before every meaningful save, Gitbox writes a dated copy such as `gitbox-20260401-143025.json` next to `gitbox.json` and keeps the 10 most recent.

When `gitbox.json` cannot be loaded, Gitbox opens **Config file could not be loaded** instead of the dashboard:

- **Restore** next to a backup brings that copy back. The broken file becomes another backup first, so nothing is lost.
- **Auto-repair in place** reloads the file and saves it in the current format, keeping a dated backup. It cannot fix what a reload cannot read.
- **Start fresh (new config)** starts first-run setup with a new config. Its first save backs up the broken file, so it can still be recovered by hand.
- **Exit** quits without changing anything.

[Configuration reference](config-reference.md) covers versions, migration and the backup rules.
