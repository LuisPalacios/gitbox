#!/usr/bin/env bash
#
# refresh-bench.sh — Measure refresh and Fetch all on a fixture fleet (#432).
#
# Builds gitbox-server for this machine (the gitboxserver build of cmd/gui)
# and test/fleetbench, then runs fleetbench: every server on loopback, every
# git setting, token and ssh file inside EMPTY_DIRECTORY. Nothing reads
# ~/.config/gitbox, ~/.gitconfig or ~/.ssh, and nothing leaves the machine.
#
# Usage:
#   scripts/demo-fleet/refresh-bench.sh {50|200|500} EMPTY_DIRECTORY [fleetbench flags]
#
# Extra flags go to fleetbench, for example -runs 1, -skip fetch-blackhole
# or -json report.json. GITBOX_SERVER=<path> measures that gitbox-server
# build instead of one built from this checkout.

set -euo pipefail

case "$(uname -s)" in
    Darwin|Linux) ;;
    *) echo "refresh-bench.sh: runs on macOS and Linux" >&2; exit 2 ;;
esac
case "${1:-}" in 50|200|500) ;; *) echo "usage: refresh-bench.sh {50|200|500} EMPTY_DIRECTORY [fleetbench flags]" >&2; exit 2 ;; esac
[[ $# -ge 2 ]] || { echo "usage: refresh-bench.sh {50|200|500} EMPTY_DIRECTORY [fleetbench flags]" >&2; exit 2; }
size=$1 dir=$2
shift 2

mkdir -p "$dir"
dir="$(cd "$dir" && pwd -P)"
[[ -z "$(ls -A "$dir")" ]] || { echo "refresh-bench.sh: $dir must be empty" >&2; exit 1; }
repo="$(cd "$(dirname "$0")/../.." && pwd)"
bin="$(mktemp -d)"
trap 'rm -rf "$bin"' EXIT

server="${GITBOX_SERVER:-}"
if [[ -z "$server" ]]; then
    server="$bin/gitbox-server"
    (cd "$repo" && go build -tags gitboxserver -o "$server" ./cmd/gui)
fi
[[ -x "$server" ]] || { echo "refresh-bench.sh: $server is not executable" >&2; exit 1; }
(cd "$repo" && go build -o "$bin/fleetbench" ./test/fleetbench)

"$bin/fleetbench" -size "$size" -dir "$dir" -server "$server" "$@"
