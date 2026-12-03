#!/usr/bin/env bash
#
# shots.sh — Regenerate the documentation screenshots from the demo fleet.
#
# One command builds everything it needs and writes the images:
#   1. the frontend (cmd/gui/frontend/dist), when it is missing;
#   2. gitbox-server, with a fixed version stamp;
#   3. the demo fleet (build.sh), saved as $DEMO_ROOT/pristine.tar;
#   4. the mock provider APIs (mock.py), stopped on exit;
#   5. every image of shots/manifest.json, rendered by shots/capture.mjs in
#      headless Chrome, in English and Spanish;
#   6. a 256-colour palette for each PNG (shots/pngtool.py), then the copy
#      into assets/ (English) and assets/es/ (Spanish).
#
# --verify writes nothing to assets/. It builds the fleet twice and compares
# every commit SHA, checks that the fleet shows the states the History
# screenshots need, then captures every image twice and compares them pixel
# by pixel. It exits non-zero on any difference.
#
# Needs: git, go, node (22 or later), npm, uv and Google Chrome (set CHROME
# to its binary when it is not in the macOS default place). Nothing touches
# ~/.config/gitbox, ~/.gitconfig or the credential store.
#
# Usage:
#   ./scripts/demo-fleet/shots.sh                    # every image, both languages
#   ./scripts/demo-fleet/shots.sh --only hero,history --lang en
#   ./scripts/demo-fleet/shots.sh --out /tmp/shots   # write there, not assets/
#   ./scripts/demo-fleet/shots.sh --verify

set -euo pipefail
# shellcheck source=env.sh
source "$(dirname "$0")/env.sh"

only='' lang='' out='' verify=0
while [[ $# -gt 0 ]]; do
    case "$1" in
        --only)   only="$2"; shift 2 ;;
        --lang)   lang="$2"; shift 2 ;;
        --out)    out="$2"; shift 2 ;;
        --verify) verify=1; shift ;;
        -h|--help) sed -n '3,29p' "$0"; exit 0 ;;
        *) echo "error: unknown option $1" >&2; exit 2 ;;
    esac
done
for tool in git go node npm uv tar curl; do
    command -v "$tool" >/dev/null || { echo "error: $tool is not installed" >&2; exit 1; }
done

shots="$KIT_DIR/shots"
server="$DEMO_ROOT/bin/gitbox-server"
mkdir -p "$DEMO_ROOT/bin"

step() { printf '\n== %s\n' "$*"; }

step "frontend"
if [[ ! -f "$REPO_ROOT/cmd/gui/frontend/dist/index.html" ]]; then
    (cd "$REPO_ROOT/cmd/gui/frontend" && npm ci && npm run build)
else
    echo "cmd/gui/frontend/dist is built"
fi

step "gitbox-server"
(cd "$REPO_ROOT" && go build -tags gitboxserver \
    -ldflags "-X main.version=2.0.0-demo -X main.commit=0000000000000000000000000000000000000000" \
    -o "$server" ./cmd/gui)
echo "$server"

fleet() { # fleet — build the demo fleet and save it for capture.mjs
    "$KIT_DIR/build.sh"
    tar -cf "$DEMO_ROOT/pristine.tar" -C "$DEMO_ROOT" states upstreams
}

