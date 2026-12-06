#!/usr/bin/env bash
#
# gate-lane.sh — One lane of the local gate (scripts/gate.sh).
#
# gate.sh copies this script and a git bundle of the commit under test to
# each host, then runs it there. The lane checks the bundled commit out into
# a clean work slot under ~/.cache/gitbox-gate (or <root>/gitbox-gate, see
# GITBOX_CACHE_ROOT below) and runs that platform's checks,
# so it never touches a working checkout. It never runs from the repo itself.
#
# Work slots (#590): a lane reuses the clone at slot-<lane>-<n> and the
# temporary folder t-<lane>-<n> from run to run. Go keys its build, vet and
# test caches on the package directory and on the environment the tests read
# (TMPDIR among them), so fixed paths let unchanged packages hit the cache.
# Each run forces the checkout and removes every untracked and ignored file
# first, so the slot is as clean as a fresh clone. A lock folder holds a slot
# for one run; parallel gates of the same lane take the next free slot.
#
# Usage:
#   bash gate-lane.sh <mac|linux|win|remote-it> <sha> <bundle> [full|docs]
#
# Lanes:
#   mac    frontend, scripts/health.sh (HEALTH_FUZZ=1), coordination suites,
#          server binaries, Wails build, artifact check
#   linux  frontend, go vet, go test -short, bootstrap fixtures,
#          server binaries, Wails build (webkit2_41), artifact check
#   win    frontend, coordination suites, go test -short, bootstrap fixtures,
#          server binaries, Wails build, artifact check
#   remote-it  the sshd integration tests of remote mode (scripts/remote-it.sh);
#          needs Docker on a Linux host, and builds no GUI
#
# The docs mode, for a commit that changes only documentation since a gated
# base (scripts/gate-scope.sh --docs), runs only the checks that read it:
#   mac    scripts/health.sh markdown docs-parity ui-labels harness,
#          coordination suites
#   win    coordination suites
#
# Every lane but remote-it builds GitboxApp the way a release does: with the three
# gitbox-server binaries inside (scripts/build-server.sh, -tags serverbin),
# checked for identity and size by scripts/check-gui-artifact.sh.
#
# Environment:
#   GATE_FRESH=1  run every Go test again instead of reusing cached results
#                 (GOFLAGS=-count=1)
#   GITBOX_CACHE_ROOT  folder that replaces ~/.cache for the lane's cache
#                 repository, work slots and temporary folders; gate.sh passes
#                 the lane platform's CACHE_ROOT_* from .env. It must be a real
#                 path: a link or junction on the way makes tests fail.

set -euo pipefail

if [[ $# -lt 3 || $# -gt 4 ]]; then
    echo "usage: bash gate-lane.sh <mac|linux|win|remote-it> <sha> <bundle> [full|docs]" >&2
    exit 2
fi
lane="$1" sha="$2" bundle="$3" mode="${4:-full}"
case "$lane" in
    mac|linux|win|remote-it) ;;
    *) echo "unknown lane: $lane" >&2; exit 2 ;;
esac
case "$mode:$lane" in
    full:*|docs:mac|docs:win) ;;
    *) echo "no $mode mode for lane $lane" >&2; exit 2 ;;
esac

# Same Wails CLI version as the CI workflows.
WAILS="github.com/wailsapp/wails/v2/cmd/wails@v2.16.0"

# A caller running inside a git hook exports these, and every git call the
# test suite makes would then target the caller's repository.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY

# Non-interactive SSH sessions skip the login profile. Same prefixes as
# scripts/ship.sh: Homebrew, /usr/local, the Go tarball and per-user bins.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$HOME/go/bin:$HOME/.local/bin:$PATH"

if [[ "$lane" == "win" ]]; then
    # The Windows CI runner sets these with `git config --global`. Scoping
    # them to this process gives the tests the same Git behaviour without
    # changing the host user's global config.
    export GIT_CONFIG_COUNT=2
    export GIT_CONFIG_KEY_0=core.autocrlf GIT_CONFIG_VALUE_0=false
    export GIT_CONFIG_KEY_1=core.longpaths GIT_CONFIG_VALUE_1=true
fi

# cache_root prints the folder that holds the lane's work: GITBOX_CACHE_ROOT
# when set, after checking it, or ~/.cache.
cache_root() {
    local r="${GITBOX_CACHE_ROOT:-}" d re='^(/|[A-Za-z]:/)[A-Za-z0-9_./:-]*$'
    if [[ -z "$r" ]]; then
        echo "$HOME/.cache"
        return
    fi
    [[ "$r" =~ $re ]] || { echo "GITBOX_CACHE_ROOT is not an absolute path of safe characters" >&2; return 1; }
    if command -v cygpath >/dev/null 2>&1; then r="$(cygpath -u "$r")"; fi
    [[ "$r" == "/" ]] || r="${r%/}"
    # Tests compare the paths they build with the paths git and the OS
    # report, which differ when a link or junction sits on the way.
    d="$r"
    while [[ "$d" != "/" && "$d" != "." ]]; do
        [[ ! -L "$d" ]] || { echo "GITBOX_CACHE_ROOT crosses a link or junction at $d; name the real folder" >&2; return 1; }
        d="$(dirname "$d")"
    done
    mkdir -p "$r" || return 1
    echo "$r"
}
root="$(cache_root)" || exit 2
cache="$root/gitbox-gate"
# One cache repository per lane: lanes that share a host run at once, and a
# shared repository makes them race on its config and refs.
repo="$cache/repo-$lane.git"
bundle="$(cd "$(dirname "$bundle")" && pwd)/$(basename "$bundle")"
inbox="$(dirname "$bundle")"
self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"

