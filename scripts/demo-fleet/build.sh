#!/usr/bin/env bash
#
# build.sh — Create the fake gitbox fleet for screenshots and demos.
#
# Builds, under $DEMO_ROOT (see env.sh):
#   - upstreams/: one bare repository per project, served by mock.py
#   - states/<name>/: a home folder with the clones (home/git) and a
#     config folder (config/gitbox) with gitbox.json and token files
#       full   four accounts: forge-homelab (Forgejo), github-alexdev
#              (personal GitHub), github-acme (corporate GitHub) and
#              gitlab-oldjob (GitLab, whose token mock.py rejects). Clones
#              up to date, behind, ahead, with local changes, diverged, on
#              a local branch and not cloned. acme-corp/web-portal holds
#              the History showcase: five authors, feature branches,
#              merges, a tag, an unpublished and an incoming version,
#              unsaved changes and a linked worktree. tools/dotfiles has
#              240 versions, so its History offers Load older history,
#              and infra/ansible is only behind, so its Changes tab offers
#              Bring in updates.
#       hero   one account (github-alexdev) with three up-to-date clones
#       found  full, plus three clones on disk that match no account
#       empty  no gitbox.json: the first run
#   - gitconfig and gitignore_global: the isolated global Git config
#   - fleet-shas.txt: every ref of every repository, for --verify
# Every author is fake (@example.com) and every date is fixed, so two
# builds give the same commit SHAs. Nothing touches ~/.config/gitbox,
# ~/.gitconfig or the OS credential store.
#
# Usage:
#   ./scripts/demo-fleet/build.sh        # (re)build from scratch

set -euo pipefail
# shellcheck source=env.sh
source "$(dirname "$0")/env.sh"
export LC_ALL=C TZ=UTC

mkdir -p "$DEMO_ROOT"
cd "$DEMO_ROOT"
# config and fleet are the layout before states/ (#557).
rm -rf states upstreams config fleet gitconfig gitignore_global fleet-shas.txt
mkdir -p states upstreams

git config --global credential.helper manager
git config --global init.defaultBranch main
git config --global core.autocrlf false
git config --global advice.detachedHead false

