#!/usr/bin/env bash
#
# release-local.sh — Build every release asset of a tag on my own machines
# and create the draft release.
#
# Runs on macOS, Linux or Windows (Git Bash). It builds the three platform
# lanes at once, each from a clean clone of the tag: a lane runs on this
# machine when it is that lane's platform, and otherwise over SSH on the
# build host that .env names, as gate.sh does:
#
#   mac    arm64 Mac   SSH_MAC_ARM_HOST    scripts/release-macos.sh: zips and DMGs
#   win    Windows     SSH_WIN_INTEL_HOST  scripts/release-lane.sh: zip and Inno Setup installer
#   linux  Linux       SSH_LINUX_HOST      scripts/release-lane.sh: zip and AppImage, in an
#                                          ubuntu:22.04 container (glibc 2.35 at most)
#
# Each lane clones and builds under ~/.cache/gitbox-release on its machine,
# or under <root>/gitbox-release when .env sets CACHE_ROOT_<PLATFORM> for the
# lane's platform; the Linux lane builds inside its container either way.
#
# Every lane builds with Wails v2.16.0, Node 24 and the current stable Go.
# Then the script collects the eight assets, writes one checksums.sha256,
# creates the draft release (or completes its own unsigned draft from an
# earlier run) and uploads everything. scripts/sign-release.sh then signs
# and publishes it. GitHub Actions only build a release when I start the CI
# workflow by hand (docs/releasing.md, CI fallback).
#
# Usage:
#   ./scripts/release-local.sh v2.19.0             # build, create the draft, upload
#   ./scripts/release-local.sh v2.19.0 --no-upload # build only; the tag may be local
#   ./scripts/release-local.sh -h                  # help
#
# The tag's commit must have passed ./scripts/gate.sh, because a tag push
# no longer runs tests: a pass marker in this clone for that commit or for
# one with the same tree (a squash merge lands its PR head's tree), or a
# passing local-gate status on GitHub. RELEASE_ALLOW_UNGATED=1 lifts that
# for --no-upload only. APPLE_IDENTITY and NOTARY_PROFILE reach
# release-macos.sh only when the mac lane runs on this machine.
#
# Output: ~/.cache/gitbox-release/<tag>-assets/ (dist/ and one log per lane).

# shellcheck source=_common.sh
source "$(dirname "$0")/_common.sh"

ASSETS=(
    gitbox-linux-amd64.zip
    gitbox-macos-amd64.dmg
    gitbox-macos-amd64.zip
    gitbox-macos-arm64.dmg
    gitbox-macos-arm64.zip
    gitbox-win-amd64-setup.exe
    gitbox-win-amd64.zip
    gitbox-x86_64.AppImage
)
LANES=(mac win linux)
CACHE=".cache/gitbox-release" # relative to the home folder of each machine
INBOX="$CACHE/in"

usage() {
    sed -n '2,/^$/p' "$0" | sed 's/^# \{0,1\}//'
    exit "${1:-0}"
}

tag="" upload=true
while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help) usage 0 ;;
        --no-upload) upload=false; shift ;;
        v*) [[ -z "$tag" ]] || die "one tag only"; tag="$1"; shift ;;
        *) die "unknown argument: $1 (see --help)" ;;
    esac
done
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "usage: release-local.sh <vX.Y.Z> [--no-upload]"
for t in git curl ssh scp; do
    command -v "$t" >/dev/null || die "$t not found"
done
$upload && { command -v gh >/dev/null || die "gh not found"; }

# ── Lanes: on this machine, or over SSH on the host from .env ──
lane_platform() {
    case "$1" in
        mac) echo "mac-arm" ;;
        win) echo "win-intel" ;;
        linux) echo "linux" ;;
    esac
}
lane_is_local() { [[ "$(lane_platform "$1")" == "$LOCAL_OS" ]]; }
lane_host() { ssh_host_for "$(lane_platform "$1")"; }
# lane_root <lane>: the folder that replaces ~/.cache for the lane's clone
# (CACHE_ROOT_* in .env), or nothing for the default.
lane_root() { cache_root_for "$(lane_platform "$1")"; }
lane_where() {
    if lane_is_local "$1"; then echo "this machine"; else echo "the $1 build host"; fi
}
# lane_run <lane> <command>: run a command in the lane machine's home folder.
lane_run() {
    if lane_is_local "$1"; then
        (cd "$HOME" && bash -c "$2")
    else
        run_on "$(lane_platform "$1")" "$2"
    fi
}
# lane_put <lane> <file> <path>: copy a file to a path under the lane machine's home.
lane_put() {
    if lane_is_local "$1"; then
        mkdir -p "$(dirname "$HOME/$3")" && cp "$2" "$HOME/$3"
    else
        scp -q "$2" "$(lane_host "$1"):$3"
    fi
}
# lane_get <lane> <path> <dir>: copy a file under the lane machine's home here.
lane_get() {
    if lane_is_local "$1"; then
        cp "$HOME/$2" "$3/"
    else
        scp -q "$(lane_host "$1"):$2" "$3/"
    fi
}
# lane_out <lane>: where the lane leaves its assets, under its home.
lane_out() {
    case "$1" in
        mac) echo "$CACHE/$tag/dist" ;;
        *) echo "$CACHE/out-$tag-$1" ;;
    esac
}
lane_assets() {
    case "$1" in
        mac) echo "gitbox-macos-arm64.zip gitbox-macos-amd64.zip gitbox-macos-arm64.dmg gitbox-macos-amd64.dmg" ;;
        win) echo "gitbox-win-amd64.zip gitbox-win-amd64-setup.exe" ;;
        linux) echo "gitbox-linux-amd64.zip gitbox-x86_64.AppImage" ;;
    esac
}

