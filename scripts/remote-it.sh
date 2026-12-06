#!/usr/bin/env bash
#
# remote-it.sh — sshd integration tests of the remote-mode bootstrap (#239).
#
# Builds the gitbox-sshd test image (test/sshd) and a linux/amd64
# gitbox-server with the e2e_sentinel tag and the fake forge of the token
# canary (test/fakeforge, #242), then runs the sshd_integration
# tests of pkg/remote against fresh containers on an internal Docker network.
# It needs Docker and a Linux host: Docker Desktop on macOS cannot reach
# container IPs from the host. The local gate runs it in its remote-it lane.
#
# Usage:
#   scripts/remote-it.sh                 # every test
#   GITBOX_IT_RUN=TestFish scripts/remote-it.sh   # a -run pattern
#   GITBOX_SHARDS=4 scripts/remote-it.sh          # another number of processes
#
# It prints how long each part took, each shard's time, and the slowest
# tests, which is what scripts/remote-it-weights.txt is made from.
#
# It changes nothing outside a temporary folder, the gitbox-sshd image and
# the containers and network the tests start and remove.

set -euo pipefail

cd "$(dirname "$0")/.."

command -v docker >/dev/null 2>&1 || { echo "remote-it: docker is required" >&2; exit 1; }
[[ "$(uname -s)" == "Linux" ]] || { echo "remote-it: runs on Linux only (container IPs must be reachable)" >&2; exit 1; }

# begin NAME opens a timed part of the run and done_part closes it, printing
# how long it took.
begin() {
    part_name="$1" part_t0=$SECONDS
    echo ">> $part_name"
}
done_part() { echo "<< $part_name ($((SECONDS - part_t0))s)"; }

eval "$(bash scripts/stamp.sh)"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

begin "image gitbox-sshd"
docker build -q -t gitbox-sshd test/sshd >/dev/null
done_part

begin "server linux/amd64 (gitboxserver,e2e_sentinel) $VERSION"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -tags gitboxserver,e2e_sentinel -ldflags "$LDFLAGS" \
    -o "$out/gitbox-server" ./cmd/gui
done_part

begin "fakeforge linux/amd64"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$out/fakeforge" ./test/fakeforge
done_part

# The tests run in GITBOX_SHARDS test processes at the same time (default 5,
# 1 runs them in one process). Each process creates its own Docker network,
# named after its process id, so they never collide. GITBOX_IT_RUN narrows the
# battery before it is split.
shards="${GITBOX_SHARDS:-5}"
[[ "$shards" =~ ^[1-9][0-9]*$ ]] || { echo "remote-it: GITBOX_SHARDS must be a positive number" >&2; exit 1; }

begin "go test -c -race -tags sshd_integration ./pkg/remote/"
go test -c -race -tags sshd_integration -o "$out/remote.test" ./pkg/remote/
done_part

# The test binary cannot list its tests without the harness's environment, so
# read the names from the source files of the tagged build instead.
mapfile -t files < <(go list -tags sshd_integration -f '{{range .TestGoFiles}}{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{.}}{{"\n"}}{{end}}' ./pkg/remote/)
mapfile -t tests < <(cd pkg/remote && sed -n 's/^func \(Test[A-Za-z0-9_]*\)(t \*testing\.T).*/\1/p' "${files[@]}" | { grep -E -- "${GITBOX_IT_RUN:-.}" || true; } | sort -u)
[[ ${#tests[@]} -gt 0 ]] || { echo "remote-it: no test matches '${GITBOX_IT_RUN:-.}'" >&2; exit 1; }
[[ $shards -le ${#tests[@]} ]] || shards=${#tests[@]}

# A shard lasts as long as the sum of its tests, so the split balances
# measured seconds, not counts: scripts/remote-it-weights.txt holds the tests
# that take three seconds or more, and any other test weighs two.
default_weight=2
declare -A weight
while read -r secs name _; do
    [[ "$secs" =~ ^[1-9][0-9]*$ && "$name" =~ ^Test[A-Za-z0-9_]*$ ]] || continue
    weight[$name]=$secs
done < scripts/remote-it-weights.txt

# Longest first, each test to the shard with the least seconds so far.
mapfile -t ordered < <(
    for t in "${tests[@]}"; do
        printf '%d %s\n' "${weight[$t]:-$default_weight}" "$t"
    done | sort -k1,1nr -k2,2 | cut -d' ' -f2
)
declare -a pattern load count
for ((n = 0; n < shards; n++)); do
    pattern[n]="" load[n]=0 count[n]=0
done
for t in "${ordered[@]}"; do
    best=0
    for ((n = 1; n < shards; n++)); do
        if ((load[n] < load[best])); then best=$n; fi
    done
    pattern[best]+="${pattern[best]:+|}$t"
    load[best]=$((load[best] + ${weight[$t]:-$default_weight}))
    count[best]=$((count[best] + 1))
done
# The shards add up to the list: no test is left out or run twice.
covered=0
for n in "${!pattern[@]}"; do
    covered=$((covered + count[n]))
done
[[ $covered -eq ${#tests[@]} && ${#ordered[@]} -eq ${#tests[@]} ]] ||
    { echo "remote-it: shards cover $covered of ${#tests[@]} tests" >&2; exit 1; }

# The daemon tests of #247 wait minutes for the daemon's own fetch runs,
# beyond go test's default of 10 minutes for the whole battery.
echo ">> ${#tests[@]} tests in $shards shard(s)"
t_shards=$SECONDS
pids=()
for n in "${!pattern[@]}"; do
    (
        set +e
        t0=$SECONDS
        cd pkg/remote || exit 1
        GITBOX_IT_SERVER="$out/gitbox-server" \
        GITBOX_IT_FAKEFORGE="$out/fakeforge" \
        GITBOX_IT_VERSION="$VERSION" \
        GITBOX_IT_COMMIT="$COMMIT" \
        GITBOX_IT_IMAGE=gitbox-sshd \
            "$out/remote.test" -test.count=1 -test.v -test.timeout 30m -test.run "^(${pattern[n]})\$" \
            >"$out/shard-$n.log" 2>&1
        rc=$?
        echo $((SECONDS - t0)) >"$out/shard-$n.secs"
        exit $rc
    ) &
    pids+=($!)
done

rc=0
for n in "${!pids[@]}"; do
    if wait "${pids[n]}"; then status=ok; else status=FAILED; rc=1; fi
    echo ">> shard $((n + 1))/$shards: $status ($(cat "$out/shard-$n.secs" 2>/dev/null || echo "?")s, ${count[n]} tests, weight ${load[n]})"
    cat "$out/shard-$n.log"
done
echo "<< shards ($((SECONDS - t_shards))s)"

# What scripts/remote-it-weights.txt is made from.
echo ">> slowest tests (seconds)"
sed -n 's/^--- PASS: \(Test[A-Za-z0-9_]*\) (\([0-9.]*\)s)$/\2 \1/p' "$out"/shard-*.log | sort -rn | head -12
exit $rc
