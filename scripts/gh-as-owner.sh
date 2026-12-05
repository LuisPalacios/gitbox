#!/usr/bin/env bash
#
# gh-as-owner.sh — Run one gh command as the account that owns this clone's
# origin, without changing gh's active account (#583).
#
#   ./scripts/gh-as-owner.sh <gh arguments...>
#   ./scripts/gh-as-owner.sh --owner        print the owner and exit
#
# gh keeps one active account per host for every terminal and agent session
# of the user, so `gh auth switch` in one session changes it for all the
# others. Instead, this reads the owner's stored token with
# `gh auth token --user <owner>` and hands it to this one gh process in
# GH_TOKEN. The token never reaches the output, a file or a log.
#
# The owner is the first path segment of remote.origin.url in the clone that
# holds this script. When gh has no login for that account, it stops: it
# never falls back to the active account and never runs `gh auth login`.
set -euo pipefail

host=github.com
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

die() { printf 'gh-as-owner: %s\n' "$*" >&2; exit 1; }

origin_url="$(git -C "$repo_root" config --get remote.origin.url)" \
    || die "this clone has no remote.origin.url"
owner="$(printf '%s\n' "$origin_url" | sed -E 's|\.git$||; s|/+$||; s|.*[:/]([^/:]+)/[^/]+$|\1|')"
[[ "$owner" =~ ^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$ ]] \
    || die "cannot read an owner from remote.origin.url"

if [[ "${1:-}" == "--owner" ]]; then
    printf '%s\n' "$owner"
    exit 0
fi
[[ $# -gt 0 ]] || die "usage: gh-as-owner.sh <gh arguments...> | --owner"

command -v gh >/dev/null || die "gh not found"
token="$(gh auth token --hostname "$host" --user "$owner" 2>/dev/null)" && [[ -n "$token" ]] \
    || die "gh has no login for '$owner' on $host; log in with 'gh auth login' or confirm the intended account"

GH_TOKEN="$token" exec gh "$@"
