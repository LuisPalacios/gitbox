#!/usr/bin/env bash
#
# env.sh — Shared paths for the demo fleet scripts (sourced, not run).
#
# DEMO_ROOT holds everything the demo creates: states/, upstreams/,
# gitconfig and logs. It defaults to /tmp/gitbox-demo, a fixed path with no
# user name in it, because screenshots show clone paths. Under Git Bash it
# defaults to a short temp path instead, because Windows MAX_PATH (260)
# breaks git object writes under deep folders. Paths are exported in native
# form so GitboxApp.exe and Python see the same thing.
#
# DEMO_STATE picks the fleet state (build.sh lists them); full by default.

KIT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Used by build.sh, run.sh and shots.sh, which source this file.
# shellcheck disable=SC2034
REPO_ROOT="$(cd "$KIT_DIR/../.." && pwd)"

native() { # native <path> — Windows-style path under Git Bash, unchanged elsewhere
    if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi
}

if [[ -z "${DEMO_ROOT:-}" ]]; then
    if command -v cygpath >/dev/null 2>&1; then
        DEMO_ROOT="$(native "${TEMP:-/tmp}")/gbdemo"
    else
        DEMO_ROOT=/tmp/gitbox-demo
    fi
fi
DEMO_STATE="${DEMO_STATE:-full}"
export DEMO_ROOT DEMO_STATE

# Isolation: the app and every git call read only demo state.
export XDG_CONFIG_HOME="$DEMO_ROOT/states/$DEMO_STATE/config"
export GIT_CONFIG_GLOBAL="$DEMO_ROOT/gitconfig"
export GIT_CONFIG_NOSYSTEM=1