# The first free work slot of this lane. mkdir is atomic, so two runs never
# take the same slot. A lock older than three hours belongs to a run that
# was killed before its exit trap.
mkdir -p "$cache"
slot="" lock=""
for n in $(seq 0 31); do
    find "$cache" -maxdepth 1 -name "lock-$lane-$n" -mmin +180 -exec rm -rf {} + 2>/dev/null || true
    if mkdir "$cache/lock-$lane-$n" 2>/dev/null; then
        slot="$n" lock="$cache/lock-$lane-$n"
        break
    fi
done
if [[ -z "$slot" ]]; then
    echo "every work slot of lane $lane is locked under $cache" >&2
    rm -f "$bundle" "$self"
    exit 1
fi
work="$cache/slot-$lane-$slot"

# Every temporary file of the lane (go build and go test work folders, npm,
# Node's compile cache, mktemp) goes to a private folder on the cache disk
# instead of the host's /tmp, which can be a small tmpfs shared with other
# work. The name stays short: tests build socket paths under it. It stays
# the same from run to run, because a test that reads TMPDIR would otherwise
# miss Go's test cache.
tmp="$cache/t-$lane-$slot"
rm -rf "$tmp"
mkdir -p "$tmp"
if [[ "$lane" == "win" ]]; then
    # Go and Node read TMP and TEMP on Windows, in Windows form.
    TMP="$(cygpath -m "$tmp")" TEMP="$(cygpath -m "$tmp")"
    export TMP TEMP
fi
export TMPDIR="$tmp"

if [[ "${GATE_FRESH:-}" == "1" ]]; then
    export GOFLAGS="${GOFLAGS:+$GOFLAGS }-count=1"
fi

# gate.sh copies this script and the bundle into the inbox for one run.
# Remove both and the temporary folder, and free the slot, however the lane
# ends, pass or fail; the subshells of step() do not run it.
trap 'rm -f "$bundle" "$self"; cd "$cache" 2>/dev/null; rm -rf "$tmp" 2>/dev/null; rmdir "$lock" 2>/dev/null || true' EXIT

# Each step runs in a subshell outside any condition: bash ignores set -e
# inside a function called from an `if`, which would let a failed command
# in the middle of a step pass unnoticed.
step() {
    local name="$1"; shift
    local t0=$SECONDS rc
    printf '\n>> %s\n' "$name"
    set +e
    (set -e; "$@")
    rc=$?
    set -e
    if [[ $rc -eq 0 ]]; then
        printf '<< %s ok (%ss)\n' "$name" $((SECONDS - t0))
    else
        printf '!! %s FAILED after %ss (clone left in %s until the next run of this slot)\n' \
            "$name" $((SECONDS - t0)) "$work"
        exit 1
    fi
}