sha256() {
    # Git Bash's sha256sum marks binary files with "*"; ci.yml's lines have two spaces.
    if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi | sed 's/ \*/  /'
}

cd "$REPO_ROOT" || exit 1
origin_url="$(git config --get remote.origin.url)"
repo="$(printf '%s\n' "$origin_url" | sed -E 's|\.git$||; s|.*[:/]([^/]+/[^/]+)$|\1|')"
if $upload; then
    # Act as the owner for this script only; gh's active account stays (#583).
    command gh auth token --hostname github.com --user "${repo%%/*}" >/dev/null 2>&1 ||
        die "cannot select the gh account '${repo%%/*}' for $repo"
    gh() { "$REPO_ROOT/scripts/gh-as-owner.sh" "$@"; }
fi

header "Local release of $repo $tag"

# ── The tag: pushed and identical for an upload, local is enough for a dry run ──
git fetch -q origin "refs/tags/$tag:refs/tags/$tag" 2>/dev/null || true
local_obj="$(git rev-parse -q --verify "refs/tags/$tag")" || die "tag $tag not found"
remote_obj="$(git ls-remote origin "refs/tags/$tag" | awk '{print $1}')"
if $upload || [[ -n "$remote_obj" ]]; then
    [[ "$local_obj" == "$remote_obj" ]] || die "local tag $tag differs from origin's (or is not pushed)"
else
    info "tag $tag is not on origin: building it locally only"
fi
commit="$(git rev-parse "$tag^{commit}")"
ok "tag $tag → ${commit:0:12}"

