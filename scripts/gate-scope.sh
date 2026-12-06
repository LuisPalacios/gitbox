#!/usr/bin/env bash
#
# gate-scope.sh — Decide what a diff can affect, for the local gate (#403, #590).
#
# gate.sh runs only the work whose inputs changed since a commit that already
# passed every lane. This script holds that policy; gate.sh only applies it.
#
# Usage:
#   scripts/gate-scope.sh [BASE]          # can the diff affect the remote-it lane?
#   scripts/gate-scope.sh --files         # same, changed paths read from stdin
#   scripts/gate-scope.sh --docs BASE     # is the diff documentation only?
#   scripts/gate-scope.sh --docs --files  # same, changed paths read from stdin
#   scripts/gate-scope.sh --base DIR      # nearest gated commit (markers in DIR)
#
# BASE defaults to origin/main; HEAD is the head. Any doubt (a failed git or
# go call) counts as needed.
#
# remote-it mode prints "needed: <path>" and exits 1 when the lane must run,
# or prints "unaffected" and exits 0. A path needs the lane when it is:
#   - under pkg/remote/, test/sshd/ or test/fakeforge/
#   - go.mod, go.sum, or one of the scripts that build or run the lane
#   - a non-test source or embedded file of any Go package that the lane's
#     builds or tests compile (go list -deps of the server build, the fake
#     forge and the sshd_integration test build of pkg/remote)
#
# --docs prints "docs-only" and exits 0 when every changed path is
# documentation, or prints "code: <path>" and exits 1. Documentation is a
# path that no build, Go test, frontend test or script reads:
#   - anything under docs/
#   - a Markdown file outside cmd/, pkg/, internal/, test/, scripts/ and
#     ai/scripts/ (Go embeds Markdown there, and tests read fixtures)
#   - a screenshot under assets/ (png, jpg, gif, webp), except the app icon
#     and assets/svg/, which the GUI build reads
#   - scripts/demo-fleet/shots/manifest.json, which only the screenshot tool reads
# The gate's docs lane then runs the checks that do read them: Markdown lint,
# docs parity, UI labels, the harness drift check and the coordination suites.
#
# --base prints the nearest first-parent ancestor of HEAD, HEAD included,
# whose tree has a full pass marker in DIR (status=pass), and exits 0; it
# exits 1 when none of the last 200 commits has one. A marker vouches for its
# tree, so a squash merge of a gated PR head counts.

set -euo pipefail

cd "$(dirname "$0")/.."

needed() { echo "needed: $1"; exit 1; }

static_match() {
    case "$1" in
        pkg/remote/*|test/sshd/*|test/fakeforge/*) return 0 ;;
        go.mod|go.sum) return 0 ;;
        scripts/remote-it.sh|scripts/remote-it-weights.txt) return 0 ;;
        scripts/gate.sh|scripts/gate-lane.sh|scripts/gate-scope.sh) return 0 ;;
        scripts/stamp.sh|scripts/_common.sh) return 0 ;;
    esac
    return 1
}

# doc_path PATH — true when no build, test or script reads PATH.
doc_path() {
    case "$1" in
        scripts/demo-fleet/shots/manifest.json) return 0 ;;
        cmd/*|pkg/*|internal/*|test/*|scripts/*|ai/scripts/*) return 1 ;;
        docs/*|*.md) return 0 ;;
        assets/svg/*|assets/appicon.png) return 1 ;;
        assets/*.png|assets/*.jpg|assets/*.gif|assets/*.webp) return 0 ;;
    esac
    return 1
}

# Repo-relative files of every package the lane compiles, one per line.
lane_sources() {
    local root
    # On Windows go prints C:\dir paths, so take the root in that form
    # (pwd -W, Git Bash only) and compare both with forward slashes.
    root="$(pwd -W 2>/dev/null || pwd)"
    # The lane runs on linux/amd64, so list that platform's files.
    export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
    {
        go list -deps -tags gitboxserver,e2e_sentinel \
            -f '{{.Dir}}{{"\t"}}{{join .GoFiles " "}} {{join .CgoFiles " "}} {{join .EmbedFiles " "}}' ./cmd/gui
        go list -deps -tags sshd_integration \
            -f '{{.Dir}}{{"\t"}}{{join .GoFiles " "}} {{join .EmbedFiles " "}}' ./pkg/remote ./test/fakeforge
    } | awk -F'\t' -v root="$root/" '
        { gsub(/\\/, "/", $1) }
        index($1, root) == 1 {
            dir = substr($1, length(root) + 1)
            n = split($2, f, " ")
            for (i = 1; i <= n; i++) print dir "/" f[i]
        }' | sort -u
}

# gated_base DIR — the nearest first-parent ancestor of HEAD whose tree has
# a full pass marker in DIR.
gated_base() {
    local dir="$1" f sha shas=() trees commit tree
    [[ -d "$dir" ]] || return 1
    for f in "$dir"/*; do
        sha="${f##*/}"
        [[ "$sha" =~ ^[0-9a-f]{40}$ ]] && grep -qx 'status=pass' "$f" && shas+=("$sha")
    done
    [[ ${#shas[@]} -gt 0 ]] || return 1
    # The trees that passed, one per line; a marker of a commit this clone
    # no longer has prints "missing" and matches nothing.
    trees="$(printf '%s^{tree}\n' "${shas[@]}" | git cat-file --batch-check='%(objectname)')"
    while read -r commit tree; do
        if grep -qxF -- "$tree" <<<"$trees"; then
            echo "$commit"
            return 0
        fi
    done < <(git log --first-parent -n 200 --format='%H %T' HEAD)
    return 1
}

mode=remote-it
case "${1:-}" in
    --base)
        [[ $# -eq 2 ]] || { echo "usage: gate-scope.sh --base DIR" >&2; exit 2; }
        gated_base "$2"
        exit ;;
    --docs) mode=docs; shift ;;
esac

if [[ "${1:-}" == "--files" ]]; then
    changed="$(cat)"
else
    base="${1:-origin/main}"
    changed="$(git -c core.quotepath=false diff --name-only "$base"...HEAD --)" || {
        if [[ "$mode" == docs ]]; then echo "code: git diff against $base failed"; exit 1; fi
        needed "git diff against $base failed"
    }
fi

if [[ "$mode" == docs ]]; then
    while IFS= read -r path; do
        [[ -n "$path" ]] || continue
        doc_path "$path" || { echo "code: $path"; exit 1; }
    done <<<"$changed"
    echo "docs-only"
    exit 0
fi

[[ -n "$changed" ]] || { echo "unaffected"; exit 0; }

sources=""
while IFS= read -r path; do
    [[ -n "$path" ]] || continue
    if static_match "$path"; then needed "$path"; fi
    case "$path" in
        *.go|*.s|*.h|*.c|*/embed/*|*/gen/*|*.json|*.txt|*.tmpl) ;;
        *) continue ;;
    esac
    case "$path" in *_test.go) continue ;; esac
    if [[ -z "$sources" ]]; then
        sources="$(lane_sources)" || needed "go list failed"
        [[ -n "$sources" ]] || needed "go list returned no packages"
    fi
    if grep -qxF -- "$path" <<<"$sources"; then needed "$path"; fi
done <<<"$changed"

echo "unaffected"
