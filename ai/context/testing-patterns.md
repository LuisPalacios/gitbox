---
read-when: Before running, writing or changing tests; it holds the per-package test table, test levels, helpers and naming.
---

# Test authoring patterns

How to write new tests for gitbox. Reference this when adding or modifying tests.

Application business logic lives in `pkg/`, so its tests live there too: plain `go test` packages with no UI driver. `cmd/gui` keeps a few tests for the Wails-bound `App` methods.

## Which tests to run

After any code change, always run the relevant tests:

| What changed                                | Command                                                        |
| ------------------------------------------- | -------------------------------------------------------------- |
| `pkg/` (shared library)                     | `go test ./pkg/...`                                            |
| Account/credential/clone flows (`pkg/ops/`) | `go test ./pkg/ops/`                                           |
| Credential logic (`pkg/credential/`)        | `go test ./pkg/credential/ ./pkg/ops/ ./cmd/gui/`              |
| Path identity (`pkg/pathkey/`)              | `go test ./pkg/pathkey/ ./pkg/config/`                         |
| Config logic (`pkg/config/`)                | `go test ./pkg/config/ ./pkg/ops/ ./cmd/gui/`                  |
| Fleet recipes (`pkg/recipe/`)               | `go test ./pkg/recipe/ ./cmd/gui/`                             |
| Diagnostics export (`pkg/diag/`)            | `go test -short ./pkg/diag/ ./cmd/gui/`                        |
| Disk reconcile (`pkg/reconcile/`)           | `go test ./pkg/reconcile/ ./pkg/adopt/ ./cmd/gui/`             |
| GUI bindings (`cmd/gui/`)                   | `go test ./cmd/gui/`                                           |
| Svelte components                           | `npm run test:dom` in `cmd/gui/frontend`                       |
| Update logic (`pkg/update/`)                | `go test ./pkg/update/`                                        |
| Doctor / tool detection (`pkg/doctor/`)     | `go test ./pkg/doctor/`                                        |
| Harness catalog (`pkg/harness/`)            | `go test ./pkg/harness/ ./pkg/launch/ ./cmd/gui/`              |
| Server protocol (`pkg/rpc/`)                | `go test -race ./pkg/rpc/ ./cmd/gui/`                          |
| Fetch decisions (`pkg/freshness/...`)       | `go test -race ./pkg/freshness/... ./pkg/provider/ ./pkg/git/` |
| Embedded server (`cmd/gui/serverbin/`)      | `go test ./cmd/gui/...`                                        |
| SSH bootstrap (`pkg/remote/`)               | `go test -race ./pkg/remote/ ./cmd/gui/`                       |
| Server-side code (`gitboxserver` files)     | `go test -race -tags gitboxserver ./cmd/gui/`                  |
| Unsure what's affected                      | `go test ./...`                                                |

`cmd/gui` tests (and `./...`) need `cmd/gui/frontend/dist` — build the frontend once if it is missing.

The embedded binaries themselves only exist in a `serverbin` build. After `scripts/build-server.sh`, `go test -tags serverbin ./cmd/gui/serverbin/` reads each one back against its pin; the gate lanes run it.

## Remote mode tests