# Pre-install gitbox's managed gitignore block (taken from the source of
# truth in pkg/gitignore) so the "global gitignore" banner stays quiet.
awk '/SentinelBegin *= *"/ { sub(/.*= *"/, ""); sub(/"$/, ""); b = $0 }
     /SentinelEnd *= *"/   { sub(/.*= *"/, ""); sub(/"$/, ""); e = $0 }
     /^const recommendedBody = `/ { f = 1; sub(/^const recommendedBody = `/, "") }
     f { if (sub(/`$/, "")) { body = body $0; f = 0 } else body = body $0 "\n" }
     END { print b; print body; print e }' \
    "$REPO_ROOT/pkg/gitignore/gitignore.go" > gitignore_global
git config --global core.excludesfile "$DEMO_ROOT/gitignore_global"

# --- Fixed identities and dates ----------------------------------------------

# Every commit, merge and tag takes the next tick: 2026-10-01 09:00 UTC plus
# 4h53m per tick. A clone's own work restarts at tick 90, so the same work
# gives the same SHAs in every state.
BASE=1790845200 STEP=17580 TICK=0 STAMP='' NAME='' EMAIL=''
tick() { TICK=$((TICK + 1)); STAMP="@$((BASE + TICK * STEP)) +0000"; }
who() { # who <key> — sets NAME and EMAIL
    case $1 in
        alex)   NAME="Alex Demo";  EMAIL="alex@example.com" ;;
        work)   NAME="Alex Demo";  EMAIL="alex.work@example.com" ;;
        old)    NAME="Alex Demo";  EMAIL="alex.old@example.com" ;;
        home)   NAME="Alex Demo";  EMAIL="demo@example.com" ;;
        sam)    NAME="Sam Rivera"; EMAIL="sam@example.com" ;;
        priya)  NAME="Priya Nair"; EMAIL="priya@example.com" ;;
        jordan) NAME="Jordan Lee"; EMAIL="jordan@example.com" ;;
        mei)    NAME="Mei Chen";   EMAIL="mei@example.com" ;;
        *) echo "build.sh: unknown author $1" >&2; exit 1 ;;
    esac
}
as() { # as <author> <git args...> — run git as that author at the next tick
    who "$1"; shift; tick
    GIT_AUTHOR_NAME=$NAME GIT_AUTHOR_EMAIL=$EMAIL GIT_AUTHOR_DATE=$STAMP \
    GIT_COMMITTER_NAME=$NAME GIT_COMMITTER_EMAIL=$EMAIL GIT_COMMITTER_DATE=$STAMP \
        git "$@"
}
change() { # change <dir> <author> <file> <message> — one commit that edits file
    mkdir -p "$(dirname "$1/$3")"
    printf '%s\n' "$4" >> "$1/$3"
    git -C "$1" add -A
    as "$2" -C "$1" commit -qm "$4"
}

# --- Upstreams ---------------------------------------------------------------

# upstream <account> <org/repo> <author> [incoming...] — a bare upstream with
# two commits, then the commits only the upstream has, one per message.
upstream() {
    local acct=$1 full=$2 author=$3 msg
    local seed="upstreams/_seed/$acct/$full"
    shift 3
    mkdir -p "$seed"
    git init -q "$seed"
    printf '# %s\n\nDemo repository.\n' "${full#*/}" > "$seed/README.md"
    git -C "$seed" add -A
    as "$author" -C "$seed" commit -qm "Initial commit"
    change "$seed" "$author" docs/index.md "Add docs"
    for msg in "$@"; do change "$seed" "$author" CHANGELOG.md "$msg"; done
    git clone -q --no-local --bare "$seed" "upstreams/$acct/$full.git"
}

upstream forge-homelab  infra/ansible         home "Pin collection versions" "Add backup role" "Rotate SSH host keys"
upstream forge-homelab  infra/k8s-cluster     home

# tools/dotfiles: a long history, 240 versions, one a day before the fleet's
# clock starts, so its History tab offers Load older history (the tab reads
# 200 versions at a time). It keeps its own clock and then takes the two
# ticks a short upstream takes, so every other SHA stays the same.
s=upstreams/_seed/forge-homelab/tools/dotfiles
mkdir -p "$s" && git init -q "$s"
printf '# dotfiles\n\nDemo repository.\n' > "$s/README.md"
git -C "$s" add -A
who home
dotfile_files=(zshrc gitconfig vimrc tmux.conf starship.toml)
dotfile_verbs=("Tune" "Tidy" "Update" "Comment" "Simplify" "Fix")
for i in $(seq 0 239); do
    stamp="@$((BASE - (240 - i) * 86400)) +0000"
    if (( i == 0 )); then
        msg="Initial commit"
    else
        msg="${dotfile_verbs[i % 6]} ${dotfile_files[i % 5]}"
        printf '# %s\n' "$i" >> "$s/${dotfile_files[i % 5]}"
        git -C "$s" add -A
    fi
    GIT_AUTHOR_NAME=$NAME GIT_AUTHOR_EMAIL=$EMAIL GIT_AUTHOR_DATE=$stamp \
    GIT_COMMITTER_NAME=$NAME GIT_COMMITTER_EMAIL=$EMAIL GIT_COMMITTER_DATE=$stamp \
        git -C "$s" commit -qm "$msg"
done
git clone -q --no-local --bare "$s" upstreams/forge-homelab/tools/dotfiles.git
TICK=$((TICK + 2))

upstream forge-homelab  docs/wiki             home
upstream github-alexdev alexdev/blog          alex
upstream github-alexdev alexdev/cli-tools     alex
upstream github-alexdev alexdev/notes         alex
upstream github-alexdev alexdev/raytracer     alex
upstream github-alexdev alexdev/site-theme    alex "Darker code blocks"
upstream github-acme    acme-corp/payments    jordan
upstream gitlab-oldjob  oldjob/legacy-api     old
upstream gitlab-oldjob  oldjob/reports        old "Monthly totals" "Fix rounding"

# acme-corp/api-gateway: main and a published feature branch.
s=upstreams/_seed/github-acme/acme-corp/api-gateway
mkdir -p "$s" && git init -q "$s"
printf '# api-gateway\n\nDemo repository.\n' > "$s/README.md"
git -C "$s" add -A
as jordan -C "$s" commit -qm "Initial commit"
change "$s" sam   routes.yaml "Route the billing service"
git -C "$s" switch -qc feature/rate-limit
change "$s" priya limits.yaml "Limit requests per client"
git -C "$s" switch -q main
change "$s" jordan routes.yaml "Add health check route"
git clone -q --no-local --bare "$s" upstreams/github-acme/acme-corp/api-gateway.git

# acme-corp/web-portal: the History showcase.
s=upstreams/_seed/github-acme/acme-corp/web-portal
mkdir -p "$s" && git init -q "$s"
printf '# web-portal\n\nThe customer portal.\n' > "$s/README.md"
git -C "$s" add -A
as jordan -C "$s" commit -qm "Initial commit"
change "$s" sam    src/login.html   "Add login page"
change "$s" alex   src/session.js   "Keep sessions in cookies"
git -C "$s" switch -qc feature/search
change "$s" priya  src/search.js    "Add search box"
git -C "$s" switch -q main
change "$s" jordan src/app.css      "Fix header spacing"
git -C "$s" switch -q feature/search
change "$s" priya  src/search.js    "Rank results by date"
git -C "$s" switch -q main
as sam -C "$s" merge -q --no-ff -m "Merge branch 'feature/search'" feature/search
as sam -C "$s" tag -a v1.0.0 -m "Release 1.0.0"
git -C "$s" switch -qc feature/dark-mode
change "$s" mei    src/theme.css    "Add colour tokens"
git -C "$s" switch -q main
change "$s" jordan package.json     "Update dependencies"
git -C "$s" switch -q feature/dark-mode
change "$s" mei    src/theme.css    "Dark theme for settings"
git -C "$s" switch -q main
as alex -C "$s" merge -q --no-ff -m "Merge branch 'feature/dark-mode'" feature/dark-mode
git -C "$s" switch -qc feature/export
change "$s" sam    src/export.js    "Export reports to CSV"
git -C "$s" switch -q main
change "$s" priya  src/i18n/es.json "Add Spanish strings"
change "$s" jordan docs/api.md      "Document the API"
change "$s" priya  src/settings.js  "Translate settings page"
git -C "$s" branch -qD feature/search feature/dark-mode
git clone -q --no-local --bare "$s" upstreams/github-acme/acme-corp/web-portal.git

rm -rf upstreams/_seed
# Dumb-HTTP metadata so mock.py can serve git fetches as static files.
for b in upstreams/*/*/*.git; do git --git-dir="$b" update-server-info; done

# --- States ------------------------------------------------------------------

port_of() {
    case $1 in
        forge-homelab) echo 3001 ;; github-alexdev) echo 3002 ;;
        github-acme) echo 3003 ;; gitlab-oldjob) echo 3004 ;;
    esac
}
author_of() {
    case $1 in
        forge-homelab) echo home ;; github-alexdev) echo alex ;;
        github-acme) echo work ;; gitlab-oldjob) echo old ;;
    esac
}

# clone <state> <account> <org/repo> <how> — a clone of the upstream, then
# its own work: synced | behind:N | ahead:N | dirty | diverged | local-branch
clone() {
    local state=$1 acct=$2 full=$3 how=$4 n i
    local dst="states/$state/home/git/$acct/$full"
    mkdir -p "$(dirname "$dst")"
    git clone -q --no-local "upstreams/$acct/$full.git" "$dst"
    who "$(author_of "$acct")"
    git -C "$dst" config user.name "$NAME"
    git -C "$dst" config user.email "$EMAIL"
    TICK=90
    case $how in
        behind:*) git -C "$dst" reset -q --hard "HEAD~${how#*:}" ;;
        ahead:*)
            n=${how#*:}
            for i in $(seq "$n"); do change "$dst" "$(author_of "$acct")" CHANGELOG.md "Local change $i"; done ;;
        dirty)
            echo "tweak" >> "$dst/README.md"
            echo "new" > "$dst/notes.txt" ;;
        diverged)
            git -C "$dst" reset -q --hard HEAD~1
            change "$dst" "$(author_of "$acct")" CHANGELOG.md "Local change" ;;
        local-branch) git -C "$dst" switch -qc feature/dark-mode ;;
    esac
    # Point origin at the mock provider; mock.py serves fetches from upstreams/.
    git -C "$dst" remote set-url origin "http://127.0.0.1:$(port_of "$acct")/$full.git"
}

# web_portal <state> — the History showcase's clone: two unpublished versions,
# one incoming, unsaved changes and a linked worktree outside the root.
web_portal() {
    local home="states/$1/home"
    local dst="$home/git/github-acme/acme-corp/web-portal"
    clone "$1" github-acme acme-corp/web-portal synced
    git -C "$dst" reset -q --hard HEAD~1
    change "$dst" work src/cache.js "Tune cache headers"
    change "$dst" work src/export.js "Retry failed exports"
    mkdir -p "$home/worktrees"
    git -C "$dst" worktree add -q -b hotfix/login-timeout "$DEMO_ROOT/$home/worktrees/web-portal-hotfix" HEAD~2
    change "$home/worktrees/web-portal-hotfix" work src/login.html "Raise the login timeout"
    printf '.header { padding: 12px; }\n' >> "$dst/src/app.css"
    printf 'Ask Priya about the date format.\n' > "$dst/TODO.md"
}

# config <state> <account...> — gitbox.json, token files and the clone root.
config() {
    local state=$1 dir="states/$1/config/gitbox" acct first=1 repos
    shift
    mkdir -p "$dir/credentials" "states/$state/home/git"
    chmod 700 "$dir/credentials"
    {
        printf "{\n  \"\$schema\": \"https://raw.githubusercontent.com/LuisPalacios/gitbox/main/json/gitbox.schema.json\",\n"
        printf '  "version": 6,\n  "global": {\n    "roots": ["%s"],\n' "$DEMO_ROOT/states/$state/home/git"
        printf '    "credential_ssh": { "ssh_folder": "~/.ssh" },\n'
        printf '    "credential_gcm": { "helper": "manager", "credential_store": "wincredman" },\n'
        printf '    "credential_token": {}\n  },\n  "accounts": {\n'
        for acct in "$@"; do
            [[ $first == 1 ]] || printf ',\n'
            first=0
            printf '    "%s": %s' "$acct" "$(account_json "$acct")"
            echo "demo-token-$acct" > "$dir/credentials/$acct"
            chmod 600 "$dir/credentials/$acct"
        done
        printf '\n  },\n  "sources": {\n'
        first=1
        for acct in "$@"; do
            [[ $first == 1 ]] || printf ',\n'
            first=0
            repos=$(repos_of "$state" "$acct")
            printf '    "%s": { "account": "%s", "repos": { %s } }' "$acct" "$acct" "$repos"
        done
        printf '\n  }\n}\n'
    } > "$dir/gitbox.json"
}
account_json() {
    case $1 in
        forge-homelab)  echo '{ "provider": "forgejo", "url": "http://127.0.0.1:3001", "username": "demo", "name": "Alex Demo", "email": "demo@example.com", "default_credential_type": "token" }' ;;
        github-alexdev) echo '{ "provider": "github", "url": "http://127.0.0.1:3002", "username": "alexdev", "name": "Alex Demo", "email": "alex@example.com", "default_credential_type": "token" }' ;;
        github-acme)    echo '{ "provider": "github", "url": "http://127.0.0.1:3003", "username": "alex-acme", "name": "Alex Demo", "email": "alex.work@example.com", "default_credential_type": "token" }' ;;
        gitlab-oldjob)  echo '{ "provider": "gitlab", "url": "http://127.0.0.1:3004", "username": "alex-old", "name": "Alex Demo", "email": "alex.old@example.com", "default_credential_type": "token" }' ;;
    esac
}
repos_of() { # repos_of <state> <account> — the tracked repos as JSON members
    local list
    case $2 in
        forge-homelab)  list="infra/ansible infra/k8s-cluster tools/dotfiles docs/wiki" ;;
        github-alexdev) list="alexdev/blog alexdev/cli-tools alexdev/notes alexdev/raytracer alexdev/site-theme" ;;
        github-acme)    list="acme-corp/api-gateway acme-corp/web-portal acme-corp/payments" ;;
        gitlab-oldjob)  list="oldjob/legacy-api oldjob/reports" ;;
    esac
    [[ $1 == hero ]] && list="alexdev/blog alexdev/cli-tools alexdev/notes"
    local r out=''
    for r in $list; do out+="${out:+, }\"$r\": {}"; done
    printf '%s' "$out"
}

# full and found share every clone.
for state in full found; do
    clone "$state" forge-homelab  infra/ansible       behind:3
    clone "$state" forge-homelab  infra/k8s-cluster   synced
    clone "$state" forge-homelab  tools/dotfiles      synced
    clone "$state" github-alexdev alexdev/blog        synced
    clone "$state" github-alexdev alexdev/cli-tools   synced
    clone "$state" github-alexdev alexdev/notes       local-branch
    clone "$state" github-alexdev alexdev/raytracer   ahead:1
    clone "$state" github-alexdev alexdev/site-theme  diverged
    clone "$state" github-acme    acme-corp/api-gateway synced
    clone "$state" github-acme    acme-corp/payments  synced
    web_portal "$state"
    clone "$state" gitlab-oldjob  oldjob/legacy-api   synced
    clone "$state" gitlab-oldjob  oldjob/reports      behind:2
    config "$state" forge-homelab github-alexdev github-acme gitlab-oldjob
    # A VS Code workspace in the corporate account's folder.
    cat > "states/$state/home/git/github-acme/acme-platform.code-workspace" <<'EOF'
{ "folders": [ { "path": "acme-corp/api-gateway" }, { "path": "acme-corp/web-portal" }, { "path": "acme-corp/payments" } ] }
EOF
done

# found: three clones on disk that gitbox cannot place on its own.
TICK=110
f=states/found/home/git
git init -q "$f/forge-homelab/scratch/notes-2025"
change "$f/forge-homelab/scratch/notes-2025" home notes.md "Meeting notes"
git init -q "$f/github-acme/acme-corp/billing-legacy"
change "$f/github-acme/acme-corp/billing-legacy" work README.md "Import billing scripts"
git -C "$f/github-acme/acme-corp/billing-legacy" remote add origin https://git.example.org/acme/billing-legacy.git
git init -q "$f/shared/pixel-guild/tilemap-spec"
change "$f/shared/pixel-guild/tilemap-spec" alex SPEC.md "Draft the tile format"
git -C "$f/shared/pixel-guild/tilemap-spec" remote add origin http://127.0.0.1:3002/pixel-guild/tilemap-spec.git
# A folder below the scan's depth limit (8), so the dialog says what it skipped.
mkdir -p "$f/archive/2019/backups/old/laptop/home/src/legacy/tools"

# hero: one account, every clone up to date.
for r in alexdev/blog alexdev/cli-tools alexdev/notes; do clone hero github-alexdev "$r" synced; done
config hero github-alexdev

# empty: a home and a config folder without gitbox.json.
mkdir -p states/empty/home states/empty/config/gitbox

# Every ref of every repository, paths relative to $DEMO_ROOT.
{
    for g in upstreams/*/*/*.git; do
        git --git-dir="$g" for-each-ref --format="$g %(objectname) %(refname)"
    done
    while IFS= read -r g; do
        d=${g%/.git}
        git -C "$d" for-each-ref --format="$d %(objectname) %(refname)"
        printf '%s %s HEAD\n' "$d" "$(git -C "$d" rev-parse HEAD)"
    done < <(find states -name .git -type d | sort)
} > fleet-shas.txt
echo "demo fleet ready in $DEMO_ROOT ($(wc -l < fleet-shas.txt | tr -d ' ') refs)"
