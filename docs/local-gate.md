# Local gate

> For maintainers: how `scripts/gate.sh` verifies a commit on my own machines, what the git hooks enforce, and what still runs on GitHub.

`scripts/gate.sh` verifies one exact commit on macOS, Linux and Windows in parallel, plus the sshd tests of remote mode. It is the merge gate.

## Why I gate locally

Hosted runners queued the macOS job for up to 15 minutes, and self-hosted runners on a public repository could run code from a fork's pull request. The local gate runs on hardware I control and only code I reviewed.

## How a run works

1. The gate refuses uncommitted changes to tracked files: it tests the committed `HEAD`, never the working tree.
2. It bundles `HEAD` and its tags and copies the bundle and `scripts/gate-lane.sh` to each lane's host under `~/.cache/gitbox-gate/in/`.
3. It picks the [scope](#scope-run-only-what-changed): the lanes the commit can change, and the lanes that inherit a pass from a gated ancestor.
4. The lanes run at once, each in a work slot at `~/.cache/gitbox-gate/slot-<lane>-<n>`, with temporary files under `~/.cache/gitbox-gate/t-<lane>-<n>` instead of `/tmp`. A [work root](#work-folder-on-another-disk) moves both to another disk.
5. The gate prints one line per lane and keeps each log at `${TMPDIR:-/tmp}/gitbox-gate/<sha>/<lane>.log`.
6. When every lane passes, it records a marker for the SHA.

### Work slots

A lane reuses its slot from run to run. Before the checks, it forces the checkout of the commit and deletes every untracked and ignored file with `git clean -ffdx`, then checks that `git status --porcelain --ignored` is empty: the slot is as clean as a fresh clone. The fixed paths matter because Go keys its build, vet and test caches on the package directory and on the environment the tests read, `TMPDIR` among them. In a new folder per commit, every run recompiled the module and ran every test again. In a slot, a package whose inputs did not change gets its cached result. A test that lists a folder makes every entry there an input, and one that resolves a path through a folder makes that folder's date one. The `cmd/gui` tests therefore run from a folder of their own and read their own files from the test binary, so nothing that a run rebuilds or rewrites in `cmd/gui` (`frontend/dist`, `frontend/wailsjs`, `build/`, the server archives, the Windows build resources) reaches their cache key (#592).

A lock folder holds a slot for one run, so gates of the same lane from several worktrees take the next free slot. A failed run leaves its clone in the slot until the next run of that slot. A slot unused for two weeks goes on the next run of its lane.

`./scripts/gate.sh --fresh` runs every Go test again (`GOFLAGS=-count=1`) and inherits nothing. I use it when something outside the repository changed on a host, such as Git, Go or the system, because Go's test cache does not see what a test reads through another program.

## Lanes

Every lane but remote-it builds like a release: the frontend, the three `gitbox-server` binaries (checked against their pinned SHA-256) and the GUI with `wails@v2.16.0 build -tags serverbin`. It checks that the regenerated bindings match the committed ones, and `scripts/check-gui-artifact.sh` checks the stamp, the three server targets and the size ceiling in `scripts/size-ceilings.txt`.

- **mac**: `HEALTH_FUZZ=1 ./scripts/health.sh` (every checker, including the nine fuzz targets and the harness drift check) and the three coordination suites. The build targets macOS 13.
- **linux**: `go vet ./...`, `go test -short ./...` and `bash scripts/test-bootstrap.sh`, then the build with `-tags webkit2_41`.
- **win**: the three coordination suites, `go test -short ./...` and the bootstrap fixtures, then the build. It sets `core.autocrlf=false` and `core.longpaths=true` through `GIT_CONFIG_COUNT` only, so the host's global Git config never changes.
- **remote-it**: `scripts/remote-it.sh` on the linux host, in `GITBOX_SHARDS` processes (default 5), each test against a fresh container. It gives every process about the same seconds of tests, from the measured times in `scripts/remote-it-weights.txt`, and checks that the processes together run every test once. It builds no GUI. See [Testing › Remote mode tests](testing.md#remote-mode-tests).

The health check runs its Go checks and its frontend, script and documentation checks as two streams at once, after the frontend build check, because every Go compile of `cmd/gui` embeds `frontend/dist`.

The real-host tests (`scripts/remote-host-it.sh`) need a disposable Mac account, so they are not a lane. I run them by hand when a change touches the host side of remote mode, and say so in the PR.

## Hosts

Hosts come from `.env` ([Multiplatform](multiplatform.md)). A lane runs locally when this machine matches its platform, over SSH otherwise:

```bash
SSH_WIN_HOST="user@windows-host"     # win lane (or SSH_WIN_INTEL_HOST)
SSH_LINUX_HOST="user@linux-host"     # linux and remote-it lanes
SSH_MAC_ARM_HOST=""                  # mac lane; empty when the gate runs on that Mac
```

A linked worktree uses the main clone's `.env`. Each host needs key-based SSH without prompts, `git`, Go, Node with npm, `ssh-keygen` from OpenSSH 8.2 or later and `bash` (Git Bash on Windows). The mac and win lanes need `uv`, and the mac lane the [health check tools](testing.md#health-check). The Linux host needs `libgtk-3-dev libwebkit2gtk-4.1-dev`; Debian works as well as Ubuntu. The remote-it lane needs Docker there with the SSH user in the `docker` group; Docker Desktop on macOS cannot reach container IPs, so it is Linux-only. The first run on a host fills the Go, npm and Wails caches.

### Starting the gate from Windows

I start the gate from Git Bash on the Windows workstation with the same command. Its `.env` leaves the Windows host empty and names the other two:

```bash
SSH_WIN_INTEL_HOST=""               # win lane; empty when the gate runs on this PC
SSH_MAC_ARM_HOST="user@mac-host"    # mac lane, over SSH
SSH_LINUX_HOST="user@linux-host"    # linux and remote-it lanes
```

The win lane runs here and the other three over SSH. The scope, the markers, `--only`, `--skip`, `--full` and `--report` work as they do from the Mac. What differs:

- The scripts use the Windows OpenSSH client, because the one in Git Bash cannot reach an SSH agent on Windows ([Multiplatform › Troubleshooting](multiplatform.md#troubleshooting)).
- The mac lane runs in an SSH session, which skips the login profile and finds the login keychain locked. The lane adds Homebrew, Go and the per-user tool folders to `PATH` itself, and nothing in it reads the keychain.
- `--report` runs `gh` on the machine that starts the gate, so that machine needs the `gh` login of the repository's owner.
- A marker lives in the clone of the machine that ran the gate. Another machine sees the result only as the `local-gate` status that `--report` posts.

From Windows, a full gate takes about 4m30s when the win lane's Go test cache is empty and about 1m50s when it is warm. The win lane's `go test -short ./...` goes from 232 to about 20 seconds between the two. [Multiplatform › A Dev Drive on Windows](multiplatform.md#a-dev-drive-on-windows) explains where that time goes.

### Work folder on another disk

Each lane works under `~/.cache/gitbox-gate` on its host. To put that work on a faster disk, I set the platform's key in `.env`:

```bash
CACHE_ROOT_WIN_INTEL="D:/dev/.cache"   # the win lane works under D:/dev/.cache/gitbox-gate
```

The keys follow the SSH host names: `CACHE_ROOT_MAC_ARM`, `CACHE_ROOT_MAC_INTEL`, `CACHE_ROOT_WIN_INTEL`, `CACHE_ROOT_WIN_ARM` and `CACHE_ROOT_LINUX`. The `.env` of the machine that starts the gate decides, also for the lanes it runs over SSH. An empty key keeps `~/.cache`.

The key moves the cache repository, the clone and the temporary folder together, because the clone hardlinks its objects from the cache repository. The bundle and the lane script still arrive in `~/.cache/gitbox-gate/in/`. The value must be an absolute path made of letters, digits, `_`, `-`, `.`, `/` and `:`, because it travels inside an SSH command. It must also name a real folder: the tests compare the paths they build with the paths Git and the system report, and a symbolic link or a Windows junction on the way makes them differ, so the lane refuses to start. I keep the path short, because the tests build socket paths under the temporary folder.

On Windows I point it at a Dev Drive. [Multiplatform › A Dev Drive on Windows](multiplatform.md#a-dev-drive-on-windows) has the setup and what it saves.

## Scope: run only what changed

A lane whose inputs did not change since a commit that passed it adds nothing. The gate looks for the gated base: the nearest first-parent ancestor of `HEAD`, `HEAD` included, whose tree has a full `pass` marker (`scripts/gate-scope.sh --base`). A marker vouches for its tree, so the squash merge of a gated PR head is a gated base too. Then:

- **Same tree as the base:** the base's pass covers `HEAD`. No lane runs, and the gate records the marker at once.
- **Documentation only since the base:** `scripts/gate-scope.sh --docs` decides it. The mac lane runs the health checks that read documentation (`markdown`, `docs-parity`, `ui-labels`, `harness`) and the coordination suites, and the win lane runs the coordination suites. The linux and remote-it lanes inherit the base's pass. Documentation is anything under `docs/`, a Markdown file outside `cmd/`, `pkg/`, `internal/`, `test/`, `scripts/` and `ai/scripts/`, a screenshot under `assets/` other than the app icon and `assets/svg/`, and the screenshot manifest `scripts/demo-fleet/shots/manifest.json`. No build, Go test, frontend test or script reads those paths.
- **Anything else:** the mac, linux and win lanes run in full. remote-it inherits the base's pass when `scripts/gate-scope.sh` says the diff cannot change it: nothing under `pkg/remote/`, `test/sshd/` or `test/fakeforge/`, `go.mod`, `go.sum`, the gate scripts, or a non-test Go file the lane compiles. Any doubt counts as needed.

An inherited lane ran on the base, and its inputs on `HEAD` are the same, so the marker stays a full `pass`. It records `scope`, `base` and `inherited`. Without a gated base in the last 200 commits, every lane runs.

## Running the gate

```bash
./scripts/gate.sh                  # what changed since the gated base
./scripts/gate.sh --full           # every lane, inheriting nothing
./scripts/gate.sh --fresh          # every lane, and every Go test again
./scripts/gate.sh --only linux     # one lane (repeatable)
./scripts/gate.sh --skip win       # every lane but one (repeatable)
./scripts/gate.sh --report         # publish the HEAD marker as a commit status
```

A commit whose own marker already says `pass` stops at once; `--full` runs it again.

`--only` and `--skip` record a **partial** marker, for when a host is down; the PR says so. They inherit nothing.

`--auto` used to skip remote-it against `origin/main` and record a partial marker with `auto_skip=remote-it`. The scope does that now with a full pass, so `--auto` stays accepted and changes nothing. `/merge-pr` still accepts an older `auto_skip=remote-it` partial after re-checking the scope. Any other partial marker needs my explicit acceptance.

`--report` posts the marker of a pushed commit as a `local-gate` status: `success` for a full pass, `pending` for a partial one. The description ends with the scope and base when a lane was inherited.

## Markers and the pre-push hook

The marker lives at `$(git rev-parse --git-common-dir)/gitbox-gate/<sha>`, shared by every worktree. A failed lane removes it; a passing `--only` or `--skip` re-run keeps an earlier full pass.

`.githooks/pre-push` enforces it:

- A push that updates `main` needs a `pass` marker. A `partial` one passes only with `GATE_ALLOW_PARTIAL=1`.
- A push to another branch runs `gofmt -s -l`, `go vet ./...` and `go test -short ./...` unless the commit has a marker, building the frontend first when `cmd/gui/frontend/dist` is missing.
- Tag pushes and branch deletions skip the gate and the Go checks.

`/merge-pr` merges only a PR head with a `pass` marker or a successful `local-gate` status, and never over a failed GitHub check. A rebase changes the SHA, so the gate runs again. [worktree-workflow.md](worktree-workflow.md) covers merging several PRs on one gate.

## Git hooks

I activate the hooks once per clone:

```bash
git config core.hooksPath .githooks
```

No commit carries AI attribution (an AI co-author trailer, session trailer or "generated with" footer): a squash merge would copy it into `main`. `.githooks/commit-msg` rejects such a message, and `pre-push` rejects any pushed commit or annotated tag message with one, whatever the ref. Both use `.githooks/ai-attribution.sh`, which `/merge-pr` also runs on the PR text. Human co-authors and plain mentions of a tool are fine.

Nothing on GitHub requires a check; the ruleset only protects `main` from deletion and force pushes. `git push --no-verify` bypasses the hook, so I never use it on `main`.

## What stays on GitHub

Nothing on GitHub starts on its own: a pull request, a push to `main` or a tag push runs no workflow. Two workflows stay as manual tools:

- `.github/workflows/pr.yml` runs the Linux `check` job: `HEALTH_FUZZ=1 ./scripts/health.sh`, a Linux GUI build and a `--version` smoke on a clean `ubuntu-22.04` runner. I start it with `gh workflow run pr.yml --ref <branch>` when I want a check on a machine that is not mine.
- `.github/workflows/ci.yml` is the release fallback for when a build host is unavailable. Its `test` job runs vet, the short tests and the three coordination suites on Linux and Windows, then it builds their release assets; with `draft=true` it also creates the draft release ([Releasing](releasing.md#ci-fallback)). `gh workflow run ci.yml -f version=v0.0.0` is a dry run that skips the release job.

Neither the gate nor CI launches the GUI; I check that by hand on each desktop.

## Replicating the gate in another repository

1. Copy `scripts/gate.sh`, `scripts/gate-lane.sh` and the helpers they use from `scripts/_common.sh`.
2. Edit the lane steps in `gate-lane.sh` for the project's build, tests and smoke. Keep the cleaned work slot, its fixed paths and the subshell in `step()`, because bash ignores `set -e` inside a function called from an `if`.
3. Create a `.env` with one SSH host per platform, check `ssh -o BatchMode=yes <host> true`, install the toolchain and warm the caches with one run.
4. Add the marker check to the `pre-push` hook and the merge procedure.
5. Remove GitHub's required status checks, keep deletion and force-push protection, and keep native jobs only where a release needs them.

## Troubleshooting

- **"host unreachable" right away:** the gate checks SSH with a 10-second timeout and `BatchMode`. I wake the host or fix its key, or use `--skip <lane>` and accept a partial marker.
- **"uncommitted changes to tracked files":** I commit first.
- **A lane fails:** the summary shows the tail of its log and the log path; the clone stays in its slot on that host until the next run of that slot.
- **"every work slot of lane … is locked":** 32 runs of that lane hold a slot, or killed runs left their locks. A lock older than three hours goes on the next run; I remove a younger `lock-<lane>-<n>` folder by hand only when no gate runs.
- **Windows tests fail on locked files:** an open handle blocks temp cleanup. I close the handle explicitly.
