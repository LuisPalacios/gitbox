# Gitbox — architecture and design

For the product overview (what Gitbox does, who it's for, and why it exists), see the [README](../readme.md).

---

## 1. Architecture overview

Gitbox is a Go monorepo that produces one binary, the `GitboxApp` desktop app, on top of a shared library in `pkg/`:

<p align="center">
  <img src="diagrams/architecture-overview.png" alt="Architecture Overview" width="800" />
</p>

The GUI is a Wails v2 app with a Svelte frontend. The Go side lives in `cmd/gui/` and is a thin layer of Wails bindings, locking and events. Application-level operations (account lifecycle, credential switching, clone planning, discovery) live in `pkg/ops`. Everything below that (config, credentials, providers, git, status, mirrors) lives in the other `pkg/` packages. The GUI supports GCM, SSH and Token credentials.

The app needs no companion binary. It shells out only to tools already on the system: `git`, Git Credential Manager, `ssh` / `ssh-keygen` / `ssh-add`, `wsl` on Windows, and the user's terminals and editors.

The v1 CLI and its embedded TUI were removed in v2. They live on in the v1 maintenance line on the `release/v1` branch.

### Scope and positioning

Gitbox manages identities, credentials and clones across accounts and providers. Each clone carries its identity and credential configuration in its own `.git/config`. Discovery only adds repositories to the inventory, root changes keep existing clones pinned, and fleet status shows what Gitbox observed and what needs attention.

Gitbox handles clone setup, status and fast-forward updates. Use a terminal or editor to stage changes, commit, push a branch, rebase, merge or resolve conflicts. Use the browser to open the repository on its provider and work with pull requests. Those tools give you control over changes to code and history.

Keep new features focused on managing accounts and clones. Hand repository transfers to the provider and cleanup of branches with a missing upstream or squash-equivalent changes to the Git client. Mirror setup uses provider APIs and replication runs on provider servers.

## 2. Core concepts

### Accounts, sources, and repos

<p align="center">
  <img src="diagrams/config-model.png" alt="Config Model" width="800" />
</p>

Accounts and sources are separate because one account can have several sources (for example, different GitHub orgs under the same login). Sources group repos logically. Repos use `org/repo` naming, and the org part becomes the folder structure.

### Credential model

[credentials.md](credentials.md) covers user-facing setup. This section covers the design.

Each credential type is **self-sufficient** for the account. Per-repo credential isolation gives every clone a self-contained `.git/config`: an empty `credential.helper =` line cancels inherited (global and system) helpers, then the type-specific helper is set. Clones don't depend on `~/.gitconfig`.

**Design decisions:**

- **Token** stores the PAT in one gitbox credential file per account, `~/.config/gitbox/credentials/<key>` (git-credential-store format; mode `0600` on Unix, ACL-controlled access on Windows). Gitbox reads it for API calls, and every clone of the account points `credential.helper = store --file <path>` at it for git.
- **GCM** uses `helper = manager` with per-host `username` and `provider` scoped per repo, plus `credential.credentialStore`. GCM keeps its secrets in the OS credential store.
- **SSH** only cancels helpers (auth goes through `~/.ssh/config`). Discovery needs an optional PAT, kept in the same credential file as a token account's.

**Credential lifecycle.** Gitbox verifies the replacement before saving a credential-type change, reconfigures clones, and then retires unused artifacts. Account renames preserve clone paths and stage managed credential copies before changing references. The saved account records enough information to retry interrupted repair and cleanup.

### Config as local database

The JSON config file (`~/.config/gitbox/gitbox.json`) is the **desired state**: a local database of the accounts, sources and repos that should exist, and of the clone roots they live in.

**Discovery** is a northbound query. It asks the provider API which repos exist and lets the user add them to the config. Discovery only adds, on demand, and never removes repos.

**Reconcile** is its counterpart on disk: Gitbox reads back which clones exist under the clone roots. The config stays the record of intent (accounts, roots, mirrors, overrides, repos wanted but not cloned yet), and `pkg/reconcile` keeps the inventory in step. It adopts the clones it recognises in place, re-links moved ones, and leaves the rest for the user. It preserves working-tree files and keeps repos whose clones are missing.

### Folder structure

Repos are cloned into a 3-level hierarchy under a clone root. `global.roots` lists the roots, the default first. Each source clones into one of them (`source.root`, empty for the default), and a single repo can live in another (`repo.root`):

```text
~/00.git/                          <- a root in global.roots
  github-personal/                 <- source key (1st level)
    MyOrg/                         <- org from "MyOrg/project-a" (2nd level)
      project-a/                   <- repo name (3rd level)
      project-b/
    other-org/
      tools/                       <- cross-org repo, same credentials
  forgejo-work/
    infra/
      homelab-ops/
    infra-prod/                    <- id_folder override
      homelab/
```

Each level can be overridden:

- **1st level**: `source.folder` overrides the source key.
- **2nd level**: `repo.id_folder` overrides the org part.
- **3rd level**: `repo.clone_folder` overrides the repo name. An absolute value (`/` or `~`) replaces the entire path, and so does one starting with `../`, resolved against the root.

Changing a source's root or the default root pins the root every existing clone already resolves through, so no clone path moves. Clones outside this tree (nested clones inside a multi-repo container, clones found away from the standard layout) always carry an absolute `clone_folder`, so Gitbox never moves them.

I use `pkg/pathkey` to compare resolved clone paths according to the filesystem containing each directory. Windows folds case, macOS queries the volume and Linux checks the directory. A missing child inherits the rule of its nearest existing parent. Gitbox stores the original spelling, refuses an inaccessible destination or a collision before placement, adoption or relinking, and reports existing collisions in the log and **Needs attention**.

---

## 3. Component design

### cmd/gui — Wails bindings

`cmd/gui/app.go` exposes the methods the Svelte frontend calls through auto-generated TypeScript bindings. Bound methods take the config lock for shared state, call `pkg/ops` or another `pkg/` package for the work, save changes, and emit Wails events for progress. Neighbouring files hold GUI-only concerns: terminal profiles (`profiles.go`), multi-repo containers and their workspace files (`containers.go`), clone roots (`roots.go`), disk reconcile (`reconcile.go`), PR badges (`pr.go`), autostart, and per-OS process lifecycle. Every `exec.Command` in `cmd/gui/` goes through `git.HideWindow`, so no console window flashes on Windows.

The Svelte renderer calls the generated bindings through `frontend/src/lib/bridge.ts` and the link helpers in `frontend/src/lib/external.ts`. The [binding inventory](../cmd/gui/testdata/bound_methods.txt) lists each exposed method and its purpose by area. Wails receives the lifecycle callbacks directly through its options in `main.go`. Internal helpers use unexported methods. Each session has its own bridge, `bridgeFor(session)`: the process's default session calls the generated bindings, and any other session runs its REMOTE and MIXED methods through `SessionCall`, so a call stays on its session when the window shows another one before it ends. `bridge` reads the active session when a call is issued.

`TestBoundSurface` compares the inventory with the exported `*App` methods and both generated binding files. When I change the renderer API, I update the inventory and regenerate the bindings with `wails build` in `cmd/gui/`.

`main.go` handles three flags before Wails starts: `--version` prints the build version and exits, `--list-server-targets` prints the `gitbox-server` binaries the build carries and checks them (see [developer-guide.md](developer-guide.md#embedding-gitbox-server)), and `--test-mode` routes the config through a temp directory built from the `test-gitbox.json` fixture (see [testing.md](testing.md)). Remote mode is always on (#336): the retired `--experimental-remote` flag is ignored, and `global.experimental_remote` is read and dropped on the next save.

#### Backend seam

The `App` struct does two jobs, and `cmd/gui` keeps them apart so that remote mode can run the first one on another host:

- **The work** (config, git, credentials, providers) sits behind the `Backend` interface in `backend.go`. Each bound method that does work calls `a.be()`, which resolves the backend of the session the window shows through the window's `SessionManager` (`session_manager.go`), under its lock. The manager holds the process's sessions keyed by session id, `local` or `remote:<alias>`, and still opens one, from the launch flags: the local session with no flag, the session of `<alias>` with `--remote <alias>`. Each session emits through its own event stream; the default session, the one the process was launched for, shares the window's stream and leaves its events untagged. A binding whose behaviour depends on where its session runs asks the session's capabilities (`session_capabilities.go`), never the kind of window process: a local session offers the file manager, the local editor, the folder picker, Git Credential Manager, autostart, recipes, diagnostics, every call and the update check; a remote session offers only the editors, terminals and AI harnesses it opens over SSH. The session of a call also formats its error: a remote session's carries its code and catalog hint, a local session's its plain message. The REMOTE and MIXED bindings keep their bodies on a per-session API (`sessionAPI`, `session_api.go`), whose `be()`, client preferences and per-session preference key resolve to one session. Each binding on `App` forwards to the API of the default session, the one the process was launched for, so today's calls keep their behaviour. The dispatcher (`session_dispatch.go`) addresses any open session by id: `SessionCall(session, method, args)` runs one REMOTE or MIXED body on that session's API, decodes the arguments with `rpc.Func` as `gitbox-server` does, and gives the call the session's lifetime context, so a call keeps its session when the window switches to another one while it runs. Its error carries the session, and the one `ErrorFormatter` formats it for that session's kind. `ListSessions` reports each session's id, kind, alias, connection state and capabilities. `OpenSession` opens a configured remote as its owner and shows it, `CloseSession` ends a session and its lifetime but never the default one, `SetViewMode` saves tabs, pill or windows in `global.session_view` and tells the window with `session:view` when the view on screen changes (#390), and `GetViewMode` reports `{mode, saved}`, the view the window shows and the saved one (#391). `RunTask` and `RemoteInfo` are LOCAL bindings whose answer is a session's: their `App` bindings answer for the default session, and `SessionCall` runs them on any open one (`sessionWindowMethods`). `OpenSession` opens a session beside the default one only in the main window, which shows its sessions as tabs by default (#389) and reports it through `MultiSessionEnabled`; a remote window, the Remote hosts window and the terminals manager keep their one session. The view is a process model (#391): `main.go` reads `global.session_view` before the window opens (`loadViewMode`), and the process keeps the view it started in. Tabs and pill hold every session in the main window and switch at once. In separate windows the main window keeps only the local session, so `MultiSessionEnabled` is false and a change to or from separate windows applies at the next launch. Every window stores its geometry under its default session, never the tab it shows, so the main window finds its size in every view. In the main window, `CloseSession` closes the session's tab instead: the session, its connection and its owner lock stay alive for 10 minutes, as long as `ControlPersist=600` keeps the SSH master, then it closes for good, unless `OpenSession` reopens it first. A window holds at most 8 sessions, closed tabs still alive included: at the cap an open closes the oldest closed tab for good, and with none it fails with `session.limit`, whose catalog entry the window shows in English or Spanish. `localBackend` runs the body on the session (`localSession`, `local_session.go`) as an unexported `<name>Local` method. `localBackend` owns no state. `Init` and `Close` are the backend half of the Wails lifecycle hooks; on the local backend they are the session's `startSession` and `closeSession`, which one process can run again and again: a start after a close waits for every worker of the closed run, then opens a new run with a fresh context, where the host can schedule its checks again. Scheduled checks live in two registries. The session's registry holds tool detection and the fleet checks (fetch all, mirror status, PR refresh) on the session's own `periodic_sync` interval, and its checks end with the session's run. The window's shell registry holds the update check, which a session's close and restart never touch. A remote session's registry drives the fleet checks of its host, unless the host's daemon runs them, and a remote window's shell holds no check. Only the window's shutdown keeps its checks from ever starting again. The session reaches its process only through the `shell` interface: the window's `App` implements it, and `gitbox-server` hosts its session on a `headlessShell` (`session_headless.go`), with no `App`, updater, terminals window or window geometry.
- **The window** (geometry, dialogs, the updater, autostart, launching local apps) is the local shell. Those methods never go through `Backend`. The ones that call the Wails runtime live in `shell.go`.

Every event goes through one `EventSink` (`events.go`): code calls `a.sink().Emit("name", …)` with a literal name, `startup` installs the Wails sink, and an `App` without a sink drops events.

Each event carries the session that produced it (`EventMetadata.Session`). An empty session is the process's default session, the one it was launched for, and it stays off the wire. Any other session is `local` or `remote:<alias>`. The remote relay stamps its own session on every event it relays and never passes on the host's. The frontend keeps one Wails subscription per event name and hands each event only to the router of its session (`createSessionSubscriptions` in `lib/events.ts`). Each `SessionController` builds its own router over its session's subscription, with its own watermark, config revision and startup queue, so a snapshot or a reset in one session never moves another's. `events` in `lib/bridge.ts` only subscribes: it follows the window's active session for the components that listen through it.

`classification.go` records each renderer binding, backend-only operation and event as LOCAL, REMOTE or MIXED, with the owning phase and whether it changes state on the host. Guard tests check coverage and agreement with `Backend`. The server serves the RPC methods listed in `server.go`.

#### Client preferences

Part of `global` describes the machine that shows the window, not the host that has the data: `theme`, `language`, `ui_mode`, `show_pull_plan`, `window`, `collapsed.sidebar`, `editors`, the terminal lists (`terminal_apps`, `shells`, `terminal_profiles`, legacy `terminals`), `periodic_sync`, `remotes`, `remote_tint`, `local` and `session_view`. `config.ClientPrefs` (`pkg/config/prefs.go`) names exactly those keys. Every other global key is domain data, including the rest of `collapsed`, which names accounts, sources and repos.

`cmd/gui` reads and writes client keys only through `prefsStore` (`prefs.go`):

- `sharedPrefs` is local mode. The preferences are the client keys of the one in-memory config, saved to the one file. A change starts from the preferences on disk and writes the config with only its own keys changed (`savePrefs`).
- `filePrefs` keeps the preferences in the client's own `gitbox.json`, apart from the backend's config. Non-local backends use it, and so does the terminals window, which writes no domain data (`useOwnPrefsFile`). It reloads the file before each change, writes only the client keys back, and refuses to save over a file it could not load.

The LOCAL preference methods never ask the backend. The MIXED ones split their data: `GetConfig`, `GetStartupSnapshot` and `ReloadConfig` return the backend's config with the client preferences laid over it, and `SetCollapsed` sends the sidebar rail to the store and the rest to the backend. Window geometry is stored per destination: the local window uses `global.local.window`, falling back to `global.window`, and a remote window uses its own `remotes[]` entry.

Periodic sync, the pull plan, the sidebar rail and, while each session has its own window, the window geometry are per session (#385). The local session keeps its values in `global.local` and a remote session in its `remotes[]` entry; an unset value falls back to the general key. `ClientPrefs` resolves them by the session's alias (`PeriodicSyncFor`, `ShowPullPlanFor`, `SidebarCollapsedFor`, `WindowFor`), `overlayPrefs` lays the active session's values over the config the frontend reads, and the setters write only the active session's values through `UpdateSession`. `syncTaskInterval` gives each session's fleet checks that session's interval. Builds from before #385 drop the new `remotes[]` keys on save; those remotes then use the general values.

I keep periodic work in each session’s Go task registry. One timer wakes the next due tasks, each in its own goroutine. Fetch uses the session’s interval as its quick check interval; mirror status and PR refresh follow it too, but never run more often than every five minutes. Each waits for the host work to finish before starting its next period. The local session also detects installed assistants, and the window’s shell registry checks for updates. A remote session schedules its fleet checks on the connected host, where the server owns assistant detection. A remote session connected to a host's daemon keeps no fleet timer at all: it sends its interval with `SetFleetSchedule`, and the daemon runs the three checks in its own registry, with or without a window. Closing a session cancels its registry, and the window's shutdown cancels the shell's.

**State ownership.** Inside one process, `cmd/gui` is the only owner of the config: it holds `a.mu` while it reads or changes `a.cfg`, and it alone saves, through `saveConfig`. Work that runs after the lock is released (mirror status and discovery, the system check, the SSH setup) gets a copy from `snapshotLocked` and never keeps the live pointer or a map inside it. It writes its outcome back through `commitConfig`, which applies the change to the live config under the lock and saves it, and restores the config when the change or the save fails. A writer replaces a credential block (`SSH`, `CredentialGCM`) with a new value instead of writing through a pointer that a copy may share. `pkg/` never saves: `credential.FixGlobalGCMConfig` reports what it backfilled. `TestLayeringNoSaveInPkg` fails when a file under `pkg/` outside `pkg/config` calls `config.Save`.

The local window, remote windows, the Terminals Manager and host servers can all write the same `gitbox.json`. Each window fingerprints the bytes it reads. Before saving, it takes `gitbox.json.lock` and checks the current file. It merges changes confined to preferences and layout, preserving the latest window geometry, launcher profiles and folded view. A domain conflict reloads the file and reports that the pending change was not saved. Layout changes retry once on the new config. An invalid file or a file removed by another process stays untouched. Repair and restore check the file they replace. The Terminals Manager reads, edits and writes its launcher settings under the same lock. A writer waits up to two seconds for a lock and can remove one older than 30 seconds only after confirming that its owner exited.

A server uses the other half of the boundary: `config.StripClientPrefs` removes the client keys from what it sends, and `config.PreserveClientPrefs` keeps the ones on disk when it saves, so a host that also runs GitboxApp locally keeps its own theme, editors and window geometry.

`gitbox-server`, the process remote mode runs on the other host, is this same package built with `-tags gitboxserver` and `CGO_ENABLED=0`. A second binary cannot import `package main`, so a build tag is how the server reuses the backend code and its DTOs. Every file that imports Wails carries `//go:build !gitboxserver` (`main.go`, `shell.go`, `events_wails.go`), a guard test enforces it, and the health check compiles the server build for Linux, macOS and Windows on amd64 and arm64. [Server and protocol](#server-and-protocol) describes what it serves.

Startup returns config, preferences, collapse state and path-derived nesting in one detached snapshot. The frontend renders it before local status arrives and shows pending spinners until checking or fetching finishes. Cross-source children stay under their containers but keep their own source for status, actions and ownership. Editor and terminal-profile detection runs outside the config lock and merges into the current settings, so concurrent edits survive.

The local session keeps its status between launches (#360, `cmd/gui/status_snapshot.go`). `closeSession` writes the rows the window shows, with the network checks they rest on (the last fetch, the last existence check and whether the upstream is gone), to `status-snapshot.json` next to `gitbox.json`. The file is readable by its owner only and holds no error text, problem detail, URL or provider output; a row that ended in an error stays out. Only the local window gives its session a freshness window, so `gitbox-server` and the other window processes keep nothing. On the next start, `initLocal` reads the file under rule D4 of #353: a snapshot is fresh while it is younger than the local session's periodic sync interval (15 minutes when off) and was taken for the same config revision, the domain hash of the file (`FileRevision.Domain`). A fresh snapshot seeds the network checks and hands its rows to `StartupSnapshot.StatusResume` until the first status sweep completes. Whether a clone fetches is the quick check's decision alone, as on any start (#435), and every working tree, the credentials, the mirrors and the PRs are checked as on any start. A domain change in the running session drops the snapshot. The frontend paints the rows at once and marks the top bar **Refreshing…** until the startup status pass and that fetch run end; without a fresh snapshot the same mark covers the full refresh.

`cmd/gui/limits.go` bounds each kind of work: 20 seconds for the local status of one clone, 120 for a fetch or a pull, 15 for the configuration reads before them. A clone has no bound and stops when the app closes. Waiting for a turn in the fetch and credential queues can be interrupted. Closing the app cancels everything in flight, which reaches the git processes and what they started, and waits five seconds at most; no clone or pull starts after that.

`cmd/gui/refresh.go` coordinates refresh work:

- Overlapping callers share one active run of local status, Fetch all, per-clone fetch, and each account's credential check.
- Fetch and pull share eight transfer slots, with at most two per hostname by default. An account's `fetch_concurrency` sets its server's slots; accounts on one hostname share them, and the smallest explicit setting among them wins. The fetch dispatcher (`dispatch.go`) is the only enforcer of both limits. Fetches, pulls and downloads drain each host's queue independently, so a slow host leaves room for the other hosts.
- One pending local-status invalidation is kept, results computed from a config that has since changed are dropped, and closing the app cancels refresh work.
- When the account changes or a re-check is requested during a credential check, the check runs again against the current config. Offline results retry with backoff; authentication errors don't.
- A Fetch all cycle publishes local status before waiting for provider work. `fetch:alldone` follows its final status and remote checks.

`cmd/gui/planner.go` is each session's fetch planner (#435), its one queue of fetches. The periodic check, Fetch all, the startup run and network recovery all run a fetch cycle; the cycle runs the quick check of `pkg/freshness` and submits only the clones it decided to fetch, and an explicit fetch of one clone submits that clone. A remote window holds no planner: `RunFleetCheck`, `FetchAllRepos` and `FetchRepo` reach its host's `gitbox-server`, whose session runs the same planner, as a daemon does with no window connected. The planner keeps one priority queue per hostname, ordered by `freshness.Reason.Priority` with an explicit fetch above all, and drains it with at most that host's transfer limit of workers. Each job runs the one fetch path: `fetchOne`, `performFetch`, `prepareClone`, the network guard and the dispatcher. The planner only orders the work; pull, clone and mirror status stay outside it and share only the dispatcher and the network guard.

The cycle decides every host before any fetch starts, so its `fetch:allstart` opens the run: with no payload when every clone fetches, and with `partial` and the clones it fetches otherwise. Each host's clones are checked beside the others. The check reads each clone's refs locally, eight at a time, and its lightweight queries, the `ls-remote` per clone and the provider batch alike, run through a `probe.Limiter` over `onServer` and the dispatcher, keyed by hostname, so they take the same slots and see the same down servers as fetches. Each query has its own bound, `headsQueryTimeout`, 10 seconds from when it holds its slot: a server that accepts connections and never answers holds the others that long at most, and a git query that reaches the bound marks its server lost for the rest of the cycle, so its fallback fetches skip as unreachable. A server the guard already holds down skips its queries at once. A batch that reaches the bound only sends its clones to the fallback fetch, because the API host is not the git host. A clone the check proves unchanged gets its verification in the session's status network record, so its row's checked time stays current; every clone origin answered for gets its existence settled. A clone the check skips also skips `prepareClone`'s repair until its next fetch, which the maximum fetch age guarantees at least once a day. The credential sweep of the cycle runs at most every five minutes, sooner after a credential edit or when the last one found an account offline.

`cmd/gui/safepull.go` uses the same gate per physical path for fetch, repair and pull. Account changes can save during an existing transfer. The follow-up repair waits for that path, and Gitbox discards a fetch result whose account settings changed. A pull rechecks repository settings, repairs the clone and inspects the working tree and operation markers before calling `git pull --ff-only --no-autostash --prune`. Pull all takes a configuration snapshot, uses the same safety check for clones that are known to be behind and queues missing downloads after the pull phase. The frontend reads the scope and per-clone outcomes from backend events. The batch has its own operation ID. Each successful pull or download reports authoritative `status:one` for its repository using the same operation ID as that row’s completion. Other processes can still write after the final check. When Git refuses an update and the checkout now has local work, Gitbox reports the skip with the observed status.

The Pull all preview reads the latest in-memory status check that matches the configuration, including the local-work checks that decide whether a pull can run. It creates an in-memory plan ID tied to the proposed actions. On confirmation, it checks the configuration, the working tree and the destination again and reports how many planned actions were skipped since the preview. Each plan ID can be used once. The preview runs no Git commands and makes no repairs.

`cmd/gui/pr.go` keeps each App’s pull request results in memory. Overlapping refreshes share an account’s request, and at most two accounts refresh at once. Closing the app cancels the requests. Changes to an account or badge settings discard outdated results, and a failed refresh keeps the last successful data for the same account and draft setting. When a provider reports an incomplete search or a listing reaches its page limit, the PR popover labels the results as potentially incomplete.

`cmd/gui/network.go` keeps the app from working against a server it cannot reach. The moment a server stops answering, everything that uses it stops:

- `reachable` answers with one TCP connect to the host and port of the account's URL (or of the proxy the environment sets for it), bounded to 3 seconds and retried once when it is refused at once. Callers that ask about the same server share that connect, and a good answer is reused for 10 seconds.
- `onServer` runs a piece of network work under the guard: it does not start when the server is unreachable, and its context is cancelled when the server goes down. Fetch, pull and the fetch cycle use it; clone, repository discovery and the credential, upstream, PR and mirror checks ask `reachable` first.
- While work is in flight, a monitor connects every 3 seconds to each server that has some. A failed connect marks the server down and cancels that work, so a network that dies in the middle of a run stops the run within seconds.
- Work that was not attempted or was stopped reports `skipped` with the `git.offline` code and the host, and the window puts the row back as it was.
- `network:state` tells the window which servers are down. While any is, a watcher connects to each every 30 seconds; when one answers it clears it, publishes the state and starts a fetch cycle, so the work resumes by itself.

`cmd/gui/probe.go` shares and throttles the sweeps that check whether each upstream still exists:

- Credentials resolve once per account, and each upstream is probed once per sweep. A sweep that follows a quick check leaves out every repository whose existence the check settled, so an account the batch answered sends no per-repository request.
- Limits: four requests at a time, 10 seconds per request, 30 seconds per sweep (credential resolution included), and at least 60 seconds after a completed sweep before the next one.
- Errors and cancellation keep the known upstream state. Results superseded by newer fetches or credential changes are discarded.

`cmd/gui/api_token.go` is the session's one source of API tokens. The upstream probe, the PR refresh and the quick check ask it, and it keeps each account's answer, a token or the lack of one, while the account's credential revision and its credential file stay the same, for 10 minutes at most. The same file check (`sameCredentialFile`) also discards a PR result when the credential file changed during its request.

#### Error boundary

An error text that reaches the window, an event or the config file can never hold a secret. Two layers guarantee it.

**At the source.** `pkg/git` and `pkg/provider` build their errors only from allowlisted parts:

- Every git command fails with a `*git.GitError`: the subcommand (`Op`), a `Code` (`auth_failed`, `not_fast_forward`, `no_upstream`, `offline`, `timeout`, `cancelled`, `not_a_repo`, `lock_held`, `repo_not_found`, `unknown`), a `Hint` and the exit status. Its text is `git <op>: <code> (exit N)`. The arguments, what git printed and the remote URL never enter it.
- Every provider API request fails with a `*provider.ProviderError`: the HTTP `Status`, a `Class` (`unauthorized`, `scope_denied`, `forbidden`, `rate_limited`, `not_found`, `server_error`, `offline`, `timeout`, `unknown`) and a text made of the method, the host and the status. The path, the query, the headers and the response body never enter it.
- What git printed (4 KiB at most) and the start of the response body stay in unexported fields that only the classifiers of the same package read: `git.IsUpstreamGoneError`, `git.IsRefusedFast`, `provider.IsAlreadyExists`. Code that needs to know why something failed asks the type (`errors.As`, `provider.IsNotFound`, `provider.IsUnauthorized`, `provider.IsForbiddenError`) and never reads the message.
- `git.ParseRemoteURL` reports the host and the shape problem, never the URL.

**At the boundary.** `toUserError` in `cmd/gui/errors.go` turns any error into a `usererr.UserError{Code, Hint, Detail}`. The type lives in `pkg/usererr` so that remote mode can carry it over the wire. `Code` and `Hint` come from the typed error. `Detail` is the error text after a scrub that removes credentials in URLs, authorization headers, long bearer or token values and the token formats of the supported providers, drops control characters and caps the text at 300 runes. Every `Error` and `Message` field of a DTO and every `"error"` event payload takes `userMsg(err)` or `userText(…)`; a guard test fails when a binding calls `.Error()` on its own.

`Hint` is a catalog key, not prose: `error.git.<code>` or `error.provider.<class>`, each with an English and a Spanish entry in `i18n.ts`. The fields that carry errors are still strings, so the frontend shows `Detail` today.

The frontend never parses that text. Where it needs to know what happened, the backend says so as data: a failed `fetch:done` carries `code`, `host` (the server git could not reach, a bare host name taken from `GitError.Host`) and `refusedFast` next to `error`. The Fetch all result card groups unreachable servers by those fields and explains a classified failure with the catalog entry for its code.

#### Browser funnel and untrusted data

A link can come from a gitbox-server on another host, a provider API or the config, so the window treats every link, name and path as untrusted.

- **One way to the browser.** `OpenExternal(url, confirmed)` in `cmd/gui/external.go` is the only code that opens a link. It parses the URL and opens it only when the scheme is `https`, or `http` with `confirmed` set; the host is not empty; there is no user information, no control character or space, and at most 2,048 bytes. An unconfirmed `http` link returns `url.needs_confirmation`, which the bound methods `OpenInBrowser`, `OpenAccountInBrowser` and `OpenRepoInBrowser` turn into `ExternalOpenDTO{needsConfirm, url}`; the frontend shows the full address in `ExternalConfirm.svelte` and calls again with `confirmed` only when I accept. Anything else fails with `url.rejected`, and the log records only the scheme. Wails' `BrowserOpenURL` checks with a denylist that lets `vscode:` and `ms-settings:` through, so the frontend never calls it: `lib/external.ts` is its only path, and the `funnel` check of `health.sh` fails on any other use. The backend halves of the two MIXED methods only resolve the link, so a host never opens a browser.
- **Text, not markup.** Server and config strings render as Svelte text. `{@html}` is allowed only for compile-time markup listed by file and text in `health.sh`.
- **Opaque paths.** In a remote window a path names a folder on the host: the client never joins or resolves it, and opens it only through `pkg/remote` (#243). `cmd/gui/remote_launch.go` checks it (absolute for the host, no NUL, CR or LF, at most 4,096 bytes), quotes it for the host's login shell, and builds each local layer: `code --remote ssh-remote+<alias> <folder>` as separate arguments, or a terminal that runs `ssh -t -- <alias> <command>`, through the profile's app on macOS and Linux and `remote.StartConsole` (`CreateProcess` with a new console, no `cmd.exe`) on Windows. The alias is the window's, from the local `remotes` list. AI harnesses must pass the catalog allowlist (`harness.RemoteCommand`). `OpenInExplorer`, `OpenAccountFolder` and `OpenFileInEditor` refuse with `not_available_remote`; every launch leaves through one hook, `remoteSpawn`.
- **Closed shapes.** Results decode into their Go types, and each relayed event decodes into the shape this build emits, so an unknown event, an unknown field or a wrong type is dropped with a log line.
- **Bounded lists.** A remote window takes at most 10,000 repositories and 1,000 accounts. A longer list is cut, logged, and marked as `truncated` in `remote:state`.
- **Errors in my language.** The window's Wails `ErrorFormatter` hands each failed call to its session, and a remote session formats it with `windowError`: the call crosses as JSON text with the scrubbed message, its code and its catalog hint, because the Wails runtime keeps only text. The bridge decodes it into a `WindowError` whose message is the translated hint. While the window is disconnected it starts no background call, a `remote.not_connected` failure raises no other banner, and a new connection clears what the disconnection left.

### Server and protocol

`gitbox-server` runs the backend on another host and serves it on its stdin and stdout, so anything that carries two byte streams can connect a window to it. Remote mode carries them over SSH, through the bootstrap described in [SSH bootstrap](#ssh-bootstrap). Only a remote session selects `RemoteBackend`, in a remote window, `GitboxApp --remote <alias>`, or in a host's tab of the main window; the local session stays on the local backend.

**Commands.** `gitbox-server serve --stdio [--client-id <id>]` serves one client until its input ends. `gitbox-server proxy --client-id <id>` relays its stdin and stdout to the daemon of its build, and `gitbox-server run [--idle <duration>]` is that daemon (see Daemon and proxy below). `gitbox-server --version` prints `<version> <commit>`. `gitbox-server --doctor` prints a JSON report about the host: OS, architecture, home, config path, whether the config folder accepts new files and lets them run, the git version, the credential folder audit, the clone roots and the daemon's state. Stdout carries the protocol and nothing else; text for a person goes to stderr. The exit code is 0 for a clean end, 1 for a failure, 2 for wrong usage and 3 for a client of another build.

**Framing.** `pkg/rpc` sends each message as a JSON-RPC 2.0 object behind the LSP base-protocol header: `Content-Length: N`, a blank line and N bytes. A frame holds at most 16 MiB and its headers 1 KiB. A malformed header closes the connection; neither side tries to find the next frame.

**Handshake.** The server writes four magic bytes (`00 FE 67 62`) and a greeting with its version, commit, OS, architecture and process id. A login shell may print a banner first, so the client discards everything before the magic, up to 1 MiB, and fails with `banner_overflow` past that. The client answers with its own version and commit. Unless both match exactly, the server refuses with `version_mismatch` and exits.

**Requests.** The server answers a closed list of methods, `servedMethods` in `cmd/gui/server.go`; any other name fails as `unsupported`, which `RemoteBackend` reports as `not_implemented_remote`. Today the list holds every read of remote mode P4: the 39 REMOTE reads of the classification and the read halves of the MIXED methods `GetConfig`, `GetStartupSnapshot`, `ReloadConfig`, `GetCollapsed`, `GetOS`, `OpenAccountInBrowser` and `OpenRepoInBrowser`. P6 adds `AccountFolder`, the host half of the account launchers (a Backend method with no binding, in `backendOnlyClass`), and the AI harness detection, `SyncAIHarnesses` and `RefreshAIHarnesses`, which is idempotent and not a mutation. P5 adds the config mutations (#294) and the repository mutations (#295), and P5b the token credentials (#242): `CredentialStoreToken`, `ChangeCredentialType` and `CredentialDelete`, with `CredentialSetupGCM` served only to refuse it with `gcm_unsupported_remote`, as is a change to GCM. P7 adds the SSH keys (#244): `CredentialSetupSSH`, `CredentialRegenerateSSH` and the read `CredentialSSHAgentReport`. With them every mutation of the Backend is served; the client still refuses a mutation outside the list before it leaves (`read_only`), for the next one. It grew one phase at a time, each method with the checks its parameters need, and a test fails when a method that changes state on the host enters the list before that. Parameters are positional and batches are refused.

**Cancellation and shutdown.** `$/cancelRequest` answers the cancelled request at once and drops its late result. `Backend` methods take no context, so the work itself stops when the connection ends: the end of the server's input is its only shutdown signal. It cancels everything in flight, which reaches the git processes and what they started, waits five seconds at most and exits. A session through the daemon is the exception: its work outlives the connection.

**Heartbeat and repeats.** The client sends `$/ping` every 10 seconds and declares the link dead after three misses; its pending calls fail as `disconnected`. A request can carry `meta.requestId`: the server remembers the last 256 mutations of the session, keyed by method and id (the daemon keeps them across sessions, keyed by the client id as well, for 10 minutes after they finish), and answers a repeat with the stored result instead of running it again (`rpc.Server.Remember` limits this to the methods classified as mutating). A failed attempt whose request was cancelled is not kept, so a repeat runs again; a success that finished despite a late cancel is. `RemoteBackend` sends an id with every method classified as mutating. Across sessions, idempotence comes from the domain: the config CRUD methods fail with errors that unwrap to `config.ErrExists` or `config.ErrNotFound`, which reach the window as `config.exists` and `config.not_found`, and `mutationIdempotence` in `cmd/gui/server.go` says for each served mutation what a duplicate does.

**Daemon and proxy.** Since #247 a remote window's session goes through the host's daemon. The start script runs `gitbox-server proxy`, which reaches `<root>/<build>/state/rpc.sock`, starts `gitbox-server run` detached (`setsid`) from the same verified file when no daemon answers, sends one line with its client id and whether it started the daemon, and relays the session. The daemon holds `state/daemon.lock` (`flock`) and `daemon.pid`, listens on the 0600 socket in the 0700 state folder, refuses a peer of another uid (`SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS), and opens no TCP port. Both entry points change into the state folder once, before anything else runs, because the full socket path can pass the 104 or 108 bytes a socket name allows; library code takes socket paths and never changes the working folder. The daemon keeps one `App` and one persistent `rpc.Server` (`rpc.Persistent`) for its life: requests run under the daemon's context, so the end of a connection cancels none of them, and remembered results are shared by the connections. Every event carries a sequence number; the events that end an operation go into a ring of 1,000, mirrored to `state/events.log` (0600) exactly as they went on the wire. A reconnecting client sends `$/resume` with the daemon instance and the last number it saw and gets the missed events before any live one, or a gap. A connection that cannot keep up with its events is closed instead of stalling the others. The daemon runs the fleet checks at the interval the last window set, and ends after 24 hours with no client and nothing running, or on SIGTERM. When the daemon cannot be used (an unsafe state folder, a failed start, a socket that does not answer, an unsupported system), the proxy serves the session in its own process as `serve --stdio` does, names the reason in the handshake (`Hello.Fallback`) and the server log, and leaves it in `<build>/daemon.fallback` for `--doctor`.

**Events.** Each backend event crosses as an `event` notification with its name and payload. `*:progress` events collapse to one per operation every 100 ms, keeping the latest. The output queue holds 1024 messages; when it fills, the server drops progress, never a `*:done` event or a response.

**Errors and trust.** A failure crosses as a `UserError` built by the same `toUserError` boundary the window uses, so no git output, URL or token reaches the wire. The client still treats the server as untrusted: results decode into the method's own types, error text goes through the scrub again, a code or a hint is kept only when it looks like an identifier, and an event is dropped unless the relay table of `RemoteBackend` lists it: the P4 and P5 events and P6's `harnesses:updated`, each decoded into its payload shape. A server can therefore never send a LOCAL event such as `remote:state` or `update:quit`, nor an event of a later phase.

**Secrets.** `CredentialStoreToken` is the one method whose parameters carry a secret, the token. `rpc.SecretParams` marks its position on both ends: the server withholds the panic value of such a request and removes the token from its answer, and the client removes it from whatever the server answers. Neither end logs request parameters, and `SecretParams.Redact` is the form a future trace must log. The token travels once, from the window to the host's credential file. `TestTokenCanary` follows a random one through every credential and repository flow, in process and over SSH, and finds it only in that request and that file. An SSH key needs no marker, because no parameter carries it: the host makes the key pair and keeps the private key, and only the public key and SHA-256 fingerprints come back. `TestPrivateKeyNeverOnWire`, in process and over SSH, taps both directions of the wire and both logs through a setup, a verify, an agent report and a regenerate, and finds no line of either private key.

**Served mutations.** Since P5 the server serves the config mutations (#294) and the repository mutations (#295), and each save goes through the cross-process guard (`config.SaveIfUnchanged`). The token credentials (#242) and the SSH keys (#244) follow. The background workers start as on a desktop, the harness watcher saves what it detects, and fetch and pull repair each clone's `.git/config` first. Against an sshd container, `TestReadsLeaveTheDomainUntouched` checks the reads, `TestMutationsOverSSH` every served mutation, `TestCutSSHMidSave` a dropped connection during a save, `TestConfigChangedConflictOverSSH` two servers saving the same file, `TestCutSSHMidClone` a dropped connection during a clone in a session without the daemon, and `TestLatency300ms` a slow link. Through the daemon, `daemon_integration_test.go` checks a killed `ssh` during a fetch-all, a resumed clone, the sync while no client is connected, the stop of old and uninstalled daemons, the socket's permissions, the heartbeat on a dead link and two clients saving through one daemon.

**Long work.** On a desktop, clone, pull and mirror setup start in the background and return at once. On the server they run inside their request instead (`requestBoundHandlers` in `cmd/gui/server.go`), under a context that ends with the request or with the app, so `$/cancelRequest` and the end of the connection cancel the work (on the daemon, only `$/cancelRequest` and the end of the daemon do), and the runner's tree kill stops its git processes. Each answers once its `*:done` event is queued, which goes out before the answer. A clone git was asked to stop removes its own folder, and one killed outright is reported by `Reconcile` as incomplete (`git.IsIncompleteClone`), never removed.

**Client side.** `RemoteBackend` in `cmd/gui/backend_remote.go` implements `Backend` with one line per method, each calling the server method of the same name. A call may take as long as the work it asks for (`cmd/gui/limits.go`) plus five seconds. A method with no error to return answers its zero value and keeps the failure in `LastError`. `StartupSnapshot.AppVersion` carries the client's own version; `StartupSnapshot.ServerVersion` carries the server's, taken from the handshake, and is empty in a local window. `GetOS` and `StartupSnapshot.OS` are the client's system, and `StartupSnapshot.ServerOS` the host's, kept only when it looks like an identifier; both are `runtime.GOOS` in a local window. Before the connection is up and after it ends, every method fails with `not_connected`. A remote window's backend refuses, before the wire and with `read_only`, a method classified as mutating that the server does not serve yet (`refuseUnserved`), and `SetCollapsed` keeps the host's half in the window. The frontend dims the same calls: each `use:ro` names the bridge calls its control ends in. The four long methods return at once on this side too (`goLong`): the call waits in the background, and when it fails before the server's `*:done` arrived, the backend hands the window a `*:done` of its own with the error, through the same relay. Through a daemon, a long call whose link dropped waits for the next connection and asks again with its first request id, so the daemon answers with the first attempt's outcome; it fails only when the reconnects give up or the window closes. After a dead link the session makes up to three attempts (`remote.DefaultReconnect`, after 2, 5 and 10 seconds), each checked for the same build as a first connect, and resumes from the last event it received. Closing the window and Disconnect send no cancellation. Events from a connection the backend replaced or detached are dropped. After each reconnect the frontend reconciles and waits for a status refresh before it enables actions again.

### SSH bootstrap

`pkg/remote` starts a matching `gitbox-server` on a host and returns its stdin and stdout as one connection. It runs only the system `ssh`, with `-T -o BatchMode=yes -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -o ConnectTimeout=10 -e none <alias>`, and never passes `StrictHostKeyChecking`, `UserKnownHostsFile` or `-F`: the user's configuration and `known_hosts` decide. `TestNoConfigOverrideInProduction` holds that line. On macOS and Linux clients it reuses a control master of the user's, or keeps its own for 10 minutes under the gitbox config folder, so a reconnect in that time needs no new signature. When the first `ssh` of an operation (a connection, an uninstall, a reinstall or a doctor run) has not logged in after 3 seconds, `OnSlowLogin` reports it, with 1Password named when the alias's `IdentityAgent`, or `SSH_AUTH_SOCK`, is its socket; the window then says where the agent's approval request shows. A login still waiting after 75 seconds is stopped with `ssh_login` (#336). A cancel or that limit kills `ssh` and, off Windows, also closes the read end of its stdout, so a descendant that holds the pipe, such as a `ProxyCommand`, cannot keep the operation waiting. Every process start hides its console on Windows.

**Remote commands.** Each one is a POSIX script sent as `sh -c '<script>' gbx <args>`, every argument single-quoted, so a fish or csh login shell hands it to `sh` unchanged. The scripts are one line and contain no `!` and no double backslash. A command whose output the client parses prints `\0GBX\0` first, and the client discards everything before it, up to 1 MiB (`banner_overflow` past that). A noisy `.bashrc` therefore cannot corrupt a hash.

**One connect.** A probe returns `uname -s`, `uname -m`, the shell, the home and the first line of `ldd --version`. Linux on amd64 or arm64 and macOS on arm64 continue; an Intel Mac stops with `unsupported_intel_mac`, and Windows through Git Bash or Cygwin, a Windows shell that answers "is not recognized", and anything else stop with `unsupported_os` or `unsupported_arch`. Then one command verifies and starts the server: it hashes `<root>/<build>/gitbox-server` with the first of `sha256sum`, `shasum -a 256` and `openssl dgst -sha256`, prints the hash after the marker, and runs `proxy --client-id <id>` (`serve --stdio --client-id <id>` when `remote.Options.Daemon` is off) only when the hash equals the pin the client passed. The client compares the hash too before it starts the handshake of [Server and protocol](#server-and-protocol). An installed server costs two SSH commands per connection.

**Install.** When the start reports the server missing, the client takes the binary and its pin from `serverbin`, checks `df -Pk` for twice its size (`disk_full`), streams it into `<root>/<build>/.gitbox-server.<random>.tmp` with `umask 077`, and runs one more script. That script checks the hash first and deletes the file on a mismatch, so a file with the wrong hash never runs; then it runs the file once with `--version`, where exit 126 or "Permission denied" means a `noexec` mount; then it renames the file into place with `mv -f`, which is atomic, so concurrent installs converge. A final file with the wrong hash, or one the hash tool cannot read, is never replaced silently: it fails the start with `hash_mismatch`, and Reinstall deletes only that build folder. Only a final file that does not exist leads to an install.

**The server root.** `server_dir` of the remote, or `~/.gitbox-server`. `<build>` is `<version>-<commit>-<pin8>`. Folders are 0700 and nothing goes to `/tmp`. A root that is the home or the filesystem root is refused on both sides (`server_dir_unsafe`).

**Markers and garbage collection.** The installed server finds its root and build from its own path. The proxy, or the server of a session without the daemon, writes `in-use.<client id>` with `{pid, clientId, startedAt}` in its build folder, refreshes its mtime every 60 seconds and deletes only its own marker when it stops. Right after it starts, the server collects garbage under a `mkdir` lock, `.gc.lock` with an owner file, which works on NFS where `flock` does not; a lock older than 5 minutes is broken and logged. It deletes every other build folder with no marker refreshed in the last 10 minutes and no upload younger than an hour, after it stops that build's daemon (SIGTERM, then SIGKILL, to the pid of the lock's holder only; a build whose daemon does not stop stays), upload files older than an hour, and the logs of builds that are gone. The collection runs in the server rather than in the client, so it costs no extra SSH command and is plain Go that unit tests cover. Collection and uninstall only touch names that gitbox gives: build folders that match the build pattern, the build logs in `logs/`, `.gc.lock/` and upload files. Uninstall and Reinstall first stop the daemon of each build they delete, signalling the pid in `daemon.pid` only when that process is a `gitbox-server`. Uninstall removes those, then `logs/` and the root only if they are empty, so a file the user put there survives.

**Logs.** The client keeps a ring of 2,000 lines: each step with its exit code and duration, the banner size, the install decisions and hashes, and the stderr of `ssh` and the server. `cmd/gui` scrubs each line with `userText` before it emits `remote:log` or returns the log. The server also writes `<root>/logs/<build>.log`, rotated at 1 MiB with three older files.

**The remote window.** `GitboxApp --remote <alias>` is its own process with the single-instance lock `com.luispalacios.gitbox.remote.<alias>`, and it gets no `--parent-pid`, so it outlives the main window. `startup` loads only the client preferences through `filePrefs` and does no network work. Before the window starts, it takes its session's owner lock, and it hands the launch to another process that owns the session (#388, below). `domReady` shows the window and connects in the background, emitting `remote:state` (`connecting`, `installing`, `connected`, `failed`, `disconnected`, with the code and catalog hint of a failure, and while connecting again after a dead link the attempt and the number of attempts) and `remote:log`. The frontend asks `GetWindowMode`, which answers `remote`, and shows the connected view until the first `connected` state. Then it loads the host's data into the full window with `remoteReadOnly` set: the session's capabilities, read from `ListSessions`, decide what it refuses; `use:ro` disables the controls that would change the host, the session's bridge refuses those calls as a backstop (`lib/readonly.ts`), and the window does not reconcile on focus, but it asks the host to re-probe its harnesses. The editor, terminal and AI harness launchers stay on: the top bar sets `remoteHost` from the remote state, and `use:remoteOff` dims only what a remote window cannot open (`lib/remotehost.ts`). Each reconnect loads everything again; after a disconnect the last state stays, dimmed, under a reconnect banner. The new methods (`RemoteInfo`, `RemoteLog`, `RemoteDisconnect`, `RemoteReconnect`, `RemoteReinstall`, `RemoteUninstall`, `RemoteRunDoctor`, `ListRemotes`, `AddRemote`, `RemoveRemote`, `ConnectRemote`) and both events are LOCAL. `--prefs-file` hands a test-mode window's remotes to the window it starts, and is refused outside test mode.

**The host switcher and the Remote hosts window (#330).** The top bar of every window shows `HostSwitcher.svelte`, which takes the place of the remote badge. It lists this computer and the remotes from `ListRemotes`, which reads the client preferences from the file on every call, so a remote that another window added shows at once. Each remote window holds an exclusive lock on `windows/remote-<alias>.lock` next to the client's `gitbox.json` while it runs and writes its connection state, and what a slow login waits for (`agent` or `1password`), to `remote-<alias>.json` from the state funnel (`pkg/config` window presence). A reader counts a remote as open only while the lock is held, so a crashed window never counts. The lock is the owner lock of the session (#377): the local window holds `windows/local.lock` the same way, the state file records the owner's PID and single-instance lock id, opening a session whose lock another holder keeps fails with an "owned elsewhere" result, and taking a lock retries for a moment, because a reader probes it by taking it for an instant. A reader that finds the lock held retries reading the state for a moment too, since the holder replaces it with a rename that a read on Windows can meet, so a hand-off never misses the owner. When it connects, a remote window saves the system, architecture and server version the host reported, and the time, in its `remotes[]` entry. `GitboxApp --remotes-window` runs the Remote hosts window: its own process with the single-instance lock `com.luispalacios.gitbox.remotes`, no `--parent-pid`, and its own preferences store, like the terminals window. Closing it hides it; while it shows, its view calls `ListRemotes` every minute, and every second after **Connect** or while a host connects, and ten minutes without a call end the process. `ListSSHHosts` reads `~/.ssh/config` and the files it includes through `remote.ConfigHosts`, one entry per `Host` line with its first name as the alias, and never writes it. `ShowRemoteLog` reaches the process that owns the session with `--show-log` (#388, below); that process emits `remote:show-log` and opens its log. `ShowLocalWindow` starts a plain launch, which reaches the local window's lock. An uninstall counts no session of this process as another client of the host, since two aliases can reach the same machine. During an uninstall, `RemoteUninstall` emits `remote:waiting` (`{alias, waiting}`) when the login waits for the SSH agent, and the window shows it next to the host. These methods and both events are LOCAL.

**Hand-off between processes (#388).** A session is open in one window process at a time, and a request for a session that another process owns goes to that owner instead of opening a second connection to the host. The owner's single-instance lock id, which its presence records, maps back to the launch arguments that reach it (`ownerArgs`, `handoff.go`): a plain launch for the main window, or `--remote <alias>` for a remote window. The request adds `--open-session <id>`, and `--show-log` to show the session's connection log. `ConnectRemote`, which the host switcher and the Remote hosts window both call, opens the session in its own process when that process holds it, closed tab included, or is the main window, which opens it as a tab. Otherwise it goes to the owner; to the main window when nobody owns the host and the main window's presence says it opens other sessions (`PresenceOwner.MultiSession`, which a main window of a build without tabs does not record); and otherwise to a window of its own, as before. `ShowRemoteLog` reaches the owner the same way. A `--remote <alias>` launch takes its owner lock before its window starts. When another lock owns the session, it starts that owner's request and exits, with no window and no connection; when the owner is a window of the same alias, `wails.Run` reaches it through the single-instance lock, as before. A remote window whose claim still fails in `domReady` hands the session off and quits, or stays disconnected. The main window reads the request in `OnSecondInstanceLaunch`, and in `domReady` for its own launch. `focusSession` opens the session as its owner, or reopens its closed tab, makes it the active session and emits `session:focus` (`SessionDTO`) on the window's stream; with `--show-log` it also emits `remote:show-log` on that session's stream. A main window in separate windows (#391) records no `MultiSession`, so requests go to a window of its own for each host, and one that still reaches it passes on to that window (`windowOfItsOwn`). Any other window without tabs, such as a remote window, ignores a request for a session it does not hold. The retired `--multi-session` flag is ignored, so an old shortcut still opens the main window. A session that another process took after the request left goes to that owner once more; a remote window never passes a request on. The `session.owned_elsewhere` refusal of `OpenSession` keeps the owner for the caller. In the frontend, the default session's controller passes `session:focus` to the shell (`SessionHost.showSession`), which shows the session's tab (#387); at start, `showHeldSessions` (`lib/session/focus.ts`) opens a tab for each session Go already holds. The event is LOCAL.

**The tint of remote windows (#331).** `global.remote_tint` is a client preference (one of `config.RemoteTintPresets`, absent means blue), so `StripClientPrefs` keeps it off every host. `GetRemoteTint` and `SetRemoteTint` read and save it; only a preset is accepted. A remote window runs `watchRemoteTint`: each second it stats this computer's `gitbox.json`, re-reads it when its time or size changed, and emits `remote:tint` when the color changed, so a choice made in the Remote hosts window reaches open remote windows without reconnecting. `lib/tint.ts` mixes the color into the top bar and sidebar surfaces and nudges their text to keep 4.5:1, and since #338 its `solid()` gives the alias badge of the host switcher a shade of the color whose text keeps 4.5:1, while `style.css` draws a stripe of the color along the top edge of the top bar; `App.svelte` sets `data-remote-tint` and the `--tint-*` colors on `<html>` only while a remote session's shell is on screen, in a remote window or a host's tab. Only a remote window runs `watchRemoteTint`, so a host's tab in the main window keeps the color its shell read when it started. The methods and the event are LOCAL.

### pkg/ops — Application operations

The service layer between the GUI bindings and the lower-level packages. It holds the operations that touch several packages at once: `AddAccount`, `RenameAccount`, `DeleteAccount`, `StopTrackingRepo`, `DeleteRepoClone`, `ChangeCredentialType`, `DeleteCredential`, `RemoveCredentialArtifacts`, `ReconfigureClones` (runs `heal.RepoContext` on each clone), `PlanClone` / `Clone`, `ListRemoteRepos`, `ListAccountOrgs`, `CreateRemoteRepo`, `AddDiscoveredRepos`, and `ProviderClient`.

Each operation works on a `*config.Config` plus the files it owns on disk (clones, SSH keys, credential files). Operations never save the config and never lock: the caller serializes access and persists afterwards. Operations that touch every clone of an account (`ReconfigureClones`) are separate, so the caller can run them after a successful save.

### pkg/config — Configuration management

Handles the v5 configuration file and migrates v2, v3 and v4 files on load. Core types: `Config`, `Account`, `Source`, `Repo`, `Mirror`. Clone roots (`Global.Roots`, `Source.Root`, `Repo.Root`) and their mutators live in `roots.go`, and `status.RepoPath` resolves every clone path through them. Multi-repo containers (`Repo.Container`, `Repo.Workspace`), the nested-scan depth (`Global.NestedScanDepth`) and the GUI collapse state (`Global.Collapsed`, pruned of stale keys on every `Save`) round out the model. `pkg/config/config.go` holds the struct definitions; [section 4](#4-config-format-v5) is the field reference.

**Key design decisions:**

- **JSON order preservation:** `SourceOrder`, `RepoOrder` and `MirrorOrder` make iteration follow the order of the config file.
- **Credential inheritance:** repos inherit `default_credential_type` from their account unless they override it.
- **CRUD with referential integrity:** `DeleteAccount` fails if any source references the account, and `DeleteSource` cascades to its repos.

### pkg/credential — Credential management

Manages tokens, SSH keys, GCM integration and per-repo credential isolation. See `pkg/credential/credential.go`, `pkg/credential/validate.go` and `pkg/credential/repoconfig.go`.

**Token storage:** `StoreTokenWithAccount` writes the git-credential-store line (`https://user:TOKEN@host`) directly when the account is known, including GUI saves and account renames. `StoreToken` keeps the raw-token compatibility path. `GetToken` reads both formats and `DeleteToken` removes the file `~/.config/gitbox/credentials/<key>` (`CredentialFilePath`). There is no other token store.

**Shared writer:** both storage paths and `WriteCredentialFile` use one private writer. It serializes comparison and replacement, skips identical content, and prepares changed content in a temporary file in the destination directory. It sets mode `0600` before writing, calls `Sync`, closes the file and renames it over the destination; errors before replacement preserve the previous file and clean up the temporary file. A normal write can repair an existing Unix file's mode to `0600`. Windows replacement uses the operating system's rename semantics; this does not promise uniform crash or power-loss durability across filesystems.

**Permission audit:** `AuditCredentialDir` inspects metadata without reading secrets or changing permissions. Unix checks expect directory mode `0700` and file mode `0600`. Windows checks inspect directory and file DACLs, flag grants outside the owner/SYSTEM/Administrators allowlist, and distinguish exposure from permissions they cannot verify. The GUI runs the audit once after loading config, outside the config lock, caches the findings for the startup snapshot, and reruns it through System check. A warning above the dashboard highlights exposure; the report includes all findings and suggested actions.

**Token resolution chain (`ResolveToken`):** the `GITBOX_TOKEN_<KEY>` environment variable, then `GIT_TOKEN`, then the credential file.

**API token dispatch:** routes by credential type. `token` uses `ResolveToken`, `gcm` runs `git credential fill` and falls back to `ResolveToken`, and `ssh` tries `ResolveToken` (the optional discovery PAT). `ResolveMirrorToken` requires a portable PAT for mirrors (see [pkg/mirror](#pkgmirror--repository-mirroring)).

**SSH key management:** generates key pairs, writes `~/.ssh/config` entries and tests connections. Naming convention: host alias `gitbox-<account-key>`, key file `gitbox-<account-key>-sshkey`. `ops.SetupSSHCredential` and `ops.RegenerateSSHCredential` (`pkg/ops/ssh_setup.go`) run the whole setup on the machine that runs git, so a remote host keeps its keys. `credential.SSHAgentReport` (`agent.go`) compares the account's key with the agent's keys by fingerprint, and reads whether its `Host` entry pins the key with `IdentitiesOnly`.

**Per-repo credential config** (`repoconfig.go`): `ConfigureRepoCredential()` makes each clone's `.git/config` self-contained, and `WriteCredentialFile()` writes the git-credential-store line for token accounts. `pkg/ops` and `pkg/heal` call the same functions.

`credential.CheckContext` verifies one account and honours cancellation, which reports as offline. GCM and SSH verification subprocesses stop after 15 seconds or the caller's earlier deadline.

### pkg/provider — Repository discovery

Abstraction layer for Git hosting provider APIs. Each provider implements `ListRepos()` returning `RemoteRepo` structs. See `pkg/provider/provider.go` for the interface.

| Provider      | API          | Auth                        | Notes                         |
| ------------- | ------------ | --------------------------- | ----------------------------- |
| GitHub        | REST v3      | Bearer token                | Supports GitHub Enterprise    |
| GitLab        | REST v4      | PRIVATE-TOKEN header        | Self-hosted compatible        |
| Gitea/Forgejo | REST /api/v1 | Token + Basic auth fallback | Same API, same implementation |
| Bitbucket     | REST v2      | HTTP Basic (app password)   | Cloud only                    |

`CheckAuth()` validates a credential, and `TokenCreationURL()` and `TokenRequiredScopes()` give the GUI each provider's PAT page and scopes. `CheckAuth()` also returns the token's expiry: GitHub reads the `GitHub-Authentication-Token-Expiration` header from `GET /user`. GitLab starts with `GET /personal_access_tokens/self` and checks `GET /user` when the server or credential does not support the token endpoint. Gitea, Forgejo and Bitbucket use their authenticated user endpoint and return no expiry. `credential.StatusResult.ExpiresAt` carries it to the GUI's `CredentialStatus.expiresAt`, and `accountHealth` in `src/lib/status.ts` turns a working token within 14 days of expiry into a warning.

The shared HTTP client uses context deadlines of 10 seconds for a resource and 20 seconds for a listing, subject to shorter caller deadlines. Rate limits stay separate from missing scopes and other forbidden responses. PR refresh may wait once for a provider-specified delay of up to five seconds. The bounded, in-memory ETag cache isolates listings by account, credential revision, effective authorization and request URL. PR and organization listings report whether their pages cover the entire result.

**Optional interfaces** (via type assertions):

- `RepoCreator`: create repos (under the user or an org, with a description) and check existence (all providers).
- `OrgLister`: list the organizations or groups the user belongs to, for the owner dropdown when creating a repo (all providers).
- `PushMirrorProvider`: server-side push mirrors (Gitea/Forgejo, GitLab).
- `PullMirrorProvider`: pull mirrors via the migrate API (Gitea/Forgejo).
- `RepoInfoProvider`: fetch the HEAD commit and visibility for sync comparison (GitHub, GitLab, Gitea/Forgejo).
- `BranchHeadsProvider`: report the default branch and named branch heads of many repositories through GraphQL, 50 repositories per GitHub request and 20 per GitLab request (GitHub, GitLab). A missing or invisible repository fails alone; a rate limit or a rejected token stops the remaining requests.

### pkg/git — Git operations

Thin wrapper around `os/exec` for all Git operations, with no libgit2 dependency. Provides `Clone`, `CloneWithProgress`, `Pull`, `Status`, `Fetch`, `ConfigSet`, `ConfigAdd`, `ConfigUnsetAll` and more (see `pkg/git/git.go`). Multi-value git config keys such as `credential.helper` are managed with `ConfigUnsetAll` + `ConfigAdd`.

I run `Status` and `DetailedStatus` with `git --no-optional-locks status` so background checks and repo details do not refresh the index or take its optional write lock. An existing `index.lock` does not block these reads.

I use `QueryOriginHeads` in `pkg/git/remote_heads.go` to ask origin for its default branch and a few branch heads with one `git ls-remote`, without a fetch. `ReadTracking` reads the checked-out branch, its upstream and origin's remote-tracking refs with one local `for-each-ref`, and `LastFetchTime` reads the `FETCH_HEAD` modification time from disk.

I use `IncomingCommits` in `pkg/git/incoming.go` to read `HEAD..@{upstream}` from local refs, returning each incoming commit's hash, author and subject without fetching or modifying the clone. `GetRepoDetail` includes this history when the branch is behind and reports history errors separately from local-file details. The frontend's `repo-detail.ts` loader discards superseded reads so switching clones or refreshing an open panel cannot display an older response.

On macOS, `GitBin()` probes the Homebrew paths (`/opt/homebrew/bin/git`, `/usr/local/bin/git`) before falling back to `PATH`, so the GUI finds a GCM-enabled git even with the minimal `PATH` that macOS GUI apps inherit.

Every git process starts in one place: the `Runner` in `pkg/git/runner.go`. A `Request` names the directory, the arguments, the environment policy (`NonInteractive` by default, which also asks git for English so the error classifiers can read its output), optional input and an output bound; a `Result` carries stdout, stderr, the exit status and whether the output was cut. The default runner hides the console window on Windows and bounds the output it keeps (8 MiB per stream; output that was cut is an error for the commands whose output is parsed). The package's functions and the few git commands outside it (the credential helper, version detection) all go through `git.Run`, and a guard test fails when any other file starts git. `SetRunnerForTest` replaces the runner in a test; `TestRunnerContract` holds the real runner and the scripted fake to the same table.

A cancelled command is stopped together with everything it started: credential helpers, `ssh` and hooks, which would otherwise stay alive holding git's output open. On Unix git runs in its own process group; a cancel sends `SIGTERM` to the group, so git removes its lock files, and `SIGKILL` to whatever is left two seconds later (`proc_unix.go`). On Windows git is put in a Job Object right after it starts, and a cancel terminates the job (`proc_windows.go`). The tree is only stopped on cancellation: what git leaves running on purpose after a command that finished well, such as a background gc, is left alone. Gitbox never deletes a lock file, and an interrupted pull or clone leaves the tree as git left it. The functions on the status, fetch, pull, clone and heal paths take a context (`StatusContext`, `ReadConfigSnapshotContext`, `status.CheckAllContext`, `heal.RepoContext`), so all of them can be cancelled.

The status sweep starts one git process per clone. `DefaultBranchContext` reads `origin/HEAD`, `main` and `master` from the loose refs and `packed-refs` of the clone's common directory (`refs.go`), and asks git only when those files don't settle the answer: reftable, an unreadable or unusual ref, or a linked worktree whose `commondir` cannot be read. `gitDir` and `commonDir` (`gitdir.go`) are the one place that resolves a `.git` link and the common directory of a worktree.

Fetch and pull reuse SSH connections on macOS and Linux (`sshreuse.go`). They add `GIT_SSH_COMMAND` with an OpenSSH control master, `ControlPersist=60` and `ControlPath=<folder>/<alias prefix>-%C` in a private socket folder. The alias prefix, the first 16 hex characters of the SHA-256 of the one SSH alias the clone's remotes reach after git's `insteadOf` rewrites, keeps two accounts on one server apart; with `%C` it gives every socket path a fixed length, and a check on the folder keeps it within `sun_path`. A clone whose remotes reach more than one SSH alias gets no reuse. That variable outranks `core.sshCommand`, so it is set only when the clone's last tracked config snapshot (`ReadConfigSnapshotContext`, which heal reads before every fetch and pull) shows no `core.sshCommand`, `ssh.variant` or submodules, and the environment sets no SSH override. After heal the check starts no git process. Without a snapshot from the last five minutes, as for the quick check's query of a clone it does not heal, the command first reads the clone's effective settings with one `git config` and records them the same way; when that read fails, and always on Windows, git runs as before; a config write through `pkg/git` drops the clone's entry. The master of a cancelled command notices within one 15-second keepalive, then exits after its persistence.

### pkg/status — Sync status checking

Determines the sync state of local clones relative to their upstream. States: Clean, Dirty, Behind, Ahead, Diverged, Conflict, NotCloned, NoUpstream, Error, UpstreamGone, RootOffline. A repo whose clone root is missing reads RootOffline instead of NotCloned (`RepoRootOffline`), so an unplugged drive doesn't look like deleted clones. Priority: Conflict > Dirty > Diverged > Behind > Ahead > NoUpstream > Clean. `ComputeNesting` derives parent → child relationships between container clones and the clones nested inside them. See `pkg/status/status.go`.

### pkg/freshness — Fetch decisions

`pkg/freshness` decides which clones need a fetch and why. It is pure policy: it takes the fleet, origin's heads, a clock, the idle flag and the settings, starts no git process and sends no HTTP request. A test fails if it ever depends on `os/exec`, `net/http`, `pkg/git` or `pkg/provider`.

The quick check watches two branches per clone: origin's default branch and the checked-out branch's upstream. A clone whose remote-tracking refs match origin is skipped. A changed head, a branch gone upstream or a missing local ref fetches that clone only. Each account has a mode. GitHub and GitLab accounts with a token answer in batches; providers without a batch API (Gitea, Forgejo, Bitbucket) use one `ls-remote` per clone, token or not, because it authenticates with git's own credentials. A batch-capable account without a token fetches.

Whenever the check cannot prove a clone unchanged, the clone fetches as before, with a typed reason: no token, provider failure, timeout, rate limit, repository not visible, failed query, `fetch_all_remotes`, an upstream on another remote, or a detached HEAD. A clone whose last fetch is older than the maximum age (`DefaultMaxAge`, 24 hours, until it becomes a setting), or that was never fetched, fetches too. While gitbox is idle, an unchanged clone whose last fetch is at least the idle age old becomes an idle sweep candidate. Each decision carries a priority: changes first, then fallbacks, then the maximum age, then the idle sweep.

`pkg/freshness/probe` supplies the facts. It calls `BranchHeadsProvider` for batched heads and runs each `QueryOriginHeads` through a required `Limiter`, keyed by account, so the session applies its network guard and per-host fetch bound to the queries too. Over SSH the query reuses gitbox's connection to the server, as a fetch does. The probe also reads each clone's refs and `FETCH_HEAD` time from disk. `FETCH_HEAD` is the single clock for the maximum age: gitbox's fetch and pull both prune, and a fetch from a terminal also rewrites it and may not prune. The check assumes the default fetch refspec, so a clone that maps origin's branches elsewhere fetches on every check.

### pkg/identity — Git identity management

Manages per-repo git identity (`user.name`, `user.email`) with a resolution chain: repo-level overrides fall back to account-level values. See `pkg/identity/identity.go`. `heal.RepoContext` checks each clone's identity and repairs drift.

`CheckGlobalIdentity()` and `RemoveGlobalIdentity()` handle the global identity in `~/.gitconfig`. Gitbox encourages removing it, so the per-repo identity set at clone or reconfigure time is always authoritative.

`pkg/credential` does the same for the global GCM helper (`gcm_config.go`). Without a GCM helper in `~/.gitconfig`, `git credential fill` falls through to `/dev/tty` and fails with "Device not configured" in GUI contexts. The design:

- **When:** `IsGlobalGCMConfigNeeded()` gates the check on at least one account using GCM, so SSH- and token-only setups never see the warning.
- **Check:** `CheckGlobalGCMConfig()` expects `credential.helper` to resolve to GCM and `credential.credentialStore` to match (`keychain`, `wincredman` or `secretservice`), taking the expected values from `global.credential_gcm` or the OS defaults. It reads the full multi-value `credential.helper` list and applies git's reset rule (an empty value clears the helpers before it). A helper resolves to GCM when it is `manager`, the legacy `manager-core`, or a path (quoted or not) whose binary is `git-credential-manager`. A stock `git-credential-manager configure` chain (a reset plus an absolute path) therefore passes without a fix.
- **Fix:** `FixGlobalGCMConfig()`, behind the GUI's fix button, first backfills `DefaultCredentialHelper()` and `DefaultCredentialStore()` into `gitbox.json` when `global.credential_gcm` lacks them. It then writes only what the check flags: a helper chain that already resolves to GCM stays untouched, and one that doesn't is replaced as a whole with `--replace-all`, as is a wrong `credentialStore`.

Per-host `[credential "https://…"]` sections, including the per-repo config Gitbox writes, still take precedence over these global values.

### pkg/update — Auto-update

Provides version checking and self-update via GitHub Releases. The design:

- **Check:** `CheckLatest()` queries the GitHub API on every call. The GUI calls it at launch and every six hours, and follows the release GitHub marks as latest. A `MaxMajor` option caps the major version; the v1 CLI on `release/v1` uses it to stay on 1.x.
- **Token:** I send `GITHUB_TOKEN` only over HTTPS to the exact lowercase hosts `api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com` and `uploads.github.com`. API requests and downloads remove authorization after a redirect to any other host or to HTTP, including later redirects back to GitHub. I preserve the caller's redirect policy, or Go's default redirect limit when none is set, without restoring tokens that Go removes.
- **Verify:** `DownloadRelease()` first verifies that the release's `checksums.sha256.sig` is an `ssh-keygen -Y sign` signature in the `gitbox-release` namespace, by the key embedded from `release-signing-key.pub`, over `gitbox <tag>` plus the checksums (a small sshsig verifier on `golang.org/x/crypto/ssh`). Only then does it fetch the platform-specific artifact and verify its SHA256 checksum. It fails closed when the signature or `checksums.sha256` is missing, unreadable or invalid, or doesn't list the artifact. See [release-signing.md](release-signing.md).
- **Install:** `ExtractUpdate()` and `InstallExtracted()` unpack the zip and replace what is installed next to the running app. Gitbox swaps the whole `GitboxApp.app` bundle on macOS and uses an atomic rename on other Unix systems. On Windows, a non-elevated update copies the extracted binary to `GitboxApp.exe.new`, flushes it to disk, and checks its size and SHA-256. Gitbox records the backup before moving the running binary to `GitboxApp.exe.old`. If that name already exists, it preserves the existing file and adds a unique suffix to the new backup. It installs the staged binary and restores the previous one if the final move fails. Extraction rejects invalid paths, symlinks, archives with more than 2,000 entries and more than 512 MiB of uncompressed data.
- **Windows administrator approval:** When the installation requires administrator privileges, Windows asks me to approve the installed `GitboxApp.exe`. The helper receives the downloaded files through handles from the original process and checks the signature, tag, ZIP checksum, and that the release is newer. It accepts only one regular file named `GitboxApp.exe` and checks its size. The original GUI removes its downloads and quits after the helper confirms verification. The helper waits up to 60 seconds for the GUI to exit and uses the same replacement transaction in the app's directory.
- **Update recovery.** I retain the previous executable or bundle beside the installation and record its name, version, timestamp and SHA-256 digests. The first main-window launch records an attempt. The frontend confirms startup after configuration and bridge initialization. An interrupted attempt makes the next launch offer the verified backup. Confirmation or the seven-day retention limit triggers cleanup of the recorded backup. On Windows, if the new app cannot start, close Gitbox and find the backup filename in the `old` field of `GitboxApp.exe.update-state.json`. Move the new `GitboxApp.exe` aside if it exists and rename the recorded backup to `GitboxApp.exe`. Before retrying the update, move any leftover `GitboxApp.exe.new` and `GitboxApp.exe.update-state.json` out of the install folder. Keep the saved files until the app starts successfully.
- **Relaunch:** `Relaunch()` starts the new version detached with `--wait-pid=<old PID>` (on macOS through `open -n` on the bundle), and the GUI quits. The new process waits in `WaitForExit()` until the old one has exited, so the single-instance lock is free. For an elevated Windows update, the original GUI starts a waiting process with its user's permissions. That process relaunches the app if the elevated helper exits successfully.

### pkg/doctor — External-tool detection

Probes the host for every external binary Gitbox may call (`git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add`, and `wsl` on Windows) and reports path, version and per-OS install hints for anything missing. `PrecheckForCredentialType()` powers the GUI setup flows, so a missing tool shows as a yellow banner with the install command instead of a cryptic runtime error. For GCM the probe asks `git credential-manager --version` first, because git resolves it from its own directories, which need not be on `PATH`. It falls back to the known install folders only when git can't run it. The GUI shows the full report under **Settings → System check**, alongside the credential permission audit from `pkg/credential`.

The probe never runs `C:\Windows\System32\wsl.exe`: Windows ships that file as a stub that prompts to install WSL, in a window of its own, when the package is absent. `doctor.WSLDistros()` reads the distros from the registry, and the version comes from the package's own binary under `Program Files\WSL`. Shell detection uses the same list, so the `wsl` shell only appears when a distro is installed.

### pkg/heal — Repo .git/config self-heal

`heal.RepoContext(ctx, cfg, sourceKey, repoKey)` idempotently reconciles a clone's `.git/config` against the account spec: `user.name`, `user.email`, the canonical `origin` URL (credential-type specific, no embedded secrets), and the credential helper. Every trigger point runs it (clone, fetch, pull, `ops.ReconfigureClones` and the GUI's periodic sync), so clones that drift out of spec are repaired silently.

Identity, origin and credential checks share one `git.ReadConfigSnapshot`: two Git processes read the effective config (with includes) and the direct local config. An unchanged clone causes no credential-config or credential-file writes. Changed token files use the shared credential writer, which serializes updates, prepares complete replacement files and applies the Unix file mode policy. The permission audit separately reports Windows ACL exposure and any permissions it cannot verify. If a later include or worktree config still overrides a repair, heal reports a maintenance warning and the GUI skips the fetch rather than use the wrong identity, origin or helper chain.

The **Why this account?** panel calls `heal.Proof` on the host that owns the clone. Proof uses the same snapshot as repair to compare the expected identity and helpers with Git's effective configuration. It resolves the fetch URL locally and checks matched HTTP credential subsections in order through synthetic Git config. It returns the scope and key of a conflict with a hidden value. Credential checks retain only session metadata for the current account settings, and proof never invokes a credential helper or writes to disk. The **Repair** action uses the existing clone maintenance locks.

Discovery reads the origin and credential usernames of an untracked clone with command-scoped settings that disable the filesystem monitor, hooks, SSH commands and the file transport. For a tracked clone, heal checks the entry Git would use for a filesystem monitor command, a hooks directory outside the clone or a URL rewrite that redirects the managed origin to another host. It judges each setting by its scope: a value from the clone's `.git/config`, its `config.worktree` or a file that config includes is a finding, and a value from the user's global or system config is trusted (#344). A finding is a `git.TrustFinding` with the setting and the scope, never the value. It pauses fetch and pull of that clone with a typed `git.unsafe_config` error, which reaches the window with the setting and scope (`unsafeConfig`) so the row explains how to review it. Gitbox leaves the value in place.

### pkg/gitignore — Global gitignore self-heal

Installs a curated managed block of OS-junk patterns (`.DS_Store`, `Thumbs.db`, `*~`, …) into `~/.gitignore_global` and points `core.excludesfile` at it. Sentinel markers (`# >>> gitbox:global-gitignore >>>` / `# <<< gitbox:global-gitignore <<<`) wrap the block, so re-installs rewrite only the managed region. User entries and negation patterns (`!.DS_Store`) outside the sentinels are preserved, and duplicates of managed patterns outside them are removed. The write is an atomic tmp+rename with a rolling cap of 3 backups (`.bak-YYYYMMDD-HHMMSS`). `global.check_global_gitignore` in `gitbox.json` gates only the automatic startup check; explicit actions always run. The GUI exposes it as a banner with an **Install** button.

### pkg/workspace — Container workspace files

Ties VS Code `.code-workspace` files to the clones that hold them. Gitbox never creates, edits, generates or deletes workspace files.

- `Sync` reads each clone root. One workspace file makes the clone a container and sets `repo.workspace`. With several files, Gitbox uses the preferred file if present, keeps the current file if it still exists, or asks the user to choose. A successful read with no workspace files clears the current file and keeps the container flag. On a read failure, Gitbox preserves both and marks the workspace as stale.
- `Apply` writes each change only if the clone path, container flag, current file and preferred file still match the scan. Gitbox schedules one coalesced retry if it skips a stale change. It clears a preferred file only after two consecutive successful reads of the same clone root that both show the file is missing.
- `Members` reads up to 1 MiB from a workspace file and resolves the existing folders it lists inside its container. `Inspect` returns file diagnostics, configured members for the workspace colour, and dimmed rows for missing or external folders. Missing folders that already have a clone row or live inside a nested clone stay out of the workspace rows.

Workspace files are JSON with comments, so comments and trailing commas are stripped before parsing. The disk reconcile binding runs `Sync` on a snapshot without the config lock, applies the changes under it, then runs the reconcile scan, so a container that just gained a workspace file has its nested clones adopted in the same pass.

### pkg/adopt — Orphan repo discovery

Scans every root in `global.roots` and the working trees of container repos for clones that are not in `gitbox.json`, then scores each against every host-matching account. All signals are additive, and the highest score wins:

| Signal                                                                    | Score | Source                                                             |
| ------------------------------------------------------------------------- | ----- | ------------------------------------------------------------------ |
| Host match (required baseline)                                            | 1     | account URL hostname or SSH alias vs the parsed remote host        |
| Owner equals `account.username`                                           | +3    | owner segment of the remote URL path                               |
| Repo lives under the account's source folder                              | +5    | first path component of the repo relative to the root holding it   |
| HTTPS URL embeds `user@` where user equals `account.username`             | +10   | `url.User.Username()` of the origin remote                         |
| `.git/config` has `credential.<url>.username` equal to `account.username` | +10   | `git config --get-regexp '^credential\..*\.username$'` in the repo |

If two or more accounts share the top score (including a bare host-only tie), the match is ambiguous and no account is picked. A unique match is **confident** when its score is above the host-only baseline, so something beyond the server ties the clone to the account. Adoption never moves files: a clone at its standard spot under a root records that root, and any other clone gets an absolute `clone_folder`. Adopted clones get credential isolation, identity, and a remote URL rewritten to match the credential type.

Ordinary orphan discovery stops at each clone boundary, including a `.git` file used by a worktree. Explicit roots are scanned independently. Each ordinary root has a depth limit of eight. Each container and each workspace folder resolved inside it starts a separate walk down to `nested_scan_depth`. Reconcile counts inaccessible and depth-limited branches and applies only changes supported by observed clones. **Find on disk** searches a resolved external folder on request. Adoption rechecks that the workspace still lists the external folder and that the chosen clone and account still match.

### pkg/reconcile — Disk reconcile

`Plan` runs the orphan scan and decides, for each clone the config doesn't track, in this order:

- A linked worktree, or a clone without a usable remote, waits for the user.
- A clone whose repo key and server match exactly one tracked repo whose clone went missing, with its root online, **re-links** that entry to the new path.
- A confident match is **adopted** in place.
- Everything else waits in the Unmatched list with its reason: host-only, ambiguous, unknown host, no remote, already tracked, or worktree.

The GUI runs a pass at startup, on window focus, after a manual Fetch all, after clone-root changes and on a container rescan. I sync workspace files and scan the roots without the config lock. Under the lock, I check each proposed adoption or re-link against the live source, account, repository key, path and workspace. A concurrent edit to another entry can proceed. If an entry moved, was renamed or is already tracked, I skip it and show its path in **Unmatched clones**. Paths in `global.ignored_clones` stay separate.

Removing a scanned root or changing the nested scan scope invalidates the whole scan. I try twice, then request one coalesced follow-up after the current fetch and status work. Skipped entries request the same follow-up. It reports its result through `reconcile:done` and never reschedules itself. After saving an adoption, I use `pkg/heal` to check the clone’s origin, Git identity and credential settings. Within the clone, repairs write only to `.git/config`. Fetch, pull, clone completion and account reconfiguration coordinate repairs by filesystem path. Repairs to different clones can proceed concurrently. If a repair fails, the clone stays tracked and **Needs attention** shows the warning. Repos under a missing root stay tracked.

### pkg/recipe — portable fleet recipes

The local window projects configuration onto the v1 allowlist in `json/gitbox-recipe.schema.json`. Accounts use provider server and username references, and clone roots use ordered slots. Import plans run on a detached configuration with destination-machine identities and root mappings. Apply recomputes the reviewed plan under the config owner's lock and saves through the existing cross-process check. Neither operation prepares credentials or changes clone folders on disk.

### pkg/mirror — Repository mirroring

Handles push and pull mirror setup, status checking, discovery and manual setup guides. Mirrors keep backup copies of repos on another provider without cloning locally.

**Mirror types:**

| Type | Direction                       | Use case                                        |
| ---- | ------------------------------- | ----------------------------------------------- |
| Push | Origin server pushes to backup  | Source repo on Forgejo/GitLab; backup on GitHub |
| Pull | Backup server pulls from origin | Source repo on GitHub; backup on Forgejo        |

**Provider automation:**

| Provider      | Create repo | Push mirror              | Pull mirror           |
| ------------- | ----------- | ------------------------ | --------------------- |
| Gitea/Forgejo | Yes         | Yes                      | Yes (via migrate API) |
| GitHub        | Yes         | No (guide only)          | No                    |
| GitLab        | Yes         | Yes (remote mirrors API) | No                    |
| Bitbucket     | Yes         | No (guide only)          | No                    |

**Key design decisions:**

- **Config model:** `mirrors` is an optional top-level section (`omitempty`), so configs without mirrors stay valid. Each mirror group pairs two accounts (`account_src`, `account_dst`) with per-repo direction and origin settings.
- **Mirror tokens:** remote servers need portable PATs, not machine-local GCM OAuth tokens. `ResolveMirrorToken()` enforces this, so GCM accounts must store a separate PAT for mirrors.
- **Immediate sync:** after creating a push mirror on Forgejo/Gitea, the code calls `/push_mirrors-sync`, so the first sync runs immediately instead of waiting for the configured interval.
- **Status comparison:** `CheckStatus()` queries the HEAD commit SHAs of origin and backup via the provider APIs and compares them. Mirror status is derived from these live checks, never stored.
- **Visibility checks:** status warns when backup repos are not private.
- **Discovery:** scans all account pairs for existing mirror relationships, with decreasing confidence: push mirror API (confirmed), pull mirror flag (likely), name match (possible).

### pkg/terminals, pkg/launch, pkg/harness — Open-in actions

`pkg/terminals` owns the compiled-in catalog of supported terminals and shells per OS, host detection, OS-aware Profile composition, and the merge logic that keeps `terminal_apps[]`, `shells[]` and `terminal_profiles[]` in step with what is installed. `pkg/launch.ResolveArgs` expands a Profile's argv template for a folder outside the Wails runtime, so the token rules are unit-tested. `pkg/harness` parses the embedded [`tools-directory.md`](../pkg/harness/tools-directory.md) table to decide which AI CLI harnesses the GUI auto-detects; [agentic-tools-directory.md](agentic-tools-directory.md) documents its rules. See [Terminal profiles](#terminal-profiles) for the detection and launch rules.

### pkg/i18n — UI language

Resolves and normalizes the UI language, in order: the `GITBOX_LANG` environment variable, `global.language`, the OS locale, and English as the fallback. The string catalogs ship in the Svelte frontend (`cmd/gui/frontend/src/lib/i18n.ts`); this package only decides which one to use.

---

## 4. Config format (v5)

The config lives at `~/.config/gitbox/gitbox.json`. The [annotated JSON example](../json/gitbox.jsonc) shows a complete config with comments, and the [JSON Schema](../json/gitbox.schema.json) drives editor validation and autocompletion. The top-level keys are `$schema` (optional), `version`, `global`, `accounts`, `sources` and the optional `mirrors`.

**Versioning:** `config.CurrentVersion` is 5. Gitbox validates known v5 settings and migrates v2, v3 and v4 files on load (in memory, persisted on the next save). The v3 → v4 step turns `global.folder` and `global.extra_folders` into `global.roots`, in that order, so every clone keeps its path. The v4 → v5 step drops the `workspaces` section, and the next disk reconcile records each container's workspace file in `repo.workspace`. Any other version is an error. Additive changes never bump the version.

When I save a v5 file, Gitbox writes back unknown direct members of `global`, each account, each source and each repo. It keeps them on disk as opaque JSON. The schema accepts extensions at those same four boundaries. Only known settings reach the GUI or affect behavior. Legacy migrations still remove retired keys, and account fixture metadata (`_test`) stays out of the saved config. Builds released before this policy still drop unknown keys on save.

**Automatic backups:** every meaningful save first writes a dated backup in the same directory (for example, `gitbox-20260401-143025.json`) and keeps the 10 most recent. Same-second snapshots use the suffixes `-1` through `-9`, in creation order; after ten snapshots in one second, Gitbox warns and skips that backup without blocking the save. The GUI's corruption-recovery screen restores any of them in one click. Saves that only change the window position, the layout (`collapsed`) or the theme skip the backup, so cosmetic churn never rotates real pre-corruption copies out of the ring.

**Safe saves:** I keep the live config intact while Gitbox writes, sets permissions, syncs and closes a temporary file in the same directory, then replaces the live path with `os.Rename`. Existing file permissions survive the replacement and carry over to backups. Unix filesystems provide atomic rename; Go does not guarantee atomic rename on Windows. Antivirus locks and network shares can prevent replacement, and syncing the file alone does not guarantee directory-entry durability after power loss. Backups publish complete temporary files through exclusive hard links, so a collision never overwrites an existing snapshot or exposes an empty reservation. Filesystems without hard-link support skip the backup with a warning; the config save still proceeds.

**Credential type inheritance:** repos inherit `default_credential_type` from their account unless they set their own `credential_type`.

**Folder resolution:** `root / sourceFolder / idFolder / cloneFolder`, where the root is `repo.root`, else `source.root`, else the first of `global.roots`, with overrides possible at each level. An absolute `clone_folder` replaces the entire hierarchy.

### Global

| Field                             | Type   | Required | Description                                                                                                                                                                                                                                                                                                                                                                                                              |
| --------------------------------- | ------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `roots`                           | array  | Yes      | Clone roots: the folders Gitbox clones into and scans. The first is the default. Supports `~`.                                                                                                                                                                                                                                                                                                                           |
| `nested_scan_depth`               | int    | No       | Levels Gitbox descends below a container repo to find nested clones. Default `1` (immediate children).                                                                                                                                                                                                                                                                                                                   |
| `ignored_clones`                  | array  | No       | Absolute paths of clones under a root that the user chose not to track. Reconcile never adopts or lists them.                                                                                                                                                                                                                                                                                                            |
| `language`                        | string | No       | UI language. Empty means the OS locale (English as the fallback).                                                                                                                                                                                                                                                                                                                                                        |
| `periodic_sync`                   | string | No       | Background fetch interval: off, `5m`, `15m`, or `30m`.                                                                                                                                                                                                                                                                                                                                                                   |
| `ui_mode`                         | string | No       | `"simple"` or `"advanced"` GUI experience. Absent means advanced; onboarding writes `"simple"` on a new install.                                                                                                                                                                                                                                                                                                         |
| `show_pull_plan`                  | bool   | No       | Show the plan before Pull all. Absent means on in Simple and off in Advanced.                                                                                                                                                                                                                                                                                                                                            |
| `theme`                           | string | No       | `"light"` or `"dark"` GUI theme. Absent follows the OS. Theme-only saves skip the backup ring.                                                                                                                                                                                                                                                                                                                           |
| `collapsed`                       | object | No       | GUI layout state: folded account groups (`sources`), folded parent clones (`repos`, as `"<source>/<repo>"`), `sidebar` (folded to the icon rail) and `view` (`attention`, `all`, `mirrors` or `account:<key>`). Absent means all expanded and Needs attention. `Save` prunes stale keys, a deleted account's view and the retired `workspaces` view; a rename rewrites the view. Layout-only saves skip the backup ring. |
| `local`                           | object | No       | The local session's own `periodic_sync`, `show_pull_plan` (`auto`, `on` or `off`), `sidebar_collapsed` and `window`. Each absent value uses the general key.                                                                                                                                                                                                                                                             |
| `session_view`                    | string | No       | How the main window shows its sessions: `tabs`, `pill` or `windows`. Absent or unknown means `tabs`. The window reads it at launch; a change to or from `windows` applies at the next launch.                                                                                                                                                                                                                            |
| `window`                          | object | No       | Saved position and size (`x`, `y`, `width`, `height`) of the window.                                                                                                                                                                                                                                                                                                                                                     |
| `check_global_gitignore`          | bool   | No       | Run the automatic `~/.gitignore_global` check at startup. Default `true`.                                                                                                                                                                                                                                                                                                                                                |
| `pr_badges_enabled`               | bool   | No       | Fetch and show PR / review indicators on clone rows. Default `true`.                                                                                                                                                                                                                                                                                                                                                     |
| `pr_include_drafts`               | bool   | No       | Count draft PRs in the "my PRs" badge. Default `true`.                                                                                                                                                                                                                                                                                                                                                                   |
| `credential_ssh`                  | object | No       | SSH platform defaults. Presence indicates SSH is available.                                                                                                                                                                                                                                                                                                                                                              |
| `credential_ssh.ssh_folder`       | string | No       | SSH config directory. Default `~/.ssh`.                                                                                                                                                                                                                                                                                                                                                                                  |
| `credential_gcm`                  | object | No       | GCM platform defaults. Presence indicates GCM is available.                                                                                                                                                                                                                                                                                                                                                              |
| `credential_gcm.helper`           | string | No       | Credential helper. Typically `"manager"`.                                                                                                                                                                                                                                                                                                                                                                                |
| `credential_gcm.credential_store` | string | No       | `"wincredman"`, `"keychain"`, or `"secretservice"`.                                                                                                                                                                                                                                                                                                                                                                      |
| `credential_token`                | object | No       | Token/PAT platform defaults (no fields yet). Presence indicates token auth is available.                                                                                                                                                                                                                                                                                                                                 |
| `editors`                         | array  | No       | Code editors for the "Open in" menu. Auto-populated on first launch.                                                                                                                                                                                                                                                                                                                                                     |
| `editors[].name`                  | string | Yes      | Display name (for example, `"VS Code"`).                                                                                                                                                                                                                                                                                                                                                                                 |
| `editors[].command`               | string | Yes      | Full path or command name (for example, `"C:\\...\\code.cmd"`).                                                                                                                                                                                                                                                                                                                                                          |
| `terminals`                       | array  | No       | Legacy flat terminal list from before Terminal Profiles. Read only to migrate old configs into the three arrays below on load; Gitbox never writes it.                                                                                                                                                                                                                                                                   |
| `terminal_apps`                   | array  | No       | Detected terminal emulators, from the `pkg/terminals` catalog (see [Terminal profiles](#terminal-profiles)).                                                                                                                                                                                                                                                                                                             |
| `terminal_apps[].id`              | string | Yes      | Stable id (`"wt"`, `"wezterm"`, `"gnome-terminal"`, `"iterm"`, …), referenced by `terminal_profiles[].terminal`.                                                                                                                                                                                                                                                                                                         |
| `terminal_apps[].name`            | string | Yes      | Display name shown in the Terminals Manager and the per-row launcher.                                                                                                                                                                                                                                                                                                                                                    |
| `terminal_apps[].command`         | string | Yes      | Resolved absolute path, filled in at detect time.                                                                                                                                                                                                                                                                                                                                                                        |
| `terminal_apps[].args_template`   | array  | No       | Argv template that `pkg/launch.ResolveArgs` expands per Profile. Tokens: `{path}` (appended when absent), `{command}` (AI harness argv, empty for plain launches), `{shell_command}` (resolved shell binary), `{shell_args}` (the shell's default args).                                                                                                                                                                 |
| `shells`                          | array  | No       | Detected shells, from the `pkg/terminals` catalog, plus one `wsl-<distro>` row per installed WSL distro on Windows.                                                                                                                                                                                                                                                                                                      |
| `shells[].id`                     | string | Yes      | Stable id (`"cmd"`, `"pwsh"`, `"git-bash"`, `"wsl-ubuntu"`, …), referenced by `terminal_profiles[].shell`.                                                                                                                                                                                                                                                                                                               |
| `shells[].name`                   | string | Yes      | Display name.                                                                                                                                                                                                                                                                                                                                                                                                            |
| `shells[].command`                | string | Yes      | Resolved absolute path.                                                                                                                                                                                                                                                                                                                                                                                                  |
| `shells[].args`                   | array  | No       | Default args spliced where the terminal's `args_template` references `{shell_args}`.                                                                                                                                                                                                                                                                                                                                     |
| `terminal_profiles`               | array  | No       | Launchable Profiles, read by the per-row launcher and the "Open in" menu. Composition is OS-aware (see [OS-aware composition](#os-aware-composition)).                                                                                                                                                                                                                                                                   |
| `terminal_profiles[].id`          | string | Yes      | Stable id (`"wt+pwsh"`, `"wezterm+launchmenu-mybash"`, `"user-1"`, …).                                                                                                                                                                                                                                                                                                                                                   |
| `terminal_profiles[].name`        | string | Yes      | Display name (for example, `"Windows Terminal — PowerShell 7"`).                                                                                                                                                                                                                                                                                                                                                         |
| `terminal_profiles[].terminal`    | string | Yes      | `terminal_apps[].id` to launch. Empty only for bare-shell Profiles on Windows.                                                                                                                                                                                                                                                                                                                                           |
| `terminal_profiles[].shell`       | string | No       | `shells[].id` to run inside the terminal. Empty means the terminal's default, which on macOS and Linux is the host's login shell.                                                                                                                                                                                                                                                                                        |
| `terminal_profiles[].args`        | array  | No       | Override argv. When empty the launcher uses `terminal_apps[].args_template`. WezTerm `launch_menu` rows store the full `start --cwd {path} -- <argv>` shape here.                                                                                                                                                                                                                                                        |
| `terminal_profiles[].default`     | bool   | No       | Marks the Profile the per-row launcher's primary action runs. At most one Profile has it.                                                                                                                                                                                                                                                                                                                                |
| `terminal_profiles[].preferred`   | bool   | No       | Lists the Profile under Open with in the ⋯ menus.                                                                                                                                                                                                                                                                                                                                                                        |
| `terminal_profiles[].hidden`      | bool   | No       | Hides the Profile from menus without deleting it. This is the only way to suppress a non-user Profile, since a deleted one comes back on the next detect cycle.                                                                                                                                                                                                                                                          |
| `terminal_profiles[].source`      | string | No       | **Internal field**, never displayed. Origin tag that gates delete versus hide: only `"user"` Profiles can be deleted; `"detected"`, `"wt-profile"`, `"wezterm-launchmenu"` and `"migrated"` rows can only be hidden.                                                                                                                                                                                                     |
| `ai_harnesses`                    | array  | No       | AI CLI harnesses for the "Open in" menu. Detected in the background (shortly after launch, every 10 minutes, and on window focus) from the embedded catalog plus `~/.local/bin`, Homebrew prefixes and per-tool well-known directories. Launched inside the default Terminal Profile's shell (see `terminal_profiles[].default`).                                                                                        |
| `ai_harnesses[].name`             | string | Yes      | Display name (for example, `"Claude Code"`).                                                                                                                                                                                                                                                                                                                                                                             |
| `ai_harnesses[].command`          | string | Yes      | Absolute path or on-PATH binary (for example, `"claude"`).                                                                                                                                                                                                                                                                                                                                                               |
| `ai_harnesses[].args`             | array  | No       | Optional extra args for the harness. Usually empty.                                                                                                                                                                                                                                                                                                                                                                      |
| `ai_harnesses[].source`           | string | No       | **Internal field.** The harness sync adds `"detected"` entries and may re-resolve their `command` after a reinstall; it never alters `"user"` entries beyond `missing`. Empty on older entries until the first sync classifies them.                                                                                                                                                                                     |
| `ai_harnesses[].missing`          | bool   | No       | Set by the harness sync when the binary can no longer be found. The entry is hidden from menus but kept, so a reinstall restores it with its `args` intact. Cleared when the binary reappears.                                                                                                                                                                                                                           |
| `remotes`                         | array  | No       | Remote-mode destinations of this machine. A client preference.                                                                                                                                                                                                                                                                                                                                                           |
| `remotes[].alias`                 | string | Yes      | An `ssh_config` `Host` alias, resolved only by the system `ssh`. Gitbox stores no hostname, user or key. 1 to 64 letters, digits, `.`, `_` or `-`, not starting with `-`, and unique in the list.                                                                                                                                                                                                                        |
| `remotes[].server_dir`            | string | No       | Overrides where `gitbox-server` is installed on the remote, for homes mounted `noexec`. Absolute, or starting with `~/`.                                                                                                                                                                                                                                                                                                 |
| `remotes[].editor`                | string | No       | Remote-capable editor command for this remote. Empty means automatic.                                                                                                                                                                                                                                                                                                                                                    |
| `remotes[].server_os`             | string | No       | Operating system the host's server reported on the last connection, as Go spells it. Saved automatically; the Remote hosts window shows it.                                                                                                                                                                                                                                                                              |
| `remotes[].server_arch`           | string | No       | Architecture the host's server reported on the last connection, as Go spells it. Saved automatically.                                                                                                                                                                                                                                                                                                                    |
| `remotes[].server_version`        | string | No       | Version of the host's server on the last connection. Saved automatically.                                                                                                                                                                                                                                                                                                                                                |
| `remotes[].last_connected`        | string | No       | When the window of this remote last connected (RFC 3339). Saved automatically.                                                                                                                                                                                                                                                                                                                                           |
| `remotes[].window`                | object | No       | Saved position and size of this remote's own window in full view. The local window keeps `window`.                                                                                                                                                                                                                                                                                                                       |

### Account

| Field                     | Type    | Required    | Description                                                                        |
| ------------------------- | ------- | ----------- | ---------------------------------------------------------------------------------- |
| `provider`                | string  | Yes         | `"github"`, `"gitlab"`, `"gitea"`, `"forgejo"`, `"bitbucket"`, `"generic"`         |
| `url`                     | string  | Yes         | Server URL (scheme+host, no path).                                                 |
| `username`                | string  | Yes         | Account username.                                                                  |
| `name`                    | string  | Yes         | Default `git user.name`.                                                           |
| `email`                   | string  | Yes         | Default `git user.email`.                                                          |
| `default_credential_type` | string  | No          | Default auth: `"gcm"`, `"ssh"`, or `"token"`.                                      |
| `fetch_concurrency`       | integer | No          | Fetches at once against its server, 1–8. Absent keeps the default, 2.              |
| `ssh.host`                | string  | Conditional | SSH Host alias (for example, `"gt-myuser"`). **Mandatory** when SSH is configured. |
| `ssh.hostname`            | string  | No          | Real SSH hostname. Derived from the URL if omitted.                                |
| `ssh.key_type`            | string  | Conditional | `"ed25519"` or `"rsa"`. **Mandatory** when SSH is configured.                      |
| `gcm.provider`            | string  | No          | GCM provider hint.                                                                 |
| `gcm.useHttpPath`         | boolean | No          | Scope credentials by HTTP path.                                                    |

An account is unique by `(hostname, username)`. Deleting an account cascades through every source and mirror that references it.

### Source

| Field     | Type   | Required | Description                                                                         |
| --------- | ------ | -------- | ----------------------------------------------------------------------------------- |
| `account` | string | Yes      | References an account key.                                                          |
| `folder`  | string | No       | Overrides the first-level clone folder. Default: the source key.                    |
| `root`    | string | No       | Clone root it clones into, remembered from the last clone. Default: the first root. |
| `repos`   | object | Yes      | Repos keyed by `org/repo`.                                                          |

### Repo (within source.repos)

| Field                 | Type   | Required | Description                                                                                                          |
| --------------------- | ------ | -------- | -------------------------------------------------------------------------------------------------------------------- |
| `credential_type`     | string | No       | Overrides the auth method. Inherits from the account.                                                                |
| `name`                | string | No       | Overrides `git user.name`.                                                                                           |
| `email`               | string | No       | Overrides `git user.email`.                                                                                          |
| `id_folder`           | string | No       | Overrides the 2nd-level dir (org folder).                                                                            |
| `clone_folder`        | string | No       | Overrides the 3rd-level dir. An absolute value replaces the entire path.                                             |
| `root`                | string | No       | Clone root, set only when it differs from the source's.                                                              |
| `container`           | bool   | No       | Marks a multi-repo container; Gitbox scans inside it for nested clones.                                              |
| `workspace`           | string | No       | The container's `.code-workspace` file, relative to the clone root. `pkg/workspace.Sync` keeps it in step with disk. |
| `workspace_preferred` | string | No       | The preferred file. Gitbox clears it after two successful reads confirm it is missing.                               |

### Mirrors

```json
{
  "mirrors": {
    "forgejo-github": {
      "account_src": "my-forgejo",
      "account_dst": "github-personal",
      "repos": {
        "infra/homelab": {
          "direction": "push",
          "origin": "src"
        },
        "MyUser/dotfiles": {
          "direction": "pull",
          "origin": "dst"
        }
      }
    }
  }
}
```

| Field                     | Type   | Required | Description                                                  |
| ------------------------- | ------ | -------- | ------------------------------------------------------------ |
| `account_src`             | string | Yes      | Source account key.                                          |
| `account_dst`             | string | Yes      | Destination account key (must differ from `account_src`).    |
| `repos.<key>.direction`   | string | Yes      | `"push"` or `"pull"`.                                        |
| `repos.<key>.origin`      | string | Yes      | `"src"` or `"dst"`: which account holds the source of truth. |
| `repos.<key>.target_repo` | string | No       | Overrides the target repo name (default: same as the key).   |
| `repos.<key>.last_sync`   | string | No       | RFC3339 timestamp of the last known sync.                    |
| `repos.<key>.error`       | string | No       | Last error message.                                          |

Mirror status is not stored: the GUI derives it from live checks (see [pkg/mirror](#pkgmirror--repository-mirroring)).

### Terminal profiles

`pkg/terminals` owns the `terminal_apps[]` + `shells[]` + `terminal_profiles[]` trio. It ships a compiled-in catalog of the terminals and shells Gitbox knows how to detect and launch per OS. Adding a terminal is a code change in `pkg/terminals/catalog.go`. The catalog covers:

- **Windows:** Windows Terminal, WezTerm, Alacritty, Tabby, ConEmu, Hyper, Mintty and ZOC; shells PowerShell 7, PowerShell 5, Command Prompt, Git Bash, and WSL (one `wsl-<distro>` row per installed distro).
- **macOS:** iTerm2, Terminal, Warp, Kitty, Ghostty, WezTerm and Alacritty; shells Zsh, Bash, Fish and Dash.
- **Linux:** GNOME Terminal, Konsole, Terminator, Foot, Alacritty, Kitty, Tilda, Guake and xterm; shells Bash, Zsh, Fish, Ksh and Dash.

On every launch the catalog probes the host and merges the result into `gitbox.json`:

- Installed catalog entries are added to `terminal_apps[]` and `shells[]` only if missing, so existing rows survive re-detection.
- Hidden flags survive re-detection, including after upgrades that grow the catalog.
- User Profiles (`source: "user"`) and migrated legacy Profiles (`source: "migrated"`) are kept verbatim, even when they aren't in the freshly detected set.
- Catalog entries that aren't installed are skipped silently and appear once the binary is installed.

#### OS-aware composition

The auto-derived Profile set follows different rules per platform:

- **Windows:** each Profile pairs a Terminal with a Shell, for every modern Terminal and every Shell. The four directly launchable shells (`pwsh`, `powershell`, `cmd`, `wsl`) also get a bare-shell Profile, hidden by default. When no modern Terminal is installed, every shell gets a visible bare-shell Profile instead, and the Manager shows a banner: "Install Windows Terminal for the best experience."
- **macOS and Linux:** each Profile is Terminal-only (`terminal_profiles[].shell == ""`). The host's login shell is implicit: `pkg/launch.ResolveArgs` collapses the empty shell tokens to zero items, and the Manager shows the login shell as a dim badge next to the Terminal name. A Terminal can still be paired with a non-login Shell through the Manager's `+ Add profile` form, which stamps the row `source: "user"`.

The Add-Profile form follows the same rules: on macOS and Linux the shell selector defaults to a `(login shell)` entry, and on Windows a shell is mandatory.

#### How launch matching works

A `WezTerm — PowerShell 7` or `Windows Terminal — PowerShell 7` Profile doesn't just run the generic per-Terminal template. Gitbox first looks for a matching entry in the user's own terminal config and falls back to the generic template only when none matches.

The lookup runs at every launch, behind an in-process cache invalidated by file mtime and size, so edits to `wezterm.lua` or `settings.json` apply without a restart:

- **WezTerm:** Gitbox parses `wezterm.lua` (`$WEZTERM_CONFIG_FILE`, then `$XDG_CONFIG_HOME/wezterm/wezterm.lua`, then `~/.config/wezterm/wezterm.lua`, then `~/.wezterm.lua`) and looks for a `config.launch_menu` entry whose label matches the Gitbox shell. On a hit it launches `wezterm-gui.exe start --cwd <path> -- <entry args>` and applies the entry's `set_environment_variables` on top of the parent environment. The parser binds only to the documented `config.launch_menu` table. Entries kept in a custom variable (`local profiles = { … }`) that drives a custom picker stay invisible; adding `config.launch_menu = profiles` at the end of `wezterm.lua` exposes them without changing the picker. Lua picker callbacks (per-entry `color_scheme`, `mux.spawn_window` overrides, `window-focus-changed` handlers) are not reproduced, since they fire only when an entry is picked from WezTerm's own launcher, never when a pane is spawned externally.
- **Windows Terminal:** Gitbox parses `settings.json` (Store install, then Preview install, then the unpackaged install under `%LOCALAPPDATA%`) and looks for a profile in `profiles.list` whose `name` matches the Gitbox shell. Hidden WT profiles and profiles whose `source` appears in WT's top-level `disabledProfileSources` never match. On a hit it runs `wt.exe -w 0 nt --profile "<name>" -d <path>`, and `wt.exe` reads the profile's `commandline`, font, colours and starting flags itself. The `-w 0 nt` prefix opens a new tab in the most recent WT window (or a new window if none exists), so `firstWindowPreference: persistedWindowLayout` doesn't spawn a second window when WT was closed with saved tabs.
- **No match, no config, or terminal not installed:** Gitbox falls back to the generic argv template (`wezterm-gui.exe start --cwd <path> -- <shell> <args>`, `wt.exe -d <path> <shell> <args>`, and so on), which suits shells not wired into the terminal config.

Bare-shell Profiles (no terminal) skip the lookup: there is no terminal config to consult, so running the shell directly is correct. On Windows they launch through `cmd.exe /C start "" /D <path> <shell>`, which gives the shell a fresh console and its starting folder.

The shell-name matcher is forgiving:

- **Direct match:** the entry's normalised name equals the Gitbox shell's display name (`"PowerShell 7"`, `"WSL — Ubuntu-24.04"`).
- **Em-dash suffix:** for Gitbox names like `"WSL — Ubuntu-24.04"`, an entry labelled just `"Ubuntu-24.04"` matches too.
- **Pattern fallback:** `pwsh` matches entries containing `"powershell 7"`, `"powershell core"` or `"pwsh"`; `powershell` matches `"powershell 5"` or `"windows powershell"`; `cmd` matches `"command prompt"` or `"cmd exe"`; `git-bash` matches `"git bash"`; `wsl-<distro>` matches the bare distro slug (`"ubuntu 24 04"`).

#### AI harness launches

An AI harness runs inside a shell of the default Terminal Profile, so it inherits the user's rc files (where nvm, npm and Git Bash put most harness CLIs on `PATH`), and the shell stays open when the harness exits. `pkg/launch.HarnessInShell` wraps the harness per shell family:

- **PowerShell:** `-NoExit -EncodedCommand <base64>`, which survives WT's argv rebuild and the `cmd.exe start` wrapper without quoting.
- **cmd:** `/K <harness> <args>`.
- **fish:** `-C '<harness> <args>'`.
- **WSL:** `-- sh -lc '<harness>; exec "${SHELL:-sh}" -l'`.
- **Other POSIX shells** (bash, zsh, sh, dash, ksh, Git Bash): the shell's args plus `-i -c '<harness>; exec <shell> <args>'`.

On Windows, Git Bash receives npm `.cmd` shims by bare name (npm also installs an extensionless shim on the same `PATH`) and other binaries by path with forward slashes, and WSL always gets the bare name. Native Windows shells get the resolved path.

`pkg/terminals.ResolveLaunch` places the wrapped shell:

- A Profile without a shell (the macOS and Linux default) wraps `$SHELL`, falling back to `/bin/sh`.
- A matched WT profile gets the wrapped shell as WT's trailing commandline, and a matched WezTerm `launch_menu` entry is wrapped around the shell from the entry's args.
- macOS Terminal and iTerm are driven through AppleScript (`osascript`), which runs `cd <folder> && <harness>` in a new window.
- Terminals whose template can't host a command (Warp, Kitty, Ghostty and Alacritty on macOS) return an error that asks for a Profile that hosts a shell.

Harness detection resolves binaries through `doctor.Lookup` without changing the process `PATH`, so it is safe while fetches and clones run.

---

## 5. Credential architecture

<p align="center">
  <img src="diagrams/credential-flow.png" alt="Credential Flow" width="800" />
</p>

<p align="center">
  <img src="diagrams/credential-types.png" alt="Credential Types" width="800" />
</p>

### Token flow

The user picks Token in the account's credential settings → the app shows the provider-specific PAT creation URL with the required scopes → the user pastes the token → the app validates it via the provider API and stores it directly in git-credential-store format in the credential file (`~/.config/gitbox/credentials/<key>`). Before cloning, Gitbox ensures that file matches the resolved credential and passes an empty credential-helper reset followed by the account's store-file helper to Git. The clone URL and process arguments never contain the token. Each clone's `.git/config` gets `credential.helper = store --file <path>` pointing at that same file, so `git push` and `git pull` from any terminal work without GCM.

### GCM flow

The user picks GCM in the account's credential settings → the app runs `git credential fill`, which opens GCM's browser sign-in → the app runs `git credential approve` to persist the result → it tests API access with the GCM token. Clones use HTTPS with the username. Each clone's `.git/config` gets `credential.helper = manager` plus per-host `username` and `provider` and `credential.credentialStore`, making it self-contained. API access extracts the OAuth token via `git credential fill`.

### SSH flow

The user picks SSH in the account's credential settings → the app writes a `~/.ssh/config` entry and generates a key pair (`ssh.key_type`, ed25519 by default) → it shows the public key for the user to register at the provider → it tests the SSH connection. Clones use `git@<host-alias>:repo.git` URLs routed through the SSH config. API access optionally uses a PAT for discovery, stored in the credential file. Each clone's `.git/config` sets an empty `credential.helper =` to cancel any global credential helper.

### Credential type switching

When an account's credential type changes, `ops.ChangeCredentialType` and `ops.ReconfigureClones`:

1. **Remove the old type's artifacts** (`ops.RemoveCredentialArtifacts`).
2. **Update the account config** with the new type and credential sub-object.
3. **Reconfigure every existing clone**: remote URL and per-repo credential config.

What step 1 removes depends only on the old type, so no ghost credentials outlive a switch. `ops.DeleteCredential` runs the same cleanup.

| Old type | Credential file `credentials/<key>` | GCM cached credential (`git credential reject`) | SSH key pair + `~/.ssh/config` host |
| -------- | ----------------------------------- | ----------------------------------------------- | ----------------------------------- |
| Token    | Deleted (the PAT)                   | ---                                             | ---                                 |
| GCM      | Deleted if present (mirror PAT)     | Deleted                                         | ---                                 |
| SSH      | Deleted if present (discovery PAT)  | ---                                             | Deleted                             |

---

## 6. GUI architecture

The Go backend (`cmd/gui/app.go`) exposes methods the Svelte frontend calls through auto-generated TypeScript bindings, wrapped by `cmd/gui/frontend/src/lib/bridge.ts`. Long-running operations (clone, status refresh, pull, mirror discovery) run in goroutines and push progress to the frontend through Wails events.

The startup snapshot initializes the repository rows. Eight workers check local status and send `status:batch` after eight results or 250 ms. The renderer accepts batches for its own pass and configuration revision, preserves other rows, and schedules fetch, mirrors and PR work after the first result or an empty completion. The frontend paints the first batch immediately and groups later results into updates at most 125 ms apart while work arrives. It flushes pending rows at completion and then starts local discovery. A completed sweep also serves blocking `GetAllStatus` callers in configuration order.

Long-running events carry a schema, the host configuration revision, a stable operation ID and a sequence that increases per app instance. The startup snapshot captures the latest sequence together with the configuration. The renderer drops events covered by the snapshot and events from older revisions, and checks that each repo still exists in configuration before updating its row. Reconnecting starts a new host sequence. The RPC relay preserves the metadata and applies its event allowlist and payload filters. I run `go generate ./cmd/gui` to update the TypeScript event types.

When a clone or pull succeeds, the row shows **Checking…** until Git reports the working-tree status. The backend checks that repo and emits `status:one` with the same operation ID. An older check cannot replace the result of a newer operation on the same row.

**Frontend structure:**

- `App.svelte` is the shell of one session: it composes the dashboard and holds layout, modals, navigation and the actions several parts share; `src/lib/session/controller.ts` (`SessionController`) owns its session's event router and listeners, the run bookkeeping they update and the session lifecycle (config load, dashboard snapshot, startup status pass, reconcile and a remote window's connection). App starts it, renders from its stores and applies the window settings a snapshot carries.
- Each session keeps its own store bundle (`src/lib/session/bundle.ts`): the config and what derives from it, the repository states and their summaries, mirrors, pull requests, workspaces, the remote state and the notices. `src/lib/session/active.ts` holds `activeSession`, the bundle the shell shows; the exports of `src/lib/stores.ts`, the notices and the translator are read-only proxies that follow it, so components keep their imports. A controller writes only to its own bundle, and a component that changes session state writes to the bundle of the session its action started in, captured before the first `await`. `src/lib/session/bundle.test.mjs` proves every proxy follows a switch and fails when a file writes through one.
- Each bundle carries its session's id and capabilities. `bridgeFor(bundle)` in `src/lib/bridge.ts` is that session's bridge, and its read-only guard follows the bundle's capabilities, as do `use:ro` and the controls only one kind of session offers (GCM, the folder picker, the fleet recipe, the diagnostics export, the config file in the local editor). `src/lib/session/methods.ts` lists the methods `SessionCall` dispatches. An action that awaits and calls again captures `bridgeFor(get(activeSession))` with the bundle it writes to, before its first `await`; App and its controller use the bridge of App's own session.
- `Window.svelte` is the window: the shell of its default session and, in the main window, where tabs are the default (#389), a tab bar (`components/SessionTabs.svelte`) and one shell per session the session registry (`src/lib/session/registry.ts`) opened beside it. Each tab shows its host, its connection state, its tint and how many repositories need attention there. The host switcher shows this computer in the window's own tab and sends a host through `ConnectRemote` (#388): Go opens it as a tab, reopens its closed tab or shows its open one, and tells the window with `session:focus`, or hands the request to the process that owns the host, and then the window opens no tab. The controller of the default session passes `session:focus` to its shell (`SessionHost.showSession`), which shows that session's tab, and at start `showHeldSessions` (`lib/session/focus.ts`) opens a tab for each session Go already holds, as after a launch with `--open-session`. Go asks for a tab's connection log (`remote:show-log`) right after it shows the tab, before the tab is on screen to hear it, so the window keeps the request (`everySession` in `lib/events.ts`) until the tab's host switcher or connection card shows the log. Each shell builds its session's controller over its own bundle, reads that bundle, calls through that session's bridge and keeps its own layout, banners and modals, so nothing a tab does reaches another. Only the active shell renders its dashboard; a hidden one keeps its timers, its events and its open modals, out of sight, until its tab is chosen again. Choosing a tab makes its bundle `activeSession`, points `events` at its controller's router before its dashboard mounts, and calls `OpenSession` so that Go's active session, which the LOCAL bindings follow, is the tab on screen. Closing a tab keeps its shell mounted while Go keeps the session alive, so reopening it shows its status at once and starts no load; the registry follows Go's list every 30 seconds and before a reopen, and a session Go closed for good unmounts its shell, which stops its controller. The update and the rollback notice belong to the app: only the default session hears the update events, so the window hands its controller's update stores to every other tab's footer, and the default shell's rollback notice stays above every tab, below the tab bar. In pill view (#390) the window keeps the same registry and shells but renders no tab bar and sets no `--tabs-h`: the host switcher in the top bar is the session pill. Through the tabs context (`pill` and `close` in `lib/session/tabs.ts`) it names the session on screen, counts the other open ones, switches in place with the same `open` the tab bar uses and closes the session on screen. The window reads `GetViewMode` once tabs are on and again on each `session:view`, keeping the last answer, so tabs and pill change at once and nothing reloads. In separate windows (#391) `MultiSessionEnabled` is false, so the main window renders only its default shell, with no tab bar and no registry, and each host runs in a remote window of its own.
- `src/lib/components/` holds the dashboard parts (top bar, activity strip, banners, settings panel, sidebar, the Needs attention, All repos, account and Mirrors views, account card and menu, repo tree, rows and detail panel, footer, notices). They render from props.
- `src/lib/modals/` holds one component per modal, each with its own state. App opens a modal through a small exported function and binds only the state it shares, such as the credential flow common to Add account and Change credential. `modals.css` holds the dialog shell, buttons and form controls the modals share; `src/style.css` holds the theme tokens.
- `src/lib/presentation.ts` classifies each repo for its row, rings and counts. The classifier returns the label, colour, Simple kind, primary action, attention rank and pending state in either mode. `src/lib/status.ts` supplies the palette, glyphs and account credential health. `src/lib/views.ts` resolves the saved view and builds the Needs attention list and counts. `src/lib/activity.ts` tracks Fetch all and Pull all runs and their summaries. `src/lib/notice-list.ts` holds the result cards and error messages that replace `window.alert()`, one list per session; `src/lib/notices.ts` shows the active session's. `src/lib/repo-tree.ts` builds the nested clone tree and sorts siblings (`compareRepoKeys`). Each has a `node:test` file.
- Every user-facing string goes through `$t()` from `src/lib/i18n.ts`, which holds the English and Spanish catalogs with the same keys. `createTexts` builds the texts of one session from the host it shows, so a remote session reads the `<key>.remote` variants; the shell's `$t()` follows the active session. A sentence with an inline config key, bold or emphasis stays one catalog entry with `` `code` ``, `**strong**` and `*em*` markers, rendered by `src/lib/Rich.svelte`. `src/lib/i18n.test.mjs` fails on hard-coded template text, on keys missing in either language, and on keys the code asks for that don't exist.

**Layout structure** (the [GUI guide](gui-guide.md) describes each part from the user's side):

- **Tab bar:** in the main window's tabs view, one tab per open session above the top bar, this computer first. Pill view and separate windows show none.
- **Top bar:** the GitBox logo (the sidebar toggle, ⌘B / Ctrl+B on this computer's session), the host switcher (the session pill in pill view), the repo health ring, the mirror health ring (Advanced, when mirrors exist), Pull all and Fetch all, then Delete mode and theme in Advanced, the Simple/Advanced switch and the Settings gear.
- **Experience:** Simple shows plain-language states and hides git detail, Mirrors and the advanced controls; Advanced shows everything. Saved as `global.ui_mode`; new installs start in Simple.
- **Activity strip:** below the top bar while Fetch all or Pull all runs, with its scope and a progress bar.
- **Sidebar:** Needs attention and All repos with their counts, one entry per account (provider logo, health, attention count), Add account, Found on disk (orphans), and Mirrors in Advanced. It folds to an icon rail, is always the rail below 780 px, and remembers the view and the rail in `global.collapsed`.
- **Views:** Needs attention (accounts with a credential to fix, then repos grouped by what they need), All repos (a tree of nested clones per account group, with a container's missing workspace folders as dimmed rows), the account view (account card and its clones), and Mirrors (Advanced only). There is no Workspaces view: workspaces live on their container in the clone tree.
- **Result cards:** what Fetch all or Pull all did, and any action's error, bottom right, above modals.
- **Summary footer:** aggregated counts for repos and mirrors, plus the update pill when a newer release exists.

**Cross-cutting behaviour:**

- **Config auto-backup:** see [Automatic backups](#4-config-format-v5).
- **Window state:** position and size are saved under the window's default session, never the tab on screen (`global.local.window`, falling back to `window`, in the main window, or the remote's own entry in a remote window), and restored on launch.
- **Autostart:** platform-specific registration (macOS launch agent, Windows registry), configurable from the GUI.
- **Create repo:** repos can be created on the provider (under the user or an org) from the account card or menu, with the owner dropdown filled via `OrgLister`.
- **External edits:** when `gitbox.json` changes on disk, the GUI reloads it when the window regains focus.

---

## 7. UX design principles

The user doesn't need to know Git internals: actions are verbs that do what they say.

- **Live feedback:** each repo's status updates as soon as it is known, not in a batch. Long operations show progress, then snap to the final state; Fetch all and Pull all state their scope while they run and leave a result card.
- **Quiet by default:** the UI highlights errors, warnings and repos that need attention; clean repos stay calm.
- **Consistent colours:** status colours match across rings, badges and rows. The [GUI guide](gui-guide.md#automatic-checking) lists what each state and colour means.
- **Predictable behaviour:** lists follow config file order, actions are idempotent, errors say what to do next, and tokens are never displayed.

---

## 8. Security

- **No secrets in the config file.** `gitbox.json` holds only URLs, usernames, folder paths and preference flags. Provider API calls read tokens from credential files or GCM at runtime.
- **PATs** live in gitbox credential files (`~/.config/gitbox/credentials/<key>`), plaintext in git-credential-store format. Unix files use mode `0600` in a `0700` directory; Windows ACLs determine access. The metadata-only permission audit reports exposure and unverifiable permissions without repairing them.
- **GCM OAuth tokens** live in the OS credential store (Windows Credential Manager, macOS Keychain, Linux Secret Service), managed by Git Credential Manager.
- **SSH private keys** are standard `~/.ssh/` files with 0600 permissions.
- **Secret-free clone URLs:** cloning and later git operations authenticate through the per-repo credential helper. URLs and process arguments never contain the token. If a clone fails, Gitbox leaves any remaining destination in place and reports its path without rewriting the origin.
- **Per-repo credential isolation:** each clone's `.git/config` cancels global credential helpers and sets its own, which prevents credential leakage between accounts and ghost credentials from GCM's OAuth refresh tokens.
- **No secrets in output:** tokens are never displayed, not even in error messages. Git and provider errors are built from allowlisted parts, and every error passes one scrubbing boundary before it leaves the process (see [Error boundary](#error-boundary)).
- **Public repository:** tracked files contain no real hostnames, usernames, emails or tokens.

---

## 9. Diagrams

The diagrams live in `docs/diagrams/` as editable `.drawio` files, which open in [draw.io](https://app.diagrams.net/) or the VS Code drawio extension:

- `architecture-overview.drawio`: high-level system components.
- `credential-flow.drawio`: per-type credential resolution flow.
- `credential-types.drawio`: which secrets power discovery, git operations and mirrors per credential type.
- `config-model.drawio`: the accounts, sources, repos and mirrors data model.