- `pkg/remote` unit tests run everywhere. `fakessh_test.go` points `remote.SetSSHPath` at a fake `ssh` that runs the real remote scripts with the local `sh` in a temp home (POSIX only); `export_test.go` holds the only hooks that add `-F` or wrap the upload, and `TestNoConfigOverrideInProduction` checks the production argv never does.
- The remote launches (#243) are tested with real interpreters, never by comparing strings alone: `TestRemoteTerminalArgv` runs each hostile folder through every shell the host has (`<shell> -c <command>`, as sshd does) with a small `sh` script as the program that prints `$PWD`, and checks for a marker file. A race-built test binary as the helper process is too slow for hundreds of runs; the Windows file uses it only for cmd and PowerShell. In `cmd/gui`, `recordRemoteSpawn(t)` replaces `remoteSpawn`, the one exit of every remote launch, and `attachSession(t, a)` gives an App from `startHostile` a session of `my-server`.
- Files tagged `gitboxserver` (marker, server log) are tested with `go test -race -short -tags gitboxserver ./cmd/gui/`. A `cmd/gui` test that calls the window shell (`startup`, `beforeClose`, the classification and DTO guards) carries `//go:build !gitboxserver`.
- `TestRemoteLifecycle` (`remote_test.go`) builds a remote window's `App` with `remoteApp(t, dial)` and `pipeServer(t, path)`, a dialer that serves a real server over in-memory pipes. Swap `a.remote.dial` for failures and `a.checkAlias` for `ssh -G`.
- Remote mode (#240, #294, #295) has its own seams. `TestHostileServer` (`hostile_test.go`) starts a fake `rpc.Server` with hostile handlers through `startHostile(t, handlers)`; `recordBrowser(t)` replaces `openBrowser`, the funnel's only exit, and `trapPath(t)` puts recording fakes of every launcher first on `PATH`. `TestRemoteWindowReadOnly` checks that a remote window's unserved mutations never reach `answerEverything`'s wire. A method added to `servedMethods` also needs a row in `contractRows` (a read), `mutationRows` (a config mutation) or `repoMutationRows` (a repository mutation, run against two hosts built by `repoHost`), each mutation with its line in `mutationIdempotence`, and a line in `readOnlyCalls` or `mutationCalls` of the sshd tests; `TestIntegrationCallsEveryServedMethod` and `TestServedMutationsHaveIdempotence` fail otherwise. In the frontend every `use:ro` names the bridge calls its control ends in; `ro-names.test.mjs` fails otherwise. `TestBackendContract` answers provider requests with `fakeProvider` and leaves `*:progress` events out, since the wire collapses them.
- The sshd integration tests (`pkg/remote/integration_test.go`, tag `sshd_integration`) run only through `scripts/remote-it.sh` on Linux with Docker: one fresh `gitbox-sshd` container per test on an `--internal` network, the server built with `e2e_sentinel` (its `ran.log` proves a file never ran). `ctOpts{netAdmin, gitDaemon}` gives a container `tc netem` and the 60 MB fixture on `git://127.0.0.1:9418` for the fault tests; `TestCancelReachesBackgroundWork` in `cmd/gui` covers the cancel itself everywhere else, with a shell transport that hangs as a real child of git. The gate runs them in its `remote-it` lane; this Mac has no Docker, so I run them on the `.env` Linux host from a scratch clone. `TestTokenCanary` (`canary_integration_test.go`) copies `test/fakeforge` into its container: a fake Gitea and git over HTTP behind a tokens file, so the token is on no command line the `ps` sampler watches.
- The daemon of #247 has its own seams. In `cmd/gui`, `newDaemonHost(t)` (`server_daemon_test.go`, Linux and macOS) gives a build folder, its state folder and a socket path under `/tmp`, short enough for macOS; `startDaemon` runs `runDaemon` in process, and `daemonConfig.prepare` reaches its `App` and adds handlers; `runProxied` runs the real `runProxy` over pipes; `env.enterErr` forces the fallback to an in-process session. No test changes the working folder: only `proxyMain` and `daemonMain` do. `remote_daemon_test.go` puts `remoteApp` on that daemon through `daemonDialer`, whose `cut()` breaks both pipes as a killed ssh does, and shortens `remoteSession.policy`; a cut during Fetch all goes through `App.RunTask`, the logo bar's path. `frozenLink` stops a link without closing it, and its test runs in `testing/synctest` so the heartbeat's 10-second pings pass in virtual time. In `pkg/remote`, the test binary doubles as a daemon with `GBX_FAKE_DAEMON` (`daemon_unix_test.go`), copied as `gitbox-server` when a host script must recognize it with `ps`. In the sshd lane, `daemon_integration_test.go` turns `Options.Daemon` on with `c.daemonClient`; every other test keeps `serve --stdio`, the path of a session without the daemon. `pgrepF` keeps `pgrep -f` from matching the shell that runs it, and the e2e build accepts fleet intervals of 10 seconds or more, which no window offers, through `testFleetInterval` (`resolveHostFreshness`).
- The real-host lane (#245, tag `remote_host`) runs the same files against a disposable account through `scripts/remote-host-it.sh` (`SSH_REMOTE_MAC_HOST`, `SSH_REMOTE_MAC_KNOWN_HOSTS` in `.env`). The harnesses define `container` twice: `itdocker_test.go` (`sshd_integration`) and `ithost_test.go` (`remote_host && !sshd_integration`). A test runs on a real host only when it is in `hostTests` and its `ctOpts` need no container; port it with the portable helpers (`c.mode`, `c.age`, `c.sha256`, `q`, `c.home()`, `c.scratch()`, `s.root`), never with `stat -c`, `touch -d`, `sha256sum`, `/tmp` or `testHome`. The harness refuses an account without `~/.gitbox-it-host` or the one the tests run from; never point it at a real account. On macOS, `ps -axww` as a plain user lists every user's processes.
- Secrets (#242) have two canaries. The structural one, `internal/secretcheck`, walks every output DTO of `cmd/gui` and the wire types of `pkg/rpc`: a field named like a token fails until it is allowlisted with its exact type and JSON name. The value one, `TestTokenCanary` in `cmd/gui` and in `pkg/remote`, stores a random `gbx-canary-<hex>` and asserts it is everywhere absent but in the one request and the store file, with a positive control for each tap. A canary that passes must also fail with the leak put back (I checked it against an old leak: a token inside a push URL). A test that stores a token, or repairs a clone, sets `XDG_CONFIG_HOME` to a temp dir: `contractConfig` does it, so the credential files of the contract tests never reach the real home. SSH keys (#244) need no marker, because no parameter carries one: `TestPrivateKeyNeverOnWire`, in `cmd/gui` and in `pkg/remote`, taps both directions and both logs through setup, verify, agent report and regenerate, finds no line of either private key, and finds the public keys as its positive control. The `cmd/gui` `TestMain` points `HOME` and `USERPROFILE` at a temp folder, keeping the Go caches, because an SSH setup on a config without `credential_ssh.ssh_folder` writes into `~/.ssh`; in `pkg/ops` and `pkg/credential`, give the config a temp SSH folder.
- `remote_smoke_test.go` (tag `remote_smoke`) drives the client methods against a real host; it needs `scripts/build-server.sh` and `-ldflags "-X github.com/LuisPalacios/gitbox/cmd/gui.version=$VERSION -X github.com/LuisPalacios/gitbox/cmd/gui.commit=$COMMIT"`, because a test binary takes the stamp under the import path.

## Harness checks

For changes limited to `ai/` and its rendered trees, I run `uv run ai/scripts/test_sync.py`, `uv run ai/scripts/test_fixing_markdown.py`, `uv run ai/scripts/test_coordinate_issues.py`, `uv run ai/scripts/test_coordinate_roadmap.py`, `uv run ai/scripts/test_work_issue_access.py`, `uv run ai/scripts/sync.py verify` and `./scripts/health.sh harness markdown shellcheck actionlint`. These changes do not require Go tests or a GUI build; the full health check still runs before a PR. I test formatter selection against temporary fixtures, including rendered targets and symlinks, without formatting the real repository. The harness health gate runs all five Python suites. On POSIX hosts, the formatter suite runs real pinned tools through `pnpm dlx` with global formatters absent from `PATH`, checks harness markers, and compares complete fixture snapshots for unexpected dependency files or check-mode writes. It also runs the Markdown health gate without a frontend build to check clean input, lint findings and malformed configuration. The isolated PATH invokes bootstrap tools at their original paths so package-manager launchers can resolve relative payloads; a fixture covers that behavior. The real-tool checks need pnpm and Node and may populate their cache; Windows skips the restricted-PATH fixtures because they use POSIX shell launchers.

I also assert that the health gate and formatter pin the same markdownlint package. A separate POSIX fixture runs the real `health.sh harness` without `frontend/dist`, records its five uv calls with a stub to avoid recursive tests, and rejects any npm invocation. Its checkout snapshot must remain unchanged.

I test the coordination registry with temporary Git repositories and separate processes: competing claims, required work-unit scope, same-container exclusion, independent-container concurrency, legacy registry preservation, all-or-none batches, recovery fencing, resource exclusion and evidence invalidation. I simulate a finite queue with 15 and four worker slots, refill while peers run, saturation, waiting for integration, recovery without duplicates and the original three-issue batch. I separately test minimal optional work-unit checkbox edits, idempotency, ambiguous references and unrelated text preservation. The tests need no GitHub credentials or live agents. The local gate's macOS and Windows lanes run both coordination suites, and the release workflow runs them on Ubuntu and Windows; I report native results only after one of them runs.

## Bootstrap verification tests

I run `bash scripts/test-bootstrap.sh` or `./scripts/health.sh bootstrap` for installer changes. The fixtures sign local checksums with a throwaway SSH key, check parity with the updater's pinned public key, and reject wrong keys, modified archives/checksums, replayed tags, missing signatures and ambiguous checksum entries. They prove verification precedes extraction, exercise both download paths with local stubs, and check bundled desktop registration and quarantine policy without installing software or touching credentials. The local gate runs the same fixtures on macOS through its health check and directly in the Linux and Windows lanes.

## Health check argument tests

I run `bash scripts/test-health-args.sh` or `./scripts/health.sh selftest` after changing the argument handling or the check list of `health.sh`. It expects exit code 2 with the valid names for an unknown check or option and for `fuzz` without `HEALTH_FUZZ=1`, exit 0 for `-h`/`--help`, and no started check in any case. It also keeps `CHECKS`, the dispatched checks and the help text in step. When I add a check, I add its name to `CHECKS`, its `want` line and the header comment together. The suite also checks that `failures_first` puts a failed `go test`'s `--- FAIL` lines and messages ahead of stderr noise (#346). `HEALTH_SH=<copy>` runs the suite against another version of the script as a negative control.

I run `uv run scripts/test_ui_labels.py` or `./scripts/health.sh ui-labels` after changing `scripts/ui_labels.py`, `docs/.ui-labels-ignore` or a catalog label the docs quote. The suite builds a fake `i18n.ts` and docs tree in a temporary folder and checks that a wrong bold label fails in `readme.md`, `docs/` and `docs/es/`, that each folder uses its own language, that paths, composed labels, placeholders, run-in headings, keys and icons follow the rules in the script's docstring, that an unused ignore entry fails, that an unreadable catalog line fails loudly, and that the checker writes nothing. A wrong label planted in a real doc must fail before I trust a clean run.

I run `uv run scripts/test_readability.py` after changing `scripts/readability.py`, the report-only readability tool that no health check or gate runs. The suite pins English and Spanish syllable counts of known words, the words and sentences of a page with front matter, a heading, a table, code and a link, both formulas on one-sentence fixtures, and the report on a temporary tree, where each page under `docs/es/` is scored as Spanish.

## Git hook tests

I run `bash scripts/test-githooks.sh` or `./scripts/health.sh selftest` after changing `.githooks/`. It checks the patterns of `.githooks/ai-attribution.sh` (AI co-author trailers, session trailers and "generated with" footers flagged; human co-authors and plain tool mentions allowed; the whole `HEAD` history clean), then runs `commit-msg` and `pre-push` in throwaway repositories with an isolated `HOME`. `HOOKS_DIR=<copy>` runs it against another copy of the hooks as a negative control.

## GitHub CLI wrapper test

I run `bash scripts/test-gh-as-owner.sh` or `./scripts/health.sh selftest` after changing `scripts/gh-as-owner.sh`. A fake `gh` on `PATH` checks that the wrapper reads the owner from HTTPS and SSH origins, gives `gh` that owner's token in `GH_TOKEN`, passes arguments and exit status through, never runs `gh auth switch`, never prints the token, and stops before the command when `gh` has no login for the owner. `GH_AS_OWNER_SH=<copy>` runs it against another copy of the wrapper as a negative control.

## Test levels

- **Unit tests** — always run, no credentials needed. Package-level tests in `pkg/`, isolated with `t.TempDir()` and `t.Setenv()`; `cmd/gui` tests call `App` methods directly, without the Wails runtime.
- **Integration tests** — require `test-gitbox.json` at repo root with real provider credentials, through `requireIntegration(t)`. They fail with a clear message when the file is missing and skip with `-short`. Today the only one is the scenario test, `TestScenario_FullLifecycle` in `pkg/ops`: the full account → clone → rename → delete lifecycle against a real provider. Name new ones `TestIntegration_*`.

## Fuzz tests

I keep Go fuzz targets in `pkg/<package>/fuzz_test.go` and small checked-in corpora in `pkg/<package>/testdata/fuzz/<target>/`. Ordinary tests run the seeds; `HEALTH_FUZZ=1 ./scripts/health.sh fuzz` generates mutations for a fixed number of executions per target, about 10 seconds each, with two workers, all ten targets at the same time; `scripts/test-health-args.sh` fails when a `func Fuzz…` target in `pkg/` is missing from that list; an exec count instead of `-fuzztime=10s` avoids the spurious `context deadline exceeded` of Go before 1.26.12 and 1.27.5 (#409). The Linux PR health job opts in. A longer pass selects exactly one target, for example `go test ./pkg/config/ -run='^$' -fuzz='^FuzzDecodeRoundTrip$' -fuzztime=1m -parallel=2`.

`FuzzDecodeRoundTrip` uses external `config_test` to compare repository intent through `status.RepoPath` without an import cycle, and checks migration to `CurrentVersion`. `FuzzStripJSONC` checks no panic, no growth and exact preservation of valid JSON. `FuzzDecodeFrame` in `pkg/rpc` checks that the frame reader never panics or returns a body over its cap, and that an accepted frame survives a write and a second read. `FuzzBranchHeadsResponse` in `pkg/provider` feeds any GraphQL answer to the GitHub and GitLab readers: every query gets an answer or an error, and only valid commit names of requested or default branches come back. `FuzzParseOriginHeads` and `FuzzParseTracking` in `pkg/git` do the same for `ls-remote --symref` and `for-each-ref` output. `FuzzGraphLayout` lays out random histories (merges of any width, several roots, an unsaved changes row) and replays the lanes row by row, for the whole history and for a first page. I keep a minimized failure in the target's corpus after fixing the cause, retain example tests with distinct assertions, and leave the generated fuzz cache untracked.

`FuzzRepoPath` checks absolute results and lexical containment within the selected default/source/repo root for absolute roots and safe relative components. The relative-path domain allows empty and nested paths but excludes parent segments, backslashes, NUL and leading tildes. Separate branches check absolute clone overrides and one leading `../` followed by a safe relative path. Native temporary-root seeds keep the property active on Windows and POSIX. This is a test boundary, not config validation or a symlink guarantee; arbitrary accepted configs can still escape roots or resolve relatively.

## When adding features or fixing bugs

- Add or update tests that cover the change. Check the helpers below before writing new ones.
- `pkg/` changes: add package-level tests. Account, credential, clone and discovery flows go in `pkg/ops` (helpers: `isolate`, `makeClone`, `gitRun`).
- Flows that need real credentials or API calls: gate them with `requireIntegration(t)`, or extend `TestScenario_FullLifecycle` with a new step.
- GUI binding changes: add `cmd/gui` tests that build an `App` and call the method.
- Keep packages cacheable: a test that lists or opens a regenerated repository folder (such as `cmd/gui`, through `os.ReadDir`, `filepath.Glob` or `t.Chdir`) keys Go's test cache on every entry there, so the package reruns on every gate. The `cmd/gui` tests run from an empty folder of their own (`TestMain`): read cmd/gui's own files from the test binary with `goSources`, `readSource` and `readPkgFile` (`cmd/gui/sources_test.go`; the GUI build rewrites `frontend/wailsjs` with a new date), reach other repository files through `repoPath`, never set `exec.Cmd.Dir` to a repository folder (use `go -C`), and change folders with `chdirForTest`.

## Test infrastructure files

- `pkg/ops/ops_test.go` — isolation and git helpers for the account, credential, clone and discovery service layer
- `pkg/ops/fixture_test.go` — `test-gitbox.json` loader and fixture helpers for integration tests
- `pkg/ops/scenario_test.go` — `TestScenario_FullLifecycle`, the end-to-end run against real providers

## Package unit tests (`pkg/...`)

Unit tests never touch the real home directory, git config, or network. Use `t.TempDir()` for every path and `t.Setenv()` for every environment override, so cleanup is automatic.

```go
func TestRenameAccount_Something(t *testing.T) {
    _, cfg := isolate(t)                            // temp XDG_CONFIG_HOME, git global config, ssh folder
    if err := AddAccount(cfg, "old", testAccount("token")); err != nil {
        t.Fatal(err)
    }
    if err := cfg.AddRepo("old", "alice/repo", config.Repo{}); err != nil {
        t.Fatal(err)
    }
    makeClone(t, cfg, "old", "alice/repo", "https://github.com/alice/repo.git")

    if err := RenameAccount(cfg, "old", "new"); err != nil {
        t.Fatal(err)
    }

    // Assert on the config struct, then on disk: the clone moved with the
    // account, so look it up again with PlanClone and inspect it with gitRun.
    if _, ok := cfg.Accounts["new"]; !ok { t.Error(...) }
}
```

### `pkg/ops` helpers

- `isolate(t) (root string, cfg *config.Config)` — points `XDG_CONFIG_HOME`, `GIT_CONFIG_GLOBAL` and the SSH folder at a temp dir, sets `GIT_CONFIG_NOSYSTEM=1`, returns an empty current-version config whose only root (`global.roots`) is `<root>/git`
- `testAccount(credType) config.Account` — a GitHub account (`alice`) with the given default credential type
- `gitRun(t, dir, args...) string` — runs git in `dir` with `git.Environ()`, fails the test on error, returns trimmed output
- `makeClone(t, cfg, sourceKey, repoKey, origin) string` — `git init` at the planned clone path with the given `origin`, returns the path

### `pkg/update` helpers

- `releaseServer{...}.start(t)` — an `httptest` server for one fake release: artifact, `checksums.sha256` and its `.sig`, each with an optional failing status; `artifactHits` counts artifact downloads
- `release(t, srv, withChecksums, withSig)` — the `ReleaseInfo` for that server, tagged `testTag`
- `isolateTemp(t)` — points the temp dir at a fresh directory, so a refused update can be checked for leftovers
- `newTestSigner(t)` — an in-process ed25519 key that writes `ssh-keygen -Y sign` compatible signatures (`sign(t, tag, checksums, namespace, hashAlg)`); `useAsReleaseKey(t)` makes `DownloadRelease` trust it for one test
- `testdata/*.sig` — signatures made by real `ssh-keygen` (private key discarded), proving the verifier reads what OpenSSH writes. To add one, sign `"gitbox v9.9.9\n" + testdata/checksums.sha256` with a throwaway key and commit only the `.pub` and the `.sig`; `.gitattributes` keeps the bytes exact

Other packages follow the same idea with their own local helpers. Prefer table-driven tests for parsers, URL handling and status logic.

### Replacing git and HTTP in a test

- `git.SetRunnerForTest(t, runner)` replaces the runner that starts every git process, and restores it when the test ends. A runner implements `Run(ctx, git.Request) (git.Result, error)`. Read the exit status from `Result.ExitCode` or `GitError.ExitCode`, never from the error's type. `pkg/git/runner_test.go` has a scripted `fakeRunner` and `TestRunnerContract`, the table that both the real runner and the fake must pass; extend the table when the fake learns something new.
- `provider.SetDoerForTest(t, doer)` replaces the client that sends every provider API request.
- Both setters change package state: a test that uses one must not call `t.Parallel()`.
- File operations with failure tests are passed in instead: `saveWithFiles` in `pkg/config` and `replaceOps` in `pkg/update`. Follow that style for new ones.

## GUI binding tests (`cmd/gui/`)

`TestBoundSurface` compares every exported `*App` method and both generated Wails binding files with the documented inventory in `cmd/gui/testdata/bound_methods.txt`. Update the relevant group and give each new renderer binding a one-line purpose. Regenerate the bindings with `wails build` in `cmd/gui/`.

Build the `App` struct directly and call the bound method. No Wails runtime, no window:

```go
func TestSomething(t *testing.T) {
    dir := t.TempDir()
    cfg := &config.Config{Version: config.CurrentVersion, Global: config.GlobalConfig{Folder: dir}, ...}
    a := &App{cfg: cfg, cfgPath: filepath.Join(dir, "gitbox.json"), mu: sync.Mutex{}}

    a.syncEditors()

    // Assert on a.cfg and on the config file at a.cfgPath.
}
```

For a test that needs the backend and the client apart, `newTestApp(backend, localPath)` (`prefs_test.go`) builds an `App` whose client preferences live in their own gitbox.json, `fileBackend(t, path)` gives it a backend that owns a different file, and `seedConfig` writes either one. Set `a.windowGeom` to run `beforeClose` without a Wails runtime.

For a test that needs a `gitbox-server` and its client joined, `serveRemote(t, path, extra)` (`backend_contract_test.go`) starts the server on a config and connects a `RemoteBackend` to it over in-memory pipes; `extra` adds handlers only that test needs, and `link.Sent` holds every byte the server wrote. A method added to `servedMethods` needs a row in the table of `TestBackendContract`, which runs it against the local backend and the remote one and fails when it is missing. In `pkg/rpc`, `connect(t, newServer(handlers))` (`harness_test.go`) does the same one level down.

Keep business logic out of `cmd/gui`: if a test needs more than the `App` glue, the logic belongs in `pkg/` and the test goes with it.

## Refresh concurrency tests

I inject refresh work through `refreshHooks` in `cmd/gui` tests and use channels to coordinate overlapping callers. I assert shared active work, bounded follow-ups, event ordering, cancellation, and rejection of stale results without starting Wails. The quick check has its own hooks (#435): `local` replaces `probe.ReadClone`, `heads` builds the `freshness.Sources` from the accounts and the session's `probe.Limiter` (a fake must run its queries through that limiter, as `fakeOrigin` in `planner_test.go` does, or the query bound and the lost set go untested), `token` replaces the API token resolution and `planned` sees each job submitted to the fetch planner. With hooks set and `local` nil no clone's refs can be read, so every clone fetches, which keeps older refresh tests unchanged. The idle sweep (#436) reads each clone's last fetch time and lock through `sweepRead`; its tests run in `testing/synctest`, so hours of idle age pass in virtual time, and they make the window away with `App.SetWindowAway` after `a.sessions()` has attached the window as the local session's viewer. I use local HTTP servers for provider deadlines and cancellation. I isolate Git config and token files, and use `GIT_TRACE2_EVENT` to count real pre-fetch Git processes rather than mocking the config wrappers.

For deterministic overlaps, `pkg/git/testutil` provides a scripted runner adapter and a channel barrier that announces entry. I use it in `cmd/gui/schedules_test.go` to pause a scan, clone or fetch while a binding changes the config, then check the persisted state. For real Git credential waits, `pkg/git/credential_schedule_test.go` uses a temporary bare repository, loopback HTTP and a helper that signals entry before blocking. I use file-operation seams in `pkg/config/save_fault_test.go` to inject errors after writes, sync and rename. On macOS and Linux the default health check runs `go test -race -short ./cmd/gui/ ./pkg/config/ ./pkg/git/...` at the same time as `go test -short` over every other package; the race pass replaces the plain run of those packages. Windows keeps one plain pass over everything.

## Frontend tree and status tests

I run `go generate ./cmd/gui` after changing an event DTO. `TestEventTypesGenerated` checks the committed TypeScript definitions, `TestCloneCompletionPublishesDirtyWorkingTree` exercises a real post-checkout hook, and `events.test.mjs` covers stale events, reconnects and correlated status results.

I test incoming history in `pkg/git/incoming_test.go` with isolated local Git repositories, including diverged branches, differently named upstreams, long lists and unchanged working files. `cmd/gui/repo_detail_test.go` checks that incoming commits and local-file details coexist and refresh after an update. `src/lib/repo-detail.test.mjs` uses deferred promises to check out-of-order loads, cancellation, refreshes and errors without Wails or a browser.

I test the History graph (#548) in `pkg/git/graph_test.go` on a fixture with a feature merge, an octopus merge, a second root, an unpublished and an incoming commit and a detached HEAD: each commit appears once with its parents, and `checkLayout` replays the lanes. The partial clone test removes the promisor remote and hashes every file of the clone before and after the read. `cmd/gui/repo_graph_test.go` covers the binding on a normal and a read-only host. `src/lib/graph.test.mjs` checks the lane curves, pills and next step; `history.dom.test.mjs` checks the rows, Git terms, paging and the virtual list, and `session-tabs.dom.test.mjs` a host's graph. The "You are here" jump control (#570) has pure cases in `graph.test.mjs` (`herePlace`, `hereScrollTop`) and mounted ones in `history.dom.test.mjs`: direction without a distance, the centred scroll target with and without reduced motion (a stubbed `scrollTo` and `globalThis.matchMedia`), the flash, **Most recent**, the track mark and the pages read when HEAD is not loaded yet. The split divider has `src/lib/split.test.mjs` for the bounds and steps, tied to the Go constants and the schema, and `dashboard.dom.test.mjs` for the drag, double-click, debounced key steps, the restored share and the cover a too-narrow window derives, with a stubbed `getBoundingClientRect` on `.clones` and a fake `ResizeObserver` because jsdom has no layout. Both read the minimums from `split.ts`, so changing `LIST_MIN_PX` needs no test edit; the cover test also sets `--list-min` on `.clones` to prove the live minimum moves the edge and the bounds.

I test the History's version detail (#574) in `pkg/git/commit_detail_test.go` on the graph fixture plus a tag on a merge and a version authored with another email that renames a file and adds a binary one: each block, a merge's parents and their lines (a deleted branch leaves its line unnamed), the root version, the 500-file cap and refused names. The partial clone case removes the promisor remote, reads a version whose parent blob was never fetched, expects the files block unavailable with the rest read, and hashes the clone before and after. `cmd/gui/commit_detail_test.go` covers the author comparison and the binding on a normal and a read-only host, `TestCommitWebURL` each provider's page, and the `GetCommitDetail` row of `TestBackendContract` the same detail over a remote session. `src/lib/versiondetail.test.mjs` ties the sizes to the Go constants and the schema and checks the fallback, the clamps and the words; `version-detail.dom.test.mjs` opens, moves and closes versions, keeps the menus and the unsaved row's save panel, checks the blocks and actions, the switch and the preference, the dividers' limits, steps and resets, and the narrow fallback with a stubbed `clientWidth` and a fake `ResizeObserver`. The full-width place (#580) has pure cases in `versiondetail.test.mjs` (`placeIn` with a stage height, `clampDock`) and mounted ones in `version-detail.dom.test.mjs`: without a dock the switch keeps two places and a saved `full` shows below; with a dock passed through the render `context` (`DETAIL_DOCK_KEY` from `testing/entry.ts`) the detail moves into it, its bottom-counted divider steps, clamps and resets, and a short stage (stubbed `clientHeight` on `.clones-stage`) or a removed dock brings it back below the graph. Changing clones (#580) is one mounted case too: with the detail open, the next clone opens its newest version, a clone I return to reopens the version it kept after loading its older page again, and a closed detail stays closed; the memory lives in `lib/historydetail.ts`, per session and clone.

I test the account folder rename (#634) in `pkg/ops/account_folder_test.go` on temporary roots: the folder follows a new key, a missing folder moves nothing, an explicit or shared `folder` stays, an existing destination refuses the rename before anything changes, a case-only rename goes through an intermediate folder, an interrupted rename resumes, a busy folder is retried, and moved clones keep their `~` paths, `ignored_clones` entries and linked worktrees (with `HOME` set to a temporary folder). `pkg/reconcile` re-links clones moved before the save. `cmd/gui` serves the preview as `AccountRenamePlan`, and `edit-account.dom.test.mjs` checks the folder row, the warning, **Cancel**, **Rename** and a refused conflict.

I test tidying clones into the account folder (#635) in `pkg/ops/clone_tidy_test.go` on temporary roots: which clones qualify (an absolute `clone_folder` outside the folder, a custom root, a clone already inside, a nested clone, a container, an offline root and a clone not on disk), a move with linked worktrees inside and outside the clone that removes emptied parents and keeps a non-empty one, a refused existing or tracked destination, a move that finished before its save, and unknown clones. `cmd/gui` serves `CloneTidyPlan` and `TidyClones`, and `AccountLocations` counts where an account's clones live for Account check, served as `AccountCheck`. `tidy-clones.dom.test.mjs` checks that the card shows no hint, the account menu's **Account check…**, the account page's Check list (problems first, each action, **Check again**), the Tidy up panel under its row, opened by the clone menu narrowed to that clone, the panel's rows and reasons, and the report after **Move**: the moved clones, then the rest under **Not moved**, with **Close** alone. `edit-account.dom.test.mjs` runs the Settings section on the account page: the folder, the rename warning, **Back**, **Cancel** and **Save**, the session name and the switch to Check.

I test Save version and Publish (#550) in `pkg/git/commit_test.go` and `push_test.go` against throwaway repositories with a local bare remote, never the network. A config identity that differs from the account proves the forced identity (with a positive control), a multiline non-ASCII message comes back byte for byte, and a rename, an unborn branch, a failing pre-commit hook (its canary output stays out of the error) and bare `pre-receive` hooks for protected and write-denied pushes cover the refusals. The signing probe runs the test binary itself as a fake signer through `GITBOX_TEST_FAKE_SIGNER` (`ok`, `needs-input`, `hang`). `TestSaveAndPublishNeverForceAndNeverPrompt` records every argv and checks no force, no `--no-verify`, no `+` refspec, `NoTTY` on the commit and a non-interactive environment. `cmd/gui/save_publish_test.go` covers the bindings: the happy path, the upstream confirmation, an unsafe identity, a read-only host and failures that carry codes without output. `src/lib/save.test.mjs` checks the pure helpers and `save-publish.dom.test.mjs` the strip, the Changes tab form, the confirmation, the locks and the terminal hand-off.

I test the default-branch file reader in `pkg/git/refs_test.go` against git's own lookup on real clones, counting processes with a wrapping runner, and the status sweep's one process per clone in `pkg/status/processes_test.go`. SSH connection reuse runs the real OpenSSH client in `pkg/git/sshreuse_integration_test.go` (macOS and Linux) against a loopback `golang.org/x/crypto/ssh` server that counts connections. A wrapper `ssh -F <fixture config>` comes first on `PATH`, with the Homebrew folders after it so `Environ()` does not put them in front, and `sshControlDir` points at a short folder under `/tmp`, because `t.TempDir()` on macOS is too long for a socket path. While waiting for a master to exit, I watch the socket folder and `pgrep`, never `ssh -O check`: each check is a client of the master and restarts its persistence. The server must end a held command when the client goes away, as sshd does, or the master never goes idle.

I run `npm test` from `cmd/gui/frontend` for pure clone-tree regressions, including cross-source ownership, duplicate prevention, nested collapse state, alphabetical order, and recovery from stale parent references. `src/lib/status.test.mjs` covers the status icons, palette and account health in `src/lib/status.ts`, and that each icon name has its file in `assets/svg/ui/`, `src/lib/presentation.test.mjs` checks `src/lib/presentation.ts` across all statuses, branch identities and display modes, `src/lib/views.test.mjs` the view resolution and Needs attention list in `src/lib/views.ts`, `src/lib/activity.test.mjs` the Fetch all and Pull all runs in `src/lib/activity.ts`, `src/lib/theme.test.mjs` the provider colours in `src/lib/theme.ts`, and `src/lib/notices.test.mjs` the result cards in `src/lib/notice-list.ts` (it uses `mock.timers` for auto-dismiss and makes a fresh list per test with `createNotices`). `src/lib/css-colors.test.mjs` fails on any `color-mix()` in the frontend sources, comments aside, and recomputes each mixed token of `style.css` in both themes; a new mixed token needs its line in `RECIPES`. `src/lib/no-pictographs.test.mjs` (#619) fails on any emoji, dingbat or shape character in a `.svelte`, `.ts` or `.css` source, literal, as an HTML entity or as an escape, outside the typography of its `ALLOWED` list; a picture becomes a UI icon instead. A fixture case proves it flags each encoding and lets typography and comments through. `src/lib/contrast.test.mjs` (#580) holds `--text-primary` and `--text-repo` to 7:1 and `--text-secondary` and `--text-muted` to 4.5:1 on `--bg-base`, `--bg-card` and `--bg-hover` in both themes, and fails on forced `-webkit-font-smoothing: antialiased`; `lib/tint.ts` mirrors the tokens and `tint.test.mjs` checks the mirror. The Copy path entry (#580) has mounted cases in `worktree-rows.dom.test.mjs` with a stubbed `navigator.clipboard`: a clone and a worktree copy their path with a success notice, a refused clipboard reads as an error notice, and a clone without a path offers no entry. `src/lib/i18n.test.mjs` reads the catalogs from the `i18n.ts` syntax tree, checks that `en` and `es` share keys and placeholders and that every literal `$t('…')` and `<Rich key>` key exists, and scans every `.svelte` template with `svelte/compiler` for hard-coded text; when it flags a string, I move the string to `i18n.ts`, or mark verbatim content with `<code>` or `translate="no"`. To run the translator itself, it bundles `i18n.ts` with the session modules it imports through vite; that is how it checks that the active session's texts and each session's own texts read each `<key>.remote` variant with `{host}` filled in, and that a count of 1 reads the `<key>.one` variant, which every count on the result card has. Each other test file transpiles its TypeScript module with `typescript` and imports it from a data URL, so the module under test must have no runtime imports. I keep these tests independent of Wails and credentials. `scripts/health.sh frontend-test` runs the same suite.

## Frontend component tests

I add `*.dom.test.mjs` under `cmd/gui/frontend/src/lib/components/` for behavior that needs real mounted Svelte components. `npm test` runs both the pure Node and DOM suites. I use `testing/mount.mjs` with Node's test runner, jsdom and Svelte Testing Library. I use `testing/fakeBridge.ts` to script generated Wails binding replies and emit typed envelopes while keeping the real bridge and event router active. A component rendered alone, without `App` or a SessionController, never releases its events from the startup queue: I make `events` follow a router past startup first (`const router = createEventRouter(sessionEvents.forSession('')); router.snapshot(0, () => 0); events.follow(router)`, all exported by `testing/entry.ts`), as `first-project.dom.test.mjs` does. I use fake accounts and tokens, resolve in-flight calls explicitly, and assert on the rendered UI and cleanup. `UIIcon` marks each icon with `data-icon`, and `iconText` in `testing/icons.mjs` reads a node's text with each icon as its name in brackets (`( main [arrow-up]1 )`); `hintKeys` reads a hover help's key line the same way. The row-width test uses the mounted text, narrow-content CSS and a monospace estimate since jsdom supplies no layout. I use the packaged Wails smoke and the native webview for platform behavior and actual rendering. `src/lib/session/controller.test.mjs` bundles the SessionController with vite, as `mount.mjs` does, gives each case a store bundle of its own and drives its handlers through the controller's own event router, over a fake runtime subscription, and a fake bridge without a DOM. To prove that sessions stay apart, I build two controllers over one runtime with `createSessionSubscriptions` and give them interleaved events with overlapping sequences. `src/lib/session/bundle.test.mjs` switches `activeSession` between two bundles and proves every proxy of `src/lib/stores.ts` follows; its source scan fails when a file writes (`.set`, `.update`, a `$store` assignment or a `bind:`) to a proxy it imports. A test that needs session state writes to a bundle: `defaultBundle` (exported by `testing/entry.ts`) or `get(activeSession)`. `src/lib/session/bridge.test.mjs` bundles `lib/bridge.ts` over a fake `window.go.main.App` and proves calls stay on their session: a call on session A that ends after the switch to B lands only in A's bundle. `testing/fakeBridge.ts` serves `ListSessions` (a remote session when `GetWindowMode` answers `remote`) and `SessionCall` (it runs the named binding's response and records the call under that name with its `session`), so a test answers a call the same way on any session. To test controls that follow a session's capabilities, I make a `createStoreBundle('remote:<alias>')` with `REMOTE_CAPABILITIES` active (both exported by `testing/entry.ts`). `terminals-page.dom.test.mjs` (#598) does so for Manager in Preferences › Terminals, which opens the Terminals page locally and stays off with its reason on a host, and drives the page's edits and back action; `TestTerminalsPageSaveKeepsOtherChanges` and `TestRemoteSessionRefusesTerminalProfiles` in `cmd/gui/prefs_test.go` cover the save and the refusal in Go. `testing/fakeBridge.ts` answers `MultiSessionEnabled` as Go does: `true` for the main window (no `GetWindowMode` answer, or `main`) and `false` for the other windows, so a mounted `Window` shows its tab bar by default (#389); its fourth argument answers one session's `SessionCall`s before the shared responses, so two tabs can hold different data (`session-tabs.dom.test.mjs` mounts `Window` from `testing/entry.ts`). Its `ConnectRemote` answer does what Go does with tabs: it opens the session and emits `session:focus`, or opens nothing for a host another process owns. jsdom keeps hidden text in `textContent`, so a tab test looks for dashboard text, which only the active shell renders. Its `openWindow` takes a `view` (`tabs` or `pill`, what `GetViewMode` answers) and returns `setView`, which emits `session:view` as `SetViewMode` does; in pill view `pill()` is the host switcher's trigger of the session on screen. `src/lib/session/registry.test.mjs` bundles the tab registry with the real bridge and controllers over a fake Wails App and proves each session opened beside the default one keeps its own calls and events. In Go, `pipeServer` takes optional `prepare` hooks that replace a test host's handlers, such as a fetch-all held until the test releases it (`session_multi_test.go`).

## Integration tests and the fixture gate

Integration tests run real provider operations with credentials from `test-gitbox.json` at the repo root (copy `json/test-gitbox.json.example` and fill it in). The gate is `requireIntegration(t)`:

- `go test -short` — skips every integration test
- full run without the file — fails with instructions, so a full run never passes silently without coverage
- with the file — exports each account's `_test.token` as `GITBOX_TOKEN_<KEY>`, points `GIT_SSH_COMMAND` at the fixture's isolated SSH folder, and rejects fixtures whose `ssh_folder` is `~/.ssh` or with a root in `global.roots` that is the real gitbox config dir

```go
func TestIntegration_Something(t *testing.T) {
    fixture := requireIntegration(t)
    acctKey, srcKey, repoKey, ok := fixture.firstAccountWithRepos()
    if !ok { t.Skip("no account with repos and token in test fixture") }
    acct := fixture.Config.Accounts[acctKey]

    // Build a throwaway config in t.TempDir() with the real account,
    // then exercise pkg/ops against it.
}
```

### Fixture helpers

- `fixture.Config` — the parsed gitbox config from `test-gitbox.json`
- `fixture.Tokens` — map of account key → test token
- `fixture.firstAccountWithRepos() (accountKey, sourceKey, repoKey string, ok bool)` — first source (sorted) with repos whose account has a token

## Scenario test (`TestScenario_FullLifecycle`)

`pkg/ops/scenario_test.go` drives the library through the whole lifecycle as ordered subtests: add accounts → credential check → discover → add repo → clone → status → pull and fetch → update account (reconfigures clones) → re-clone → rename account → delete everything. A `persist(t)` closure saves and reloads the config after each step, the same way the GUI persists after every action, so each step also proves the config round-trips through disk.

Add a new lifecycle step as another numbered `t.Run("NN_name", ...)` in order, not as a separate scenario.

## Test isolation

- `XDG_CONFIG_HOME` → temp dir (`isolate`, or `t.Setenv` in the scenario)
- `GIT_CONFIG_GLOBAL` → temp file, `GIT_CONFIG_NOSYSTEM=1`
- `global.roots` → `[<tmpDir>/git]`
- `credential_ssh.ssh_folder` → `<tmpDir>/ssh` (fixture: its own isolated folder)
- Config → `<tmpDir>/gitbox/gitbox.json`; credentials → `<tmpDir>/gitbox/credentials/<accountKey>`
- Never fall through to the real `~/.config/gitbox/gitbox.json` or `~/.ssh`
- The pre-push hook scrubs `GIT_DIR` and friends before running tests; tests that shell out to git must not depend on them either
- AI harness detection is stubbed: `cmd/gui` tests swap `harnessLookupFn` via `stubHarnessLookup(t, map)` and `pkg/harness.Sync` tests use a map-backed `fakeLookup` — never let a test probe the real host for harness binaries.
- AI desktop app launches are stubbed: `cmd/gui` tests call `recordDesktop(t, goos)`, which swaps `startDesktop` for a recorder and sets `desktopGOOS` so every OS branch runs on every host; the Linux fallback swaps `desktopLookPath` and `desktopProbeFn`. `pkg/harness` tests check `DesktopApp.LaunchArgv` per OS with no process at all. Never start a real desktop app from a test.

## Naming conventions

- Unit tests: `TestXxx_Yyy` (e.g., `TestRenameAccount_MigratesEverything`)
- Integration: `TestIntegration_Xxx`
- Scenario: `TestScenario_FullLifecycle`
