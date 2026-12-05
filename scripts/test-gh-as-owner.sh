#!/usr/bin/env bash
# I check that gh-as-owner.sh runs gh as the origin owner with a per-command
# GH_TOKEN, never switches gh's active account, never prints the token, and
# stops when gh has no login for the owner (#583). A fake gh on PATH records
# every call; no real gh, network or keyring is touched.
# GH_AS_OWNER_SH points the fixture at another copy of the wrapper.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
wrapper="$(cd "$(dirname "${GH_AS_OWNER_SH:-scripts/gh-as-owner.sh}")" && pwd)/$(basename "${GH_AS_OWNER_SH:-scripts/gh-as-owner.sh}")"

fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
failures=0
fail() { printf 'FAIL  %s\n' "$*"; failures=$((failures + 1)); }

# The fake gh knows one login, Owner-1. `auth token` prints its token; any
# other call records its arguments and the GH_TOKEN it got, then exits 7 so
# the test sees the exit status pass through.
mkdir -p "$fixture/bin"
cat >"$fixture/bin/gh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_LOG"
if [[ "$1 $2" == "auth token" ]]; then
    [[ "$*" == "auth token --hostname github.com --user Owner-1" ]] || exit 1
    printf 'tok-secret-owner-1\n'
    exit 0
fi
printf '%s\n' "${GH_TOKEN:-}" >"$FAKE_TOKEN"
printf 'gh ran\n'
exit 7
EOF
chmod +x "$fixture/bin/gh"
export PATH="$fixture/bin:$PATH" FAKE_LOG="$fixture/gh.log" FAKE_TOKEN="$fixture/token"

# clone URL — a throwaway repository with that origin and a copy of the wrapper.
clone() {
    local dir="$fixture/repo-$RANDOM"
    mkdir -p "$dir/scripts"
    git init -q "$dir"
    [[ -n "$1" ]] && git -C "$dir" remote add origin "$1"
    cp "$wrapper" "$dir/scripts/gh-as-owner.sh"
    printf '%s\n' "$dir/scripts/gh-as-owner.sh"
}

# run WRAPPER ARGS... — sets rc, out (stdout + stderr) and resets the fakes.
run() {
    : >"$FAKE_LOG"; rm -f "$FAKE_TOKEN"
    rc=0
    out="$(bash "$@" 2>&1)" || rc=$?
}

for url in https://github.com/Owner-1/repo.git https://someone@github.com/Owner-1/repo \
    git@github.com:Owner-1/repo.git ssh://git@github.com/Owner-1/repo.git; do
    w="$(clone "$url")"
    run "$w" pr view 12 --json title
    [[ $rc -eq 7 ]] || fail "$url: exit $rc, want gh's 7"
    [[ "$out" == "gh ran" ]] || fail "$url: output '$out'"
    [[ "$(cat "$FAKE_TOKEN" 2>/dev/null)" == "tok-secret-owner-1" ]] || fail "$url: gh did not get the owner's GH_TOKEN"
    grep -qxF "pr view 12 --json title" "$FAKE_LOG" || fail "$url: arguments not passed through"
    run "$w" --owner
    [[ $rc -eq 0 && "$out" == "Owner-1" ]] || fail "$url: --owner printed '$out' (exit $rc)"
done

# Never a gh auth switch, never the token in the output.
w="$(clone https://github.com/Owner-1/repo.git)"
run "$w" issue view 1
if grep -q '^auth switch' "$FAKE_LOG"; then fail "the wrapper ran gh auth switch"; fi
case "$out" in *tok-secret*) fail "the token reached the output" ;; esac

# An owner gh has no login for stops before the gh command runs.
w="$(clone https://github.com/Other-Org/repo.git)"
run "$w" pr create --title x
[[ $rc -eq 1 ]] || fail "unknown owner: exit $rc, want 1"
grep -qF "no login for 'Other-Org'" <<<"$out" || fail "unknown owner: message '$out'"
if grep -q '^pr create' "$FAKE_LOG"; then fail "unknown owner: gh pr create ran anyway"; fi
[[ ! -e "$FAKE_TOKEN" ]] || fail "unknown owner: gh ran with a token"

# No origin, and no arguments.
w="$(clone "")"
run "$w" issue view 1
[[ $rc -eq 1 ]] || fail "no origin: exit $rc, want 1"
grep -qF "no remote.origin.url" <<<"$out" || fail "no origin: message '$out'"
w="$(clone https://github.com/Owner-1/repo.git)"
run "$w"
[[ $rc -eq 1 ]] || fail "no arguments: exit $rc, want 1"
grep -qF "usage:" <<<"$out" || fail "no arguments: message '$out'"

if [[ $failures -gt 0 ]]; then
    printf '%d failure(s)\n' "$failures"
    exit 1
fi
printf 'gh-as-owner: all cases pass\n'
