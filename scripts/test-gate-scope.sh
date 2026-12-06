#!/usr/bin/env bash
# I check that gate-scope.sh (#403) classifies changed paths for the remote-it lane:
# remote-mode files and Go sources the lane compiles are "needed", unrelated files are
# "unaffected", every static path still exists, and no input means unaffected.
# I also check its docs classification and its gated-base search (#590).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

failures=0
fail() { printf 'FAIL  %s\n' "$*"; failures=$((failures + 1)); }

# expect CODE PATH... — gate-scope.sh --files exits CODE for these paths.
expect() {
    local code="$1" rc=0; shift
    printf '%s\n' "$@" | bash scripts/gate-scope.sh --files >/dev/null || rc=$?
    [[ $rc -eq $code ]] || fail "paths '$*' exited $rc, want $code"
}

expect 1 pkg/remote/session.go
expect 1 test/sshd/Dockerfile
expect 1 scripts/remote-it.sh
expect 1 scripts/remote-it-weights.txt
expect 1 go.mod
expect 1 pkg/git/browser.go
expect 1 docs/a.md pkg/remote/x_test.go
expect 0 docs/gui-guide.md
expect 0 cmd/gui/frontend/src/main.ts
expect 0 pkg/git/hidewindow_windows.go
expect 0 pkg/reconcile/anything_test.go
printf '' | bash scripts/gate-scope.sh --files >/dev/null || fail "empty input must be unaffected"

for p in scripts/remote-it.sh scripts/remote-it-weights.txt \
    scripts/gate.sh scripts/gate-lane.sh scripts/gate-scope.sh \
    scripts/stamp.sh scripts/_common.sh go.mod go.sum pkg/remote test/sshd test/fakeforge; do
    [[ -e "$p" ]] || fail "gate-scope.sh lists $p, which no longer exists"
done

# expect_docs CODE PATH... — gate-scope.sh --docs --files exits CODE for these paths.
expect_docs() {
    local code="$1" rc=0; shift
    printf '%s\n' "$@" | bash scripts/gate-scope.sh --docs --files >/dev/null || rc=$?
    [[ $rc -eq $code ]] || fail "--docs: paths '$*' exited $rc, want $code"
}

expect_docs 0 docs/gui-guide.md docs/es/gui-guide.md readme.md
expect_docs 0 assets/screenshot-gui.png assets/es/screenshot-gui.png
expect_docs 0 ai/skills/merge-pr/SKILL.md .claude/skills/merge-pr/SKILL.md AGENTS.md
expect_docs 0 scripts/demo-fleet/shots/manifest.json docs/release-notes.md
expect_docs 1 docs/gui-guide.md pkg/git/browser.go
expect_docs 1 pkg/harness/tools-directory.md
expect_docs 1 cmd/gui/frontend/src/App.svelte
expect_docs 1 assets/appicon.png
expect_docs 1 assets/svg/ui/clone.svg
expect_docs 1 assets/icon.ico
expect_docs 1 scripts/gate.sh
expect_docs 1 scripts/notes.md
expect_docs 1 ai/scripts/sync.py
expect_docs 1 .claude/settings.json
printf '' | bash scripts/gate-scope.sh --docs --files >/dev/null || fail "--docs: empty input must be docs-only"

# The gated base: the nearest first-parent ancestor whose tree has a pass
# marker, a squash-merged copy of it included; partial markers do not count.
repo="$(mktemp -d)"
trap 'rm -rf "$repo"' EXIT
mkdir -p "$repo/scripts" "$repo/markers"
cp scripts/gate-scope.sh "$repo/scripts/"
g() { git -C "$repo" -c user.name=t -c user.email=t@example.invalid "$@"; }
g init -q
commit() { echo "$1" >"$repo/f"; g add f scripts; g commit -qm "$1"; g rev-parse HEAD; }
base_of() { bash "$repo/scripts/gate-scope.sh" --base "$repo/markers" || echo none; }
a="$(commit a)"
b="$(commit b)"
[[ "$(base_of)" == none ]] || fail "--base found a base without any marker"
printf 'sha=%s\nstatus=partial\n' "$b" >"$repo/markers/$b"
[[ "$(base_of)" == none ]] || fail "--base took a partial marker"
printf 'sha=%s\nstatus=pass\n' "$a" >"$repo/markers/$a"
[[ "$(base_of)" == "$a" ]] || fail "--base missed the gated parent"
c="$(commit c)"
# A squash merge of the gated PR head: a new commit with the same tree.
g checkout -q --detach "$a"
squash="$(commit c)"
printf 'sha=%s\nstatus=pass\n' "$c" >"$repo/markers/$c"
[[ "$(base_of)" == "$squash" ]] || fail "--base missed a commit whose tree passed elsewhere"
printf 'sha=%s\nstatus=pass\n' "0123456789abcdef0123456789abcdef01234567" \
    >"$repo/markers/0123456789abcdef0123456789abcdef01234567"
[[ "$(base_of)" == "$squash" ]] || fail "--base tripped on a marker of a commit the clone lacks"

[[ $failures -eq 0 ]] || exit 1
echo "gate-scope: all cases pass"