# check_states — the states the History screenshots show, in the full state.
check_states() {
    local wp="$DEMO_ROOT/states/full/home/git/github-acme/acme-corp/web-portal" bad=0
    local up="$DEMO_ROOT/upstreams/github-acme/acme-corp/web-portal.git"
    local authors merges tags ahead behind dirty worktrees dates
    # The incoming versions are on the server only, as after a push by
    # someone else: fetch them from the bare upstream to count them.
    git -C "$wp" fetch -q "$up" main
    authors=$(git -C "$wp" log --all --format=%ae | sort -u | wc -l | tr -d ' ')
    merges=$(git -C "$wp" log --merges --format=%h | wc -l | tr -d ' ')
    tags=$(git -C "$wp" tag | wc -l | tr -d ' ')
    ahead=$(git -C "$wp" rev-list --count '@{upstream}..HEAD')
    behind=$(git -C "$wp" rev-list --count HEAD..FETCH_HEAD)
    dirty=$(git -C "$wp" status --porcelain | wc -l | tr -d ' ')
    worktrees=$(git -C "$wp" worktree list | wc -l | tr -d ' ')
    dates=$(git -C "$wp" log --all --format=%cI | sort -u | sed -n '1p;$p' | tr '\n' ' ')
    printf '  web-portal: %s authors, %s merges, %s tags, %s unpublished, %s incoming, %s unsaved files, %s worktrees, dates %s\n' \
        "$authors" "$merges" "$tags" "$ahead" "$behind" "$dirty" "$worktrees" "$dates"
    (( authors >= 4 )) || { echo "  FAIL fewer than 4 authors"; bad=1; }
    (( merges >= 2 )) || { echo "  FAIL fewer than 2 merges"; bad=1; }
    (( tags >= 1 )) || { echo "  FAIL no tag"; bad=1; }
    (( ahead >= 1 )) || { echo "  FAIL no unpublished commit"; bad=1; }
    (( behind >= 1 )) || { echo "  FAIL no incoming commit"; bad=1; }
    (( dirty >= 1 )) || { echo "  FAIL no unsaved change"; bad=1; }
    (( worktrees >= 2 )) || { echo "  FAIL no linked worktree"; bad=1; }
    if git -C "$wp" log --all --format=%ae | grep -qv '@example\.com$'; then
        echo "  FAIL an author outside example.com"; bad=1
    fi
    # Load older history needs more versions than the History tab reads at
    # once (200); Bring in updates needs a clean clone that is only behind.
    local dotfiles="$DEMO_ROOT/states/full/home/git/forge-homelab/tools/dotfiles"
    local ansible="$DEMO_ROOT/states/full/home/git/forge-homelab/infra/ansible"
    local versions only_ahead only_behind only_dirty
    versions=$(git -C "$dotfiles" rev-list --count HEAD)
    git -C "$ansible" fetch -q "$DEMO_ROOT/upstreams/forge-homelab/infra/ansible.git" main
    only_ahead=$(git -C "$ansible" rev-list --count FETCH_HEAD..HEAD)
    only_behind=$(git -C "$ansible" rev-list --count HEAD..FETCH_HEAD)
    only_dirty=$(git -C "$ansible" status --porcelain | wc -l | tr -d ' ')
    printf '  dotfiles: %s versions; ansible: %s unpublished, %s incoming, %s unsaved files\n' \
        "$versions" "$only_ahead" "$only_behind" "$only_dirty"
    (( versions > 200 )) || { echo "  FAIL dotfiles has 200 versions or fewer"; bad=1; }
    (( only_ahead == 0 && only_behind >= 1 && only_dirty == 0 )) || { echo "  FAIL ansible is not only behind"; bad=1; }
    return "$bad"
}

step "mock provider APIs"
if curl -s -o /dev/null http://127.0.0.1:3001/api/v1/user; then
    echo "already running on 127.0.0.1:3001-3004"
else
    uv run "$KIT_DIR/mock.py" 2> "$DEMO_ROOT/mock.log" &
    mock=$!
    trap 'kill "$mock" 2>/dev/null || true' EXIT
    for _ in $(seq 60); do
        curl -s -o /dev/null http://127.0.0.1:3001/api/v1/user && break
        sleep 0.5
    done
    curl -s -o /dev/null http://127.0.0.1:3001/api/v1/user || { echo "error: mock.py did not start (see $DEMO_ROOT/mock.log)" >&2; exit 1; }
    echo "started (log: $DEMO_ROOT/mock.log)"
fi

capture() { # capture <dir> — render the selected images into <dir>
    local args=(--root "$DEMO_ROOT" --server "$server" --out "$1")
    [[ -n "$only" ]] && args+=(--only "$only")
    [[ -n "$lang" ]] && args+=(--lang "$lang")
    [[ -n "${CHROME:-}" ]] && args+=(--chrome "$CHROME")
    rm -rf "$1"
    mkdir -p "$1"
    node "$shots/capture.mjs" "${args[@]}"
}

if (( verify )); then
    step "fleet, twice"
    fleet
    cp "$DEMO_ROOT/fleet-shas.txt" "$DEMO_ROOT/fleet-shas.first"
    fleet
    if diff -u "$DEMO_ROOT/fleet-shas.first" "$DEMO_ROOT/fleet-shas.txt"; then
        echo "fleet: $(wc -l < "$DEMO_ROOT/fleet-shas.txt" | tr -d ' ') refs, identical in both builds"
    else
        echo "FAIL the two fleet builds differ" >&2; exit 1
    fi
    step "fleet states"
    check_states || { echo "FAIL the fleet misses a state" >&2; exit 1; }
    step "capture, twice"
    capture "$DEMO_ROOT/shots/first"
    capture "$DEMO_ROOT/shots/second"
    step "pixel compare"
    uv run "$shots/pngtool.py" compare "$DEMO_ROOT/shots/first" "$DEMO_ROOT/shots/second"
    echo "verify: passed"
    exit 0
fi

step "fleet"
fleet
step "capture"
capture "$DEMO_ROOT/shots/new"
step "optimize"
uv run "$shots/pngtool.py" optimize "$DEMO_ROOT/shots/new"
dest="${out:-$REPO_ROOT/assets}"
mkdir -p "$dest"
cp -R "$DEMO_ROOT/shots/new/." "$dest/"
echo "images written to $dest"
