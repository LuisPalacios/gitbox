#!/usr/bin/env bash
#
# release-lane.sh — The Windows or Linux part of a local release build.
#
# scripts/release-local.sh copies this script and a git bundle of the tag to
# each build machine, over SSH or into this machine's own home folder, and
# runs it there, the way gate.sh runs gate-lane.sh. The lane clones the tag
# into a clean directory under ~/.cache/gitbox-release, builds that
# platform's release assets exactly as ci.yml did, and leaves them in
# ~/.cache/gitbox-release/out-<tag>-<lane>/ for release-local.sh to collect.
# It never runs from the repository itself. The macOS assets come from
# scripts/release-macos.sh; this script only checks that Mac's tools.
#
# Usage:
#   bash release-lane.sh check <mac|win|linux>
#       report every missing tool and exit 1 if there is one
#   bash release-lane.sh build <win|linux> <tag> <sha> <bundle> <go-version>
#       win:   gitbox-win-amd64.zip and gitbox-win-amd64-setup.exe (Inno Setup)
#       linux: gitbox-linux-amd64.zip and gitbox-x86_64.AppImage, built inside
#              an ubuntu:22.04 container (Docker or Podman) so they need no
#              glibc newer than 2.35, whatever this host runs
#   bash release-lane.sh container <tag> <sha> <bundle>
#       the Linux build itself; `build linux` runs it inside the container
#
# Environment:
#   ISCC   path to ISCC.exe when Inno Setup is not in a standard location
#   GITBOX_CACHE_ROOT  folder that replaces ~/.cache for the Windows clone
#          (<root>/gitbox-release/work-<tag>-win); it must be a real path.
#          The Linux build works inside its container and ignores it.

set -euo pipefail

WAILS="github.com/wailsapp/wails/v2/cmd/wails@v2.16.0" # same as ci.yml and gate-lane.sh
NODE_MAJOR=24                                        # same as ci.yml
GLIBC_MAX=2.35                                       # Ubuntu 22.04, see ci.yml
IMAGE=gitbox-release-ubuntu2204

die() { printf 'error: %s\n' "$*" >&2; exit 1; }
say() { printf '>> %s\n' "$*"; }

# Non-interactive SSH sessions skip the login profile; same prefixes as gate-lane.sh.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$HOME/go/bin:$HOME/.local/bin:$PATH"

# A caller inside a git hook exports these, and every git call below would
# then target the caller's repository.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY

