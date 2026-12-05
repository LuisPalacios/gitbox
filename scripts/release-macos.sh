#!/usr/bin/env bash
#
# release-macos.sh — Build the macOS release assets locally, and attach them
# to a CI-built draft release when asked.
#
# GitHub's hosted macOS runners queue for a long time and often cancel the
# job before it starts. This script runs on the maintainer's Mac (arm64): it
# clones the tag into a clean directory, builds GitboxApp for darwin/arm64
# and darwin/amd64 with the pinned toolchain (Wails v2.16.0, Node 24, the
# current stable Go), zips each app and packs each DMG.
#
# scripts/release-local.sh runs it with --no-upload as the macOS part of a
# full local release. On the CI fallback path, it runs after the CI workflow
# has created the draft: it uploads the four files and adds their SHA-256
# lines to the draft's checksums.sha256. Then sign-release.sh signs and
# publishes the release.
#
# Usage:
#   ./scripts/release-macos.sh v2.7.4             # build and upload to the CI draft
#   ./scripts/release-macos.sh v2.7.4 --no-upload # build only, keep the files;
#                                                 # the tag may be local only
#   release-macos.sh v2.7.4 --no-upload --bundle <file>
#                     build the tag from a git bundle: how release-local.sh
#                     runs it, here or on a Mac it reaches over SSH
#
# Apple signing (optional, off unless set):
#   APPLE_IDENTITY  codesign identity from the login keychain, for example
#                   "Developer ID Application: Name (TEAMID)"
#   NOTARY_PROFILE  notarytool keychain profile (xcrun notarytool
#                   store-credentials); needs APPLE_IDENTITY
#
# Toolchain:
#   GITBOX_GO_VERSION  Go release to build with (default: the current one
#                      from go.dev); a Node other than 24 on PATH is replaced
#                      by Node 24 from nodejs.org, checked against its SHA-256
#
# Output stays in ~/.cache/gitbox-release/<tag>/. GITBOX_CACHE_ROOT, when set,
# moves the clone and the build to <root>/gitbox-release/work-<tag>-mac; it
# must be a real path. See docs/releasing.md.

set -euo pipefail

G='\033[0;32m' R='\033[0;31m' C='\033[0;36m' D='\033[0;90m' N='\033[0m'
header() { printf '\n%b━━ %s ━━%b\n\n' "$C" "$*" "$N"; }
ok()     { printf '  %bok%b    %s\n' "$G" "$N" "$*"; }
info()   { printf '  %binfo%b  %s\n' "$D" "$N" "$*"; }
die()    { printf '%berror:%b %s\n' "$R" "$N" "$*" >&2; exit 1; }

WAILS_VERSION="v2.16.0" # same as ci.yml, gate-lane.sh and release-lane.sh
NODE_MAJOR=24           # same as ci.yml and release-lane.sh
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Non-interactive SSH sessions skip the login profile; same prefixes as gate-lane.sh.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"

