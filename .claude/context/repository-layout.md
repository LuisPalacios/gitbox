---
read-when: When locating a component or changing the repository structure.
---

# Repository layout

```text
cmd/
  gui/                    Wails v2 + Svelte GUI (GitboxApp), the only binary
    frontend/src/         Svelte frontend: App.svelte composes the shell; style.css holds the theme tokens
      lib/                Shared modules (bridge, stores, status, views, activity, notices, theme, i18n, rich, repo-tree, repo-detail + *.test.mjs) and shared pieces (Card, Logo, Rich, LauncherMenu, CredentialResult, PrecheckBanner, …)
      lib/components/     Dashboard parts (logo bar, activity strip, banners, Preferences page and System check under prefs/, sidebar, Needs attention / All / account views, account card and menu, repo tree/row/detail, footer, notices)
      lib/modals/         One component per modal + modals.css (the shared dialog kit)
      lib/session/        SessionController (a window's event listeners, run bookkeeping and session lifecycle), the per-session store bundle and activeSession, the methods SessionCall dispatches (+ controller.test.mjs, bundle.test.mjs, bridge.test.mjs)
    serverbin/            The gitbox-server binaries GitboxApp embeds with -tags serverbin, pinned by SHA-256; gen/ is the build tool that compresses them and writes the pins
pkg/                      Shared Go library
  ops/                    Account, credential, clone and discovery service layer the GUI calls (+ TestScenario_FullLifecycle)
  pathkey/                Native filesystem comparison keys for local paths
  config/                 Config v6 model (clone roots in roots.go), load/save, v2→v3→v4→v5→v6 migration
  credential/             Credential verification (GCM, SSH, token); global GCM helper check accepts any helper resolving to git-credential-manager (short name or absolute path)
  rpc/                    The JSON-RPC protocol between GitboxApp and gitbox-server: frames, handshake, server, client
  remote/                 SSH bootstrap of remote mode: probe, install, verify, start, garbage collection, uninstall; system ssh only, user config untouched
  git/                    Git subprocess operations (os/exec); global config get/get-all/set/unset; incoming.go reads incoming commit history from local upstream refs; remote_heads.go queries origin heads (ls-remote) and reads tracking refs and the last fetch time
  provider/               Provider API clients (GitHub, GitLab, Gitea, Forgejo, Bitbucket); branch_heads.go batches branch heads through GraphQL
  workspace/              Container .code-workspace files: Sync (flag containers, record repo.workspace), Members, Placeholders; never writes them
  adopt/                  Orphan repo discovery + account scoring (multi-root scan, container nested-clone discovery, confident matches)
  recipe/                 Portable v1 fleet recipe, local export and add-only import planning
  reconcile/              Disk reconcile: adopt recognised clones in place, re-link moved ones, list the rest (Unmatched clones)
  status/                 Clone status checking
  freshness/              Fetch decisions: pure policy (no git process, no HTTP) over a fleet's refs, remote heads, clock, idle flag and settings
    probe/                The policy's facts: batched branch heads (pkg/provider), one ls-remote per clone and refs + FETCH_HEAD time (pkg/git)
  update/                 Auto-update: version check, signature + checksum verified download, self-replace (AppImage build is notify-only); release-signing-key.pub is the pinned release key
  diag/                   Local support bundle schema, allowlist and bounded operation history
  doctor/                 External-tool detection (git, GCM, ssh, …): point-of-use precheck + the GUI's tool check; `LookupIn` is the Setenv-free resolver (extra dirs, ~/.local/bin, Windows shims) shared by harness detection
  harness/                Embedded AI-tool catalog (tools-directory.md: alternates, well-known locations, config folder variable) + pure `Sync` that flags uninstalled harnesses `missing` instead of deleting them; profiles.go validates per-account harness folders
  ghcli/                  The GitHub CLI's active account for a host: runs only `gh config get --host <host> user` and lets only a login-shaped name out
  identity/               Global `~/.gitconfig` user.name/user.email detection + removal
  gitignore/              Global `~/.gitignore_global` managed-block install with sentinel dedup + timestamped backups
internal/
  secretcheck/            Structural secret canary shared by the tests of cmd/gui and pkg/rpc (test-only import)
docs/
  README.md               Documentation index by audience, with reading times
  getting-started.md      New users: first launch to first clone
  gui-guide.md            Everyday use of the window, sync, actions, deleting
  customizing.md          Preferences, system check, editors, terminals, AI harnesses, workspaces, updates
  credentials.md          GCM, token and SSH setup, troubleshooting (app links its anchors)
  remote-mode.md          Repositories of another computer over SSH
  config-reference.md     gitbox.json keys, versions, backups, folder resolution
  release-notes.md        Notable changes in the next release
  developer-guide.md      Build, design rules, extending, harness catalog, screenshots, contributing
  architecture.md         Technical design, package map, remote internals, security model
  testing.md              Test levels, test map, fixture, health check, pre-PR and release checklists
  local-gate.md           Local merge gate, hooks, what runs on GitHub
  multiplatform.md        Remote hosts (.env) for cross-platform testing
  worktree-workflow.md    Issue worktrees, supervised batches, merging
  releasing.md            Versioning, release procedure, signing, macOS notarization
  es/                     Spanish counterparts of every doc above
  diagrams/               Architecture diagrams
assets/                   Icons, logo, screenshots (English; Spanish in assets/es/), regenerated with scripts/demo-fleet/shots.sh
  svg/                    Tool-logo (brand/) and UI-icon (ui/) SVG originals; vite-plugin-icons.ts turns them into the app's icons at build time
scripts/
  bootstrap.sh             Cross-platform installer (verifies release signature/digest, places GitboxApp, registers the bundled Linux desktop helper; --cli-only requires a signed 1.x release)
  test-bootstrap.sh        Isolated signed-release installer fixtures (throwaway key, tampering, tag replay, quarantine policy)
  register-gitbox.sh       Linux-only desktop registrar (.desktop + icon in ~/.local/share, idempotent, supports --uninstall)
  installer.iss            Windows Inno Setup installer script (GUI only; cleans up v1's CLI and PATH entry on upgrade)
  appimage/                Linux AppImage build (build-appimage.sh + linuxdeploy, AppRun, desktop, AppStream metainfo, icon)
  dmg/                     macOS DMG installer script + README
  _common.sh               Shared helpers for the dev scripts (.env, SSH, GitboxApp paths)
  stamp.sh                 The build identity (VERSION, COMMIT, LDFLAGS) that GitboxApp and gitbox-server share; every build path evals it
  build-server.sh          Cross-compile gitbox-server for GITBOX_SERVER_TARGETS and generate what cmd/gui/serverbin embeds
  check-gui-artifact.sh    Check a built GitboxApp: identity against the stamp, embedded targets, size against size-ceilings.txt
  size-ceilings.txt        Baseline and ceiling of the main executable per platform (baseline + 30 MiB)
  ship.sh                  Build GitboxApp on each remote host in .env and stage it
  smoke.sh                 Run `GitboxApp --version` locally and on staged remotes
  gate.sh                  Local merge gate: verify HEAD on macOS, Linux and Windows hosts in parallel; per-SHA marker, --report status
  gate-lane.sh             One gate lane, copied to each host: clean clone of the bundled commit + that platform's checks
  remote-it.sh             sshd integration tests of remote mode (Docker on Linux); the gate's remote-it lane
  health.sh                Read-only run of every checker (gofmt, vet, staticcheck, modernize, govulncheck, deadcode, tests, svelte-check, frontend build warnings, npm ci warnings, npm audit, shellcheck, actionlint, markdownlint, docs parity, UI labels)
  test-commands.sh         Print GitboxApp --test-mode launch commands per platform
  run-commands.sh          Print GitboxApp launch commands per platform
  setup-credentials.sh     Run test-setup-credentials.sh locally or on remotes
  test-setup-credentials.sh  Provision test credentials from test-gitbox.json
  send-my-production-config.sh  Copy the local gitbox.json to one remote (with diff + confirm)
  release-local.sh         Build all eight release assets of a tag from any of my machines (each lane local when it is that platform, else over SSH on the .env build host), write checksums.sha256 and create the draft (--no-upload)
  release-lane.sh          One release lane, copied to each build machine: tool check (mac, win, linux); clean clone of the bundled tag, zip + Inno Setup installer, or ubuntu:22.04 container build + zip + AppImage + glibc 2.35 check
  release-macos.sh         Build the macOS zips and DMGs from a clean clone of a tag; release-local.sh runs it from a bundle (--no-upload --bundle), the CI fallback uploads them to the CI draft
  sign-release.sh          Sign a draft release's checksums through the local SSH agent and publish it (--check, --dry-run); standalone, no .env
  gh-as-owner.sh           Run one gh command as origin's owner with a per-command GH_TOKEN from `gh auth token --user`, never switching gh's active account (+ test-gh-as-owner.sh, run by the selftest health check)
  ui_labels.py             The ui-labels health check: every bold UI label in readme.md, docs/ and docs/es/ exists in the matching i18n.ts catalog; exceptions in docs/.ui-labels-ignore (+ test_ui_labels.py)
  readability.py           Report-only readability of readme.md, docs/ and docs/es/ (Flesch in English, Fernández-Huerta in Spanish, prose only); no check gates on it (+ test_readability.py, run by docs-parity)
  demo-fleet/              Fake fleet + mock provider API + scripted screenshots: shots.sh renders the frontend in headless Chrome against gitbox-server from shots/manifest.json; shot.ps1 captures a real window (build.sh, run.sh, mock.py, shots/)
test/sshd/                The gitbox-sshd image of those tests: Debian slim, OpenSSH, fish, a key-only test user, and a git-shell git user for the SSH account tests
test/fakeforge/           Fake Gitea API + git smart HTTP behind file tokens, copied into the container by TestTokenCanary
test/fleetbench/          Refresh and Fetch all benchmark (#432): drives gitbox-server over pkg/rpc on a loopback fixture fleet, counts trace2 git processes, fetches, API requests and SSH connections; run through scripts/demo-fleet/refresh-bench.sh
.githooks/pre-push        Pre-push hook (AI attribution check on pushed commits + gate marker for main + gofmt -s check, go vet and unit tests; builds the frontend if dist is missing)
.githooks/commit-msg      Commit-msg hook: rejects AI attribution in the commit message
.githooks/ai-attribution.sh  Shared AI attribution checker used by both hooks and merge-pr
.claude/settings.json     Claude Code permission allowlist (hand-edited, not rendered)
ai/                       Agent harness masters: the only hand-edited agent guidance
  harness.yaml            Render map: destinations per tool, `only:` globs, size budgets
  main.md                 Entry instructions, rendered to .claude/CLAUDE.md and AGENTS.md
  scripts/                sync.py (renders both harnesses, checks drift) and test_sync.py
  context/
    repository-layout.md  Detailed repository map
    building.md           Binary names, frontend prerequisite, Wails build and smoke commands
    config-format.md      gitbox.json keys, versioning and migration
    guideline_harness.md  Dual AI harness model: masters, sharing levels, verification
    multiplatform-testing.md  Agent recipes for remote builds and desktop testing
    guideline_js.md       JS/TS script conventions
    guideline_python.md   Python script conventions
    guideline_skills.md   Skill-authoring quick reference
    testing-patterns.md   Which tests to run, test levels, helpers, naming conventions
  skills/
    auditing-ai-harness/  Audit instruction discovery and fresh-session behavior
    wu-container/        Define a work-unit container or independent issue; shared issue rules
    wu-tasks/            Decompose one work unit into native task sub-issues with AC coverage
    wu-coordinate-tasks/ Finite work-unit queue, dependency-aware dispatch and shared reservations
    fixing-markdown/      Markdown lint + format
    merge-pr/             Merge a PR (post-work-issue), clean up worktree + branch
    preparing-brand-logos/  Find tool logos, fit them into the 150x150 brand template (tmp/), draft -dark versions
    ship-builds/          Build + stage GitboxApp on remote hosts in .env
    syncing-ai-harness/   Render both harnesses from ai/ and check drift
    test-plan/            Pre-PR and release verification
    work-issue/           Worktree → plan → code → push → PR (stops before merge)
  rules/
    ai-harness.md         Harness authoring: masters, harness blocks, tokens, rendered files
    frontend-css.md       Frontend colors: no color-mix(), per-theme mixed tokens
    skills-authoring.md   Skill creation guidelines
.claude/CLAUDE.md, rules/, context/, skills/   Rendered from ai/ for Claude Code
AGENTS.md, .codex/rules/, .codex/context/, .agents/skills/   Rendered from ai/ for Codex
.github/workflows/ci.yml  Manual release fallback (workflow_dispatch only; tag pushes start nothing, scripts/release-local.sh builds releases): Linux and Windows test, build, installer, AppImage; draft=true from the tag's ref creates the draft, then scripts/release-macos.sh adds macOS; otherwise a dry run
.github/workflows/pr.yml  Manual-only Linux clean-room check: frontend build, scripts/health.sh, Linux GUI build smoke (the merge gate is scripts/gate.sh)
allowed_signers           Release public key for manual ssh-keygen -Y verify (must match pkg/update/release-signing-key.pub)
json/
  gitbox-recipe.schema.json  Portable fleet recipe v1
  gitbox.schema.json      v6 JSON Schema
  gitbox.jsonc            v6 annotated example (Spanish comments)
go.mod / go.sum           Go module
README.md                 Project overview
```