# ── The commit passed the full local gate ──
# gate_evidence prints where the pass comes from, or fails. A squash merge
# writes a new commit with its PR head's tree, so a pass of any commit with
# the same tree counts.
gate_evidence() {
    local tree dir f sha t st head
    tree="$(git rev-parse "$commit^{tree}")"
    dir="$(git rev-parse --path-format=absolute --git-common-dir)/gitbox-gate"
    if [[ -d "$dir" ]]; then
        local shas=()
        for f in "$dir"/*; do
            sha="${f##*/}"
            [[ "$sha" =~ ^[0-9a-f]{40}$ ]] && grep -qx 'status=pass' "$f" && shas+=("$sha")
        done
        if [[ ${#shas[@]} -gt 0 ]]; then
            while read -r sha t; do
                [[ "$t" == "$tree" ]] && { echo "local gate marker of ${sha:0:12}"; return 0; }
            done < <(paste -d ' ' <(printf '%s\n' "${shas[@]}") \
                <(printf '%s^{tree}\n' "${shas[@]}" | git cat-file --batch-check='%(objectname)'))
        fi
    fi
    command -v gh >/dev/null || return 1
    # The latest local-gate status of a commit, as gate.sh --report posts it.
    status_of() {
        gh api "repos/$repo/commits/$1/statuses" \
            -q '[.[] | select(.context == "local-gate")][0] | "\(.state) \(.description)"' 2>/dev/null
    }
    st="$(status_of "$commit")" || st=""
    [[ "$st" == "success pass:"* ]] && { echo "local-gate status of ${commit:0:12} on GitHub"; return 0; }
    for head in $(gh api "repos/$repo/commits/$commit/pulls" -q '.[].head.sha' 2>/dev/null || true); do
        st="$(status_of "$head")" || continue
        [[ "$st" == "success pass:"* ]] || continue
        [[ "$(gh api "repos/$repo/git/commits/$head" -q .tree.sha 2>/dev/null)" == "$tree" ]] &&
            { echo "local-gate status of its PR head ${head:0:12} on GitHub"; return 0; }
    done
    return 1
}
if evidence="$(gate_evidence)"; then
    ok "local gate passed: $evidence"
elif ! $upload && [[ "${RELEASE_ALLOW_UNGATED:-}" == "1" ]]; then
    warn "no full local-gate pass for ${commit:0:12}; building anyway (RELEASE_ALLOW_UNGATED=1, --no-upload)"
else
    die "commit ${commit:0:12} has no full local-gate pass: check it out and run ./scripts/gate.sh here (a tag push no longer runs tests)"
fi

# ── One Go release for every machine, the current stable one ──
go_version="$(curl -fsS 'https://go.dev/VERSION?m=text' | head -1)" || die "cannot read the current Go release from go.dev"
[[ "$go_version" =~ ^go[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] || die "unexpected Go version from go.dev: $go_version"
ok "toolchain: $go_version, Node 24, Wails v2.16.0"

# ── The release: none yet, or an unsigned draft this script may complete ──
resume=false
if $upload; then
    if state="$(gh release view "$tag" --repo "$repo" --json isDraft -q .isDraft 2>&1)"; then
        [[ "$state" == "true" ]] || die "release $tag is already published"
        gh release view "$tag" --repo "$repo" --json assets -q '.assets[].name' | grep -qx 'checksums.sha256.sig' &&
            die "draft $tag is already signed; delete the draft to rebuild it"
        resume=true
        warn "an unsigned draft $tag exists: this run replaces its assets"
    elif [[ "$state" == *"release not found"* ]]; then
        ok "no release $tag yet"
    else
        die "cannot read release $tag: $state"
    fi
fi

# Remove what this run put on the build machines, however it ends. The mac
# lane's own folder stays until its assets are collected: it holds its logs.
# shellcheck disable=SC2329 # called through the trap below
cleanup_lanes() {
    local lane
    for lane in "${LANES[@]}"; do
        lane_is_local "$lane" || [[ -n "$(lane_host "$lane")" ]] || continue
        lane_run "$lane" "rm -rf $INBOX/release-*-$tag.sh $INBOX/release-$tag.bundle $CACHE/out-$tag-$lane" \
            >/dev/null 2>&1 || true
    done
}
trap cleanup_lanes EXIT

# ── Build machines: configured, reachable and ready ──
for lane in "${LANES[@]}"; do
    lane_root "$lane" >/dev/null || exit 1
    if ! lane_is_local "$lane"; then
        p="$(lane_platform "$lane")"
        [[ -n "$(lane_host "$lane")" ]] || die "no $(platform_label "$p") build host: set $(_ssh_var "$p") in .env"
        ssh -o BatchMode=yes -o ConnectTimeout=10 "$(lane_host "$lane")" true >/dev/null 2>&1 ||
            die "the $lane build host is unreachable over SSH"
        if [[ "$lane" == "mac" && -n "${APPLE_IDENTITY:-}${NOTARY_PROFILE:-}" ]]; then
            die "Apple signing needs the mac lane on this machine: run release-local.sh on the Mac"
        fi
    fi
    { lane_run "$lane" "mkdir -p $INBOX" && lane_put "$lane" "$REPO_ROOT/scripts/release-lane.sh" "$INBOX/release-lane-$tag.sh"; } ||
        die "cannot copy release-lane.sh to $(lane_where "$lane")"
    if [[ "$lane" == "mac" ]]; then
        lane_put mac "$REPO_ROOT/scripts/release-macos.sh" "$INBOX/release-macos-$tag.sh" ||
            die "cannot copy release-macos.sh to $(lane_where mac)"
    fi
    report="$(lane_run "$lane" "bash $INBOX/release-lane-$tag.sh check $lane" 2>&1)" ||
        die "$(lane_where "$lane"): ${report:-the check failed}"
    ok "$report ($(lane_where "$lane"))"
done

# ── The tag as a bundle, for clean clones on every machine ──
work="$HOME/$CACHE/$tag-assets"
dist="$work/dist"
rm -rf "$work"
mkdir -p "$dist"
git bundle create -q "$work/release.bundle" "refs/tags/$tag" 2>/dev/null || die "git bundle failed"
for lane in "${LANES[@]}"; do
    lane_put "$lane" "$work/release.bundle" "$INBOX/release-$tag.bundle" ||
        die "cannot copy the bundle to $(lane_where "$lane")"
done
rm -f "$work/release.bundle"

# ── Build on the three machines at once ──
build_lane() {
    local root
    root="$(lane_root "$1")" || return 1
    case "$1" in
        mac) lane_run mac "GITBOX_CACHE_ROOT=$root GITBOX_GO_VERSION=$go_version bash $INBOX/release-macos-$tag.sh $tag --no-upload --bundle $INBOX/release-$tag.bundle" ;;
        *) lane_run "$1" "GITBOX_CACHE_ROOT=$root bash $INBOX/release-lane-$tag.sh build $1 $tag $commit $INBOX/release-$tag.bundle $go_version" ;;
    esac
}
lane_job() {
    local lane="$1" t0=$SECONDS
    if build_lane "$lane" >"$work/$lane.log" 2>&1; then
        echo pass >"$work/$lane.status"
    else
        echo fail >"$work/$lane.status"
    fi
    echo $((SECONDS - t0)) >"$work/$lane.secs"
}
fmt_secs() { printf '%dm%02ds' $(($1 / 60)) $(($1 % 60)); }

header "Build"
t_start=$SECONDS
pids=()
for lane in "${LANES[@]}"; do
    info "$lane on $(lane_where "$lane") [log: $work/$lane.log]"
    lane_job "$lane" &
    pids+=($!)
done
for pid in "${pids[@]}"; do
    wait "$pid" || true
done
fails=0
for lane in "${LANES[@]}"; do
    secs="$(cat "$work/$lane.secs" 2>/dev/null || echo 0)"
    if [[ "$(cat "$work/$lane.status" 2>/dev/null)" == "pass" ]]; then
        ok "$(printf '%-6s %s' "$lane" "$(fmt_secs "$secs")")"
    else
        fail "$(printf '%-6s %s — %s' "$lane" "$(fmt_secs "$secs")" "$work/$lane.log")"
        tail -15 "$work/$lane.log" | sed 's/^/        /'
        fails=$((fails + 1))
    fi
done
[[ $fails -eq 0 ]] || die "$fails lane(s) failed; nothing was uploaded"
info "all lanes in $(fmt_secs $((SECONDS - t_start)))"

# ── Collect the assets and write their checksums ──
header "Assets"
for lane in "${LANES[@]}"; do
    for a in $(lane_assets "$lane"); do
        lane_get "$lane" "$(lane_out "$lane")/$a" "$dist" || die "cannot collect $a from $(lane_where "$lane")"
    done
done
lane_run mac "rm -rf $CACHE/$tag" >/dev/null 2>&1 || true

built="$(cd "$dist" && find . -maxdepth 1 -type f | sed 's|^\./||' | sort)"
want="$(printf '%s\n' "${ASSETS[@]}" | sort)"
[[ "$built" == "$want" ]] || die "the assets are not the expected eight:
$(diff <(echo "$want") <(echo "$built") || true)"
(cd "$dist" && sha256 "${ASSETS[@]}") | sort -k2 >"$work/checksums.sha256"
mv "$work/checksums.sha256" "$dist/checksums.sha256"
ok "8 assets and checksums.sha256 in $dist"

if ! $upload; then
    ok "built without uploading"
    exit 0
fi

# ── The draft release ──
header "Draft $tag"
if $resume; then
    keep="$(printf '%s\n' "${ASSETS[@]}" checksums.sha256)"
    while IFS= read -r a; do
        [[ -z "$a" ]] && continue
        grep -qxF "$a" <<<"$keep" && continue
        gh release delete-asset "$tag" "$a" --repo "$repo" --yes >/dev/null ||
            die "cannot remove the stale asset $a; re-run the script"
        info "removed stale asset $a"
    done < <(gh release view "$tag" --repo "$repo" --json assets -q '.assets[].name')
    gh release upload "$tag" --repo "$repo" --clobber "$dist"/* || die "upload failed; re-run the script"
else
    gh release create "$tag" --repo "$repo" --title "gitbox $tag" --generate-notes \
        --draft --verify-tag "$dist"/* >/dev/null || die "creating the draft failed; re-run the script"
fi

# Read the draft back: still a draft, and exactly these nine files.
[[ "$(gh release view "$tag" --repo "$repo" --json isDraft -q .isDraft)" == "true" ]] ||
    die "release $tag is not a draft after the upload"
got="$(gh release view "$tag" --repo "$repo" --json assets -q '.assets[].name' | sort)"
want="$(printf '%s\n' "${ASSETS[@]}" checksums.sha256 | sort)"
[[ "$got" == "$want" ]] || die "the draft's assets differ from the build:
$(diff <(echo "$want") <(echo "$got") || true)"
ok "draft $tag holds the 8 assets and checksums.sha256"
info "next: ./scripts/sign-release.sh $tag"