tag="${1:-}"
[[ $# -gt 0 ]] && shift
upload=true bundle=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --no-upload) upload=false; shift ;;
        --bundle) [[ $# -ge 2 ]] || die "--bundle needs a file"; bundle="$2"; shift 2 ;;
        *) die "usage: release-macos.sh <vX.Y.Z> [--no-upload] [--bundle <file>]" ;;
    esac
done
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "usage: release-macos.sh <vX.Y.Z> [--no-upload] [--bundle <file>]"
[[ -z "$bundle" ]] || ! $upload || die "--bundle builds only: add --no-upload"
[[ "$(uname -s)" == "Darwin" && "$(uname -m)" == "arm64" ]] || die "run this on an arm64 Mac"
[[ -z "${NOTARY_PROFILE:-}" || -n "${APPLE_IDENTITY:-}" ]] || die "NOTARY_PROFILE needs APPLE_IDENTITY"
for t in git go npm zip create-dmg shasum curl; do
    command -v "$t" >/dev/null || die "$t not found"
done
if $upload; then command -v gh >/dev/null || die "gh not found"; fi

if [[ -n "$bundle" ]]; then
    # release-local.sh checked the tag and sends it as a bundle, so this
    # Mac needs no clone of its own.
    [[ -f "$bundle" ]] || die "no bundle at $bundle"
    bundle="$(cd "$(dirname "$bundle")" && pwd)/$(basename "$bundle")"
    header "macOS release assets for $tag"
else
    origin_url="$(git -C "$REPO_ROOT" config --get remote.origin.url)"
    repo="$(echo "$origin_url" | sed -E 's|.*[:/]([^/]+/[^/]+)$|\1|; s|\.git$||')"
    # Act as the repo owner for this script only, when gh has its login;
    # gh's active account stays (#583).
    if command gh auth token --hostname github.com --user "${repo%%/*}" >/dev/null 2>&1; then
        gh() { "$REPO_ROOT/scripts/gh-as-owner.sh" "$@"; }
    fi

    header "macOS release assets for $repo $tag"

    # ── The local tag must be the published tag (a dry run may use a local one) ──
    git -C "$REPO_ROOT" fetch -q origin "refs/tags/$tag:refs/tags/$tag" 2>/dev/null || true
    local_obj="$(git -C "$REPO_ROOT" rev-parse -q --verify "refs/tags/$tag")" || die "tag $tag not found"
    remote_obj="$(git -C "$REPO_ROOT" ls-remote origin "refs/tags/$tag" | awk '{print $1}')"
    if $upload || [[ -n "$remote_obj" ]]; then
        [[ "$local_obj" == "$remote_obj" ]] || die "local tag $tag differs from origin's (or is not pushed)"
    else
        info "tag $tag is not on origin: building it locally only"
    fi
    commit="$(git -C "$REPO_ROOT" rev-parse "$tag^{commit}")"
    ok "tag $tag → ${commit:0:12}"
fi

if $upload; then
    is_draft="$(gh release view "$tag" --repo "$repo" --json isDraft -q .isDraft 2>/dev/null)" \
        || die "draft release $tag not found: wait for the CI workflow to create it"
    [[ "$is_draft" == "true" ]] || die "release $tag is already published"
    ok "draft release exists"
fi

# ── Pinned toolchain: Go stable and Node 24, as ci.yml's setup actions ──
# GOTOOLCHAIN makes the installed go fetch and run exactly that release.
go_version="${GITBOX_GO_VERSION:-$(curl -fsS 'https://go.dev/VERSION?m=text' | head -1)}" \
    || die "cannot read the current Go release from go.dev"
[[ "$go_version" =~ ^go[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] || die "unexpected Go version: $go_version"
export GOTOOLCHAIN="$go_version"
if [[ "$(node --version 2>/dev/null)" != "v$NODE_MAJOR."* ]]; then
    tools="$HOME/.cache/gitbox-release/tools"
    base="https://nodejs.org/dist/latest-v$NODE_MAJOR.x"
    mkdir -p "$tools"
    sums="$(curl -fsSL "$base/SHASUMS256.txt")" || die "cannot read the Node $NODE_MAJOR release list"
    name="$(awk '$2 ~ /^node-v[0-9.]+-darwin-arm64\.tar\.gz$/ {print $2}' <<<"$sums")"
    [[ -n "$name" ]] || die "no darwin-arm64 build in the Node $NODE_MAJOR release list"
    if [[ ! -x "$tools/${name%.tar.gz}/bin/node" ]]; then
        curl -fsSL "$base/$name" -o "$tools/$name" || die "downloading $name failed"
        [[ "$(shasum -a 256 "$tools/$name" | awk '{print $1}')" == "$(awk -v n="$name" '$2 == n {print $1}' <<<"$sums")" ]] \
            || die "$name does not match its published SHA-256"
        tar -xzf "$tools/$name" -C "$tools"
        rm -f "$tools/$name"
    fi
    export PATH="$tools/${name%.tar.gz}/bin:$PATH"
fi
ok "toolchain: $(go version | awk '{print $3}'), node $(node --version)"

# cache_root prints the folder that holds this build's work: GITBOX_CACHE_ROOT
# when set (release-local.sh passes the lane platform's CACHE_ROOT_* from
# .env), after checking it, or ~/.cache. Same rules as gate-lane.sh.
cache_root() {
    local r="${GITBOX_CACHE_ROOT:-}" d re='^(/|[A-Za-z]:/)[A-Za-z0-9_./:-]*$'
    if [[ -z "$r" ]]; then
        echo "$HOME/.cache"
        return
    fi
    [[ "$r" =~ $re ]] || die "GITBOX_CACHE_ROOT is not an absolute path of safe characters"
    if command -v cygpath >/dev/null 2>&1; then r="$(cygpath -u "$r")"; fi
    [[ "$r" == "/" ]] || r="${r%/}"
    d="$r"
    while [[ "$d" != "/" && "$d" != "." ]]; do
        [[ ! -L "$d" ]] || die "GITBOX_CACHE_ROOT crosses a link or junction at $d; name the real folder"
        d="$(dirname "$d")"
    done
    mkdir -p "$r" || die "cannot create $r"
    echo "$r"
}

# ── Clean clone of the tag and a pinned Wails CLI ──
# Assets and logs stay in $out, where release-local.sh collects them; the
# clone, the Wails CLI and the DMG staging go to $wrk, which is $out unless
# GITBOX_CACHE_ROOT names another folder.
out="$HOME/.cache/gitbox-release/$tag"
wrk="$out"
if [[ -n "${GITBOX_CACHE_ROOT:-}" ]]; then
    root="$(cache_root)" || exit 1
    wrk="$root/gitbox-release/work-$tag-mac"
fi
src="$wrk/src"
rm -rf "$out" "$wrk"
mkdir -p "$out/dist" "$wrk/bin"
if [[ -n "$bundle" ]]; then
    git init -q "$src"
    git -C "$src" fetch -q "$bundle" "refs/tags/$tag:refs/tags/$tag"
    commit="$(git -C "$src" rev-parse "refs/tags/$tag^{commit}")"
    ok "tag $tag → ${commit:0:12}"
else
    git clone -q --no-hardlinks "$REPO_ROOT" "$src"
fi
git -C "$src" -c advice.detachedHead=false checkout -q "$commit"
GOBIN="$wrk/bin" go install "github.com/wailsapp/wails/v2/cmd/wails@$WAILS_VERSION"
mkdir -p "$src/cmd/gui/build"
cp "$src/assets/appicon.png" "$src/cmd/gui/build/appicon.png"
sed -i '' "s/\"productVersion\": \"0.0.0\"/\"productVersion\": \"${tag#v}\"/" "$src/cmd/gui/wails.json"
ok "clean clone and Wails $WAILS_VERSION"

# ── One build identity, and the six gitbox-server binaries both apps embed ──
export GITBOX_VERSION="$tag" GITBOX_SERVER_TARGETS=all
VERSION="" COMMIT="" LDFLAGS=""   # assigned by the eval below
eval "$(bash "$src/scripts/stamp.sh")" || die "stamp.sh failed"
[[ "$COMMIT" == "$commit" ]] || die "the clean clone is at $COMMIT, not at the tag's $commit"
bash "$src/scripts/build-server.sh" >"$out/build-server.log" 2>&1 \
    || die "building gitbox-server failed, see $out/build-server.log"
ok "six gitbox-server binaries for $VERSION"

# build_arch <arch>: GUI → zip → optional codesign → DMG (→ optional notarization)
build_arch() {
    local arch="$1" bin="$src/cmd/gui/build/bin" stage="$wrk/stage-$1"
    info "building darwin/$arch"
    (
        cd "$src/cmd/gui"
        # Go's runtime targets macOS 13; give cgo and the linker the same minimum.
        CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0 GOARCH="$arch" \
            "$wrk/bin/wails" build -clean -platform "darwin/$arch" -tags serverbin \
            -ldflags "$LDFLAGS" >"$out/build-$arch.log" 2>&1
    ) || die "build failed for $arch, see $out/build-$arch.log"
    # This machine runs the arm64 app, so that one answers for its identity;
    # the amd64 app is only measured, never started. Starting it runs it
    # under Rosetta, and macOS then lists GitboxApp as an Intel app that
    # stops opening in a later release (#350).
    local v="" exe="$bin/GitboxApp.app/Contents/MacOS/GitboxApp" what="all"
    if [[ "$arch" == "arm64" ]]; then
        v="$("$exe" --version 2>/dev/null || true)"
    else
        what="--size-only"
    fi
    if [[ "$what" == "all" ]]; then
        VERSION="$VERSION" COMMIT="$COMMIT" bash "$src/scripts/check-gui-artifact.sh" \
            "$exe" "darwin/$arch" >>"$out/build-$arch.log" 2>&1
    else
        bash "$src/scripts/check-gui-artifact.sh" "$what" "$exe" "darwin/$arch" >>"$out/build-$arch.log" 2>&1
    fi || die "the darwin/$arch app failed its check, see $out/build-$arch.log"
    (cd "$bin" && zip -qr "$out/dist/gitbox-macos-$arch.zip" GitboxApp.app)

    mkdir -p "$stage"
    (cd "$stage" && unzip -q "$out/dist/gitbox-macos-$arch.zip")
    cp "$src/scripts/dmg/Install Gitbox.command" "$src/scripts/dmg/README.txt" "$stage/"
    chmod +x "$stage/Install Gitbox.command"
    sed -i '' 's/\r$//' "$stage/Install Gitbox.command"
    if [[ -n "${APPLE_IDENTITY:-}" ]]; then
        codesign --force --deep --sign "$APPLE_IDENTITY" --options runtime "$stage/GitboxApp.app"
    fi
    create-dmg --volname "gitbox" \
        --window-pos 200 120 --window-size 660 500 --icon-size 100 \
        --icon "GitboxApp.app" 150 170 --app-drop-link 450 170 \
        --hide-extension "GitboxApp.app" \
        --icon "Install Gitbox.command" 150 370 --hide-extension "Install Gitbox.command" \
        --icon "README.txt" 450 370 \
        "$out/dist/gitbox-macos-$arch.dmg" "$stage/" >>"$out/build-$arch.log" 2>&1 || test $? -eq 2 \
        || die "create-dmg failed for $arch, see $out/build-$arch.log"
    if [[ -n "${NOTARY_PROFILE:-}" ]]; then
        xcrun notarytool submit "$out/dist/gitbox-macos-$arch.dmg" --keychain-profile "$NOTARY_PROFILE" --wait
        xcrun stapler staple "$out/dist/gitbox-macos-$arch.dmg"
    fi
    ok "darwin/$arch: ${v:-built} → zip and DMG"
}

build_arch arm64
build_arch amd64
[[ "$wrk" == "$out" ]] || rm -rf "$wrk"

if ! $upload; then
    ok "built without uploading: $out/dist"
    exit 0
fi

# ── Attach to the draft and extend its checksums ──
header "Upload to draft $tag"
existing="$(gh release view "$tag" --repo "$repo" --json assets -q '.assets[].name')"
grep -qx "checksums.sha256.sig" <<<"$existing" && die "draft $tag is already signed"
gh release download "$tag" --repo "$repo" --pattern checksums.sha256 --dir "$out" --clobber \
    || die "the draft has no checksums.sha256"
grep -Ev ' \*?gitbox-macos-' "$out/checksums.sha256" > "$out/checksums.new" || true
(cd "$out/dist" && shasum -a 256 gitbox-macos-arm64.zip gitbox-macos-amd64.zip \
    gitbox-macos-arm64.dmg gitbox-macos-amd64.dmg) >> "$out/checksums.new"
sort -k2 "$out/checksums.new" > "$out/dist/checksums.sha256"
gh release upload "$tag" --repo "$repo" --clobber "$out"/dist/gitbox-macos-* "$out/dist/checksums.sha256" \
    || die "upload failed; re-run the script"
ok "uploaded 4 macOS assets and the extended checksums.sha256"
info "next: ./scripts/sign-release.sh $tag"