checkout() {
    local s
    # Per-SHA clones and temporary folders from before the work slots.
    find "$cache" -maxdepth 1 \( -name 'work-*' -o -name 't-*-???????' \) -mtime +1 \
        -exec rm -rf {} + 2>/dev/null || true
    # Slots of this lane unused for two weeks, unless a run holds them. A
    # file beside the slot records its last use: touching the slot itself
    # would change a folder some tests stat, and miss Go's test cache.
    for s in "$cache/slot-$lane-"*; do
        [[ -d "$s" && "$s" != "$work" && ! -d "$cache/lock-$lane-${s##*-}" ]] || continue
        [[ -z "$(find "$cache/used-${s##*/slot-}" -mtime -14 2>/dev/null)" ]] || continue
        rm -rf "$s" "$cache/used-${s##*/slot-}"
    done
    # Inbox files of a run killed before its exit trap, older than a day.
    find "$inbox" -maxdepth 1 -type f -name 'gate-*' -mtime +1 -delete 2>/dev/null || true
    [[ -d "$repo" ]] || git init -q --bare "$repo"
    # fetch would start a detached auto gc that repacks the cache while the
    # clone below hardlinks its objects ("hardlink different from source").
    # Written only when missing: a write takes the config lock, which a
    # parallel gate of the same lane may hold.
    [[ "$(git -C "$repo" config --get gc.auto || true)" == "0" ]] ||
        git -C "$repo" config gc.auto 0
    [[ "$(git -C "$repo" config --get maintenance.auto || true)" == "false" ]] ||
        git -C "$repo" config maintenance.auto false
    # A per-SHA ref, so concurrent gates from parallel worktrees never
    # fight over the same ref lock.
    git -C "$repo" fetch -q --force "$bundle" \
        "+HEAD:refs/heads/gate-$sha" "+refs/tags/*:refs/tags/*"
    if [[ -d "$work/.git" ]]; then
        git -C "$work" fetch -q --force origin \
            "+refs/heads/gate-$sha:refs/gate/head" "+refs/tags/*:refs/tags/*"
    else
        rm -rf "$work"
        git clone -q --no-checkout "$repo" "$work"
        # A detached auto gc would keep working in the slot during the steps.
        git -C "$work" config gc.autoDetach false
    fi
    touch "$cache/used-$lane-$slot"
    git -C "$work" checkout -q --force --detach "$sha"
    git -C "$work" clean -ffdxq
    git -C "$repo" update-ref -d "refs/heads/gate-$sha"
    rm -f "$bundle"
    [[ "$(git -C "$work" rev-parse HEAD)" == "$sha" ]]
    # As clean as a fresh clone: no change, no untracked or ignored file.
    [[ -z "$(git -C "$work" status --porcelain --ignored)" ]]
}

frontend() {
    (cd cmd/gui/frontend && npm ci --no-audit --no-fund && npm run build)
}

health() {
    HEALTH_FUZZ=1 ./scripts/health.sh
}

# The checks that read documentation, for the docs mode.
docs_checks() {
    ./scripts/health.sh markdown docs-parity ui-labels harness
}

coordination() {
    uv run ai/scripts/test_coordinate_issues.py &&
        uv run ai/scripts/test_coordinate_roadmap.py &&
        uv run ai/scripts/test_work_issue_access.py
}

vet() { go vet ./...; }

unit_tests() { go test -short ./...; }

bootstrap() { bash scripts/test-bootstrap.sh; }

# The three gitbox-server binaries GitboxApp embeds, and the test that reads
# each one back against its pin.
server_build() {
    bash scripts/build-server.sh
    go test -short -tags serverbin ./cmd/gui/serverbin/
}

gui_build() {
    mkdir -p cmd/gui/build/windows
    cp assets/appicon.png cmd/gui/build/appicon.png
    cp assets/icon.ico cmd/gui/build/windows/icon.ico
    eval "$(bash scripts/stamp.sh)"
    local tags=serverbin
    case "$lane" in
        linux) tags=webkit2_41,serverbin ;;
        mac)
            # Go's runtime targets macOS 13; same minimum as ci.yml.
            export CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0
            ;;
    esac
    # -s: the frontend step already built frontend/dist.
    (cd cmd/gui && go run "$WAILS" build -s -tags "$tags" -ldflags "$LDFLAGS")
}

# The clean clone's `wails build` regenerated the bindings, so any difference
# from the committed ones is drift. Wails rewrites trailing whitespace and
# file modes on every run; those are not drift.
bindings() {
    git -c core.fileMode=false diff --exit-code --ignore-space-at-eol -- cmd/gui/frontend/wailsjs/go
}

# The built executable reports the stamp it was built from, carries the three
# server binaries of that same build, and is within its size ceiling.
artifact() {
    local exe
    case "$lane" in
        mac)   exe=cmd/gui/build/bin/GitboxApp.app/Contents/MacOS/GitboxApp ;;
        linux) exe=cmd/gui/build/bin/GitboxApp ;;
        win)   exe=cmd/gui/build/bin/GitboxApp.exe ;;
    esac
    eval "$(bash scripts/stamp.sh)"
    VERSION="$VERSION" COMMIT="$COMMIT" bash scripts/check-gui-artifact.sh \
        "$exe" "$(go env GOOS)/$(go env GOARCH)"
}

remote_it() { bash scripts/remote-it.sh; }

printf 'lane %s (%s) on %s, commit %s, slot %s\n' "$lane" "$mode" "$(uname -sm)" "$sha" "$slot"
step "checkout" checkout
cd "$work"
if [[ "$mode" == "docs" ]]; then
    [[ "$lane" != "mac" ]] || step "docs checks" docs_checks
    step "coordination" coordination
    printf '\nlane %s passed\n' "$lane"
    exit 0
fi
if [[ "$lane" == "remote-it" ]]; then
    step "remote-it" remote_it
    printf '\nlane %s passed\n' "$lane"
    exit 0
fi
# One identity for the whole lane, taken before any step changes the tree.
GITBOX_VERSION="$(git describe --tags --always)-gate"
export GITBOX_VERSION GITBOX_SERVER_TARGETS=all
step "frontend" frontend
case "$lane" in
    mac)
        step "health" health
        step "coordination" coordination
        ;;
    linux)
        step "go vet" vet
        step "go test -short" unit_tests
        step "bootstrap" bootstrap
        ;;
    win)
        step "coordination" coordination
        step "go test -short" unit_tests
        step "bootstrap" bootstrap
        ;;
esac
step "server binaries" server_build
step "gui build" gui_build
step "bindings" bindings
step "artifact" artifact

printf '\nlane %s passed\n' "$lane"