valid_tag() { [[ "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; }
valid_sha() { [[ "$1" =~ ^[0-9a-f]{40}$ ]]; }

# find_iscc prints the Inno Setup compiler: $ISCC, the machine-wide install
# folders, or the per-user one.
find_iscc() {
    local local_app="" c
    [[ -n "${LOCALAPPDATA:-}" ]] && local_app="$(cygpath -u "$LOCALAPPDATA" 2>/dev/null || true)"
    for c in "${ISCC:-}" \
        "/c/Program Files (x86)/Inno Setup 6/ISCC.exe" \
        "/c/Program Files/Inno Setup 6/ISCC.exe" \
        "${local_app:+$local_app/Programs/Inno Setup 6/ISCC.exe}"; do
        [[ -n "$c" && -f "$c" ]] && { printf '%s\n' "$c"; return 0; }
    done
    command -v ISCC.exe 2>/dev/null || command -v iscc 2>/dev/null
}

# container_engine prints docker or podman, whichever answers.
container_engine() {
    local e
    for e in docker podman; do
        command -v "$e" >/dev/null 2>&1 && "$e" info >/dev/null 2>&1 && { echo "$e"; return 0; }
    done
    return 1
}

check() {
    local lane="$1" missing=() t
    case "$lane" in
        mac)
            [[ "$(uname -s)/$(uname -m)" == "Darwin/arm64" ]] || missing+=("an arm64 Mac (found $(uname -s)/$(uname -m))")
            for t in git go npm zip create-dmg shasum curl; do
                command -v "$t" >/dev/null 2>&1 || missing+=("$t")
            done
            ;;
        win)
            command -v powershell.exe >/dev/null 2>&1 || missing+=("powershell.exe")
            for t in git go node npm; do
                command -v "$t" >/dev/null 2>&1 || missing+=("$t")
            done
            if command -v node >/dev/null 2>&1; then
                local v
                v="$(node --version)"
                [[ "$v" == "v$NODE_MAJOR."* ]] || missing+=("Node $NODE_MAJOR (found $v)")
            fi
            find_iscc >/dev/null || missing+=("Inno Setup 6 (ISCC.exe; set ISCC if it lives elsewhere)")
            ;;
        linux)
            [[ "$(uname -m)" == "x86_64" ]] || missing+=("an x86_64 host (found $(uname -m))")
            command -v git >/dev/null 2>&1 || missing+=("git")
            container_engine >/dev/null || missing+=("a working docker or podman (info failed or not installed)")
            ;;
        *) die "unknown lane: $lane" ;;
    esac
    if [[ ${#missing[@]} -gt 0 ]]; then
        local list
        list="$(printf '%s; ' "${missing[@]}")"
        printf 'missing on the %s build machine: %s\n' "$lane" "${list%; }"
        return 1
    fi
    printf '%s build machine ready\n' "$lane"
}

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

# checkout <bundle> <tag> <sha> <dir>: a clean clone of exactly that tag.
checkout() {
    local bundle="$1" tag="$2" sha="$3" dir="$4"
    rm -rf "$dir"
    git init -q "$dir"
    git -C "$dir" fetch -q "$bundle" "refs/tags/$tag:refs/tags/$tag"
    [[ "$(git -C "$dir" rev-parse "refs/tags/$tag^{commit}")" == "$sha" ]] || die "tag $tag in the bundle is not at $sha"
    git -C "$dir" -c advice.detachedHead=false checkout -q --detach "$sha"
}

# prepare_tree <tag>: icons and the numeric product version, as ci.yml does.
prepare_tree() {
    local tag="$1"
    mkdir -p cmd/gui/build/windows
    cp assets/appicon.png cmd/gui/build/appicon.png
    cp assets/icon.ico cmd/gui/build/windows/icon.ico
    sed -i.bak "s/\"productVersion\": \"0.0.0\"/\"productVersion\": \"${tag#v}\"/" cmd/gui/wails.json
    rm -f cmd/gui/wails.json.bak
}

# glibc_check <file>...: no ELF file needs a GLIBC_ symbol version above GLIBC_MAX.
glibc_check() {
    local f top worst="" worst_file=""
    for f in "$@"; do
        top="$(objdump -T "$f" 2>/dev/null | grep -o 'GLIBC_[0-9][0-9.]*' | sed 's/GLIBC_//' | sort -V | tail -1 || true)"
        [[ -n "$top" ]] || continue
        if [[ -z "$worst" || "$(printf '%s\n%s\n' "$worst" "$top" | sort -V | tail -1)" == "$top" ]]; then
            worst="$top" worst_file="$f"
        fi
    done
    [[ -n "$worst" ]] || die "glibc check: no dynamic glibc symbols found in $*"
    if [[ "$(printf '%s\n%s\n' "$GLIBC_MAX" "$worst" | sort -V | tail -1)" != "$GLIBC_MAX" ]]; then
        die "glibc check: $worst_file needs GLIBC_$worst, above $GLIBC_MAX"
    fi
    say "glibc check: highest GLIBC_$worst (limit $GLIBC_MAX)"
}

build_win() {
    local tag="$1" sha="$2" bundle="$3" go_version="$4"
    local cache="$HOME/.cache/gitbox-release" iscc root
    # The clone may live on another disk; the assets stay under the home
    # folder, where release-local.sh collects them.
    root="$(cache_root)" || exit 1
    local work="$root/gitbox-release/work-$tag-win" out="$cache/out-$tag-win"
    iscc="$(find_iscc)" || die "Inno Setup 6 not found (set ISCC)"
    # The Windows CI runner sets these with `git config --global`; scoped to
    # this process, as in gate-lane.sh, they leave the host's config alone.
    export GIT_CONFIG_COUNT=2
    export GIT_CONFIG_KEY_0=core.autocrlf GIT_CONFIG_VALUE_0=false
    export GIT_CONFIG_KEY_1=core.longpaths GIT_CONFIG_VALUE_1=true
    export GOTOOLCHAIN="$go_version"

    say "checkout $tag in $work"
    mkdir -p "$(dirname "$work")"
    checkout "$bundle" "$tag" "$sha" "$work"
    rm -rf "$out"
    mkdir -p "$out"
    cd "$work"
    say "Wails and toolchain: $(go version)"
    # Go on Windows reads GOBIN in Windows form.
    GOBIN="$(cygpath -m "$work/.bin")" go install "$WAILS"
    prepare_tree "$tag"

    export GITBOX_VERSION="$tag" GITBOX_SERVER_TARGETS=all
    VERSION="" COMMIT="" LDFLAGS=""
    eval "$(bash scripts/stamp.sh)"
    [[ "$COMMIT" == "$sha" ]] || die "the clone is at $COMMIT, not at $sha"
    say "server binaries"
    bash scripts/build-server.sh
    say "GUI build"
    (cd cmd/gui && "$work/.bin/wails.exe" build -tags serverbin -ldflags "$LDFLAGS")
    VERSION="$VERSION" COMMIT="$COMMIT" bash scripts/check-gui-artifact.sh cmd/gui/build/bin/GitboxApp.exe windows/amd64

    say "installer"
    mkdir -p tmp-win release
    cp cmd/gui/build/bin/GitboxApp.exe tmp-win/GitboxApp.exe
    MSYS2_ARG_CONV_EXCL='*' "$iscc" /Q "$(cygpath -w "$work/scripts/installer.iss")"
    [[ -f release/gitbox-win-amd64-setup.exe ]] || die "Inno Setup wrote no gitbox-win-amd64-setup.exe"

    # Windows has no zip command; PowerShell's archiver writes the same zip.
    powershell.exe -NoProfile -NonInteractive -Command \
        "Compress-Archive -LiteralPath '$(cygpath -w "$work/tmp-win/GitboxApp.exe")' -DestinationPath '$(cygpath -w "$out/gitbox-win-amd64.zip")'"
    cp release/gitbox-win-amd64-setup.exe "$out/"
    cd "$cache"
    rm -rf "$work"
    say "win lane done: $(cd "$out" && echo *)"
}

# The image: Ubuntu 22.04 with ci.yml's packages, Node 24, the given Go and
# the pinned Wails CLI. Docker's layer cache keeps it between runs; APT_STAMP
# changes once a day, so the packages bundled into the AppImage stay as
# fresh as a CI runner's.
dockerfile() {
    cat <<'EOF'
FROM ubuntu:22.04
ARG APT_STAMP
RUN echo "apt refresh $APT_STAMP" && apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      ca-certificates curl wget git xz-utils file binutils build-essential pkg-config zip \
      libgtk-3-dev libwebkit2gtk-4.1-dev libgles2 gobject-introspection \
      libgirepository1.0-dev appstream desktop-file-utils \
 && rm -rf /var/lib/apt/lists/*
ARG NODE_MAJOR
RUN set -eu; base="https://nodejs.org/dist/latest-v${NODE_MAJOR}.x"; \
    curl -fsSL "$base/SHASUMS256.txt" -o /tmp/sums; \
    name="$(awk '$2 ~ /^node-v[0-9.]+-linux-x64\.tar\.xz$/ {print $2}' /tmp/sums)"; \
    curl -fsSL "$base/$name" -o "/tmp/$name"; \
    (cd /tmp && grep " $name\$" sums | sha256sum -c -); \
    mkdir -p /usr/local/node && tar -xJf "/tmp/$name" -C /usr/local/node --strip-components=1; \
    rm -f /tmp/sums "/tmp/$name"
ARG GO_VERSION
RUN set -eu; f="${GO_VERSION}.linux-amd64.tar.gz"; \
    curl -fsSL "https://dl.google.com/go/$f" -o "/tmp/$f"; \
    echo "$(curl -fsSL "https://dl.google.com/go/$f.sha256")  /tmp/$f" | sha256sum -c -; \
    tar -xzf "/tmp/$f" -C /usr/local; rm -f "/tmp/$f"
ENV PATH=/root/go/bin:/usr/local/go/bin:/usr/local/node/bin:$PATH
ARG WAILS
RUN go install "$WAILS"
EOF
}

build_linux() {
    local tag="$1" sha="$2" bundle="$3" go_version="$4"
    local cache="$HOME/.cache/gitbox-release" engine ctx
    local out="$cache/out-$tag-linux" inbox self
    engine="$(container_engine)" || die "no working docker or podman"
    inbox="$(dirname "$bundle")"
    self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
    [[ "$(dirname "$self")" == "$inbox" ]] || die "the lane script and the bundle must share a folder"

    say "image $IMAGE ($engine, $go_version, Node $NODE_MAJOR)"
    ctx="$(mktemp -d)"
    dockerfile > "$ctx/Dockerfile"
    "$engine" build -q -t "$IMAGE" \
        --build-arg APT_STAMP="$(date -u +%F)" --build-arg NODE_MAJOR="$NODE_MAJOR" \
        --build-arg GO_VERSION="$go_version" --build-arg WAILS="$WAILS" "$ctx"
    rm -rf "$ctx"

    rm -rf "$out"
    mkdir -p "$out"
    say "build inside the container"
    "$engine" run --rm \
        -e HOST_UID="$(id -u)" -e HOST_GID="$(id -g)" -e ENGINE="$engine" \
        -v "$inbox:/in:ro" -v "$out:/out" \
        -v gitbox-release-gomod:/root/go/pkg/mod -v gitbox-release-npm:/root/.npm \
        "$IMAGE" bash "/in/$(basename "$self")" container "$tag" "$sha" "/in/$(basename "$bundle")"
    say "linux lane done: $(cd "$out" && echo *)"
}

# Runs inside the ubuntu:22.04 image, as root, with the inbox at /in and the
# output folder at /out.
in_container() {
    local tag="$1" sha="$2" bundle="$3" work=/build
    [[ -f /.dockerenv || -f /run/.containerenv ]] || die "the container step runs only inside the release image"
    # Rootful Docker writes /out as root; hand the files back to the host user.
    # shellcheck disable=SC2329 # called through the trap below
    give_back() {
        [[ "${ENGINE:-}" == "docker" && -n "${HOST_UID:-}" ]] && chown -R "$HOST_UID:${HOST_GID:-$HOST_UID}" /out
        return 0
    }
    trap give_back EXIT

    say "checkout $tag"
    checkout "$bundle" "$tag" "$sha" "$work"
    cd "$work"
    say "toolchain: $(go version), node $(node --version)"
    prepare_tree "$tag"

    export GITBOX_VERSION="$tag" GITBOX_SERVER_TARGETS=all
    VERSION="" COMMIT="" LDFLAGS=""
    eval "$(bash scripts/stamp.sh)"
    [[ "$COMMIT" == "$sha" ]] || die "the clone is at $COMMIT, not at $sha"
    say "server binaries"
    bash scripts/build-server.sh
    say "GUI build"
    (cd cmd/gui && wails build -tags webkit2_41,serverbin -ldflags "$LDFLAGS")
    VERSION="$VERSION" COMMIT="$COMMIT" bash scripts/check-gui-artifact.sh cmd/gui/build/bin/GitboxApp linux/amd64
    glibc_check cmd/gui/build/bin/GitboxApp

    say "AppImage"
    scripts/appimage/build-appimage.sh cmd/gui/build/bin/GitboxApp "$tag" /out/gitbox-x86_64.AppImage
    local x
    x="$(mktemp -d)"
    (cd "$x" && /out/gitbox-x86_64.AppImage --appimage-extract >/dev/null)
    local elves=()
    while IFS= read -r -d '' f; do
        [[ "$(head -c 4 "$f" | od -An -tx1 | tr -d ' \n')" == "7f454c46" ]] && elves+=("$f")
    done < <(find "$x/squashfs-root" -type f -print0)
    say "AppImage: ${#elves[@]} ELF files"
    glibc_check "${elves[@]}"
    rm -rf "$x"

    # The zip as ci.yml packed it: the app, its registration script and icon.
    local stage
    stage="$(mktemp -d)"
    install -m 755 cmd/gui/build/bin/GitboxApp "$stage/GitboxApp"
    cp scripts/register-gitbox.sh assets/appicon.png "$stage/"
    (cd "$stage" && zip -q /out/gitbox-linux-amd64.zip GitboxApp register-gitbox.sh appicon.png)
    rm -rf "$stage"
}

[[ $# -ge 1 ]] || die "usage: release-lane.sh check|build|container ... (see the header)"
mode="$1"; shift
case "$mode" in
    check)
        [[ $# -eq 1 ]] || die "usage: release-lane.sh check <win|linux>"
        check "$1"
        ;;
    build)
        [[ $# -eq 5 ]] || die "usage: release-lane.sh build <win|linux> <tag> <sha> <bundle> <go-version>"
        lane="$1" tag="$2" sha="$3" bundle="$4" go_version="$5"
        valid_tag "$tag" || die "bad tag: $tag"
        valid_sha "$sha" || die "bad commit: $sha"
        [[ "$go_version" =~ ^go[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] || die "bad Go version: $go_version"
        [[ -f "$bundle" ]] || die "no bundle at $bundle"
        bundle="$(cd "$(dirname "$bundle")" && pwd)/$(basename "$bundle")"
        check "$lane"
        printf 'release lane %s on %s, %s at %s\n' "$lane" "$(uname -sm)" "$tag" "$sha"
        case "$lane" in
            win)   build_win "$tag" "$sha" "$bundle" "$go_version" ;;
            linux) build_linux "$tag" "$sha" "$bundle" "$go_version" ;;
        esac
        ;;
    container)
        [[ $# -eq 3 ]] || die "usage: release-lane.sh container <tag> <sha> <bundle>"
        valid_tag "$1" || die "bad tag: $1"
        valid_sha "$2" || die "bad commit: $2"
        in_container "$1" "$2" "$3"
        ;;
    *) die "unknown mode: $mode" ;;
esac
