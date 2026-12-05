#!/usr/bin/env bash
#
# release-local.sh — Build every release asset of a tag on my own machines
# and create the draft release.
#
# Runs on the arm64 Mac. It builds the macOS assets here with
# scripts/release-macos.sh and the Windows and Linux assets on the build
# hosts of the local gate (.env: SSH_WIN_INTEL_HOST, SSH_LINUX_HOST), all at
# once, each from a clean clone of the tag. scripts/release-lane.sh does the
# Windows and Linux work: Inno Setup on Windows, an ubuntu:22.04 container
# (Docker or Podman) on Linux so the binaries need no glibc newer than 2.35.
# Every machine builds with Wails v2.16.0, Node 24 and the current stable Go.
#
# Then it zips the binaries, writes one checksums.sha256 for the eight
# assets, creates the draft release (or completes its own unsigned draft
# from an earlier run) and uploads everything. scripts/sign-release.sh then
# signs and publishes it. GitHub Actions only build a release when I start
# the CI workflow by hand (docs/releasing.md, CI fallback).
#
# Usage:
#   ./scripts/release-local.sh v2.19.0             # build, create the draft, upload
#   ./scripts/release-local.sh v2.19.0 --no-upload # build only; the tag may be local
#   ./scripts/release-local.sh -h                  # help
#
# The tag's commit must have a full pass of ./scripts/gate.sh, because a tag
# push no longer runs tests. RELEASE_ALLOW_UNGATED=1 lifts that for
# --no-upload only.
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
INBOX=".cache/gitbox-release/in" # relative to the SSH home, as in gate.sh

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
[[ "$LOCAL_OS" == "mac-arm" ]] || die "run this on an arm64 Mac: it builds the macOS assets itself"
for t in git zip shasum curl ssh scp; do
    command -v "$t" >/dev/null || die "$t not found"
done
$upload && { command -v gh >/dev/null || die "gh not found"; }

cd "$REPO_ROOT" || exit 1
origin_url="$(git config --get remote.origin.url)"
repo="$(printf '%s\n' "$origin_url" | sed -E 's|\.git$||; s|.*[:/]([^/]+/[^/]+)$|\1|')"
if $upload; then
    gh auth switch --hostname github.com --user "${repo%%/*}" >/dev/null 2>&1 ||
        die "cannot select the gh account '${repo%%/*}' for $repo"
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
marker="$(git rev-parse --path-format=absolute --git-common-dir)/gitbox-gate/$commit"
if [[ -f "$marker" && "$(sed -n 's/^status=//p' "$marker")" == "pass" ]]; then
    ok "local gate passed for ${commit:0:12}"
elif ! $upload && [[ "${RELEASE_ALLOW_UNGATED:-}" == "1" ]]; then
    warn "no full local-gate pass for ${commit:0:12}; building anyway (RELEASE_ALLOW_UNGATED=1, --no-upload)"
else
    die "commit ${commit:0:12} has no full local-gate pass: check it out and run ./scripts/gate.sh (a tag push no longer runs tests)"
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

# ── Build hosts: configured, reachable and ready ──
lane_platform() {
    case "$1" in
        win) echo "win-intel" ;;
        linux) echo "linux" ;;
    esac
}
# Remove what this run put on the build hosts, however it ends.
# shellcheck disable=SC2329 # called through the trap below
cleanup_hosts() {
    local lane
    for lane in win linux; do
        run_on "$(lane_platform "$lane")" \
            "rm -rf $INBOX/release-lane-$tag.sh $INBOX/release-$tag.bundle .cache/gitbox-release/out-$tag-$lane" \
            >/dev/null 2>&1 || true
    done
}
trap cleanup_hosts EXIT
for lane in win linux; do
    host="$(ssh_host_for "$(lane_platform "$lane")")"
    [[ -n "$host" ]] || die "no $(platform_label "$(lane_platform "$lane")") build host: set $(_ssh_var "$(lane_platform "$lane")") in .env"
    ssh -o BatchMode=yes -o ConnectTimeout=10 "$host" true >/dev/null 2>&1 ||
        die "the $lane build host is unreachable over SSH"
    # shellcheck disable=SC2029 # the inbox path expands on the host, on purpose
    { ssh "$host" "mkdir -p $INBOX" &&
        scp -q "$REPO_ROOT/scripts/release-lane.sh" "$host:$INBOX/release-lane-$tag.sh"; } ||
        die "cannot copy release-lane.sh to the $lane build host"
    report="$(run_on "$(lane_platform "$lane")" "bash $INBOX/release-lane-$tag.sh check $lane" 2>&1)" ||
        die "${report:-the $lane build host check failed}"
    ok "$report"
done

# ── The tag as a bundle, for clean clones on the hosts ──
work="$HOME/.cache/gitbox-release/$tag-assets"
dist="$work/dist"
rm -rf "$work"
mkdir -p "$dist"
git bundle create -q "$work/release.bundle" "refs/tags/$tag" 2>/dev/null || die "git bundle failed"
for lane in win linux; do
    scp -q "$work/release.bundle" "$(ssh_host_for "$(lane_platform "$lane")"):$INBOX/release-$tag.bundle" ||
        die "cannot copy the bundle to the $lane build host"
done
rm -f "$work/release.bundle"

# ── Build on the three machines at once ──
build_lane() {
    case "$1" in
        mac) GITBOX_GO_VERSION="$go_version" bash "$REPO_ROOT/scripts/release-macos.sh" "$tag" --no-upload ;;
        *) run_on "$(lane_platform "$1")" \
            "bash $INBOX/release-lane-$tag.sh build $1 $tag $commit $INBOX/release-$tag.bundle $go_version" ;;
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
    info "$lane [log: $work/$lane.log]"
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

# ── Bring the binaries back and pack the assets as ci.yml did ──
header "Assets"
fetch() { # fetch <lane> <file> <dest-dir>
    scp -q "$(ssh_host_for "$(lane_platform "$1")"):.cache/gitbox-release/out-$tag-$1/$2" "$3/" ||
        die "cannot fetch $2 from the $1 build host"
}
mkdir -p "$work/win" "$work/linux"
fetch win GitboxApp.exe "$work/win"
fetch win gitbox-win-amd64-setup.exe "$dist"
fetch linux GitboxApp "$work/linux"
fetch linux gitbox-x86_64.AppImage "$dist"

(cd "$work/win" && zip -q "$dist/gitbox-win-amd64.zip" GitboxApp.exe)
# The Linux zip carries the registration script and the icon of the tag itself.
git archive "$commit" scripts/register-gitbox.sh assets/appicon.png | tar -x -C "$work/linux"
mv "$work/linux/scripts/register-gitbox.sh" "$work/linux/assets/appicon.png" "$work/linux/"
chmod 755 "$work/linux/GitboxApp" "$dist/gitbox-x86_64.AppImage"
(cd "$work/linux" && zip -q "$dist/gitbox-linux-amd64.zip" GitboxApp register-gitbox.sh appicon.png)
cp "$HOME/.cache/gitbox-release/$tag/dist"/gitbox-macos-* "$dist/"

built="$(cd "$dist" && find . -maxdepth 1 -type f | sed 's|^\./||' | sort)"
want="$(printf '%s\n' "${ASSETS[@]}" | sort)"
[[ "$built" == "$want" ]] || die "the assets are not the expected eight:
$(diff <(echo "$want") <(echo "$built") || true)"
(cd "$dist" && shasum -a 256 "${ASSETS[@]}") | sort -k2 >"$work/checksums.sha256"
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
