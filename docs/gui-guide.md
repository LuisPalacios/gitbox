<p align="center">
  <img src="../assets/screenshot-advanced.png" alt="Gitbox: the account sidebar and the Needs attention view" width="800" />
</p>

# Gitbox desktop — user guide

Gitbox is a desktop app that keeps your Git projects organized and up to date, even when you work with several accounts on GitHub, GitLab, Gitea, Forgejo and Bitbucket.

This guide covers everything from first launch to day-to-day use.

## Install

Download the installer for your platform from the [Releases](https://github.com/LuisPalacios/gitbox/releases) page:

- **Windows** — `gitbox-win-amd64-setup.exe` installs `GitboxApp.exe` to Program Files with Start menu shortcuts.
- **macOS** — `gitbox-macos-arm64.dmg` or `gitbox-macos-amd64.dmg`, for macOS 13 Ventura or later. Open the DMG and run its install script from Terminal.
- **Linux** — `gitbox-x86_64.AppImage`, self-contained: download it and run it.

You can also download a ZIP archive (`gitbox-<platform>-<arch>.zip`) and extract it by hand. Each one holds only the app: `GitboxApp.exe`, `GitboxApp.app` or `GitboxApp`.

> **macOS:** Apple doesn't sign the app. The DMG includes an "Install Gitbox" script that copies `GitboxApp.app` to `/Applications/` and removes the quarantine flags. Run `bash "/Volumes/gitbox/Install Gitbox.command"` from Terminal. For a manual install, run `xattr -cr /path/to/GitboxApp.app`.

Gitbox calls tools that are already on the system: **Git** on your PATH, and [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager) for GCM accounts. **Preferences → Tools → Diagnostics → System check** lists anything missing with the install command for your OS. See [System check](#system-check).

### Bootstrap script

On macOS, Linux or Windows (Git Bash), the bootstrap script downloads the latest release and installs the app:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/LuisPalacios/gitbox/main/scripts/bootstrap.sh)
```

Use `--version <tag>` for a specific release or `--prefix <dir>` to change the install directory (default `~/bin`; macOS installs `GitboxApp.app` to `/Applications/`).

On Linux the script also registers the app in the Activities menu, so you can search for "Gitbox" or drag it to the dock. Skip that with `--no-desktop`, or run it later on its own:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/LuisPalacios/gitbox/main/scripts/register-gitbox.sh)
```

Pass `--uninstall` to the same script to remove the menu entry. In-app updates and later bootstrap runs don't need a re-register.

On Windows the setup exe and the bootstrap script are alternatives: the setup exe installs into Program Files with a Start menu entry, the bootstrap script into `~/bin` with none. Pick one. When the bootstrap script finds a copy from the setup exe, it warns that the Start menu keeps launching that copy and leaves it in place. It also flags a half-removed install (an uninstall entry whose files are gone) and prints the commands to clean it up.

Headless hosts can't run the app. There, `--cli-only` installs the latest 1.x `gitbox` CLI from the v1 maintenance line. The script picks it on its own on Linux when neither `DISPLAY` nor `WAYLAND_DISPLAY` is set.

### Linux AppImage

Download the AppImage, make it executable, and run it:

```bash
chmod +x gitbox-x86_64.AppImage
./gitbox-x86_64.AppImage
```

The app needs a desktop environment with a display server (X11 or Wayland).

## Step 1: First launch

The first time you open Gitbox, a short guided setup walks you through three steps:

1. **Where do you keep your projects?** — pick your first **clone root**, the folder where your projects live on disk, such as `~/00.git` or `C:\repos`. The preview shows the folder layout and counts nearby projects. Existing clones stay where they are. Choose **Guided setup** to go on with the next two steps, or **Skip and open gitbox** to go straight to the dashboard. Both save the folder. You can add more roots later in Preferences.
2. **Connect where your projects are stored** — pick GitHub, GitLab, Bitbucket, or the **Forgejo** and **Gitea** tile (then choose which one and type the server address). Type your username, your name and your email. The name and email are prefilled from your global git identity when it has one, and they appear on the changes you save. Gitbox suggests an account folder name, such as `github-alice`. Choose **Edit folder name** to change it before signing in. Click **Sign in with the browser** and log in. Gitbox uses Git Credential Manager (GCM) for this.
3. **Choose your first project** — check the connected provider, server and username. Pick one project to download or one of the existing clones for that account. When the root already holds clones, the step starts on **Use an existing project**; **Download a project** switches to a download. Check the exact project folder and confirm. Once the project is ready, open the dashboard. You can add more projects from the account view.

If GCM isn't installed, step 2 shows how to install it and offers **Use a token instead**, which links to the page where you create a token and asks you to paste it. If sign-in fails, you can **Try again**, switch to a token, or go back with **Change details**.

You can also **Skip for now** at steps 2 and 3 and add accounts later. After a skip, **Needs attention** shows **Add account**, which opens the account form. If you quit after the first step, the next launch opens the main screen; finish from **Add account** in the sidebar.

On later launches, Gitbox shows your clones, preferences and container nesting right away, before the status checks finish. Spinners mark the clones it is still checking or fetching.

## Step 2: Add accounts

An account tells Gitbox who you are on a particular server, for example your GitHub account or your company's GitLab.

**Add account** in the sidebar opens the account form, which also offers SSH and lets you choose the account key. Fill in:

1. **Account key** — a short name you choose, such as `github-personal`. It also becomes the folder name on disk.
2. **Provider** — GitHub, GitLab, Gitea, Forgejo or Bitbucket.
3. **URL** — the server address. For GitHub this is `https://github.com`.
4. **Username** — your account name on that service.
5. **Name and Email** — the identity used in your Git commits.
6. **Credential type** — how Gitbox authenticates (see below).

### Setting up credentials

After you create the account, Gitbox needs a way to log in to your provider. There are three options:

- **GCM (Git Credential Manager)** — the easiest. Gitbox opens your browser so you can log in. Best for GitHub and GitLab.
- **Token (personal access token)** — you create a token on your provider's website and paste it into Gitbox. The app tells you which URL to visit and which permissions to select.
- **SSH** — Gitbox generates a key pair. You copy the public key and add it to your provider's settings; the app gives you the direct link.

Once the credential works, the account's sidebar entry and card read **Credential works** next to a green mark. For details on each type and its permissions, see [credentials.md](credentials.md).

## Step 3: Find and add projects

Select the account in the sidebar and click **Find** on its card, or pick **Find projects…** from the account's ⋯ menu. Gitbox asks your provider for every repository your account can see and lists them A to Z.

- **Search field** — type to filter the list.
- **Select all** — selects everything visible, respecting the filter.
- **Already added** — repos already in your config appear dimmed and can't be selected again.

Pick the ones you want and click **Add & Pull**. Gitbox saves them to your config and clones them into the account's clone root. With two or more roots, it first asks which one they go to.

Discovery only adds repos to your config; it never removes them.

## Day-to-day

Close any dialog with **Escape** or by clicking outside it, on the dimmed window. Dialogs that are busy or that need an explicit choice (a running clone, a confirmation in progress) stay open until they finish. Account names, repo rows and organization badges also respond to **Enter** and **Space** when you reach them with **Tab**.

If another window or an editor changes the settings file while I work, Gitbox preserves the external edit. The notice offers **Retry** for settings such as pull request badges, the global gitignore check and nested scan depth.

With PR indicators enabled, rows show badges with counts for your open PRs (📝) and the PRs awaiting your review (👀). Click a badge to see the PRs.

### Git configuration

I click a cloned project, including one with a clean working tree, and select the **Git configuration** tab. A file-style box titled **Explained contents of .git/config** lists each value Git uses for the clone with a plain-language name, its Git key and its source: the repository config, the global config, the Gitbox account, or another Git scope such as an included file. It covers the commit author name and email, the fetch URL, the credential helpers and, for token and GCM accounts, the sign-in username. The box shows a value only when it matches the account and hides any other value. The panel reads the configuration on the host that owns the clone.

When every value matches the account, the panel shows a confirmation and a **Check again** link. A note says when Gitbox has no recent successful credential check. If the latest check failed or the token expires within 14 days, the panel also offers **Fix credential**.

When a value doesn't match, the panel highlights its row and says why, for example an `author.email` in the repository config that overrides the account's email. I use **Repair** to apply the existing clone maintenance, **Fix credential** to open the account's credential settings, or **Open .git/config** to edit the local clone's shared Git configuration. In a remote window I edit the file on the clone's host. I select **Check again** after making a manual edit.

### Full view

The dashboard shows the logo bar, the session tabs and, below them, a rounded card with the sidebar, the selected view and the bottom status bar. The GitBox logo at the far left folds the sidebar. The [update pill](#update-notification) appears next to the GitBox title. The Pull all, Fetch all, Delete mode, theme and Preferences buttons sit at the right.

The bottom status bar reserves two lines from startup, so the sidebar and the top of the selected view stay in place. The first line is empty when there is nothing to report. It gives precedence to a blocked session, then errors, the selected pull request, warnings, progress and informational messages. The second line normally shows live clone and mirror counts. It temporarily makes room for a second urgent message or details I open and then restores the current counts. **+N notices** lets me review other pending messages in that line. The bar does not cycle through messages on its own.

The card carries a 4px band along its top edge: grey on this computer and the host's color on a remote host, so switching sessions never moves the content. On macOS the window has no title row: the window controls sit at the left of the logo bar, dragging the logo bar or the empty space around the tabs moves the window, and a double click there does what the system setting for a title bar double click says: zoom, fill, minimize or nothing. On Windows and Linux the window keeps its system frame.

The window opens 1040 px wide the first time and can shrink to 640 × 480. It grows no wider than the sidebar plus 1100 px of content, and folding the sidebar gives its width to the content.

### The sidebar

The sidebar on the left picks what the main area shows:

- **Needs attention** — first the accounts whose credential needs a fix, each with its fix button, then every repo that needs you, grouped as needs help, local work, behind, and not cloned. Inside each group, rows sit under a header per account, in alphabetical order. A container nests the clones beside it, as in All repos; a clone whose container is in another group shows an "in \<parent\>" tag. A row that turns fine while you watch, after a clone or a pull for example, leaves the view at once. When nothing needs you, the view says so.
- **All repos** — every clone, grouped by account, in alphabetical order.
- **Accounts** — one entry per account with its provider logo, a small health mark, its name, its health in words, and how many repos need you. Click one to open the account's view.
- **More** — below the bottom separator, everything that isn't an account:
  - **Add account** — see [Step 2](#step-2-add-accounts).
  - **Found on disk** — appears when Gitbox finds clones on disk it couldn't place on its own, with how many, or when you ignored some. It opens **Unmatched clones** (see [Clones found on disk](#clones-found-on-disk)).
  - **Mirrors** — see [Mirrors](#mirrors).

The GitBox logo at the top left, or ⌘B on macOS and Ctrl+B elsewhere, folds the sidebar to an icon rail. The rail keeps the provider logos with their health mark and attention count; hovering one shows the account name and its health, and one click switches to it. In a window narrower than 780 px the sidebar always shows as the rail, and the logo opens the full sidebar over the content until you pick a view. ⌘B and Ctrl+B work in every session: on this computer's tab, on a host's tab and in a remote window, and each session keeps its own folded sidebar. They do nothing while I type in a field, during the first-run setup or on the config error screen.

Gitbox remembers the last view and the folded sidebar across restarts, and each session keeps its own folded sidebar. If that account no longer exists, Needs attention opens instead. Renaming an account keeps its view.

### Understanding the account card

An account's view starts with a three-line card:

1. **Health mark and name** on the left; click the name to edit the account. The provider and the account ⋯ menu sit on the right.
2. **Health in words**: Credential works, Works, with a warning, Offline · can't reach the server, Credential failed, or No credential set up. When something needs fixing, the button on the right does it: **Retry** checks an offline account again, and **Fix credential** or **Set up credential** opens the credential screen. Hovering the words shows the credential type and its messages.
3. **Counts**: how many repos the account holds and how many need you. **Find** discovers repos and **+ New** creates one. Both are disabled, with the reason on hover, when the credential can't reach the provider API. **Pull** updates only this account's clones (see [Pull all](#pull-all)).

When a working GitHub or GitLab token expires within 14 days, the health words change to **Token expires in N days** in orange, and **Replace token** opens the credential screen. The sidebar entry and its tooltip say the same. Hovering the words also shows the expiry date of any token that has one. Gitea, Forgejo and Bitbucket APIs don't report token expiry, so those accounts never show this warning.

A missing or broken credential tints the card light red, and a warning tints it orange. The account's clones follow the card, in alphabetical order. A clone nested in another account's container shows here with an "in \<parent\>" tag; **All repos** keeps it under its container, while its actions still use its own account.

### Collapse and expand

The **All repos** view folds at two levels, and an account's view folds parent clones too:

- **Account groups** — each account sits in its own light card, here and in **Needs attention**. Its name, in uppercase and in its provider's colour (GitHub indigo, GitLab orange, Gitea green, Forgejo red, Bitbucket blue), sits in the column of the status dots below, next to the filled ▾ caret that hangs to its left. Click the header bar or the name to fold its clone list. The header always shows how many clones it holds and how many need attention, folded or not, so a problem never hides behind a fold. The ⋯ menu on the header keeps working and never folds the group.
- **Clones with clones below them** — a clone that has nested clones or not-yet-cloned workspace folders under it shows an outlined ▾ chevron in place of its status dot, so its name stays in line with its siblings'; its status words still say how it is. Click the chevron to fold everything below, at any depth. When the clone has updates, local changes or other details to inspect, its name opens the detail panel; otherwise, its name also folds the children. A folded row shows how many rows it hides and how many of them need attention.

Gitbox remembers what you fold across restarts (`global.collapsed` in `gitbox.json`) and forgets entries for accounts or clones you delete or rename.

### Keeping projects in sync

#### Automatic checking

Gitbox watches your projects and shows their status:

- **Up to date** (green) — matches the remote.
- **N behind** (magenta) — the remote has N new commits you can pull.
- **N local changes · protected** (orange) — you have uncommitted work, and nothing in Gitbox touches it.
- **N ahead** (blue) — you have N commits that haven't been pushed.
- **Diverged**, **Conflict**, **Upstream gone** and **Error** (red) — the repo needs a look; click it for the details.
- **Not cloned** (grey) — the repo isn't on this computer yet; **Clone** downloads it.
- **Root offline** (grey) — its clone root isn't there, for example an unplugged drive. Nothing is lost: the repo comes back when the root does.
- **Local branch** (green) — on a feature branch with no upstream tracking, which is normal.
- **No upstream** (grey) — the default branch has no upstream tracking and needs attention. Gitbox waits for the default branch to be identified before counting a branch without an upstream as saved or needing attention.

Clones always appear in alphabetical order of the name the row shows, nested clones too. When some row in a list needs you, the rows with nothing to do fade slightly until you hover them, so the problems stand out.

A repo checked out on a non-default branch shows a small branch badge next to its name, such as `feature-xyz`. A detached HEAD shows a red `detached` badge.

#### Pull all

Click **Pull all** (down-arrow icon) in the logo bar to check the configured clones for updates. Gitbox pulls clean clones that are behind their known upstream with `git pull --ff-only --no-autostash --prune`, then clones repositories whose destination is missing. A behind row's **Pull · FF only** button checks the same local conditions and can discover newer upstream commits on demand.

**Pull** on an account card does the same for that account's clones only and leaves every other account alone. It follows the same plan preference and safety rules, and the progress and result in the bottom status bar name the account. While any pull runs, Gitbox disables Pull all and every account's **Pull**. An account's **Pull** is disabled when none of its clones is behind or missing, hides in delete mode, and is unavailable while a remote host is disconnected.

**Pull all** opens a plan first only if I enable it. The plan lists each repository, its proposed action and any reason to skip it. In Preferences, **Show plan before Pull all** is On or Off, and Off by default; a value of `auto` that older versions saved reads as Off. Gitbox saves the choice for the session the window shows, in `global.local.show_pull_plan` for this computer or in the remote's entry for a remote host; a session without a choice of its own uses `global.show_pull_plan`.

The plan uses the last completed local status check. Gitbox marks it as potentially out of date if the check is missing, belongs to an older config or predates a fetch. **Cancel** closes it. **Go** rechecks the proposed downloads and updates before starting them. New candidates wait for the next run. The result counts projects Gitbox had planned to change but had to skip, for example when I edited files after opening the plan.

The status puts unresolved conflicts first and local changes ahead of branch history. Before a pull, Gitbox rechecks the working tree and skips the clone if it finds local changes, conflicts or an operation in progress. Hover over the row status to see why Gitbox skipped it. The result counts these skips separately from failures. An editor can still write after the last check. If Git refuses a pull because that edit overlaps the update, the row reports the new local work without stashing it.

#### What the messages mean

Needs attention, clone details, the account card and the setup wizard explain what blocked an operation. Gitbox offers an action when it can perform it from that screen.

| Message | What I can do |
| --- | --- |
| Can't reach the server | I check the connection and click **Retry**. |
| Sign-in needed | I click **Fix credential** to check or replace the account's credential. |
| The token lacks permission | I click **Open token page** and use the permissions listed for that provider. |
| Server busy, try later | I wait. Gitbox offers **Retry** when the server's reported wait ends. |
| Changes in the clone | I use **Open in editor** to review the changes that caused Gitbox to skip the update. |
| The branches need a merge | I use **Open terminal** to review the histories with my Git tool. |
| The online copy can't be found | I check access first. If the provider and account support it, **Re-add online repository** opens a form to create an empty online repository. The clone stays on disk. I publish its history separately with my Git tool. I can also use **Stop showing this project** in the clone menu to keep the folder and remove its entry. |
| Drive not connected | I reconnect the drive or mount the folder. |
| Gitbox paused this clone for safety | The clone's own Git config sets `core.hooksPath` outside the clone, `core.fsmonitor` to a program, or a `url.*.insteadOf` rule that sends `origin` elsewhere. The row names the setting and where it lives. I open **How to fix it**, copy the commands, run the first to see the setting, remove it if I didn't add it on purpose, and fetch again. **Open terminal** opens a terminal in the clone. Settings in my global or system Git config never pause a clone. |
| Something went wrong | I can use **Show details** when a diagnostic is available. |

#### Fetch all

Click **Fetch all** (↻ icon) to check every remote for new commits without pulling. The status indicators update so you can see what changed before you pull.

Gitbox first asks each server which clones changed: one request per batch of repositories for GitHub and GitLab accounts with a token, and one lightweight query per clone for the other providers. It then fetches only the clones whose default branch or checked-out branch changed, any clone it can't verify that way, and any clone not fetched for a day, which also drops the branches deleted on the server. When nothing changed, the check fetches nothing. A fetch of one clone from its row always fetches.

#### Progress and results

While Fetch all, Pull all or an account pull runs, the bottom status bar shows its scope and progress. When the run ends, the result there includes the clones fetched, pulled or cloned, the clones now behind, skips due to offline accounts or safety checks, failures and whether local changes stayed intact. Informational and success messages go away after a few seconds. Errors stay until you dismiss them or Gitbox clears the underlying condition. Startup and periodic fetches show a result when something changes or fails.

When a clone or pull finishes, the row shows **Checking…** while Gitbox checks the local files. If it finds changes, the row shows its local changes.

Other actions report their errors the same way, for example a tool that doesn't open or a mirror that can't be added.

#### Automatic checks

Gitbox keeps clones fresh in three tiers, each set per session in **Preferences → This computer → Updates**:

- **Quick check** — every 1, 5, 15 or 30 minutes, 5 by default, Gitbox compares each clone's default branch and checked-out upstream with origin and fetches only the clones that changed, or that it can't prove unchanged. It also re-checks credential health in the background at most every 5 minutes. Mirror status and pull requests follow the same interval, never more often than every 5 minutes.
- **Maximum fetch age** — a clone whose last fetch is older than 1, 6, 12 or 24 hours (24 by default) gets a full fetch with prune at the next quick check, so a branch deleted upstream disappears.
- **Idle sweep** — while I am not using Gitbox, it fetches every clone in full, one at a time, in fleet order, and picks up where it stopped. Gitbox counts as not in use when its window is hidden, minimized or unfocused, or gets no input for 5 minutes; a remote host's daemon with no window connected counts too. The sweep skips clones fetched in the last hour (30 minutes with a 1-hour maximum age) and clones where git holds a lock file, which it retries later. It shows no spinner, card or notification: rows update as states change, and a failure shows only as the clone's state and in diagnostics. When I come back, it starts no further fetch; a fetch already running finishes in the background without blocking what I ask for.

**Off** on the quick check turns off every automatic network check: no check at launch, no check when a server comes back, no maximum-age fetch and no idle sweep. **Fetch all** and **Fetch** still work. A config without the setting uses 5 minutes, and an existing value keeps its interval. Older builds could save Off as no value at all, which now reads as 5 minutes: if you had chosen Off, choose it again.

Startup, periodic and manual checks share one refresh cycle. Local status shows as soon as the Git checks finish; the fetch indicator stays on until the credential and provider checks finish too. A slow or unreachable provider never turns a known clone into a missing upstream. If Gitbox can't restore a clone's configured identity, origin or credential isolation, it shows a warning and skips that clone's fetch.

When there is no network, Gitbox stops instead of trying every clone. Before any network work goes out (a check, a pull, a clone, a mirror or PR check), one short connection per server tells whether the server is there. If it isn't, nothing queued for that server is attempted. While work is running, Gitbox tests each server it is using every 3 seconds; if one stops answering, the work in progress against it is stopped too. The bottom status bar names the servers Gitbox can't reach and offers **Retry** to test the network again at once. Meanwhile Gitbox keeps trying quietly in the background, about every 30 seconds. When the server answers, the notice goes away and the stopped check runs by itself. Servers that still answer keep working while another is down.

#### Opening Gitbox again

When you quit Gitbox and open it again soon after, the window can show the status it had at once. The last status counts as recent for the quick check interval, never less than 5 minutes, or 15 minutes when the quick check is off, and only while the config is the same as when Gitbox quit. Gitbox still reads every working tree again, and the startup check fetches only the clones that changed, as any check does. Credentials, mirrors and pull requests are checked as on any start. If the saved status is too old or predates a config change, the window waits for the current checks. Gitbox keeps the last status in `status-snapshot.json` next to `gitbox.json`, readable only by you and with no error text, URL or token. Remote hosts keep their own status on the host.

#### Viewing details

Click the name of a repo that shows available updates, local changes, conflicts or other issues. A panel opens directly below its row; click the name again to close it. Its **Changes** tab is the default for a clone that needs attention, and its **Git configuration** tab explains the clone's [Git configuration](#git-configuration). Under **Changes** I can inspect:

- The current branch and how many commits I am ahead or behind.
- Every incoming commit, newest first, with its author and message. These are the commits from the current branch's upstream that my local branch does not contain.
- Every changed file, with an icon for what happened (added, deleted, renamed, modified).
- Any untracked files.

The panel stays compact and scrolls through the complete list. It keeps the pending-file details alongside incoming commits when both exist. The list reflects the last check for updates; **Fetch all** refreshes it. Opening the panel does not fetch or pull, and **Pull** remains the explicit action that brings incoming changes into the clone.

The panel refreshes when Gitbox detects new changes and closes when the clone no longer needs attention. Switching repositories while details load never replaces the new selection with an older result.

### Clones found on disk

Gitbox keeps `gitbox.json` in step with the clones under your clone roots. It checks at startup, when the window regains focus, after a manual **Fetch all**, and when the roots change:

- **New clones it recognises** are added on their own, in place; Gitbox never moves them. A clone counts as recognised when exactly one account matches it and something beyond the server confirms it: the owner is the account's username, it sits under that account's folder in a root, or its remote URL or `credential.<url>.username` names the account.
- **Moved clones** — when a tracked repo's folder is gone but a clone of the same repo shows up elsewhere under a root, Gitbox points the entry at the new place instead of listing it twice.
- **Deleted clones** stay listed as **Not cloned**, so you can clone them again or delete the entry.
- **Repos under a missing root** read **Root offline** and are left alone until the root comes back.

For each added clone, Gitbox configures per-repo credential isolation, sets `user.name` and `user.email` from the account, and rewrites the remote URL to match the credential type.

Everything else waits in **Unmatched clones**, opened from **Found on disk** in the sidebar. Each row says why Gitbox couldn't place it, and a row you can't adopt says what to do next:

- **matches the server only** — one account on that server, but nothing else ties the clone to it, as with someone else's project cloned to read.
- **several accounts match** — two or more accounts on the same server tie.
- **no account on this server** — the row names the server and offers **Add account**, with the form started from that server when Gitbox can tell it. Once the account exists, the row offers **Adopt** without closing the list.
- **no remote** — no `origin`, so the clone can't be adopted. Add one in a terminal with `git remote add origin <url>`; Gitbox scans again when you come back.
- **already tracked at another path** — a second checkout of a repo Gitbox already tracks. The row names the tracked path; ignore the extra copy.
- **a git worktree of another clone** — a worktree follows its main clone and isn't adopted on its own. The row names the main clone when Gitbox can read it; adopt that one.
- **This clone changed while scanning.** Gitbox kept the newer settings and queued another scan. Use **Scan again** to refresh the list.

Where an account can apply, pick it and click **Adopt**; the clone joins that account in place. **Ignore** hides a clone for good, and **Show ignored** lists the ignored ones, where you can still **Adopt** one or **Stop ignoring** it. Ignored paths are saved in `global.ignored_clones`. The intro mentions adopting only when a row on show can be adopted. The scoring rules behind the account match are in [Architecture › pkg/adopt](architecture.md#pkgadopt--orphan-repo-discovery).

To look at a clone before deciding, every row, ignored ones included, has the folder and terminal buttons of a clone row: one reveals the folder in the file manager, the other opens it with the default terminal profile. In a remote window the folder button stays off, and the terminal opens on the host.

If Gitbox adopts a clone but cannot repair its Git settings, it keeps the clone in the account. Open **Needs attention** to see which clone needs a repair and what failed. After resolving the cause, click **Retry repair** on the clone’s row. Gitbox checks the settings before fetching.

## Repo and account actions

### Clone actions

Each cloned repo row has three launch buttons: your first AI harness, your first editor and your default terminal profile. Each shows the tool's logo when Gitbox knows it (Claude, Codex, Gemini, Cursor, VS Code, Zed and every terminal app Gitbox detects) or a generic icon, and its name on hover.

Next to them, the **⋯ menu** is one flat list in sections, with no submenus:

1. **Open** — **Navigate to repo** opens the repo on the provider, and **Reveal in Finder** (Explorer, or the file manager on Linux) opens its folder.
2. **Open with** — every AI harness and editor, then the default terminal profile and the ones marked Preferred, each with its logo. The tool the row's own launch button uses carries a **default** tag.
3. **Maintenance** — **Sweep branches**, **Mark as multi-repo container** or **Unmark as multi-repo container**, **Choose workspace…** on a container with workspace files, and **Re-scan for nested clones**.
4. **Stop showing this project** and **Delete clone folder…**.

<p align="center">
  <img src="../assets/screenshot-menu.png" alt="A clone's ⋯ menu: Open, Open with every AI harness, editor and terminal, Maintenance, and the options to stop tracking or delete the clone" width="560" />
</p>

The default editor and AI harness are the first entries of `global.editors` and `global.ai_harnesses` in `gitbox.json`; reorder those arrays to change them, and the menu follows the config order. The default terminal is the profile marked Default in **Preferences → Tools → Terminals → Manager** (see [Editors and terminal profiles](#editors-and-terminal-profiles)).

When the clone hasn't finished or its status hasn't loaded yet, the folder, editor, terminal and AI harness entries say to clone first instead of doing nothing.

**🧹 Sweep branches** previews stale local branches in three groups:

- **Upstream gone** — the branch's configured upstream disappeared. Its local tip may still contain unmerged work.
- **Merged** — the default branch contains the branch's commits.
- **Squashed** — the tips have identical trees, or the default branch has equivalent patches and still matches the branch on every path it changed. A squash that Gitbox cannot verify stays in the clone. In a partial clone, Gitbox checks only the objects already on disk.

Review the list before confirming. Gitbox deletes only merged branches. Before deleting, it checks that the tip matches the preview and that the branch is still merged into both the default branch and its upstream, or `HEAD` when it has no upstream. A branch checked out in another worktree, involved in a rebase or bisect, or selected as the default stays in the clone. For branches with a missing upstream or squash-equivalent changes, use **Open in a terminal** to open the default profile at the clone and review them in your Git client.

### Account actions

Each account has a **⋯ menu**: on its card in the account's view, and on its group header in **All repos**. It uses the same sections as the repo menu, scoped to the account's folder (`<root>/<account-key>`, in the account's clone root) instead of a single clone:

- **Navigate to account** — opens the account's profile or group page on the provider, such as `https://github.com/<username>`.
- **Reveal in Finder** (Explorer, or the file manager) — opens the account's folder, handy for cross-repo searches and multi-repo edits.
- **Open with** — the same AI harness, editor and terminal entries as the repo menu, opened in the account's folder. There is no Sweep branches here.
- **Account** — **Find projects…** and **Create repo…**, disabled when the credential can't reach the provider API; **Edit account…**; and **Change credential…**.

The account folder exists only once something is cloned under the account. Until then, the folder and editor entries do nothing and the terminal and AI harness entries show "account folder does not exist", so clone at least one repo first.

### Editors and terminal profiles

Gitbox detects VS Code and Zed on your PATH at startup and writes them to `global.editors` with their full paths. Add any other editor by hand with its `name` and `command`. Cursor and other agentic IDEs show among the [AI harnesses](#ai-harness-actions), not the editors.

Terminals use profiles. At startup Gitbox detects the installed terminal apps and shells, writes them to `global.terminal_apps` and `global.shells`, and pairs them into launchable profiles in `global.terminal_profiles`:

- **Windows** — terminals: Windows Terminal, WezTerm, Alacritty, Tabby, ConEmu, Hyper, Mintty and ZOC. Shells: PowerShell 7 and 5, Command Prompt, Git Bash and WSL. A profile pairs a terminal with a shell, for example `Windows Terminal — PowerShell 7`.
- **macOS** — iTerm2, Terminal, Warp, Kitty, Ghostty, WezTerm and Alacritty. A profile is the terminal alone and runs your login shell (Zsh, Bash, Fish or Dash).
- **Linux** — GNOME Terminal, Konsole, Terminator, Foot, Alacritty, Kitty, Tilda, Guake and xterm. A profile is the terminal alone and runs your login shell (Bash, Zsh, Fish, Ksh or Dash).

**Preferences → Tools → Terminals → Manager** opens the profile editor in its own window, which closes with the main window. It lists the detected terminal apps and shells (read-only) and the profiles. Per profile, you can:

- Mark it **Default** (the row's terminal button and the menu's **default** tag), **Preferred** (listed under **Open with**) or **Hidden**.
- Edit its name, terminal and shell, add your own profiles, or delete the ones you added.
- Click **Re-detect** to pick up new shells, terminals or WezTerm `launch_menu` entries without restarting.

Re-detection keeps your flags, renames, hand-edited args and added profiles. To pass extra flags to a profile, edit its `args` in `gitbox.json`.

On Windows, bare-shell profiles that open a shell without a terminal app (`pwsh.exe`, `powershell.exe`, `cmd.exe`, `wsl.exe`) are hidden by default and only show up on their own when no modern terminal is installed. Un-hide one in the Manager for a direct shortcut.

#### Windows Terminal and WezTerm profiles

These two terminals launch through your own terminal config when they can, so the shell opens with the font, colours and startup settings you tuned there.

- **Windows Terminal** — a profile matches the WT profile with the same shell name, such as `PowerShell 7`, or the one for that WSL distro. It opens as a new tab in your most recent WT window. Hidden WT profiles and those from a disabled profile source never match. Gitbox reads `settings.json` from the Store install (`%LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\`), then Preview, then the unpackaged install (`%LOCALAPPDATA%\Microsoft\Windows Terminal\`), and picks up edits on the next launch.
- **WezTerm** — on every OS, each entry of `config.launch_menu` in `wezterm.lua` becomes a profile, and launching it runs that entry's own `args`. Lua picker callbacks (per-entry `color_scheme`, `mux.spawn_window` hooks) don't run, because they only fire when you pick the entry from WezTerm's own launcher.

Without a match, Gitbox uses the terminal's generic launch arguments. The matching rules are in [Architecture › How launch matching works](architecture.md#how-launch-matching-works).

### AI harness actions

AI CLI harnesses (Claude Code, Codex, Antigravity, Aider, Cursor Agent, OpenCode, …) are interactive programs that need a terminal. Each one Gitbox finds appears under **Open with** in the repo and account ⋯ menus, and the first is the row's AI launch button.

Clicking one opens the **default terminal profile** in the folder and runs the harness inside that profile's shell. Your shell's startup files and PATH apply (`nvm` and `npm` on macOS and Linux, Git Bash on Windows), and you land at an interactive prompt when the harness exits. Matched Windows Terminal and WezTerm profiles keep their font and colours. To change the host, mark a different profile Default in **Preferences → Tools → Terminals → Manager**.

On macOS, Terminal and iTerm2 run the harness through AppleScript, so the first run may ask for Automation permission. Warp, Kitty, Ghostty and Alacritty on macOS can't run a command at launch: with one of them as the default profile, a harness entry shows an error naming the profile. Mark iTerm2, Terminal or WezTerm as Default instead.

Gitbox looks for harnesses in the background shortly after the window opens, every ten minutes and when the window regains focus, so a newly installed tool shows up without a restart. Besides PATH, it looks in `~/.local/bin`, the Homebrew prefixes on macOS, and per-tool install folders such as `%LOCALAPPDATA%\agy\bin` for Antigravity on Windows. Found harnesses go to `global.ai_harnesses`, each with a `name`, a `command` and an optional `args` array for harness flags, such as `["--model", "sonnet-4.6"]`.

When you uninstall a harness, it disappears from the menu but stays in the config, so reinstalling it, even somewhere else on disk, brings it back with your `args`. Entries you add by hand hide the same way when their `command` stops resolving, but Gitbox never rewrites them. The list of tools Gitbox looks for is described in [Agentic tools directory](agentic-tools-directory.md).

### Creating repositories

Click **+ New** on the account card, or pick **Create repo…** from the account's ⋯ menu, to create a repository on the provider without leaving Gitbox. The dialog asks for:

- **Owner** — your personal username plus the organizations the provider API reports.
- **Name** — only `a-z`, `A-Z`, `0-9`, `.`, `_` and `-` are allowed. Other characters are stripped, and spaces turn into hyphens as you type.
- **Description** — an optional one-line summary.
- **Private** — checked by default. Uncheck it for a public repo.
- **Clone after creating** — checked by default. Gitbox then adds the repo to your config and clones it right away, and the button reads **Create & Clone** instead of **Create**.
- **Clone root** — shown when you have two or more clone roots and the clone box is checked. It defaults to the account's root.

Creation works on every provider and credential type, with the same API token discovery uses.

### Editing an account

Click the account name on its card, or pick **Edit account…** from the account's ⋯ menu. You can change:

- **Account key** — on a rename, Gitbox preserves clone folders, migrates managed credentials and updates account references. If a step fails, I resolve the problem and click **Retry**.
- **Provider** — in case you picked the wrong one.
- **All other fields** — URL, username, name, email, default branch.
- **Fetches at once** — how many fetches may run at the same time against the account's server. **Default (2)**, the recommended value shown in the list, keeps a slow or unreachable server from delaying the others. Accounts on the same server share its slots, and the lowest value any of them sets applies; an account left at **Default** doesn't count. Gitbox never runs more than 8 fetches at once in total.

### Managing credentials

Pick **Change credential…** from the account's ⋯ menu to open the credential screen. When the credential needs a fix, the button on the account card and in Needs attention opens the same screen. For each credential type and its permissions, see [credentials.md](credentials.md).

#### Changing credential type

Pick GCM, Token or SSH in the dropdown and follow the setup steps. Gitbox verifies the replacement, saves the change, updates existing clones and removes unused artifacts from the previous method.

#### Deleting a credential

While viewing the current credential type, click the red **Delete** button to remove all stored authentication data, for example to start clean after a token expired. The card then turns red and reads **No credential set up**; click **Set up credential** to start again.

### Transfer a repository across accounts or providers

Use the provider’s transfer feature when available. To copy refs to a new repository on another provider, check the destination, create a mirror clone with `git clone --mirror <source-url>`, and run `git push --mirror <destination-url>` from it. Use an empty destination because a mirror push also deletes destination refs absent from the source. When finished, import the destination repository from the corresponding account in Gitbox.

### Deleting repos and accounts

Open the project's ⋯ menu and choose **Stop showing this project**. Gitbox removes the project from its list and leaves the folder and its contents on disk. To make the clone available to track again, open **Unmatched clones**, select **Show ignored**, and stop ignoring it.

The same menu offers **Delete clone folder…**. Confirm permanent deletion to remove both the folder and the project entry. Gitbox keeps the entry and shows the failure if it cannot verify or remove the folder. A clone that contains another Git repo or has linked worktrees requires separate handling.

The logo bar's **trash icon** turns on delete mode. The bottom status bar explains the mode and offers **Exit**. Every account, project and mirror row then ends with the same small ✕, and its status dot stays visible. Hovering a ✕ fills it red. On a project the ✕ starts **Stop showing this project**, on an account it starts **Delete account**, and on a mirror it removes the mirror group or project. Each ✕ asks for confirmation first.

In the account's ⋯ menu, choose **Delete account** and type the account name. The confirmation lists the affected sources, projects and mirrors. Gitbox removes the account, its stored token and its SSH key with its `Host` entry, and keeps its clone folders on disk by default. Select **Also delete the tracked clone folders on disk** and confirm to remove those folders too. If any folder cannot be removed, Gitbox lists the failures and keeps the account so you can resolve them and retry. Some folders may already have been removed.

In a remote window, these actions affect the account, project entries and clone folders on the connected host.

## Mirrors

Mirrors keep backup copies of repos on another provider, for example pushing from a homelab Forgejo to GitHub. The providers mirror the repos server-side through their APIs; nothing is cloned locally. Mirrors are optional.

### The Mirrors view

**Mirrors** under **More** in the sidebar opens the view: a header with the **Discover** and **Check all** buttons, the mirror group cards, and the mirror detail list underneath.

### Mirror cards

Each mirror group shows as a chip (status dot and account pair) that opens into a card; click outside it or press **Escape** to fold it back. The card shows:

- **Status dot** — green when every repo is active, red when there are errors, amber otherwise.
- **MIRROR label** with the group's `active/total` mirrors, coloured like the dot.
- **Account pair**, such as `forgejo ↔ github`.
- **Check** — verifies the sync state by comparing the HEAD commits on both sides.

A **+** chip after the cards creates a new mirror group.

### Mirror count

When mirrors are configured, the second line of the bottom status bar usually shows how many are active, as `active/total mirrors`, in red when any mirror has errors. The **Mirrors** entry of the sidebar opens them.

### Mirror actions

- **Discover** — scans every account pair for existing mirrors, with decreasing confidence: push mirror API (confirmed), pull mirror flag (likely) and name match (possible). A progress bar shows each account's progress. Repos already in your config are marked **configured** and dimmed. Add the others one by one with **+ Add**, or all at once with **Apply to config**.
- **Check all** — checks the sync status of every mirror group.

### Mirror detail list

Below the cards, each group lists its mirrored repos with:

- The direction, such as `origin → backup (mirror)`.
- The sync status, such as Synced OK or Backup is behind origin.
- A warning icon when the backup repo is public.
- **Setup** for repos not yet configured through the API.
- **+ Repo** to add repos to the group.

An ordinary root scan reaches eight directory levels. Open **Unmatched clones** to see the folders Gitbox skipped, even when it found no unmatched clones. It groups them by the root, container or workspace folder whose scan skipped them, and says why:

- **Deeper than a container or workspace folder's nested scan depth** — folders below that depth weren't looked into, so a clone among them stays hidden. **Scan N levels deep** raises the nested scan depth by one, as in **Clone roots**, and scans again with the list still open.
- **Deeper than a root's eight levels** — move a clone up if it should show.
- **Unreadable** — check the folders' permissions.

**Show folders** lists each group's folders, relative to its root, container or workspace folder.

## VS Code workspaces and multi-repo containers

A **multi-repo container** is a clone that holds other clones in its working tree, for example a project repo whose `.code-workspace` ties together several sibling clones. Workspaces live in the clone list, on the container that holds them; there is no separate workspaces view. Gitbox never creates, edits or deletes `.code-workspace` files: they're yours.

### Workspace files make containers

A clone with a `.code-workspace` file at its root becomes a container on its own, and Gitbox records that file in `repo.workspace`. When the root holds two or more, Gitbox asks which one the container opens with. Until you choose, the row shows a **choose workspace** hint, and **Choose workspace…** in the ⋯ menu changes it later. Gitbox remembers your choice in `repo.workspace_preferred`. If the preferred file goes missing, another file can stand in. Gitbox forgets your choice after two consecutive successful reads of that clone root confirm the file is missing. If Gitbox cannot read the root, it keeps the last known workspace and dims the 📁 icon. Hover over the icon to see the workspace file and its stale status.

Gitbox checks at startup, on window focus, after a manual Fetch all and after you change the clone roots, so a new workspace file turns its clone into a container the next time you switch back to Gitbox. If the file disappears, Gitbox clears `repo.workspace` and keeps the container.

### Clones below a container

Every clone inside a container's working tree shows below it, indented, and folds with it. Gitbox looks for them down to the **nested scan depth** below the container, and to the same depth below each folder the workspace lists inside the container. Nested clones join their real account and organization in place, stored with an absolute `clone_folder` inside the container, and never move. A folder the workspace file lists inside the container that isn't on disk yet shows as a dimmed **not cloned** row with its path, unless it sits inside another clone, like a submodule that isn't checked out. Folders the workspace lists outside the container keep their normal place under their own account.

If a link inside the container resolves outside it, Gitbox shows a dimmed **Outside the container** row and skips that folder during automatic discovery. Click **Find on disk** to look for untracked clones in the resolved folder, then pick an account and confirm each clone you want to track. Gitbox reads up to 1 MiB per workspace file. If reading or parsing fails, or the file exceeds the limit, hover over the container’s workspace icon for details.

A container with a workspace file, the clones that file lists and its not-cloned folders show their names in blue, so you see at a glance what VS Code opens. A nested clone the workspace doesn't list keeps the normal colour.

### Opening a container

On a container with a workspace file, the editor button opens the `.code-workspace` file instead of the folder when the editor is VS Code or a fork of it (VS Code Insiders, VSCodium, Cursor, Windsurf). Other editors open the folder. The editors in the ⋯ menu behave the same way.

### Containers without a workspace file

You can flag a clone without a workspace file from the repo row's ⋯ menu, under **Maintenance**: **Mark as multi-repo container**, **Unmark as multi-repo container**, and **Re-scan for nested clones** once it is a container. A container with a workspace file has no Unmark entry, because the file is what makes it one. The **Clone roots** dialog in Preferences sets the **nested scan depth**: how many levels below a container Gitbox looks, default 1 (the container's immediate children).

The standard layout is `<root>/<account>/<org|user>/<repo>`. A clone found at that spot under any clone root is adopted in place under that root. A clone found elsewhere in a root is added where it is too, with an absolute `clone_folder`. Gitbox never moves a clone.

## Preferences and maintenance

### Preferences

Click the **gear icon** to open **Preferences**. The page takes the place of the current view inside the content card, and the sidebar stays. **Back**, the gear again or **Esc** returns to the view I came from, and a view in the sidebar opens that view.

The left index lists the sections and their groups; clicking one scrolls to it. The search field at the top filters the options by name, explanation and related words: typing `fetch` leaves the quick check, the maximum fetch age and the idle sweep, and `terminal` leaves the terminals. Every option has a **?** button that opens a plain-language explanation below it.

**General** holds the preferences of the app itself:

- **Appearance → Language** — English or Español. The change applies at once.
- **Appearance → Theme** — System, Light or Dark, chosen from thumbnails that show each theme.
- **Appearance → Sessions** — Tabs, Pill or Windows, chosen from thumbnails: how the main window shows the computers it manages (see [Sessions and tabs](#sessions-and-tabs)). Tabs and Pill apply at once; a change to or from Windows applies the next time Gitbox starts, and the option says so until then. Only the main window has this option.
- **Startup → Run at startup** — launch Gitbox when you log in, where the platform supports it.

**This computer** holds the preferences of the config the session manages. In a host's tab or window the section reads **Host** and the alias, and its options belong to that host. **Quick check**, **Maximum fetch age**, **Idle sweep** and **Show plan before Pull all** belong to the session on screen: changing them leaves the other sessions alone, and a session that never changed them uses the general value or the default.

- **Configuration → Config** — the path to your config file, with an **Open in Editor** button.
- **Configuration → Fleet recipe** — **Export recipe** and **Import recipe** move accounts and projects between computers (see [Portable fleet recipes](#portable-fleet-recipes)).
- **Clones → Clone roots** — the folders where projects live, the default first, with a **Change** button (see [Clone roots](#clone-roots)).
- **Updates → Quick check** — choose Off, 1m, 5m, 15m or 30m for fetch, mirror status and pull request checks (see [Automatic checks](#automatic-checks)); mirror status and pull requests never run more often than every 5 minutes. Each check starts its next interval when it finishes. [System check](#system-check) shows the last result, whether a check is running and its next scheduled time.
- **Updates → Maximum fetch age** — 1h, 6h, 12h or 24h: the longest a clone goes without a full fetch.
- **Updates → Idle sweep** — On or Off for the full fetch of every clone while I am not using Gitbox.
- **Updates → Show plan before Pull all** — On or Off for the plan before the bulk pull (see [Pull all](#pull-all)).
- **Pull requests → PR / reviews** — show badges with counts for your open PRs and review requests. Select a badge to see the PRs and their links in the bottom status bar. With it on, **Include drafts** counts draft PRs too.
- **Global Git → Global gitignore** — the automatic startup check of `~/.gitignore_global` (see [Global gitignore warning](#global-gitignore-warning)).

**Tools** holds the helpers:

- **Terminals → Terminals** — **Manager** opens the terminal profile editor (see [Editors and terminal profiles](#editors-and-terminal-profiles)).
- **Diagnostics → System check** — **Run** opens the [System check](#system-check) page and shows its last result next to the button.

**About** shows the current app **Version**, and the **Author** with a link to the GitHub repository.

### System check

**Preferences → Tools → Diagnostics → System check** opens a page in place of the options, with the index still on the left. Every opening runs the check again, and **Check again** in its header repeats it without changing any permission. The page shows:

- **Summary** — tiles with the tools found, the credential permission findings and the background checks.
- **Credential file permissions** — each finding, with the path, the problem and the suggested action.
- **Startup timing** — one bar per startup stage with its milliseconds from opening the application, including the first repository row, the first status, the complete status pass and the first scheduled fleet network task.
- **Background checks** — each scheduled check, its last result, whether it is running and its next scheduled time.
- **External tools** — every tool Gitbox uses (`git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add`, and `wsl` on Windows): where it's installed and its version, or what it is for and an install command when it is missing. A tool your config needs shows as required.

In a local window, **Export diagnostics…** in the header shows the JSON preview. Select **Save JSON…** to choose a file on this computer. Gitbox saves the preview exactly as shown. The file describes the structure of the configuration without any identifying data: accounts, hosts, sources, clones, roots and mirrors appear as placeholders such as `account-1`, `host-1`, `repo-1` and `root-1`, numbered within the file, with their provider, credential type, flags and last status. Global settings keep their values when they are choices, such as the theme or the quick check interval; paths, URLs, hostnames, names and commands appear only as a count or as present. The file also includes versions, recent operation codes and timings with the placeholder of the clone that failed, fetch queue depth, scheduler state, and startup timings. You can attach the saved file to a bug report.

At startup, Gitbox checks credential permissions without reading token contents. If it detects exposure, the bottom status bar shows a warning. **Review permissions** opens System check. The audit reports problems and unverifiable permissions; it never repairs them automatically. See [Credential file permissions](credentials.md#credential-file-permissions).

The add-account and change-credential flows run the same tool check: if you pick the `gcm` credential type on a machine without Git Credential Manager, a yellow banner shows the install command instead of a cryptic authentication failure later on.

### Clone roots

Gitbox keeps clones under one or more **clone roots**, for example `~/00.git` for everyday work and a bigger disk for large projects. Each clone lives at `<root>/<account>/<org|user>/<repo>`. The first root is the default, and new accounts clone into it.

Open **Preferences → This computer → Clones**, then **Change** next to **Clone roots**, to manage them. Each row shows the folder, how many repos live under it, and a **Default** badge on the default one. A root that isn't on disk shows struck through.

If two tracked entries resolve to the same folder, **Needs attention** lists both names. Check their clone folders and correct the conflicting entry. Gitbox keeps both records and their original paths.

- **+ Add root…** — pick a folder; Gitbox creates it if it doesn't exist.
- **Make default** — new accounts clone into this root from now on. Accounts that already use the old default stay on it, and no clone moves.
- **✕** — removes a root. When repos still live under it, Gitbox asks whether to forget them; their files stay on disk.

With two or more roots, an explicit clone asks once where it goes: a row's **Clone**, **Find → Add & Pull**, and the projects you pick when you add an account. The choice defaults to the account's root, and the account remembers it for its next clone. **Create repository** shows the same choice as a field. **Pull all** uses no root picker. Missing clones go to their account's root.

The same dialog sets the **nested scan depth** for [multi-repo containers](#containers-without-a-workspace-file).

### Portable fleet recipes

In the main window, open **Preferences → This computer → Configuration → Fleet recipe → Export recipe**. Review the exact JSON before saving it. The recipe carries provider servers, usernames, credential types, tracked projects, mirror definitions and logical root slots. Gitbox omits local account keys, Git author identities, credential material and absolute clone folders. A clone with a machine-specific folder uses the normal folder layout on import.

On the destination machine, configure its clone roots and choose **Import recipe**. Map each slot to a local root and enter the Git author name and email for each new account. Review the table before applying. An occupied destination or ambiguous mapping needs attention first. Gitbox keeps existing entries and only adds configuration. Use **Fix credential** to sign in and download the projects you want.

### Remotes

Remote mode manages the repositories of another computer over SSH. It is always on: in tabs view the **+** after the tabs opens and manages the hosts, and in pill view and in separate windows the host switcher next to the title does. Preferences list no hosts: I manage the hosts from the **+** menu or the switcher. The **Host** section of Preferences belongs to the host on screen, in its tab or its window (see [Preferences](#preferences)).

Outside tabs view, the host switcher says which computer the window shows: **This computer**, or the alias and the connection state of a host. Its menu lists this computer and the hosts already added, each with its state. Choosing a host shows it in the window, or in a window of its own in separate windows, without a second connection (see [Sessions and tabs](#sessions-and-tabs)). Choosing **This computer** shows this computer, or, in a remote window, brings the main window to the front. **Manage remote hosts…** opens the Remote hosts window. The switcher adds no host.

The Remote hosts window is a window of its own, which **Manage remote hosts…** in the **+** menu or the switcher opens. It opens with the hosts already added and reads the SSH configuration meanwhile. Closing it only hides it, so it opens again at once; Gitbox ends it after ten minutes hidden. It shows, for the selected host, its system, the version of its server and its last connection, which Gitbox records each time the window of that host connects. After **Connect**, and while a host connects, it follows the host's state every second; when the login waits for the SSH agent, it says so, and for 1Password it tells me to approve the request from its menu bar or tray icon.

- **Add** — type the `ssh_config` alias of the host, or choose a line of my SSH configuration, and, if the home folder there does not allow programs to run, a server folder. The window lists one line per `Host` entry of `~/.ssh/config` and the files it includes, with every name of the entry, cut short so it never takes two lines. Choosing a line fills its first name, the one after `Host`. An entry whose first name is a pattern or is already added does not show. Typing filters the lines and completes the first alias that starts with what I typed: **Tab** or **→** accepts it. Gitbox only reads the SSH configuration, and checks the alias with `ssh -G`, which catches a broken ssh config but not an unknown host.
- **Connect** — opens the remote as a tab of the main window, or, when the main window is not running, in a window of its own, titled `gitbox · <alias>`. When the host is open, in a tab or in its own window, the button says **Go to its window** and brings that window to the front with the host on screen. The first connection installs `gitbox-server` on the host. Until the server answers, the window shows the connection, with **Disconnect** and **Show log**. When the link drops, for example when I close the laptop lid, the host keeps running its work and the window connects again by itself, up to three times, then shows what finished meanwhile (see [When the connection drops during a long action](remote-mode.md#when-the-connection-drops-during-a-long-action)).
- **Connection log** — brings the host to the front, in its tab or its window, with its connection log. The log lives with the open host, so the button is off while the host is open nowhere.
- **Editor** — the editor this remote opens folders in: **Auto**, or one of the configured editors that open remote folders, such as VS Code.
- **Context menu** — a right-click on a host in the list, or the menu key or **Shift+F10**, opens its menu: **Connect** or **Go to its window**, **Connection log**, and two actions that explain what they do. **Uninstall the gitbox server…** deletes the server installed on the host, after a confirmation, and asks again when another window still uses it; the repositories and the host's `gitbox.json` stay, and the host stays in the list with its server shown as **Not installed**. **Remove from this list** forgets the remote on this computer, with its editor and server folder, after a confirmation; nothing changes on the host. **⌘-click** (**Ctrl-click** on Windows and Linux) adds or drops a host from the selection and **Shift-click** selects a range; the menu of a selection of several hosts uninstalls the server from all of them or removes them all. While it uninstalls, a login that waits for the SSH agent shows with the host's name, with the 1Password hint when that is the agent, and a login still waiting after 75 seconds fails that host.
- **Remote window color** — the color that tints the sidebar of every remote window and host's tab, expanded or as a rail, in light and dark, and fills the band over the content, the host's selected tab and the alias badge, so I tell a remote host from this computer at a glance. I choose one of six colors (blue, the default, teal, violet, amber, rose and green), or **Reset to blue**, and the preview shows the result. Open remote windows and the host's tabs in the main window change within a second, without reconnecting, and a tab that is not on screen shows the new color when I switch to it. The color is a preference of this computer: it never reaches a host's `gitbox.json`.

In a remote window, Onboarding and **Roots** take a folder typed for the host instead of the folder dialog: the line under the field says what the host resolves it to.

A host with no `gitbox.json` opens the first-run onboarding, titled **Set up gitbox on** and the alias. The folder, the account and the first project are set up on the host, or only the folder with **Skip and open gitbox**, and the host saves its own `gitbox.json`, creating `~/.config/gitbox/` when it is missing. Nothing is written there until I choose the folder, so disconnecting before then leaves the host as it was. When the connection drops during onboarding, the window shows the connection card; the next connection asks the host again and opens the dashboard if the folder was saved, or the onboarding otherwise.

Once connected, the remote window, or the host's tab, is the full Gitbox window, showing and changing the host:

- **What works** — status, **Fetch all**, **Fetch**, repository details, pull request badges, mirror status, **Find projects**, credential checks and **System check**, all run on the host. So do the changes to the host's config: editing, renaming and deleting accounts, roots, mirror groups, adding discovered repositories to the config, ignoring clones, the host's settings and git config fixes, and repairing or restoring its `gitbox.json`. Adding an account and its credential setup run there too: a token is stored on the host, and an SSH key is made and kept there, with its public key copied to this computer's clipboard (see [Remote hosts](credentials.md#remote-hosts)). Cloning, pulling, deleting clones and creating repositories, the sweep, mirror setup, adoption and the reconcile also run on the host. Its daemon keeps long-running actions going when the connection drops. A PR link opens in the browser of this computer.
- **Opening folders** — VS Code, a terminal profile and an AI harness open the folder on the host: VS Code with its Remote-SSH extension, and the terminal and the harness in a local terminal that runs `ssh -t` into the folder. On Windows a WezTerm or Alacritty profile opens the terminal in its own app, and every other profile in a new console. Other editors show dimmed with "This editor can't open folders on remote hosts", and with an editor chosen for the remote, the rest show dimmed with "This remote opens in the editor chosen in the Remote hosts window". **Reveal in Finder** or **Reveal in Explorer**, the account folder and **Open in Editor** of the config file show dimmed with "Not available for remote hosts".
- **What is disabled** — autostart is off in this window. Focus or point to a disabled action to see why in the bottom status bar. GCM is not offered, because a host refuses it. Language, theme and the sidebar are preferences of this computer, and they keep working. The local window and the remote windows share them: a change in one shows in another the next time it gets focus, and no window's save undoes it.
- **The switcher** — in a remote window the host switcher shows the alias, the system of the host, and the connection state. Its menu also opens the connection log; in a host's tab, the **+** menu does. A red **!** means the host sent a longer list than the window shows.
- **The tint** — the sidebar carries a light tint of the color chosen in the Remote hosts window, and the band over the content, the host's selected tab and the alias badge of the host switcher take a solid shade of the color, with text that keeps 4.5:1. The logo bar, the content, the cards and the status colors stay as in the local window, whose band is grey.
- **Reconnect** — when the connection drops, the last state stays on screen, dimmed. The bottom status bar shows the connection state and offers **Connect** when a manual retry is available. The actions come back once Gitbox refreshes the host's clones.
- **Links** — an `https` link opens at once. An `http` link, such as a LAN Gitea account, opens after a dialog that shows the full address. Any other kind of link is refused. This applies to the main window too.

`ssh <alias>` must log in without any prompt first. A host without a `gitbox.json` gets one through the onboarding above. [Remote mode](remote-mode.md) covers the setup, what is installed and where, what works on a remote, what a dropped connection does to a clone, the connection log and every error code.

### Sessions and tabs

The main window shows each computer it manages in a tab of its own, a session. It opens with one tab, **This computer**, and each host I open adds a tab beside it. The tabs run below the logo bar. Each tab shows its session's name and how many of its clones need attention. The tab on screen takes its session's color and joins the band of the content card below it; the other tabs are rounded, darken on hover, and a host's tab shows a mark of its color. The arrow keys, **Home** and **End** move between tabs. In tabs view, ⌘1 to ⌘8 on macOS (Ctrl+1 to Ctrl+8 elsewhere) choose the first to the eighth tab and ⌘9 (Ctrl+9) the last one, ⌘T (Ctrl+T) opens the **+** menu with its search field ready, and ⌘W (Ctrl+W) disconnects the host on screen, as its ✕ does; on **This computer** it does nothing, and it never closes the window. These keys do nothing in pill view, in a separate window, while I type in a field or while a dialog is open.

**Preferences → General → Appearance → Sessions** picks how the main window shows its sessions: **Tabs**, the default, **Pill** or **Windows**. Tabs and Pill keep every session in the main window. **Windows** opens each host in a window of its own, as `GitboxApp --remote <alias>` does, and the main window keeps **This computer** alone. Each window is a process of its own, so a change to or from Windows applies the next time Gitbox starts. Gitbox keeps the choice in `global.session_view`. In every view a host is open in one window at a time: asking for a host that another window has open brings that window to the front.

- **Opening a host** — choosing a host in the **+** menu after the tabs, or **Connect** in the Remote hosts window, opens the host as a tab, or shows its tab when it is already open. A host's tab works as the remote window above: its tint, what works and what is disabled.
- **The + menu** — the field at its top searches the hosts, or takes an SSH alias, a host name or `user@host`: **Connect to** saves it as I typed it and connects, and with `user@host` ssh logs in as that user. A value that starts with `-` or holds more than one `@` asks me to add a `Host` entry for it to `~/.ssh/config` and type its alias. The menu lists the hosts open in this window and the saved hosts, each with its state. **Connect to an SSH host…** lists the `Host` entries of my SSH configuration not added yet, **Show connection log** opens the log of the host on screen, and **Manage remote hosts…** opens the Remote hosts window.
- **Each tab on its own** — each tab keeps its own accounts, repositories, banners, dialogs and status. A dialog I leave open in one tab waits there while I work in another, since the tab bar stays above it. A hidden tab keeps running its checks, so it is current when I come back.
- **Preferences per tab** — the **This computer** or **Host** section of Preferences belongs to the tab on screen; the **General** section belongs to the app and applies to every tab (see [Preferences](#preferences)).
- **Closing a tab** — the ✕ of a host's tab disconnects the host and closes its tab; opening the host again connects anew. The **This computer** tab has no ✕.
- **Tab order** — dragging a host's tab moves it among the host tabs, and **Shift+←** or **Shift+→** moves the focused one a place. **This computer** always stays first and the **+** last, and the **+** menu lists the open hosts in the same order. The order lasts while Gitbox runs: a host opened later joins at the end.
- **Up to eight sessions** — the window holds up to eight sessions, sessions the pill closed that are still connected included. At the limit, opening a host ends the oldest of those to make room; with none, the host does not open and Gitbox asks me to close one first.
- **A host another window has open** — a host is open in one window at a time, so Gitbox never holds two connections to it. When a window of its own (`GitboxApp --remote <alias>`) already has the host, choosing the host brings that window to the front instead of opening a tab. Launching `GitboxApp --remote <alias>` while the main window has the host shows its tab instead of opening a second window.
- **The update** — the update pill stays in the logo bar when I switch tabs, and the notice after an interrupted update stays above every tab, since both concern the app (see [Update notification](#update-notification)).

#### Session pill

With **Pill** chosen in **Preferences → General → Appearance → Sessions**, the window shows the same sessions without the tab bar. The host switcher next to the title, the session pill, names the session on screen and counts the other sessions the window keeps open beside it, for example **+2**.

- **Switching** — choosing a host or **This computer** in the pill's menu switches the window in place. Each session stays on its own, as with tabs: its accounts, repositories, banners, dialogs and status. A dialog I leave open in one session waits there: the pill stays above it, so switching never closes it, and coming back shows it as I left it. The other buttons of the logo bar wait until the dialog closes. A hidden session keeps running its checks.
- **What the menu says** — the session on screen says **On screen**, a host with no session says **Not open**, and a closed one still connected says **Closed, still connected**.
- **Closing** — **Close this session** in the menu closes the session on screen, and **This computer** shows. The host stays connected for 10 minutes: choosing it again within that time brings it back as I left it, with no new load. After 10 minutes the connection ends. **This computer** never closes.
- **Changing the view** — switching between tabs and the session pill applies at once, keeps the session on screen and reloads nothing.

#### Separate windows

With **Windows** chosen in **Preferences → General → Appearance → Sessions**, each host gets a window of its own, and the main window shows **This computer** alone, with no tab bar.

- **Opening a host** — choosing a host in the host switcher, or **Connect** in the Remote hosts window, opens the host in a window of its own, titled `gitbox · <alias>`, or brings its window to the front when it is already open. The host's window works as the remote window above.
- **Changing the view** — each window is a process of its own, so a change to or from **Windows** applies the next time Gitbox starts. Until then the **Sessions** option of Preferences says so, and the open windows keep their view.

### Update notification

Gitbox checks for updates at launch and every six hours while it runs. When a newer version is available, an amber pill appears next to the GitBox title in the logo bar. Click it to download and apply the update in place. Gitbox verifies the release signature and checksum and refuses an update that fails either check; see [Release signing](release-signing.md). It replaces only what is already installed next to the app (on macOS, the whole `GitboxApp.app` bundle) and restarts on the new version. If the new version can't start on its own, the pill says so: click **Quit** and start the app again. The pill shows on every launch until you update; the ✕ hides it until the next launch.

If the first launch is interrupted, reopen Gitbox. Choose **Roll back** to restore the previous version, or **Keep this version** after confirming it works. Gitbox retains the backup for up to seven days and checks its integrity before restoring it.

The Linux AppImage only notifies: clicking the pill opens the release page, and you download the new AppImage and replace the old file yourself.

The updater follows the release GitHub marks as latest, so a v1 GUI moves to v2 the same way.

### Global identity warning

If your `~/.gitconfig` has a global `user.name` or `user.email`, the bottom status bar shows an orange warning because a global identity can override the per-repo identities Gitbox sets for each account. Click **Remove** to clear those entries, or dismiss the warning with **✕**.

### Global credential helper warning

When at least one account uses GCM, Gitbox checks that your global `~/.gitconfig` has a `credential.helper` that resolves to Git Credential Manager (`manager`, the legacy `manager-core`, or an absolute path to the `git-credential-manager` binary) and `credential.credentialStore` set for your OS (`keychain` on macOS, `wincredman` on Windows, `secretservice` on Linux). If a setting needs attention, the bottom status bar names the problem. Without a GCM helper, sign-in falls through to a terminal prompt and fails in the app with `fatal: could not read Password ... Device not configured`.

Click **Configure** to fix both entries in one step. Gitbox also saves the same defaults in `gitbox.json`, so the check keeps passing even if `~/.gitconfig` is edited later. Dismiss the warning with **✕** to handle it by hand.

### Global gitignore warning

The bottom status bar shows a warning when `~/.gitignore_global` is missing, its recommended block is out of date, managed patterns are duplicated outside the block, or `core.excludesfile` is unset. **Install** writes a curated block of OS-junk patterns (`.DS_Store`, `Thumbs.db`, `*~`, …), points `core.excludesfile` at it, and saves a timestamped `.bak-YYYYMMDD-HHMMSS` copy of any existing file, keeping the last three. Patterns and comments you add outside the managed block survive every reinstall.

**Preferences → This computer → Global Git → Global gitignore** turns the automatic startup check on or off (`global.check_global_gitignore`). The **Install** button always works, whatever the setting. The managed-block format is in [Architecture › pkg/gitignore](architecture.md#pkggitignore--global-gitignore-self-heal).

## Tips

- **Window position** — Gitbox remembers its window size and position. If the window would open off-screen, for example after you unplug a monitor, it centers on your main display.
- **External edits** — when you edit `gitbox.json` by hand, the app picks up the changes when its window regains focus.
- **Same config as v1** — the app reads `~/.config/gitbox/gitbox.json`, the same file v1 used. Older config versions migrate to version 5 on load, and the next save writes the new format.
- **Automatic backups** — every meaningful save leaves a dated copy such as `gitbox-20260401-143025.json` next to the config, and the recovery screen restores any of them in one click. See [Config format](architecture.md#4-config-format-v5).

## See also

- [Credentials](credentials.md) — credential types, permissions and troubleshooting
- [Config file reference](architecture.md#4-config-format-v5) — every `gitbox.json` key
- [Architecture](architecture.md) — technical design
