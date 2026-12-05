# Local gate

> For maintainers: how `scripts/gate.sh` verifies a commit on my own machines, what the git hooks enforce, and what still runs on GitHub.

`scripts/gate.sh` verifies one exact commit on macOS, Linux and Windows in parallel, plus the sshd tests of remote mode. It is the merge gate.

## Why I gate locally

Hosted runners queued the macOS job for up to 15 minutes, and self-hosted runners on a public repository could run code from a fork's pull request. The local gate runs on hardware I control and only code I reviewed.

## How a run works

1. The gate refuses uncommitted changes to tracked files: it tests the committed `HEAD`, never the working tree.
2. It bundles `HEAD` and its tags and copies the bundle and `scripts/gate-lane.sh` to each lane's host under `~/.cache/gitbox-gate/in/`.
3. All lanes run at once, each in a clean clone at `~/.cache/gitbox-gate/work-<lane>-<sha>`, with temporary files under `~/.cache/gitbox-gate/t-<lane>-<sha>` instead of `/tmp`. A [work root](#work-folder-on-another-disk) moves both to another disk.
4. The gate prints one line per lane and keeps each log at `${TMPDIR:-/tmp}/gitbox-gate/<sha>/<lane>.log`.
5. When every lane passes, it records a marker for the SHA.

A lane deletes its clone after a pass (`GATE_KEEP=1` keeps it) and keeps it after a failure. Leftovers older than a day go on the next run.

## Lanes

Every lane but remote-it builds like a release: the frontend, the three `gitbox-server` binaries (checked against their pinned SHA-256) and the GUI with `wails@v2.16.0 build -tags serverbin`. It checks that the regenerated bindings match the committed ones, and `scripts/check-gui-artifact.sh` checks the stamp, the three server targets and the size ceiling in `scripts/size-ceilings.txt`.

- **mac**: `HEALTH_FUZZ=1 ./scripts/health.sh` (every checker, including the nine fuzz targets and the harness drift check) and the three coordination suites. The build targets macOS 13.
- **linux**: `go vet ./...`, `go test -short ./...` and `bash scripts/test-bootstrap.sh`, then the build with `-tags webkit2_41`.
- **win**: the three coordination suites, `go test -short ./...` and the bootstrap fixtures, then the build. It sets `core.autocrlf=false` and `core.longpaths=true` through `GIT_CONFIG_COUNT` only, so the host's global Git config never changes.
- **remote-it**: `scripts/remote-it.sh` on the linux host, in `GITBOX_SHARDS` processes (default 3), each test against a fresh container. It builds no GUI. See [Testing › Remote mode tests](testing.md#remote-mode-tests).

The real-host tests (`scripts/remote-host-it.sh`) need a disposable Mac account, so they are not a lane. I run them by hand when a change touches the host side of remote mode, and say so in the PR.

## Hosts

Hosts come from `.env` ([Multiplatform](multiplatform.md)). A lane runs locally when this machine matches its platform, over SSH otherwise:

```bash
SSH_WIN_HOST="user@windows-host"     # win lane (or SSH_WIN_INTEL_HOST)
SSH_LINUX_HOST="user@linux-host"     # linux and remote-it lanes
SSH_MAC_ARM_HOST=""                  # mac lane; empty when the gate runs on that Mac
```

A linked worktree uses the main clone's `.env`. Each host needs key-based SSH without prompts, `git`, Go, Node with npm, `ssh-keygen` from OpenSSH 8.2 or later and `bash` (Git Bash on Windows). The mac and win lanes need `uv`, and the mac lane the [health check tools](testing.md#health-check). The Linux host needs `libgtk-3-dev libwebkit2gtk-4.1-dev`; Debian works as well as Ubuntu. The remote-it lane needs Docker there with the SSH user in the `docker` group; Docker Desktop on macOS cannot reach container IPs, so it is Linux-only. The first run on a host fills the Go, npm and Wails caches.

### Work folder on another disk

Each lane works under `~/.cache/gitbox-gate` on its host. To put that work on a faster disk, I set the platform's key in `.env`:

```bash
CACHE_ROOT_WIN_INTEL="D:/dev/.cache"   # the win lane works under D:/dev/.cache/gitbox-gate
```

The keys follow the SSH host names: `CACHE_ROOT_MAC_ARM`, `CACHE_ROOT_MAC_INTEL`, `CACHE_ROOT_WIN_INTEL`, `CACHE_ROOT_WIN_ARM` and `CACHE_ROOT_LINUX`. The `.env` of the machine that starts the gate decides, also for the lanes it runs over SSH. An empty key keeps `~/.cache`.

The key moves the cache repository, the clone and the temporary folder together, because the clone hardlinks its objects from the cache repository. The bundle and the lane script still arrive in `~/.cache/gitbox-gate/in/`. The value must be an absolute path made of letters, digits, `_`, `-`, `.`, `/` and `:`, because it travels inside an SSH command. It must also name a real folder: the tests compare the paths they build with the paths Git and the system report, and a symbolic link or a Windows junction on the way makes them differ, so the lane refuses to start. I keep the path short, because the tests build socket paths under the temporary folder.

On Windows, a Dev Drive excluded from real-time antivirus scanning cuts the win lane's `go test -short` step by more than half.

## Running the gate

```bash
./scripts/gate.sh                  # every lane
./scripts/gate.sh --only linux     # one lane (repeatable)
./scripts/gate.sh --skip win       # every lane but one (repeatable)
./scripts/gate.sh --auto           # skip remote-it when the diff cannot affect it
./scripts/gate.sh --report         # publish the HEAD marker as a commit status
```

`--only` and `--skip` record a **partial** marker, for when a host is down; the PR says so.

`--auto` asks `scripts/gate-scope.sh` whether the diff against `origin/main` can change the remote-it lane: anything under `pkg/remote/`, `test/sshd/` or `test/fakeforge/`, `go.mod`, `go.sum`, the gate scripts, or a non-test Go file the lane compiles. Any doubt counts as needed. Otherwise it skips the lane and records a partial marker with `auto_skip=remote-it`, which `/merge-pr` accepts after re-checking the scope. Any other partial marker needs my explicit acceptance.

`--report` posts the marker of a pushed commit as a `local-gate` status: `success` for a full pass, `pending` for a partial one.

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
2. Edit the lane steps in `gate-lane.sh` for the project's build, tests and smoke. Keep the clean clone, the per-SHA paths and the subshell in `step()`, because bash ignores `set -e` inside a function called from an `if`.
3. Create a `.env` with one SSH host per platform, check `ssh -o BatchMode=yes <host> true`, install the toolchain and warm the caches with one run.
4. Add the marker check to the `pre-push` hook and the merge procedure.
5. Remove GitHub's required status checks, keep deletion and force-push protection, and keep native jobs only where a release needs them.

## Troubleshooting

- **"host unreachable" right away:** the gate checks SSH with a 10-second timeout and `BatchMode`. I wake the host or fix its key, or use `--skip <lane>` and accept a partial marker.
- **"uncommitted changes to tracked files":** I commit first.
- **A lane fails:** the summary shows the tail of its log and the log path; the clone stays on that host.
- **Windows tests fail on locked files:** an open handle blocks temp cleanup. I close the handle explicitly.
