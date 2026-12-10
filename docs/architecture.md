# Architecture

> For contributors: how GitboxApp is put together, which package owns what, and the rules that keep state consistent and secrets out of sight.

## Overview

<p align="center">
  <img src="diagrams/architecture-overview.png" alt="Gitbox topology. On this computer the Svelte window talks through Wails bindings and events to the cmd/gui App, whose session manager gives each session a backend. The local backend calls pkg/ops and the pkg/ packages, which use gitbox.json, credential files, provider APIs and system git and ssh. A remote backend runs ssh to a host, where a hash-checked gitbox-server proxy relays over a private socket to the gitbox-server daemon, which runs the same backend on the host. The window, updater and launchers stay local." width="800" />
</p>

Gitbox is a Go monorepo that builds one desktop binary, `GitboxApp`, on a shared library in `pkg/`. The window is a Wails v2 app with a Svelte frontend. `cmd/gui/` holds the Go side: bindings, sessions, locking, scheduling and events. Flows that touch several packages live in `pkg/ops`; config, credentials, providers, git and status live in the other `pkg/` packages.

The same `cmd/gui` package, built with the `gitboxserver` tag, becomes `gitbox-server`. Remote mode installs that server on another host over SSH and drives it from the local window, so a host's clones are managed with the host's own credentials and config. `GitboxApp` carries the server binaries inside it, so nothing is downloaded.

The app runs only tools already on the machine: `git`, Git Credential Manager, `ssh`, `ssh-keygen`, `ssh-add`, editors, terminals, and WSL on Windows. Gitbox manages identities, credentials and clones; the [README](../readme.md) states the product scope.

## Core concepts

### Accounts, sources and repos

<p align="center">
  <img src="diagrams/config-model.png" alt="Config model, version 6. Config holds Global (roots, credential defaults, client preferences), Accounts (who: provider, URL, username, identity, credential type) and Sources (what: account, folder, root). Each source holds repos keyed org/repo that inherit identity and credential type. The clone path is root / source folder / org folder / clone folder." width="800" />
</p>

An account is one identity on one server. A source is what I clone from an account, and one account can feed several sources, for example two organizations under one login. Repos use `org/repo` keys, and the key becomes the folder structure under a clone root. [config-reference.md](config-reference.md) describes every key, the folder rules, migration and backups.

### Credential model

Each credential type is self-sufficient for its account, and every clone carries its own credential setup in `.git/config`. An empty `credential.helper =` line cancels the global and system helpers, then the type's helper follows. A clone never depends on `~/.gitconfig` for authentication.

- **Token** keeps the personal access token in one file per account, `~/.config/gitbox/credentials/<key>`, in git-credential-store format. Gitbox reads it for API calls, and each clone points `credential.helper = store --file <path>` at it.
- **GCM** sets `credential.helper = manager` with per-host `username` and `provider`, plus `credential.credentialStore`. GCM keeps the secret in the OS credential store.
- **SSH** only cancels the helpers and routes the clone through a `Host gitbox-<key>` entry in `~/.ssh/config`. Discovery can use an optional token kept in the same kind of file as a token account's.

A credential change runs in a fixed order: verify the new credential, save the account, repair every clone, then retire what the old type left behind. A rename stages credential copies, then renames the account folder, before it changes references; a reconcile pass re-links clones whose folder moved before the save. Tidy up moves a clone adopted from elsewhere into its account folder the same way: folder first, config after. The account records a pending `credential_transition`, identifiers only, so an interrupted repair or cleanup resumes. [credentials.md](credentials.md) explains the user side and the cleanup table.

### Desired state and reconcile

`gitbox.json` is the desired state: the accounts, sources and repos that should exist, and the clone roots they live in. Discovery asks a provider which repositories exist and adds the ones the user picks. It only adds, on demand, and never removes.

