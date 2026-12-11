# Using Gitbox

> For everyday users: how to keep clones up to date, read a clone's history, switch branches, save and publish versions, and what to do when a row needs attention.

This guide picks up where [Getting started](getting-started.md) ends. Preferences, terminals, workspaces and updates live in [Customizing Gitbox](customizing.md).

Gitbox speaks in plain words first. With **Git terms** on, it shows the Git word next to each one, and so does this guide the first time: a saved version is a commit, publishing is a push.

## The main window

![The main window with numbered callouts on the logo bar, the session tabs, the sidebar, an account card, a clone row and the status bar](../assets/annotated-window.png)

The window shows every account and clone, and what each one needs. The numbers match the callouts in the image:

1. The logo bar. The **GitBox** logo folds the sidebar. On the right sit **Pull all**, **Fetch all**, **Delete mode** (the trash icon), the theme button and **Preferences** (the gear icon). The theme button cycles through System, Light and Dark. Preferences opens in place of the clone list, and so do its [Terminals manager](customizing.md#the-terminals-manager) and its [AI tools manager](customizing.md#the-ai-tools-manager). In a remote host's tab, the Preferences header takes the host's colour and its title reads **Preferences of {host}**. An [update pill](customizing.md#updates-and-rollback) appears next to the title when a new version is out.
2. The session tabs. **This computer** comes first, then each remote host the window has open. The next launch reopens those hosts. [Remote mode](remote-mode.md) covers hosts, tabs and the host colour. Everything in this guide works the same in a host's tab.
3. The sidebar, which picks the view on its right. A thin band tops the sidebar and the view: grey on this computer, the host's colour on a remote host.
4. The account card, with the account's health and its buttons.
5. A clone row, with its state and its buttons.
6. The status bar. Its first line shows the most urgent message: a blocked session, then errors, the selected pull request, warnings, progress and information. Its second line shows live clone counts and makes room for a second urgent message. **+N notices** lists the other messages.

On macOS the window has no title row. The window controls sit in the logo bar. Drag the logo bar, or the space around the tabs, to move the window. A double click there follows the system's title bar setting. Windows and Linux keep the system frame.

The window opens 1040 px wide and shrinks to 640 × 480. It grows as wide as the screen, and the content fills it. It remembers its size and position. A position left off-screen, for example after unplugging a monitor, moves back to the main display.

**Esc**, or a click on the dimmed window, closes a dialog, unless it is busy or waits for a choice. Rows, account names and badges answer **Enter** and **Space** when reached with **Tab**. Links open in the browser: `https` at once, `http` after a dialog that shows the full address. Other links are refused.

### The sidebar

![The Needs attention view: a Credentials group with a failing account and Fix credential, then clones grouped under Needs attention, Local work and Behind · ready to pull](../assets/screenshot-attention.png)

The sidebar takes me to what needs me first:

- **Needs attention** lists only what needs action. Accounts whose credential needs a fix come first, under **Credentials**. Clones follow under **Needs attention**, **Local work**, **Behind · ready to pull** and **Not cloned**, with a header per account. A row leaves the view as soon as it turns fine.
- **All repos** lists every clone, by account.
- **Accounts** lists each account with its logo, its health and how many of its clones need attention. Select one to open its view.
- **More** holds **Add account**. It also holds **Found on disk** when Gitbox found clones it could not place.

A clone nested in another account's folder shows an "in *parent*" tag.

The logo, **⌘B** on macOS or **Ctrl+B** elsewhere, folds the sidebar to a rail of provider logos. Hover a logo for details, and click it to switch. Below 780 px of width the sidebar is always a rail. The shortcut does nothing while I type, during the first-run setup or on the config recovery screen. Gitbox remembers the view and the fold across restarts, per session.

### The account card

An account's view starts with a card. It tells me whether the account works and what I can do with it:

1. The health mark and the name, which opens the account's page on **Settings** ([Editing an account](#editing-an-account)). Then the provider and the ⋯ menu.
2. The health in words: **Credential works**, **Works, with a warning**, **Offline · can't reach the server**, **Credential failed** or **No credential set up**. The button beside it fixes the problem: **Retry**, **Fix credential** or **Set up credential**.
3. The counts, then **Find** to add projects from the provider, **New** to create one, and **Pull** to update this account's clones.

**Account check…** in the ⋯ menu opens the account's page on **Check**: its health and where its clones live ([Account check](#account-check)).

**Find** and **New** need a credential that reaches the provider's API, so an SSH account needs a companion token ([Credentials](credentials.md)). Hover a disabled button to see why it is disabled.

When a GitHub or GitLab token expires within 14 days, the health reads **Token expires in N days** in orange, and **Replace token** appears. Gitea, Forgejo and Bitbucket do not report expiry. A broken credential tints the card red, a warning orange.

### Collapse and expand

Click an account's header in **All repos** or **Needs attention** to fold its clones. The header keeps showing the counts, so a fold never hides a problem. A clone with clones inside it shows a ▾ chevron instead of its status dot. Click the chevron to fold them. Gitbox keeps the folds in `global.collapsed` ([Configuration reference](config-reference.md)).

## See which clones need me

![Clone rows in the common states (behind, up to date, not cloned, local changes, local branch, ahead and diverged), with a callout on a status segment](../assets/annotated-statuses.png)

Each row ends in one block at its right edge: pull request badges, a status segment, **Pull** or **Clone**, and the buttons that open the clone. The segment reads like a shell prompt, such as `(main ↓3)`, so one glance shows the branch and its state. The clone page, further down, uses plain words for the same states.

The segment holds, in this order:

- The provider's logo, when the branch follows a branch on the server (its upstream).
- The branch the clone is on, the default branch included. A name longer than 25 characters ends in `…`. A single version instead of a branch (a detached HEAD) shows its short commit id, such as `1a2b3c4`.
- `↑N` for saved versions not published (pushed) yet, `↓N` for new versions (commits) on the server, or `≡` when both sides match.
- A pencil with `~N` changed files and `?N` new (untracked) files, when the clone has local changes. Gitbox never touches them.

The whole segment takes one colour, from the first state that applies:

- Orange: local changes.
- Red: diverged, both sides have new versions.
- Purple: behind. **Pull** brings in the new versions.
- Blue: ahead.
- Green: up to date.
- Grey: nothing on the server to compare with. Hovering the segment names the case:
  - **Local branch**: a branch that exists only on this computer, which is normal for new work. A clone without `origin/HEAD`, `main` or `master` has no default branch Gitbox can name, so its branches show here too.
  - **No upstream**: the default branch does not follow a branch on the server, and needs attention.
  - **Detached HEAD**: the clone sits on a single version, not on a branch. It shows under **Local work**.

A few states need words beside the segment, or instead of it:

- **Conflict**, **Upstream gone**, **Error** (red): something needs a closer look. Click the name for details.
  - A clone in **Error** says why in four places: the tooltip of the word **Error**, a red message in the status bar with a **Show** button that opens the clone, the top of each of its tabs (**History**, **Changes** and **Git configuration**), and the next step of **History**, which reads **This clone has a problem** instead of **All up to date**.
  - A clone that downloaded its history but has none of its files shows **Error** too, and its details say **The files are not on this computer**. On Windows it usually happens because the project holds names the system does not allow, such as a folder that ends in a space or a dot, or a file with `|` or `:` in its name; then the cause reads **Some names in this project are not valid on Windows**. Gitbox does not rename files: I rename them in the project from macOS or Linux, delete the folder and clone again.
- **Not cloned** (grey): the project is not on this computer yet. **Clone**, at the right edge, downloads it.
- **Root offline** (grey): the folder for clones is missing, for example on an unplugged drive.

Hovering the segment, a pull request badge or **Pull** shows a short help card after a brief pause, and so does focusing them with the keyboard. The segment's card says in plain words what differs from the server, why Gitbox skipped a pull, and what each symbol on the row means. When some rows need action, the status and buttons of the others fade a little; every name stays at full strength.

When the list narrows, every row compacts its right block one step at a time, just as that block is about to touch a clone's name, so the names keep their text. First the gaps tighten. Then the pull request badges keep only their emoji, and **Pull** becomes an arrow. Then the segment drops the branch and keeps its symbols and counts. Then it keeps a single symbol in the state's colour. Last, the buttons squeeze closer and a little narrower. The five buttons that open the clone always stay, and the help cards still give the counts, the branch and the full state. Worktree rows follow the same steps: first the words of their state go, keeping the counts, then the branch, and last their buttons squeeze. Their path stays on its own line under the name. Hovering the row still shows the full path, the branch and the state. When nothing is left to compact, the longest name loses a few characters, and the list stops narrowing there.

## Keep clones up to date

### Pull all

**Pull all** brings every clean clone that is behind up to date, then downloads the projects whose folder is missing. It runs `git pull --ff-only --no-autostash --prune`, which only moves a branch forward. **Pull** on an account card does the same for one account. A row's **Pull** does it for one clone. Its help card explains the fast-forward and shows the `git pull --ff-only` it runs.

Just before each pull, Gitbox checks the clone again. It skips a clone with local changes, conflicts or an operation in progress. It never sets changes aside (stash). If an editor writes during the pull and Git refuses, the row reports the new local work. Hover the status segment to see why Gitbox skipped a clone. A pull of a single clone also says why in a notice. While a pull runs, the other pull buttons are disabled. They also stay disabled until the first fetch after launch ends, and while **Fetch all** runs, so a pull never works from out-of-date counts.

With **Show plan before Pull all** on (it starts off), **Pull all** first lists each project and what it will do. It warns when the last check may be out of date. **Cancel** closes the plan. **Go** checks each update again and runs it. The result counts the projects skipped since the plan opened.

### Fetch all

**Fetch all** checks every clone for new versions without changing any of them (fetch). Gitbox first asks each server what changed. GitHub and GitLab token accounts answer in batches; others answer with one `ls-remote` per clone. Then Gitbox fetches the clones that changed, the ones it cannot verify and the ones not fetched for a day. It also prunes branches deleted on the server. A row's **Fetch** always fetches.

The status bar shows the progress, then the result. It counts the clones fetched, pulled, cloned, now behind, skipped or failed, and says whether local changes stayed untouched. Errors stay until I dismiss or fix them.

### Automatic checks

Three settings per session, under **Preferences → This computer → Updates**, keep clones fresh:

- **Quick check** (Off, 1, 5, 15 or 30 minutes; 5 by default) fetches only the clones whose branch changed on the server. It checks credentials and pull requests again at most every 5 minutes.
- **Maximum fetch age** (1, 6, 12 or 24 hours; 24 by default) gives an older clone a full fetch.
- **Idle sweep** fetches every clone in full, one at a time, while Gitbox is hidden, minimized, out of focus or untouched for 5 minutes. It skips clones fetched in the last hour, or the last 30 minutes with a 1-hour maximum age. It also skips clones with a Git lock file, and it stops starting fetches when I come back.

**Off** turns off every automatic network check, and **Fetch all** still works. Older builds saved Off as an empty value that now reads as 5 minutes, so choose Off again if needed.

A GitHub or GitLab account without a token fetches on every check. So does a clone with a custom fetch refspec. A fetch from a terminal also resets the maximum-age clock. If Gitbox cannot restore a clone's identity, origin or credential isolation, it warns and skips that clone's fetch.

### When the network is down

Before network work, Gitbox makes one short connection per server to see whether it answers. Work for a silent server waits. During work, Gitbox tests each server every 3 seconds and stops work against a server that drops. The status bar names the servers and offers **Retry**. Gitbox also retries quietly about every 30 seconds. Other servers keep working.

### Opening Gitbox again

When I reopen Gitbox within the quick check interval and the config has not changed, Gitbox shows the last state at once. That interval is at least 5 minutes, or 15 with the check off. Gitbox updates the state as the checks report. It keeps it in `status-snapshot.json`, which only its owner can read and which holds no error text, URLs or tokens.

### Lock files and interrupted work

Background checks never take Git's index lock, and they keep working while an `index.lock` exists. Gitbox never deletes a lock file. It leaves an interrupted pull or clone as Git left it. A clone stopped before it finished shows as incomplete: delete its folder and clone it again.

## Open a clone

![A clone opened beside the list, with numbered callouts on its marked row, the Back button, the layout switch and the three tabs](../assets/annotated-clone-page.png)

Click a clone's name to open its page. The callouts in the image show what the page holds:

1. The clone's row stays marked in the list, with its state and its buttons.
2. **Back**, or **Esc**, returns to the list at the same scroll position, with the focus on that clone's row.
3. The layout switch moves the page to another place and keeps the clone open.
4. The three tabs: **Changes**, **History** and **Git configuration**. A clone always opens on **History**.

In a host's tab, the clone page shows that host's data.

### Where the clone opens

**Preferences → Appearance → Opened clone** chooses where the page shows, and so does the layout switch. **Preferences → Appearance → Version detail** places a version's detail beside or below the History graph, or under the list and the History, as [Open a version's detail](#open-a-versions-detail) explains.

![Split layout: the clone's page beside the list, with the History tab open](../assets/screenshot-clone-split.png)

**Split**, the default, shows the clone beside the list. Its row stays in the list with its state and actions, so the page's header shows only **Back** and the name.

In **Split**, I drag the divider between the list and the clone to give either side more room. The list keeps the width its rows need, never under 300 px, and the clone keeps 380 px. When the window is too narrow for both, the clone covers the list as in **Page**, and the split comes back when the window widens again. Gitbox keeps the proportion when the window changes size and after a restart. Hovering the divider highlights it, and a double-click returns it to the default 42 %. With the keyboard, I focus the divider with **Tab** and move it 2 % at a time with **←** and **→**.

![Page layout: the clone's page over the list, its header repeating the row's state and buttons](../assets/screenshot-clone-page.png)

**Page** shows the clone over the list. The header repeats every action of the row: the launchers, **Fetch**, **Pull**, the **⋯** menu and the repair actions.

![Inline layout: the clone's page open under its row, inside the list](../assets/screenshot-clone-inline.png)

**Inline** opens the clone under its row, with the layout switch at the right of its tabs.

In **Split** and **Inline**, **↑** and **↓** open the clone above or below, in the order the list shows. They stop at either end.

In **Split** and **Inline**, **Tab** moves the keyboard from the clone list to the History, and from the History back to the list. **Shift+Tab** goes the other way. While the History has the keyboard, **↑** and **↓** move through its versions and the open clone stays. The open clone and the open version each keep a blue marker, solid in the panel that has the keyboard and soft in the other, so I always see which clone and which version I am on. Reaching the History with **Tab** and no version open opens **You are here**.

### The three tabs

**Changes** shows the branch with its ahead and behind counts, the incoming versions, and the changed and new files, as of the last check. Opening it never fetches or pulls. Above them sit the full **Save version** form and **Publish**, described in [Save a version](#save-a-version) and [Publish a version](#publish-a-version).

**History** shows the clone's versions as a graph. [Read a clone's history](#read-a-clones-history) explains it.

**Git configuration** shows **Explained contents of .git/config**. It lists each value Git uses for the version's author, the fetch URL, the credential helpers and the sign-in user name, with where each value comes from. A value that differs from the account stands out, with the reason, such as a `user.email` in the clone's own config. The tab offers:

- **Repair**, which applies Gitbox's clone maintenance.
- **Fix credential**, which opens the credential screen. It also appears when the last check failed or the token expires within 14 days.
- **Open .git/config**, which opens the file.
- **Check again**, which reads the file again.

## Read a clone's history

![The History tab with numbered callouts: the next step line, Git terms, Unsaved changes, You are here on main, a version Not published, an Incoming version with the server's origin/main label, and a branch on the server](../assets/annotated-history.png)

Open a clone to see its history. The **History** tab shows every version of the clone as a graph, newest first, with every local branch and every branch on the server, and where they split and merge. Reading it never changes the clone, never fetches and never downloads missing files. That holds on this computer and on remote hosts, read-only ones included.

The numbers match the callouts in the image:

1. The next step line names the one thing to do now, such as **All up to date**, **Unsaved changes** or **Incoming**, and offers it as a button. **Save version…** opens the save form inside the line, **Publish** runs right there, and **Pull** runs the row's pull, with the same help card. The line always keeps room for two lines, so the graph stays in place when the clone or the branch changes.
2. **Git terms**, on by default, shows the Git word next to each plain label (`HEAD`, `working tree`, `ahead`, `behind`) and each version's short hash. Turning it off hides them on every clone page.
3. **Unsaved changes** (working tree) sits on top, on a dashed dot, when files changed since the last saved version.
4. **You are here** (HEAD) marks the version the clone is on, with the branch name, such as `main`. A halo on its dot and a tinted band across its row make it easy to spot, in both themes.
5. **Not published** (ahead) marks, with a hollow blue ring, a version I saved that the server does not have yet.
6. **Incoming** (behind) marks, with a dashed dot and a down arrow, a version the server has and my clone lacks. The cloud on the `origin/main` label shows how far my branch on the server reaches.
7. A grey label names a branch on the server, such as `origin/feature/export`.

Branch names are labels. My branch's copy on the server takes a softer tone of **You are here**. A house marks the default branch and its copy on the server. While I am on another branch, the default branch's label turns light blue and its copy on the server an even lighter blue, so I still spot them.

Each author's name takes one of two colours, and the colour flips when the author changes from the row above. A change of person also draws a thin line in the new author's colour across the row. A name repeated from the row above reads in a lighter weight, so the names that stand out are the changes.

Each row shows the version's date and time, in hours and minutes and in the app's language, so two versions of the same day read apart.

Every refresh reads the history again and keeps the older versions already loaded. A branch created or deleted in a terminal shows after the next refresh. With reduced motion on in the system, every movement becomes a short fade.

### Find You are here

On an older branch, **You are here** can sit far down a long history. While its row is out of view, a small control at the foot of the graph points to it with an arrow, up or down, and the branch name. Clicking it scrolls the row into view and makes its band glow for a moment. Once there, the same control offers **Most recent**, which goes back to the top.

When **You are here** lies in history not read yet, clicking the control reads older history until the row shows. A thin mark on the right edge of the graph shows where the row sits in the whole list. With reduced motion on in the system, the list jumps instead of gliding.

### Load older history

![The end of a long history: the last versions loaded, the control that points up to You are here, and the Load older history button below them](../assets/screenshot-load-older.png)

The tab first reads the latest 200 versions. At the end of the graph, **Load older history** reads the next 200, up to the latest 10,000. Only the rows in view are drawn, so long histories scroll smoothly. The graph's width follows the branches of the rows in view.

## Open a version's detail

![The detail of a merge open to the right of the History graph: Published and Merge with its short id, Copy and View on GitHub, its title, Who and when with a warning that the author's email differs from the clone's, Where it is with the branches that contain it, What changed with one file, and Comes from with the two versions it joins](../assets/screenshot-version-detail.png)

A click on a version in **History** opens its detail, and its row stays highlighted. A click on another row shows that version instead. A right-click still opens the version's menu, a branch label still opens the branch's menu, and a click on **Unsaved changes** opens the save form, not the detail. Like the graph, the detail only reads: it never changes the clone, never fetches and never downloads missing files.

The detail shows, from top to bottom:

- A top that stays in view while the detail scrolls. Its first line holds the version's state (**You are here**, **Unpublished**, **On the provider** or **Published**, plus **Merge** on a merge), its short id with **Copy**, **View on** the provider when the version is published, and **⋯**, which opens the version's menu. Its second line holds the version's title in bold.
- The rest of the message.
- **Who and when**: the author's name, email and exact date, and who saved it when someone else did, as a provider's web editor does. A version made with the clone's own identity shows a check with the account. A version by someone else reads **Another person of the project**. A version with my name but another email shows a warning that names both emails, with **Open Git configuration**. Gitbox never offers to rewrite it. A signature shows only when the version carries one, and Gitbox does not verify it.
- **Where it is**: **Only on this computer**, **Only on the provider** or **On this computer and on the provider**; how far it sits from **You are here**; and the branches and tags that contain it.
- **What changed**: each file with its kind of change and its added and removed lines, binary files marked, with totals and a bar per file. When the version is published, a click on a file opens the provider's page at that file. A merge lists what it brought into the branch it merged into. On a partial clone that lacks the files' contents, this block says the files are not available here, and the rest of the detail still shows.
- **Comes from**: the version or versions it comes from. A click opens one of them in place. A merge names the two lines it joins.
- **Switch to** a branch whose label sits on the version, with the same checks as the menu. When no branch points at the version, the detail says that switching to a single version stays in the terminal.

A click on a row gives the History the keyboard. **↑** and **↓**, in the detail's header or on the keyboard, move to the newer or older loaded version. With no version open, they open **You are here**. **Esc** or **×** closes the detail, and the graph takes its whole size again. With **Git terms** on, each block shows its Git term: `commit`, `author`, `committer`, `branch --contains`, `diff --stat` and `parent`.

While the detail is open, opening another clone keeps it open. That clone shows the version I last opened in it, or its newest version the first time. Gitbox remembers that version for each clone until it quits, so coming back to a clone shows where I left it. After I close the detail, the next clone opens without it.

### Place the detail beside the graph, below it or across the window

The detail opens to the right of the graph or below it. A switch in the detail's header moves it between the places at once, and **Preferences → Appearance → Version detail** offers the same choice as **Right**, **Below** and **Full width**. Both stay in step, and Gitbox keeps the choice after a restart. In **Split**, the right side makes three columns: the list, the History and the detail.

In **Split**, the switch offers a third place, **Below the list and the History**: the list and the History share the top of the window, and the detail spans its whole width under both, below a horizontal divider. A tall window, such as a monitor in portrait orientation, gives it plenty of room. In **Page** and **Inline** there is no third place, and a saved **Full width** shows the detail below the graph.

Every divider moves. Beside the graph, I drag the divider between the History and the detail: the History keeps at least 300 px and the detail at least 300 px, and the detail can take the rest. Below the graph, I drag the divider between the graph and the detail: the graph keeps at least 120 px and the detail 200 px. Gitbox keeps the sizes when the window changes size and after a restart. Under the list and the History, I drag the horizontal divider: the list and the History keep at least 300 px and the detail 200 px. A double-click returns a divider to its default, 380 px beside, 232 px below and 320 px across the window. With the keyboard, I focus a divider with **Tab** and move it with the arrow keys.

When the window is too narrow for the detail beside the History, the detail opens below it, while the switch still shows the right side. Widening the window brings it back to the right. When the window is too short for the list and the History over the full-width detail, the detail opens below the graph the same way, and comes back as the window grows.

## Switch to another branch

![The menu of a server branch in the History tab: Actions for origin/feature/rate-limit, with Switch to this branch, which makes a local branch that follows it](../assets/screenshot-switch-branch.png)

To work on another branch:

1. Open the clone's **History** tab.
2. Click the branch's label, or right-click it. With the keyboard, focus the label and press the menu key or Shift+F10.
3. Choose **Switch to this branch**.

Gitbox moves the clone to that branch with `git switch`. **You are here** glides to its new row. The status bar says how many files changed in the folder, and offers **Go back** to return to the previous branch.

On a branch from the server, such as `origin/feature`, the switch makes a local branch `feature` that follows it. Right-click a version to open that version's menu.

The menu first asks the clone which actions apply. An action that cannot run shows a lock and one sentence that says why, such as **Save your 3 changes first.** The switch stays locked:

- while the clone has unsaved changes, a conflict, or a merge or rebase in progress. The switch never fetches and never asks for a password.
- when a local branch with the same name already follows something else.
- on a branch that another folder of the same clone (a linked worktree) has open. The sentence names that folder.
- on partial clones and clones with Git LFS files, because switching could download files. Switch those in a terminal.
- on a single version: **Switch to this version** stays locked, and that switch belongs in a terminal.

A refused switch leaves its reason in the status bar until I dismiss it. In a host's tab, the switch runs on that host. A read-only host shows it locked.

## Save a version

![The Changes tab with Saved as and Account identity, Files to save with one changed file picked and one new file not picked, the version's description, the checks, and the Save version button](../assets/screenshot-save-version.png)

Saving a version (commit) keeps a snapshot of the files I pick, under the account's name. To save one:

1. Open the clone's **Changes** tab, or choose **Save version…** in the next step line of **History**.
2. Under **Files to save**, pick the files. Changed files start picked and new files start unpicked.
3. Describe the version under **Describe this version**.
4. Choose **Save version**, or press Cmd+Enter on macOS and Ctrl+Enter elsewhere.

**Saved as** shows the account's name and email. Gitbox writes every version as the account, whatever the clone's own settings say. It refuses only when it cannot confirm that identity, because of an override or an unreadable `.git/config`. A credential that was not checked recently still saves, because it does not change who the version names.

The message reaches Git unchanged and hooks run. Gitbox never saves part of a file, never rewrites a saved version (amend) and never skips a hook.

The form lists each check it runs. When one fails, it shows a lock and one sentence, never a red error. It refuses on a single version instead of a branch, on conflicts, during a merge or rebase, on a partly staged file, with a signing key that needs a passphrase or a touch, or when the clone changed since I opened it. Those cases belong in a terminal or editor.

## Publish a version

![The Changes tab of a clone one version ahead: Publish to origin/main, Versions to publish, and the note that publishing only adds versions](../assets/screenshot-publish.png)

Publishing (push) sends my saved versions to the server. Choose **Publish** on the **Changes** tab or in the next step line. Hovering it draws the cloud the versions go to.

Gitbox fetches first and publishes only when my clone already has every version on the server. So publishing only adds versions and never overwrites any. It runs a plain `git push` of the current branch.

A branch with no copy on the server asks first. **Create and publish** creates it on the server and follows it from then on.

When both sides have new versions, **Publish** shows a lock and **Open terminal**, because combining them is a merge or a rebase. The [save form's image](#save-a-version) shows that case.

A hook that refuses, a signing failure, a protected branch, a push the server rejects or an account without write access each get their own explanation. Each hands the next step to the terminal or the credential screen. The [token scopes](credentials.md#token-scopes-by-capability) list what each provider needs. A read-only remote host dims **Save version** and **Publish** and says why.

### Bring in updates

![The Changes tab of a clone 3 versions behind: Pull with New versions on the server: 3, and the three incoming versions below](../assets/screenshot-bring-in.png)

When the server has new versions and my clone has nothing to publish, **Pull** takes the place of **Publish**. It runs the row's pull, which only moves the branch forward (fast-forward), and carries the same help card. The incoming versions show below it. The clone stays open during the pull and shows the result when it ends.

## Linked worktrees

![An account's clones in All repos, with a linked worktree on its own row under acme-corp/web-portal, showing its folder, its branch and no local changes](../assets/screenshot-worktree.png)

A linked worktree is another folder of the same clone, with its own branch open. Gitbox shows each one on its own row below its clone, in **All repos** and in the account's view, sorted by folder name.

The row shows the folder name with its path below it, from `~/` inside my home folder, and the branch or **detached HEAD**. A **locked** tag means `git worktree lock` protects it. **local changes** shows the changed, new and conflicted counts, and **no local changes** means a clean folder. **changes not checked** means Gitbox ran out of time reading it; the next check fills it in.

The row has the clone's three launch buttons and a ⋯ menu with **Reveal in Finder** (or Explorer, or files), **Copy path** and **Open with**. They open or copy the worktree's folder as the clone's account. A worktree whose folder is gone reads **folder missing** and shows only its path. Git keeps its record until it is pruned in a terminal. Past 32 worktrees, a line reads **and N more linked worktrees**.

Coding agents such as Claude Code, Codex, Cursor or Gemini CLI create a temporary worktree for each session. Gitbox recognises them by the folder that holds them (`.claude/worktrees`, `.codex/worktrees`, `.cursor/worktrees`, `.gemini/worktrees`, `conductor/workspaces`, `.superset/worktrees`, `.claude-squad/worktrees` or `.vibe-kanban-workspaces`) and hides them. They show only while I have their clone open, after my own worktrees, in a light brown and with a small **AI** pill whose hover help names the agent. Opening another clone hides them again. My own worktrees always show.

Gitbox only lists worktrees. Creating, removing and pruning them stays in Git. A worktree folder found in a clone folder never joins an account as a clone.

## Pull request badges

With **PR / reviews** on, rows show a document icon with the open pull requests the account authored, and an eye icon with those waiting for its review. Hovering a badge says how many there are. A click opens a small panel under the badge that lists them, with each title and its draft mark. A click on one opens it on the provider, and the panel's last line opens all pull requests on the provider. **Esc**, a click elsewhere or the badge again closes it. "This list may be incomplete." means the provider returned a partial list.

## Add another account

To keep a work account next to a personal one, add each as its own account. Choose **Add account** under **More** in the sidebar. The form asks for:

- **Account key**: a short name with letters, numbers and hyphens only, such as `github-alexdev`. It is also the account's folder name on disk.
- **Provider**: GitHub, GitLab, Gitea, Forgejo or Bitbucket.
- **URL**: the server address, such as `https://github.com`.
- **Git username**: the login name on the provider, for Git and the provider's API. For Bitbucket, the field reads **Bitbucket workspace** and takes the workspace whose projects Gitbox lists.
- **Git commit author identity**: the **Name** and **Email** used only as the author of versions saved with this account, never to sign in.
- **Credential type**: **GCM**, **SSH** or **Token**. [Which type to use](credentials.md#which-type-to-use) helps choose.

**Add account** creates the account and opens **Credential setup**:

- **GCM**: **Authenticate with GCM** opens the browser to sign in.
- **Token**: open the link, create a token with the listed **Required scopes**, paste it and choose **Store token**.
- **SSH**: **Generate SSH key** creates a key pair. Choose **Copy to clipboard**, add the public key in the provider's settings through the link shown, then choose **Verify connection**.

When the credential works, choose **Done**. The account's sidebar entry and card read **Credential works** next to a green mark.

## Add projects from an account

![The Find projects dialog with owner badges, the Filter projects field, the Select all checkbox, a list of projects where added ones are dimmed, and the Add & Pull button](../assets/screenshot-find.png)

To download more projects, select the account in the sidebar and choose **Find** on its card, or **Find projects** in the account's ⋯ menu. Gitbox asks the provider for every project the account can see and lists them from A to Z.

- Owner badges, one per user or organization with its count, show or hide that owner's projects. Their checkbox selects all of that owner's shown projects.
- **Filter projects...** narrows the list as I type.
- **Hide forks** and **Hide archived** take those projects out of the list. They show only when the list holds any, start off each time, and are never saved. Turning one on also unselects the projects it hides.
- **Select all** selects every shown project, after the filter and both switches.
- Projects already added read **added** and cannot be selected again. Archived projects and forks carry a tag.

Choose **Add & Pull**. Gitbox saves the selection and downloads each project into the account's folder. With two or more clone roots, it first asks where they go: pick one and choose **Clone here**. Finding projects only adds them; it never removes any.

For an SSH account without an API token, **Find** opens a **Discovery token** dialog instead, because an SSH key cannot reach the provider's API. Paste a token there and choose **Store & discover**. **Find** stays disabled while the account has no working credential.

When the provider does not know the account's user name or workspace, the dialog says so and leaves out **Open credential settings**, because the credential worked. Check the user name, or the Bitbucket workspace, in **Edit account…**.

## Clones found on disk

Gitbox looks through the clone roots at startup, when the window gets focus, after **Fetch all** and when the roots change. A clone it recognizes joins its account where it is. A moved clone keeps its entry, a deleted one shows **Not cloned**, and one under a missing root shows **Root offline**. Gitbox never moves a clone.

Gitbox recognizes a clone when one account on its server scores above every other account and above a bare server match. Points come from four signs:

- the URL's owner equals the user name (+3);
- the clone sits in the account's folder (+5);
- the HTTPS URL contains the user name (+10);
- `credential.<url>.username` names it (+10).

An adopted clone gets credential isolation, the account's identity and a matching remote URL.

![The Unmatched clones dialog: a notice about skipped folders with Show folders, then three clones with their reasons (no remote, no account on this server, several accounts match), an Account picker with Adopt, Add account, folder and terminal buttons, and Ignore](../assets/screenshot-found-on-disk.png)

The rest wait in **Unmatched clones**, opened from **Found on disk**, each with a reason:

- **matches the server only** or **several accounts match**: pick the account.
- **no account on this server**: choose **Add account**, then **Adopt**.
- **no remote**: run `git remote add origin <url>` in a terminal.
- **already tracked at another path**: ignore the extra copy.
- **a git worktree of another clone**: adopt the main clone instead.
- **This clone changed while scanning.**: choose **Scan again**.

**Adopt** places the clone in the chosen account. **Ignore** hides it, and **Show ignored** lists hidden clones with **Stop ignoring**. Each row has folder and terminal buttons to look at the clone first.

The list also groups the folders the scan skipped. Gitbox looks eight levels deep into roots, and into containers as deep as their own setting. **Scan N levels deep** looks one level deeper. **Show folders** lists them. Unreadable folders need their permissions checked.

If Gitbox cannot repair an adopted clone's settings, **Needs attention** says why. Fix the cause and choose **Retry repair**.

## Clone actions

A cloned row has three launch buttons: the default AI harness ([AI tools manager](customizing.md#the-ai-tools-manager)), the first editor and the default terminal profile. The AI button and the **Open with** entries include [AI desktop apps](customizing.md#ai-desktop-apps): one that cannot take a folder opens or comes to the front, and a notice says the folder was not passed. Its ⋯ menu holds:

1. **Open**: **Navigate to repo**, **Reveal in Finder** (**Reveal in Explorer** on Windows, **Reveal in files** on Linux) and **Copy path**, which puts the clone's full path on the clipboard and confirms it in the status bar. On a remote host it copies the path on that host. A row not cloned yet has no **Copy path**.
2. **Open with**: every harness and editor, the default terminal profile and the preferred ones. The row button's tool carries a **default** tag. On a row not cloned yet, these entries say to clone first.
3. **Maintenance**: **Sweep branches**, **Mark as multi-repo container** or **Unmark as multi-repo container**, **Choose workspace…** and **Re-scan for nested clones** ([Customizing Gitbox](customizing.md#vs-code-workspaces-and-multi-repo-containers)). A clone outside its account's folder also shows **Move to the account folder…** ([Tidy clones into the account folder](#tidy-clones-into-the-account-folder)).
4. **Stop showing this project** and **Delete clone folder…**.

![A clone's ⋯ menu with the Open, Open with and Maintenance sections, Stop showing this project and Delete clone folder…](../assets/screenshot-menu.png)

**Sweep branches** lists old branches as **Upstream gone**, **Merged** and **Squashed**. It deletes only merged ones, after checking each one again. Branches open in another worktree, in a rebase or bisect, or set as the default stay. Review the other groups with **Open in a terminal**.

## Account actions

The account's ⋯ menu, on its card and on its **All repos** header, works on the account's folder: **Navigate to account**, **Reveal in Finder** (or Explorer, or files), **Open with**, **Find projects**, **Create repo**, **Edit account…**, **Account check…**, **Change credential…** and **Delete account**. The folder exists once a clone is in it.

### Creating repositories

**New** or **Create repo** asks for:

- the **Owner**;
- a **Name**, with letters, digits, `.`, `_` and `-`, where spaces become hyphens;
- a **Description**;
- **Private**, on by default;
- **Clone after creating**, on by default, which turns the button into **Create & Clone**.

With several roots, **Clone root** picks where the clone goes.

### Editing an account

**Edit account…** opens the account's page in the content area, on **Settings**. The page header has **Back**, which returns to the account's clones, the account key, and the session it belongs to: **This computer** or the remote host, whose header takes the host's tint. The index on the left switches between **Settings** and **Check** ([Account check](#account-check)).

**Settings** changes the **Account key**, the provider, URL, user name, name, email, default branch, and **Fetches at once**. **Save** and **Cancel** return to the account's clones.

- **Account folder** shows where new clones of the account go. The folder carries the account key, unless the configuration names another folder. While I type a new key, the row shows where the folder goes.
- A new key renames the account folder in every clone root where it exists, and moves the credentials. Before anything changes, a short warning lists what Gitbox updates and what it can't: editors, terminals or agents open in that folder, and paths I wrote elsewhere, such as editor workspaces or scripts. **Rename** goes ahead; **Cancel** changes nothing. If a step fails, **Retry** finishes it.
- The rename refuses a new key whose folder already exists or belongs to another account, and a folder on another volume. I free the name or move the folder first.
- **Default (2)** fetches keeps a slow server from holding up the rest. Accounts on one server share its slots and the lowest value wins, with 8 fetches at most in total.
- **AI harness folders** gives a harness its own folder for this account ([Customizing Gitbox](customizing.md#per-account-harness-folders)). A missing or invalid folder flags the account card.

**Change credential…** checks and saves a new credential before it updates the clones and removes the old one. **Delete current {type} credential** removes the secret. See [Credentials](credentials.md).

### Account check

**Account check…**, in the account's ⋯ menu, opens the account's page on **Check**. **Check** is one list: first what needs me, each with the action that fixes it, then what works with a ✓, then what is only informative. **Check again** verifies the credential again and reads the folders again.

- The credential and its type, with **Fix credential** or **Retry** when it fails, and whether the provider's API answers so **Find** and **New** work.
- The account's name and email, with **Settings** when one is missing, and the account folder in each clone root.
- The clones that need me, with **Show**, which returns to the account's clones.
- The clones in the account folder, the ones outside it that can move in and the ones that can't move now, with **Tidy up…** ([Tidy clones into the account folder](#tidy-clones-into-the-account-folder)), which says why, the containers and their nested clones that stay where they are, and the clones not on disk.
- Nothing changes until I choose an action. A clone I keep outside the folder on purpose shows only here and in its own menu.

### Tidy clones into the account folder

A clone I adopted from elsewhere keeps its path in the configuration, outside the account folder. **Tidy up…** in [Account check](#account-check) moves it to its standard place: `<root>/<account folder>/<owner>/<repo>`, under the clone's own root. **Move to the account folder…** in the clone's ⋯ menu opens **Check** with the panel for that clone alone.

- **Tidy up…** opens a panel under its row of **Check**, not a window. The panel lists each clone with its current path → its destination, checked by default. **Move** moves the checked ones. The panel then lists the clones that moved, and under **Not moved** the rest, each with why. A clone that did not move stays outside, so **Tidy up…** offers it again.
- A clone that can't move shows why and can't be checked: something already exists at the destination, the destination is on another volume, or Gitbox can't inspect the clone. A clone that a Git operation of Gitbox is using when I click **Move** goes under **Not moved**.
- Gitbox first stops its own Git work in the clone, then moves the folder, reconnects its linked worktrees and saves the configuration without the old path. It removes the folders the move leaves empty and keeps those that still hold something.
- Editors, terminals or agents open in the clone keep the old path, so I close them first. Paths I wrote elsewhere, such as editor workspaces or scripts, don't change.
- Containers and the clones nested in them don't move, and neither does a clone whose root is offline.

### Moving a repository to another account

Gitbox does not transfer projects; use the provider's transfer. To copy one to another provider, run `git clone --bare <source-url>`. Then run `git push --all <destination-url>` and `git push --tags <destination-url>` into an empty destination. Then add it with **Find**.

## Removing projects and accounts

**Stop showing this project** drops the entry and keeps the folder. **Show ignored** in **Unmatched clones** brings it back.

**Delete clone folder…** deletes the folder and the entry after **Yes, delete permanently**. When the server's branch is gone, the clone may be the only copy left. Its unpublished versions and local changes are then lost for good. A clone that holds another project or linked worktrees needs separate handling. Before it removes anything, Gitbox stops its own Git work in that clone, such as a History read. It removes the working files before `.git`. If the folder cannot be removed, the entry stays and **Delete clone folder…** can try again, also on the empty folder that a stopped delete leaves while Gitbox stays open.

**Delete account** asks for the account name. Then it removes the account, its token, and its SSH key with its `Host` entry. Clone folders stay unless **Also delete the tracked clone folders on disk** is selected. If a folder cannot be removed, the account stays for a retry.

The trash icon turns on delete mode. Every row gets a ✕ that asks before removing, and the status bar offers **Exit**. In a host's tab, all of this acts on the host.

## What the messages mean

| Message | What to do |
| --- | --- |
| Can’t reach the server, The Git operation timed out, The server took too long to answer | Check the connection and click **Retry**. |
| Sign-in needed | Click **Fix credential**. |
| The token lacks permission | Click **Open token page** and create a token with the listed permissions. |
| Access denied, The server couldn’t find the resource, The online repository can’t be found | Check that the item exists and the account can access it. |
| Server busy, try later, The server reported an error | Wait, then **Retry**. |
| Changes in the clone | **Open in editor**: Gitbox updates only clean clones. |
| The branches need a merge, Conflicts need attention, No upstream branch | **Open terminal** and fix it with a Git tool. |
| The repository is busy | Another Git process holds it. Wait, then **Retry**. |
| The Git operation was cancelled | Start it again. |
| Git repository unavailable | Check that the configured folder holds the clone. |
| The online copy can’t be found | Check access. **Re-add online repository…** creates an empty online repository, and the clone's history is published separately with a Git tool. **Stop showing this project** keeps the folder. |
| Drive not connected | Reconnect the drive or mount the folder. |
| Gitbox paused this clone for safety | The clone's own config sets `core.hooksPath` outside the clone, `core.fsmonitor` to a program, or a `url.*.insteadOf` rule that sends the origin elsewhere. Open **How to fix it**, run the first command to find the setting, remove it if nobody added it on purpose, and fetch again. Global and system Git config never pause a clone. |
| Something went wrong | **Show details** when available. |

## Editing gitbox.json by hand

Gitbox reloads `gitbox.json` when its window gets focus again. When an outside edit and a Gitbox save touch the same setting, Gitbox keeps the outside edit and offers **Retry**. See [Configuration reference](config-reference.md).
