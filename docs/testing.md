# Testing

> For contributors: which tests exist, where they live, how I run them safely, and the checklists I follow before a PR and before a release.

Three words come back on this page. The health check is `./scripts/health.sh`, which runs every linter, analyzer and quick test suite. The local gate is `./scripts/gate.sh`, which runs the health check, the tests and the build on macOS, Linux and Windows for one commit. The fixture is `test-gitbox.json`, a private config with test tokens. The [local gate](local-gate.md) page owns the gate, the git hooks and CI.

## Test levels

- Package unit tests live under `pkg/`. They need no setup or network, and `t.TempDir()` and `t.Setenv()` isolate them.
- GUI tests live under `cmd/gui/`. They call `App` methods without a Wails window.
- Frontend tests run with `npm test`: Node tests and jsdom component tests, without Wails or credentials.
- Remote mode integration tests use the `sshd_integration` and `remote_host` build tags. [Remote mode tests](#remote-mode-tests) explains them.
- The scenario test, `TestScenario_FullLifecycle` in `pkg/ops`, runs 11 ordered steps against a real provider, from adding an account to deleting everything. It needs the [fixture](#the-test-fixture), and `-short` skips it.

Everything outside `pkg/` embeds the built frontend, so it needs `cmd/gui/frontend/dist`. `wails build` creates it, and so does this:

```bash
(cd cmd/gui/frontend && npm ci && npm run build)
```

Expected result: `cmd/gui/frontend/dist/index.html` exists.

## Where tests live

- `pkg/<package>/*_test.go`: one suite per package. Six packages also have `fuzz_test.go` and its `testdata/fuzz/` seeds. `pkg/ops` holds the scenario and its loader, `fixture_test.go`.
- `pkg/remote`: a fake `ssh` (`fakessh_test.go`), the sshd tests (`*integration_test.go`, with the harness `itdocker_test.go`) and the real-host harness `ithost_test.go`.
- `cmd/gui/*_test.go`: bound methods, the server contract, read-only checks, the daemon and `remote_smoke_test.go`. `desktop_launch_test.go` records AI desktop app launches for every OS through a fake launcher, so no real app starts.
- `cmd/gui/serverbin/`: checks each embedded `gitbox-server` against its pinned SHA-256.
- `cmd/gui/frontend/src/lib/**/*.test.mjs`: frontend logic. `components/*.dom.test.mjs`: component tests.
- `internal/secretcheck`: fails on any output field named like a token that is not allowlisted.
- `test/sshd`, `test/fakeforge`, `test/fleetbench`: the sshd image, a fake Gitea forge and the refresh benchmark.
- `scripts/test-*.sh`, `scripts/test_docs_parity.py`, `scripts/test_ui_labels.py`, `scripts/test_readability.py`, `ai/scripts/test_*.py`: the suites for the installer, the health check, the git hooks, the gate scope, the docs checks and the AI harness.

`ai/context/testing-patterns.md` holds the per-package command table, the helpers and the naming rules.

## The test fixture

The scenario and `--test-mode` read `test-gitbox.json` at the repository root. It is a `gitbox.json` whose accounts can carry a `_test` token.

### Setting it up

```bash
cp json/test-gitbox.json.example test-gitbox.json
```

Expected result: `test-gitbox.json` exists, and `git status` does not list it.

The file is ignored by Git because it holds real tokens. Never commit it. Each account the tests may call gets a token:

```json
"github-alexdev": {
  "provider": "github",
  "_test": { "token": "ghp_xxxxxxxxxxxxxxxxxxxx" }
}
```

Accounts without `_test` get no API calls. The scenario uses the first source, in key order, that has repos and a token. That token needs the permissions of a [token credential](credentials.md#how-to-create-a-pat).

For a first-launch test, the fixture has no accounts or sources. It has a valid `global.roots`, `global.language` set to `en` or `es`, and a top-level `"_test": {"firstRun": true}`.

### GCM accounts

GCM keeps no token I can store. I leave `_test` off GCM accounts. The scenario skips them, and they stay available for manual checks in `--test-mode`.

### Verifying the tokens and SSH keys

```bash
./scripts/setup-credentials.sh
```

Expected result: every line ends with a green `ok`, and then the fixture is ready.

The script verifies each `_test` token. It sets up per-machine SSH keys in the fixture's `credential_ssh.ssh_folder`, never in `~/.ssh/config`, on this machine and on every remote in `.env`. [Multiplatform](multiplatform.md#test-fixture-and-credentials) lists its steps.

### Safety

- The harness and `--test-mode` replace `global.roots` with one temp directory. Every clone and config file lands there and is deleted afterwards.
- `credential_ssh.ssh_folder` comes from the fixture. I point it at an isolated folder such as `~/.gitbox-test/ssh`.
- The run stops at once when `ssh_folder` is `~/.ssh` or when a root is the gitbox config directory (`~/.config/gitbox`).

The loader sets `GITBOX_TOKEN_<KEY>` for each token. It points Git's SSH at the fixture's config through `GIT_SSH_COMMAND`.

## Running the tests

From fastest to slowest:

```bash
go test -short ./...                                  # unit tests, no fixture
(cd cmd/gui/frontend && npm run check && npm test)    # type check and frontend tests
go test -v -run TestScenario ./pkg/ops/               # the scenario
go test -v -p 1 -count=1 ./...                        # everything, uncached
GitboxApp --test-mode                                 # the app against the fixture
```

Expected result: every Go package prints `ok` or `no test files`. `svelte-check` reports 0 errors and 0 warnings, and each `node --test` run ends with `# fail 0`. `--test-mode` opens the window on the fixture's accounts.

`--test-mode` finds the fixture by walking up from the current directory. It writes a throwaway config with the same safety checks and passes the tokens as environment variables. My real config and clones stay untouched, and the temp directory goes away on exit. When a test window is already open, a new launch only forwards its arguments to it.

`npm run test:dom` runs only the component suite. jsdom does not draw anything, so I check drawing and focus in the packaged app.

### Focused regression runs

- `go test ./cmd/gui/ -run TestBoundSurface` checks the bound methods against the generated bindings.
- `go test -race -short ./cmd/gui/ ./pkg/config/ ./pkg/git/...` covers refresh coordination, cancellation, partial saves and stalled credential helpers.

Concurrency tests use loopback servers and an isolated Git config. A fake `wsl.exe` that writes a sentinel file proves WSL detection never runs it. Never run `wsl.exe` or a bare `bash` to probe a Windows host: without WSL, both prompt to install it.

## Health check

```bash
./scripts/health.sh              # every check, one summary line each
./scripts/health.sh go svelte    # only some checks ("go" = all Go checks)
./scripts/health.sh -v           # every finding instead of the first 15
```

Expected result: one line per check, then `ok    all checks clean`. A failure prints its first findings and ends with `FAIL  N check(s) with findings: <names>`.

The health check is read-only and fails on any finding. It exits with code 2 on an unknown check name, or on `fuzz` without `HEALTH_FUZZ=1`. It covers:

- Go: gofmt, vet, staticcheck, modernize, govulncheck, deadcode and `go test -short`, plus a race pass on macOS and Linux.
- Frontend: `npm test`, `svelte-check`, build warnings, the browser funnel, `npm ci` warnings (npm 11.19 or newer) and `npm audit`.
- Scripts and workflows: shellcheck, actionlint, the installer fixtures and the health check's own `selftest`.
- Docs: markdownlint, `docs-parity` and `ui-labels`, each with its checker's own tests.
- The harness drift check, which fails when a rendered harness file differs from its master in `ai/`.

`docs-parity` compares every English page under `docs/` with its Spanish copy: headings, code block languages, images and links. Its exceptions live in `docs/.parity-ignore`. `ui-labels` checks that every bold label in `readme.md` and the docs exists in the `i18n.ts` catalog of the page's language. `docs/.ui-labels-ignore` lists the bold text that is not a Gitbox label, and a stale entry fails the check. `docs-parity` also runs the tests of `scripts/readability.py`.

The Go analyzers install at pinned versions. I keep shellcheck 0.11.0, actionlint 1.7.12, pnpm 12.9.1, uv and Node on `PATH`, as CI does.

## Fuzz tests

Fuzzing feeds a function random inputs, built from a set of seeds, to find a crash. Ordinary `go test` runs only the seeds:

```bash
go test ./pkg/config/ ./pkg/workspace/ ./pkg/status/ ./pkg/rpc/ ./pkg/git/ ./pkg/provider/
```

Expected result: `ok` for each of the six packages.

`HEALTH_FUZZ=1 ./scripts/health.sh fuzz` adds mutation passes for ten targets at once. Each runs a fixed number of executions, about 10 seconds. The mac lane and the Linux PR job set the flag. The targets cover config round trips, JSONC stripping, clone path containment, the server frame reader, `packed-refs`, GraphQL branch heads, `ls-remote --symref`, `for-each-ref`, `git status` records and the History graph's lane layout. For a longer run I pick one target:

```bash
go test ./pkg/config/ -run='^$' -fuzz='^FuzzDecodeRoundTrip$' -fuzztime=1m -parallel=2
```

Expected result: the run prints its progress every few seconds and ends with `PASS` and `ok`.

Before Go 1.26.12 and 1.27.5, a timed run that found nothing can fail with a bare `context deadline exceeded`. That is why the health check uses execution counts. I keep a minimized failing input under `testdata/fuzz/` as a regression seed, and I never commit the fuzz cache.

## Benchmarks

`scripts/demo-fleet/benchmark.sh <size> <dir>` builds a loopback fleet of 50, 200 or 500 clones. I launch the build against it with `--print-timing`, isolated by `HOME`, `XDG_CONFIG_HOME` and `GIT_CONFIG_GLOBAL`. I keep the median of three runs per stage. SSH can't show WebView2 paint, so I time Windows on its own desktop.

`scripts/demo-fleet/refresh-bench.sh 50 <dir> -json <dir>/report.json`, on macOS or Linux, drives a real `gitbox-server` session against fake providers and an SSH host on loopback. It counts wall time, Git processes, fetches, provider requests and SSH connections per phase. It fails when two runs disagree. `GITBOX_SERVER=<path>` compares another build.

## Remote mode tests

[Remote mode](remote-mode.md) has four layers of tests:

- Unit tests in `pkg/remote` and `cmd/gui` are part of `go test -short`. A fake `ssh` runs the real remote scripts with the local `sh`, so Windows skips them. `cmd/gui` adds the contract, hostile-server, read-only, token canary and private-key checks.
- The server build runs with `go test -race -short -tags gitboxserver ./cmd/gui/`.
- The sshd integration tests run through `scripts/remote-it.sh`, only on Linux with Docker. Each test gets a fresh container on an `--internal` network with no route out. The server is built with the `e2e_sentinel` tag, which logs every start, so a test can prove a binary never ran. `GITBOX_SHARDS` sets the parallel processes (5 by default) and `GITBOX_IT_RUN` selects tests. The script splits the tests by the seconds in `scripts/remote-it-weights.txt`, prints each process's time and the slowest tests, and I copy that list into the file when a test changes pace.
- The real-host tests run through `scripts/remote-host-it.sh [alias]`, against `SSH_REMOTE_MAC_HOST` by default. The gate does not run them; I do, when a change touches the host side.

A canary is a fake secret that a test plants and then looks for. The canaries prove a token appears only in its one request and its `0600` credential file. They also prove no private key line crosses the wire or reaches a log. `TestMain` in `cmd/gui` and the fake-ssh tests use their own home, so SSH setup never writes into the real `~/.ssh`.

The real-host tests write and delete files in the remote account's home, so it must be a disposable account. The harness refuses to start without the `~/.gitbox-it-host` marker there, or when the alias reaches the account that runs the tests. It reads only the alias's key and `GITBOX_REMOTE_TEST_KNOWN_HOSTS` (from `SSH_REMOTE_MAC_KNOWN_HOSTS`), with `IdentityAgent none`. On a Mac I set up the account once:

```bash
sudo sysadminctl -addUser gitbox-it -fullName "Gitbox IT" -shell /bin/zsh -home /Users/gitbox-it -password -
sudo createhomedir -c -u gitbox-it
sudo dscl . -create /Users/gitbox-it IsHidden 1
sudo dseditgroup -o edit -a gitbox-it -t user com.apple.access_ssh
mkdir -p ~/.cache/gitbox-it && ssh-keygen -q -t ed25519 -N "" -f ~/.cache/gitbox-it/id_ed25519
printf 'localhost %s\n' "$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub)" > ~/.cache/gitbox-it/known_hosts
sudo -H -u gitbox-it sh -c 'umask 077; mkdir -p ~/.ssh; cat > ~/.ssh/authorized_keys; touch ~/.gitbox-it-host' < ~/.cache/gitbox-it/id_ed25519.pub
```

Expected result: `ssh -i ~/.cache/gitbox-it/id_ed25519 gitbox-it@localhost true` exits 0 without a password prompt.

Then I add a `Host` alias in `~/.ssh/config`, before any `Host *` block, and name it in `.env`:

```text
Host gitbox-it-mac
  HostName localhost
  User gitbox-it
  IdentityFile ~/.cache/gitbox-it/id_ed25519
  IdentityAgent none
```

`./scripts/smoke.sh remote-mac` then drives add, connect, log, doctor, disconnect and uninstall with a scratch `server_dir`. Expected result: the `remote mode (mac)` line ends with `ok`.

## Harness and workflow checks

For changes limited to `ai/`, I run `./scripts/health.sh harness markdown shellcheck actionlint`, which covers the harness suites and the drift check. I skip the Go tests and GUI builds. Before a PR I still run the full health check, and I try the work-unit skills read-only in a fresh Claude Code session and a fresh Codex session.

## Manual checks

- Credential permission audit. With a temporary `XDG_CONFIG_HOME`, a dummy credential file with mode `0644`, or a broad Windows ACL, shows a status bar warning that opens **System check**. After the fix, **Check again** clears it. I never relax production credential permissions, copy real credential files into a fixture or print a real token.
- Clone identity proof. `scripts/demo-fleet/identity-proof.sh`, on macOS or Linux, prints a fixture of ten clones. I open it with `--test-mode` and its own `home`, `xdg` and `global.gitconfig`. In **Git configuration**, `wrong-host`, `include-helper` and `scoped-helper` offer **Repair**. The panel never changes a config or shows secrets.
- Documentation screenshots. After a UI change, `./scripts/demo-fleet/shots.sh --only <id>` renders the affected images from the demo fleet. `./scripts/demo-fleet/shots.sh --verify` proves the set is reproducible: two fleet builds give the same commit SHAs, and two renders give the same pixels. It ends with `verify: passed`. See [Documentation screenshots](developer-guide.md#documentation-screenshots).

## Pre-PR checklist

I run these before every push or PR. `/test-plan` in Claude Code or `$test-plan` in Codex automates them.

- [ ] `./scripts/gate.sh` passes on the final commit; it covers the next four items on every platform
- [ ] `./scripts/health.sh` passes
- [ ] The focused tests for the changed area pass (`go test ./pkg/<area>/ ./cmd/gui/`)
- [ ] `cd cmd/gui && wails build` succeeds after copying the icons ([Building from source](developer-guide.md#building-from-source))
- [ ] `cmd/gui/build/bin/GitboxApp --version` prints `GitboxApp <version> (<sha>)`
- [ ] `./scripts/ship.sh` and `./scripts/smoke.sh` pass on every remote in `.env` (skip when it has none)

For docs I also run `./scripts/health.sh docs-parity ui-labels`. Then `uv run scripts/readability.py` prints a table with the words, words per sentence and score of each page: Flesch for English, Fernández-Huerta for Spanish. A higher score reads more easily. I compare each page's score with its last one. That report never fails.

When the change touches one of these areas, I check it on the dev machine:

- [ ] Config: it loads, and the change survives a restart
- [ ] Credentials: the account's health words match the real credential state
- [ ] Disk reconcile or containers: a clone dropped under a root is adopted or listed in **Unmatched clones** on the next focus, and an edit made during the scan survives a restart
- [ ] GUI: the changed screen renders in light and dark themes
- [ ] Windows: no console window flashes

## Full release checklist

I run this before tagging a release.

### Automated

- [ ] `./scripts/health.sh` passes
- [ ] `go test ./...` passes with `test-gitbox.json`, including `TestScenario_FullLifecycle`
- [ ] `./scripts/ship.sh` stages the GUI on every remote, and `./scripts/smoke.sh all` prints a version everywhere
- [ ] `./scripts/sign-release.sh --check` passes, so the release key is in the SSH agent
- [ ] `create-dmg` is installed on the Mac that builds the macOS assets
- [ ] `./scripts/release-local.sh <tag> --no-upload` on a local tag builds the eight assets and `checksums.sha256`

### GUI verification (interactive, all platforms)

I launch with the commands that `./scripts/run-commands.sh` (real config) or `./scripts/test-commands.sh` (fixture) print. [Using Gitbox](gui-guide.md) describes the expected behaviour.

- [ ] The app opens; on Windows without a console flash
- [ ] First run with an empty `XDG_CONFIG_HOME`: folder, **Guided setup**, **Sign in with the browser** or **Use a token instead** (**Change details** keeps the folder), first project, **Download**
- [ ] **Add account** opens the form; edit and rename keep clones, view and credential
- [ ] Sidebar views open; ⌘B / Ctrl+B folds it per session and survives a restart
- [ ] Session tabs: ⌘1, ⌘9, ⌘T and ⌘W (Ctrl elsewhere) work outside text fields; dragging reorders hosts
- [ ] Host tabs survive a restart, in tabs and pill view: the next launch shows **This computer**, reopens the open hosts in their order, closed ones aside, then shows the host that was on screen once it connects; a host that fails leaves its tab failed
- [ ] Account card: health words with their fix, **Pull**, **Find** and **New**
- [ ] Credential setup works for token, GCM and SSH
- [ ] **Find projects**, with synthetic accounts away from production credentials, keeps **Select all** and its buttons reachable in long lists; **Add & Pull** clones
- [ ] **Pull all** and **Fetch all** update the dots and the status bar
- [ ] A clone with an untracked file reads **1 local change · protected**, in English and Spanish
- [ ] The clone's page lists incoming versions without fetching
- [ ] On a scratch clone with a local bare remote, **Save version** on the **Changes** tab saves the picked files as the account, and **Publish** sends them; a pre-commit hook that fails and a rejected push each explain themselves without Git output
- [ ] **Show plan before Pull all** lists every action and cancels cleanly
- [ ] **Preferences** → **This computer** → **Clones**: add, make default, remove; with two roots **Clone** asks which
- [ ] **Unmatched clones**: **Adopt**, **Ignore**, **Show ignored**, **Stop ignoring**; an unplugged root reads **Root offline**
- [ ] A `.git/config.lock` warns in **Needs attention**; **Retry repair** clears it
- [ ] Container folds and `.code-workspace` **not cloned** rows survive a restart
- [ ] A leftover `ui_mode` opens with **Delete mode** and full rows
- [ ] The tab + offers **Connect to an SSH host…**, **Show connection log** and **Manage remote hosts…**
- [ ] **Manage remote hosts…** opens under **This computer**, also from `--remotes-window`; **Back** and **Esc** return
- [ ] The status bar keeps two lines; urgent messages win, then counts return
- [ ] A v5 config opens on **Needs attention**, keeps a backup and saves as `version: 6`
- [ ] **System check** and the terminals **Manager** open; the theme follows the OS

### Credential flows (interactive, per platform)

- [ ] Windows: token, GCM (browser), SSH (key generation)
- [ ] macOS: token, GCM (browser), SSH
- [ ] Linux: token, GCM (browser on a desktop session), SSH

### Update and upgrade (at least one platform)

- [ ] With a newer signed release, the update pill verifies, applies and restarts on it
- [ ] On Windows, updating under `Program Files` shows a User Account Control prompt naming `GitboxApp.exe` and leaves no `.cmd` file
- [ ] The Linux AppImage pill opens the release page instead of updating

The `pkg/update` tests cover the fail-closed paths: a missing or invalid signature, and a missing checksum.

### Platform-specific notes

| Area | Windows | macOS | Linux |
| --- | --- | --- | --- |
| GCM store | Windows Credential Manager | macOS Keychain | `secretservice` (default) or `gpg` |
| SSH agent | OpenSSH agent or Pageant | System ssh-agent | System ssh-agent |
| Git binary | `git.exe` (Git for Windows) | `/usr/bin/git` or Homebrew | System `git` |
| Browser open (GCM) | Always works | Works even via SSH | Needs `DISPLAY` or `WAYLAND_DISPLAY` |
| GUI framework | Wails + WebView2 | Wails + WebKit | Wails + WebKitGTK |
| Config path | `~/.config/gitbox/` | `~/.config/gitbox/` | `~/.config/gitbox/` |

`XDG_CONFIG_HOME` overrides the config path on every platform.

## Adding new checks

For a new feature I add its automated test next to the code and a manual step to the matching checklist. When it behaves differently per OS, I add a row to the platform table.

A new test must not list or open a folder of the repository that a build regenerates, such as `cmd/gui`: Go's test cache then keys the package on every entry there, and the package never comes from the cache. The `cmd/gui` tests run from an empty folder of their own, so a relative path never lands in the package. They read their own files from the test binary (`goSources`, `readSource` and `readPkgFile` in `cmd/gui/sources_test.go`), because a build rewrites some of them with the same content and a new date, reach the rest of the repository through `repoPath`, and change folders with `chdirForTest` instead of `t.Chdir`, which keeps the old folder open.