Reconcile is the counterpart on disk. `pkg/reconcile` reads back which clones exist under the roots, adopts the ones it recognizes in place, re-links moved ones and leaves the rest in **Unmatched clones**. It keeps working-tree files and keeps repos whose clones are missing. Clone paths are compared with each filesystem's own case rules (`pkg/pathkey`), so Gitbox refuses a colliding destination before it places, adopts or re-links a clone.

## Package map

| Package | Owns |
| --- | --- |
| `cmd/gui` | The app: bindings, sessions, preferences, scheduling, fetch planner, events, error boundary; with `-tags gitboxserver`, the server. |
| `cmd/gui/frontend` | The Svelte window (see [Frontend](#frontend)). |
| `cmd/gui/serverbin` | The compressed `gitbox-server` binaries a `serverbin` build carries, each pinned by SHA-256. Its `gen` command runs after `scripts/build-server.sh`. |
| `pkg/ops` | Multi-package operations: account add, rename, delete and discard; credential change and delete; SSH setup; clone planning (`PlanClone`, then `ClonePlan.Run`); discovery; repo creation; clone reconfiguration. |
| `pkg/config` | The v6 file: types, migration, validation, safe save, backups, cross-process guard, client preferences, clone paths, unknown keys. |
| `pkg/credential` | Token files, permission audit, API token resolution, SSH keys and config entries, agent report, per-repo credential config, global GCM helper check. |
| `pkg/provider` | Provider API clients: listing, auth and token expiry, repo creation, organizations, branch heads, pull requests. |
| `pkg/git` | Every git process: runner, typed errors, cancellation, status reads, the history graph, commit and push on the happy path, remote heads, SSH connection reuse. |
| `pkg/status` | Clone states and their priority, root-offline detection, nesting of clones inside containers, each clone's linked worktrees. |
| `pkg/freshness` | Pure fetch policy: which clones need a fetch and why. `pkg/freshness/probe` gathers the facts. |
| `pkg/heal` | Idempotent repair and proof of a clone's `.git/config`, and the unsafe-config check. |
| `pkg/identity` | Per-repo `user.name` and `user.email`, and the global identity check. |
| `pkg/adopt` | Finding untracked clones under the roots and scoring them against accounts. |
| `pkg/reconcile` | The disk reconcile plan: re-link, adopt or leave unmatched. |
| `pkg/workspace` | VS Code `.code-workspace` files of container clones. It never creates or edits them. |
| `pkg/recipe` | Portable fleet recipes: export, import plan and apply. |
| `pkg/gitignore` | The managed block in the global gitignore. |
| `pkg/doctor` | External tool detection, install hints and credential-type prechecks. |
| `pkg/diag` | The anonymized diagnostics bundle and its fail-closed redaction. |
| `pkg/update` | Release check, signature and checksum verification, install, rollback and relaunch. |
| `pkg/terminals` | Per-OS terminal and shell catalog, detection, profiles, Windows Terminal and WezTerm profile matching. |
| `pkg/launch` | Argument templates for launching a profile, and wrapping an AI harness in a shell. |
| `pkg/harness` | The embedded AI harness catalog that drives detection of command-line tools and AI desktop apps, and the per-account harness folders. |
| `pkg/i18n` | Normalizes language codes to `en` or `es`. |
| `pkg/pathkey` | Path comparison under each filesystem's case rules, keeping the stored spelling. |
| `pkg/usererr` | `UserError`, the one error shape allowed to leave the process. |
| `pkg/rpc` | The window-server protocol: framing, client, server, replay, event journal. |
| `pkg/remote` | Running `ssh`, host probe, install and verify, daemon, garbage collection, uninstall. |
| `internal/secretcheck` | Test-only check that flags exported fields that look like secrets. |
| `test/sshd` | The SSH container for remote mode integration tests. |
| `test/fakeforge` | A fake Gitea API and git smart HTTP server for the token canary over SSH. |
| `test/fleetbench` | A benchmark of refresh and **Fetch all** cost on a fixture fleet. |

Three layering rules hold across the map. `pkg/ops` never takes a lock and never calls `config.Save`; a credential switch or a rename persists through a commit callback its caller supplies, and `TestLayeringNoSaveInPkg` fails when a package outside `pkg/config` saves. Every git process starts through `git.Run`. Every `exec.Command` in `cmd/gui` calls `git.HideWindow`, so no console flashes on Windows.

The git runner asks git for English and non-interactive behaviour, bounds the output it keeps, and on cancel stops the whole process tree: a process group with `SIGTERM` then `SIGKILL` on Unix, a Job Object on Windows. Status reads use `git --no-optional-locks`, so background checks never take the index lock. On macOS `GitBin()` prefers Homebrew's git, because GUI apps inherit a minimal `PATH`. Fetch and pull on macOS and Linux reuse SSH connections through a private control-master folder, one per SSH alias. `ssh` bypasses a socket left by a dead master and opens a new connection, and hooks git runs during a fetch or pull inherit the reuse options in `GIT_SSH_COMMAND`, which is harmless.

Save version and Publish are the only writes Gitbox makes to a clone's history, and both stay on the happy path. `git.CommitContext` reads the working tree again, refuses with a typed reason (a detached HEAD, conflicts, an operation under way, partial staging, a selection or HEAD that moved, a signer that would prompt) and otherwise runs `git commit --only` on exactly the selected paths. The message goes in on stdin, hooks run, the account's identity is forced through the `GIT_AUTHOR_*` and `GIT_COMMITTER_*` variables, and the process runs without a terminal, so nothing can prompt. Before a signed commit, a probe signs a test payload through the same runner with a deadline, and a signer that needs input refuses the save instead of hanging. `git.PushContext` runs after a fetch under the same clone gate and transfer slot as **Fetch** and **Pull**: it pushes only when the branch is ahead and not behind, as a plain `git push` of the current branch to its upstream, never forced. A failure keeps its git code (`hook_rejected`, `signing_failed`, `protected_branch`, `push_rejected`, `diverged`, `write_denied`) and no git output. On a remote host both are served mutations that a read-only host refuses.

The provider clients differ in how they authenticate:

| Provider | API | Auth |
| --- | --- | --- |
| GitHub | REST v3, GraphQL | Bearer token; GitHub Enterprise works |
| GitLab | REST v4, GraphQL | `PRIVATE-TOKEN` header; self-hosted works |
| Gitea, Forgejo | REST `/api/v1` | Token, with Basic fallback |
| Bitbucket | REST v2 | Bearer API token; Cloud only |

GitHub and GitLab report token expiry, and the window warns 14 days ahead. Optional capabilities (`RepoCreator`, `OrgLister`, `BranchHeadsProvider`) are type assertions, so a provider adds them one at a time.

## The cmd/gui design

### Bindings and flags

`cmd/gui` exposes the methods the frontend calls through generated TypeScript bindings. [`bound_methods.txt`](../cmd/gui/testdata/bound_methods.txt) lists them by area, and `TestBoundSurface` compares it with the exported `App` methods and the generated files. When I change the renderer API, I update the inventory and regenerate the bindings with `wails build`.

`main.go` reads its flags before Wails starts: `--version`, `--list-server-targets`, `--test-mode`, `--print-timing` and the `--wait-pid=<pid>` an update relaunch passes. `remote.go` adds `--remote <alias>`, `--remotes-window`, `--open-session <id>`, `--show-log` and the test-only `--prefs-file=<path>`. The retired `--experimental-remote` and `--multi-session` are ignored, so old shortcuts still work.

### Backend seam and sessions

`App` does two jobs that I keep apart, so remote mode can run the first on another host:

- **The work** (config, git, credentials, providers) sits behind the `Backend` interface. A session's backend is `localBackend` for this computer and `RemoteBackend` for a host. `SessionManager` holds the sessions, keyed `local` or `remote:<alias>`, and every binding that does work resolves the backend of the session it addresses.
- **The window** (geometry, dialogs, the updater, autostart, launching local apps) is the local shell and never goes through `Backend`. `gitbox-server` hosts its session on a headless shell with no window.

`classification.go` marks every binding, backend-only method and event as LOCAL, REMOTE or MIXED, with whether it changes state on the host. Guard tests check that the table covers everything and agrees with `Backend`. A MIXED binding splits its work: `GetConfig`, for example, returns the backend's config with this computer's preferences laid over it.

What a binding may do depends on its session's capabilities, never on the window process. A local session offers the file manager, folder picker, GCM, autostart, recipes, diagnostics, the update check and the editing of this computer's terminal profiles; a remote session offers the editors, terminals and AI harnesses it opens over SSH. `SessionCall(session, method, args)` runs a REMOTE or MIXED body on any open session, so a call finishes on the session it started in even when the window switches tabs.

The main window shows up to 8 sessions as tabs or a pill. A tab's ✕ disconnects its session. **Close this session** in the pill hides it while its connection and owner lock stay alive for 10 minutes, as long as the SSH master persists. A session is open in one process at a time: it holds an owner lock under the config folder, and a request for it from another process is handed over with `--open-session`. Window geometry is stored under the window's default session, never the tab on screen. At quit the main window saves its open hosts in `global.open_sessions`, in the tab order the window reports with `SetTabOrder`. The next launch reopens them in the background (`restoreSessions` in `restore.go`): it holds each session, announces them with `session:held` so the window adopts their tabs without showing them, and shows the one that was on screen once it connects, unless another tab took the screen meanwhile.

### Client and domain preferences

Part of `global` describes the machine that shows the window, not the host that has the data. `config.ClientPrefs` names those keys: theme, language, pull plan, window, sidebar rail, editors, terminal lists, quick check interval, remotes, remote tint, `local`, session view and open sessions. Everything else is domain data, including the folded account and repo state in `collapsed`.

`cmd/gui` touches client keys only through its preference store. Locally that is the one in-memory config. The Terminals manager is a page of the local session and saves through that store, so its changes reach every menu at once. A remote session keeps preferences in this computer's `gitbox.json`, apart from the backend's config, and refuses to save over a file it could not load. On the server side `config.StripClientPrefs` removes client keys from what it sends and `config.PreserveClientPrefs` keeps the host's own on save, so a host that also runs GitboxApp keeps its theme and editors.

The quick check interval, maximum fetch age, idle sweep, pull plan, sidebar rail and window geometry are per session: `global.local` for this computer and each `remotes[]` entry for a host, falling back to the general keys. One resolver turns them into the planner's settings. A remote session sends its settings to the host with `SetFreshness`, and a daemon keeps them in `state/freshness.json` so they hold with no window connected.

### State ownership and saves

Inside one process `cmd/gui` is the only owner of the config. It holds the session lock while it reads or changes the live config, and it alone saves. Work that runs after the lock is released, such as the system check or SSH setup, takes a detached copy and writes its outcome back through one commit step that applies the change under the lock, saves, and restores the config if either fails. A writer replaces a credential block with a new value instead of writing through a shared pointer.

Several processes can write the same file: the main window, remote windows and a server on the same host. Each fingerprints the bytes it reads. Before saving it takes `gitbox.json.lock`, waiting up to two seconds, and checks the file again. It merges changes that touch only preferences and layout and keeps the latest window geometry. A domain conflict reloads the file and reports that the pending change was not saved. A lock older than 30 seconds is removed only after its owner is confirmed gone. Repair and restore check the file they replace.

### Scheduling and limits

Each session keeps its periodic work in its own task registry: the fleet checks (fetch cycle and pull request refresh, which never runs more often than every five minutes) and, locally, assistant detection every 10 minutes. The window's shell registry holds the update check, every six hours. Closing a session cancels its registry; a remote session attached to a daemon keeps no fleet timer, because the daemon runs the checks.

`limits.go` bounds the work: 20 seconds for one clone's local status, 120 for a fetch or a pull, 15 for the config reads before them, and five seconds of shutdown wait. A clone has no bound and stops when the app closes. Closing the app cancels everything in flight, down to the git processes and what they started.

The local session saves its last status in `status-snapshot.json`, owner-readable and free of error text, URLs and provider output. A snapshot younger than the quick check interval (at least five minutes) and taken for the same config revision paints the rows at the next start.

### Events

Every event goes through one `EventSink`. Each event carries its session; the default session's events stay untagged on the wire. Long-running events also carry the host's config revision, a stable operation ID and a sequence that increases per process. The startup snapshot records the latest sequence with the config, so the renderer drops events the snapshot already covers and events from older revisions. I run `go generate ./cmd/gui` to update the TypeScript event types.

A clone or pull that succeeds shows **Checking…** until its `status:one` arrives with the same operation ID, so an older check never overwrites a newer result. A switch, save or publish has no terminal event: its check arrives as `status:action`, which the window applies at once before it reloads the open clone.

## Fetch pipeline

![Fetch pipeline. Triggers (quick check timer, Fetch all, startup, network recovery, idle sweep, explicit fetch) feed the session planner, which runs the quick check and queues clones per host by priority. The dispatcher runs them under global and per-host slots behind the network guard; each job repairs .git/config, runs git fetch --prune and emits fetch:done and status:one. On a host the daemon runs the same planner. When a server answers again, the network watcher starts a new cycle.](diagrams/fetch-pipeline.png)

Each session has one fetch planner. The quick check timer, **Fetch all**, startup and network recovery run a fetch cycle; an explicit fetch submits one clone. A remote session's planner runs on its host's server.

A cycle first decides which clones need a fetch. `pkg/freshness` is pure policy; a test fails if it imports `os/exec`, `net/http`, `pkg/git` or `pkg/provider`. It watches origin's default branch and the checked-out branch's upstream. A clone whose remote-tracking refs match origin is skipped; a changed head, a gone branch or a missing ref fetches that clone. GitHub and GitLab accounts with a token answer in provider batches. Gitea, Forgejo and Bitbucket use one `ls-remote` per clone, and a batch-capable account without a token fetches. Whenever the check cannot prove a clone unchanged, the clone fetches with a typed reason. A clone whose last fetch (the `FETCH_HEAD` time) is older than the maximum age, 24 hours by default, fetches too. The check assumes the default fetch refspec.

The check's queries share the fetch slots and the network guard, with a 10-second bound each. A timed-out `ls-remote` marks its server lost for the cycle; a timed-out provider request only sends its account's clones to the fallback fetch.

The planner keeps one priority queue per host (explicit fetch first, then changes, fallbacks, maximum age and the idle sweep) and drains it with that host's transfer limit. The dispatcher enforces eight transfers in total and two per host, or the smallest `fetch_concurrency` among the accounts on that host. Fetches, pulls and clone downloads share these slots, and each host drains independently, so a slow host leaves room for the others. Each job runs the one fetch path: repair `.git/config` with `pkg/heal`, then `git fetch --prune`.

The network guard stops work against a server that stopped answering. A reachability check is one TCP connect, bounded to three seconds and reused for 10 seconds. While work is in flight, a monitor connects every three seconds and cancels the work of a server that went down; skipped rows report `git.offline` and return to their previous state. A watcher retries every down server every 30 seconds and starts a fetch cycle when one answers.

The idle sweep is one more planner request. While the session is away (no viewer, or every viewer unfocused or idle for five minutes), it fetches one clone at a time in fleet order, each last fetched at least an hour ago (or half the maximum age), skipping clones that hold a git lock file. Its events carry `background`, so the window shows no spinner.

Around the planner:

- Pull shares the per-path gate of fetch and repair, rechecks the clone and runs `git pull --ff-only --no-autostash --prune`. The **Pull all** preview runs no git command; its plan is rechecked on confirmation and works once.
- The upstream-existence sweep runs four requests at once, 10 seconds each, 30 seconds per sweep, at least 60 seconds apart.
- Each session caches API tokens for at most 10 minutes while the credential stays the same, and never caches a failed lookup.
- Pull request refresh runs two accounts at once and keeps the last good result on failure.

## Remote mode internals

[remote-mode.md](remote-mode.md) explains remote mode from the user's side: hosts, install, daemon, garbage collection, uninstall and error codes. This section covers the design.

### Server and protocol

`gitbox-server` is `cmd/gui` built with `-tags gitboxserver` and `CGO_ENABLED=0`, because a second binary cannot import `package main`. Every file that imports Wails carries `//go:build !gitboxserver`, and the health check builds the server for Linux, macOS and Windows on amd64 and arm64.

`serve --stdio` serves one client on stdin and stdout, `run` is the per-build daemon, and `proxy` relays a connection to it, starting it when none answers. `--version` and `--doctor` report on the host. Stdout carries only the protocol.

- **Framing.** `pkg/rpc` sends JSON-RPC 2.0 behind the LSP `Content-Length` header. A frame holds at most 16 MiB and its headers 1 KiB; a malformed header closes the connection.
- **Handshake.** The server writes four magic bytes and a greeting with version, commit, OS, architecture and PID. The client skips up to 1 MiB of login-shell banner before the magic. Unless version and commit match exactly, the server refuses with `version_mismatch`, so every host runs the window's own build.
- **Requests.** The server answers a closed list of methods with positional parameters and no batches. A mutation outside the list never leaves the client.
- **Heartbeat and replay.** The client pings every 10 seconds and declares the link dead after three misses. Mutations carry a request ID; the server remembers the last 256 results (a daemon for 10 minutes) and answers a repeat from them. Config mutations that run twice fail as `config.exists` or `config.not_found`.
- **Events.** Progress events collapse to one per operation every 100 ms. The output queue holds 1,024 messages and drops progress first, never a `*:done` event or a response.
- **Long work.** Clone and pull run inside their request on the server, so cancelling the request or ending the connection stops the git processes. A clone killed outright is reported as incomplete by reconcile and never removed.

### Daemon

A remote session connects through the host's daemon. It listens on a `0600` unix socket in a `0700` folder, refuses peers of another user and opens no TCP port. It keeps one session for its life, so a dropped connection cancels nothing. Events that end an operation go into a journal of 1,000; a reconnecting client resumes from the last sequence it saw, or learns of the gap. The daemon runs the fleet checks at the interval the last window set, sweeps clones while no client uses it, and exits after 24 hours with no client and nothing running. When the daemon cannot be used, the proxy serves the session itself and names the reason.

On the client, `RemoteBackend` implements `Backend` with one call per method. A call may take as long as its work plus five seconds. After a dead link the session makes up to three attempts, after 2, 5 and 10 seconds, each verified like a first connect, and resumes events from the last one received. A long call whose link dropped asks again with its first request ID, so the daemon answers with the first attempt's outcome.

### SSH bootstrap invariants

- `pkg/remote` runs only the system `ssh` in batch mode and never passes `StrictHostKeyChecking`, `UserKnownHostsFile` or `-F`. The user's configuration and `known_hosts` decide; `TestNoConfigOverrideInProduction` holds that line.
- On macOS and Linux it reuses the user's control master or keeps its own for 10 minutes. The first connect after a lost link ends its own master first (`ssh -O exit`), so it opens a new connection and logs in again. A login still waiting after 75 seconds stops with `ssh_login`, and one slower than three seconds tells the window to point at the agent's approval prompt.
- Each remote command is a one-line POSIX script sent as `sh -c '<script>'` with single-quoted arguments, so any login shell passes it through. Output the client parses follows a `\0GBX\0` marker, so a noisy `.bashrc` cannot corrupt it.
- One command hashes the installed server and starts it only when the hash equals the pin the client carries; the client compares it again. An install checks free space with `df -Pk`, streams the binary to a private temporary file, hashes it with the first of `shasum`, `sha256sum` or `openssl` the host has (`shasum` first, since every macOS ships it), runs it once with `--version` (catching `noexec` mounts) and renames it into place atomically. A wrong final file fails with `hash_mismatch` and is never silently replaced.
- The check catches corruption, a truncated upload and a file replaced by mistake. It cannot stop an attacker already running code as the remote user who swaps the file between the check and the start; against that, the client treats everything the server says as untrusted.
- Everything lives under `~/.gitbox-server` or the remote's `server_dir`, in `0700` folders, never in `/tmp`. A root that is the home or `/` is refused.
- The server collects its own garbage under a `mkdir` lock that works on NFS, removing build folders whose in-use markers went stale. A running server refreshes its marker every 60 seconds, and a marker counts as live for 10 minutes. A collection lock older than five minutes and an upload's temporary file older than an hour count as abandoned. Collection and uninstall touch only names Gitbox creates.

### Secrets on the wire

`CredentialStoreToken` is the one method whose parameters carry a secret. `rpc.SecretParams` marks its position on both ends, neither end logs request parameters, and the token travels once, from the window to the host's credential file. `TestTokenCanary` follows a random token through every credential and repository flow, in process and over SSH, and finds it only there. SSH keys need no marker: the host generates the pair, keeps the private key, and returns only the public key and fingerprints; `TestPrivateKeyNeverOnWire` taps both directions to prove it.

## Frontend

`Window.svelte` is the window: the shell of its default session and, in the main window, the tab bar or pill and one shell per open session. `App.svelte` is one session's shell. A `SessionController` (`lib/session/controller.ts`) owns that session's event router, run bookkeeping and lifecycle: config load, startup status pass, reconcile and a remote connection.

Each session has its own store bundle (`lib/session/bundle.ts`), and `activeSession` names the one on screen. The exports of `lib/stores.ts` are read-only proxies that follow it. A controller writes only to its own bundle, and an action captures its session's bundle and bridge (`bridgeFor`) before its first `await`; a test fails when a file writes through a proxy.

The bridge (`lib/bridge.ts`) wraps the generated bindings and follows the session's capabilities: `use:ro` dims controls that would change a read-only host, and the bridge refuses those calls as a backstop. `lib/events.ts` keeps one Wails subscription per event name and hands each event to its session's router.

- `lib/components/` holds the dashboard parts, rendered from props, including the bottom status bar (`Footer.svelte`). `lib/modals/` holds one component per dialog.
- `lib/status-messages.ts` decides what the two-line status bar shows and in what order; every warning, error and progress message goes there.
- `lib/presentation.ts` classifies each row (label, colour, action, attention rank), `lib/views.ts` builds the views and counts, and `lib/repo-tree.ts` builds the nested clone tree. Each has a `node:test` file.
- `lib/palette.ts` holds the state colours from GitHub's Primer palette for each theme. `style.css` mirrors them as `--state-*` tokens, with their RGB channels and the `--fill-*` emphasis tones for buttons, and `lib/css-colors.test.mjs` keeps the two in step and refuses the retired colours.

Every user-facing string goes through `$t()` from `lib/i18n.ts`, which holds the English and Spanish catalogs with the same keys, `<key>.remote` variants for remote sessions and `<key>.one` for a count of 1. A sentence with inline code or emphasis stays one entry that `Rich.svelte` renders. `i18n.test.mjs` fails on hard-coded text and on missing or unknown keys.

## Security model

### Secrets at rest

- `gitbox.json` holds no secret: only URLs, usernames, paths and preferences.
- Tokens live in plaintext git-credential-store files under `~/.config/gitbox/credentials/`, `0600` in a `0700` folder on Unix, ACL-controlled on Windows. One writer replaces them atomically. A metadata-only audit reports exposure and permissions it cannot verify, without repairing them.
- GCM credentials live in the OS credential store; SSH keys are ordinary `~/.ssh/` files.
- Clone URLs and process arguments never contain a token. A failed clone leaves its destination in place and reports the path without rewriting `origin`.
- The repository's tracked files hold no real hostnames, usernames, emails or tokens.

### Error boundary

An error text that reaches the window, an event or the config file never holds a secret. At the source, `pkg/git` builds every error as a `*git.GitError` with the subcommand, a typed code, a hint and the exit status, and `pkg/provider` builds a `*provider.ProviderError` with the HTTP status, a class, the method and the host. Arguments, git output, URLs, headers and response bodies stay out; only the same package's classifiers, such as `git.IsUpstreamGoneError`, read the raw output. Callers ask the type (`errors.As`, `provider.IsNotFound`) and never match the message.

At the boundary, `toUserError` in `cmd/gui/errors.go` turns any error into a `usererr.UserError`: a code, a catalog hint and a detail scrubbed of credentials and capped at 300 characters. DTO fields and event payloads take `userMsg(err)` or `userText(…)`; a guard test fails when a binding calls `.Error()` itself. Hints are catalog keys, `error.git.<code>` or `error.provider.<class>`, each with English and Spanish entries. The frontend never parses error text: a failed fetch carries its code and host as data.

### Browser funnel and untrusted data

A link or path can come from a host's server, a provider API or the config, so the window treats all of them as untrusted.

- `OpenExternal` is the only code that opens a link. It accepts `https`, or `http` after the user confirms the full address, with a host, no user information, no control characters and at most 2,048 bytes. The frontend reaches the browser only through `lib/external.ts`, and the `funnel` check in `scripts/health.sh` fails on any other use.
- Server and config strings render as text. `{@html}` is allowed only for compile-time markup listed in `health.sh`.
- In a remote window a path names a folder on the host. The client never resolves it, checks its shape, quotes it for the host's shell and opens it only through `pkg/remote`. AI harnesses must pass the catalog allowlist, and a harness folder's variable name comes from this build's catalog, never from the host.
- AI desktop apps (`kind: "desktop"`) are local to the computer that detects them. Detection reads only the filesystem and the registry, never a process or the network: the per-user package repository under `HKCU` on Windows, the bundle in `/Applications` or `~/Applications` on macOS, and the `.desktop` file in the XDG, Flatpak and Snap folders on Linux. The catalog allowlist never accepts a desktop app. `OpenInAIDesktopApp` builds the command line from the catalog row alone (`DesktopApp.LaunchArgv` in `pkg/harness`): the window sends the app's name and a folder, which must be an absolute, existing directory, and the folder only fills the URL-encoded `{folder}` slot of the app's folder link. A remote window refuses the call, the server does not serve it, and remote windows leave desktop apps out of rows and menus.
- Results decode into their Go types, relayed events into the shapes this build emits, and anything unknown is dropped. A remote window takes at most 10,000 repositories and 1,000 accounts.
- A server's error text is scrubbed again on the client, and a code or hint survives only when it looks like an identifier.

## Design principles

- Actions are verbs that do what they say; nobody needs to know git internals.
- Status updates as soon as it is known, long work shows progress, and **Fetch all** and **Pull all** state their scope and report in the status bar.
- Quiet by default: errors, warnings and clones that need attention stand out, clean clones stay calm.
- Lists follow the config file order, actions are idempotent, errors say what to do next, and tokens are never shown.
- Gitbox never deletes a git lock file, and an interrupted pull or clone stays as git left it.
- Each rule on this page has a guard test or a health check behind it.
