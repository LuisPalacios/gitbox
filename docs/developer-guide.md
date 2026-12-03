# Developer guide

> For contributors: how I build Gitbox from source, extend it, retake the screenshots and send a change.

[architecture.md](architecture.md) explains the design; [releasing.md](releasing.md) covers versions, assets and signing.

## Prerequisites

- **Go** 1.26 or newer ([install](https://go.dev/doc/install)).
- **Node.js** 20.19 or 22.12 and newer, as Vite 8 requires. CI builds on Node 24.
- **Wails CLI** at the version CI and the release script pin: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0`.
- **Platform tools:** Git for Windows on Windows, Xcode Command Line Tools on macOS (`xcode-select --install`), `libwebkit2gtk-4.1-dev` and `libgtk-3-dev` on Linux.
- **Checker tools** for the health check: shellcheck, actionlint, uv and pnpm on `PATH`. The Go analyzers, markdownlint and Prettier need no install.

```bash
brew install shellcheck actionlint uv pnpm          # macOS
scoop install shellcheck actionlint uv pnpm         # Windows (apt or dnf on Linux)
```

[multiplatform.md](multiplatform.md) covers building and testing on other machines over SSH.

## Building from source

Gitbox builds one binary, the `GitboxApp` desktop app. The v1 CLI and TUI live only on the `release/v1` branch.

```bash
eval "$(scripts/stamp.sh)"                          # sets VERSION, COMMIT and LDFLAGS
cp assets/appicon.png cmd/gui/build/appicon.png     # icons are not checked in under build/
mkdir -p cmd/gui/build/windows
cp assets/icon.ico cmd/gui/build/windows/icon.ico   # Windows only

cd cmd/gui
wails dev                                           # development mode with hot reload

export CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0   # macOS only
wails build -ldflags "$LDFLAGS"                     # Linux: add -tags webkit2_41
build/bin/GitboxApp --version                       # macOS: build/bin/GitboxApp.app/Contents/MacOS/GitboxApp
```

The macOS flags target macOS 13, the Go runtime's minimum. `wails build` cannot cross-compile, because each target needs its native webview, so I build on each platform; `scripts/ship.sh` does that over SSH ([multiplatform.md](multiplatform.md)).

The Go code embeds the compiled frontend from `cmd/gui/frontend/dist`, so `go vet ./...`, `go test ./...` and `go build -o /dev/null ./cmd/gui` need that folder. `wails build` creates it; without a full build I run `npm ci && npm run build` in `cmd/gui/frontend`.

`gitbox-server`, the backend remote mode runs on another host, is the same package with a build tag and no cgo, so it cross-compiles without Wails or the frontend:

```bash
CGO_ENABLED=0 go build -tags gitboxserver -o gitbox-server ./cmd/gui
./gitbox-server --version     # "<version> <commit>"
./gitbox-server --doctor      # JSON report about this host
```

`TestGitboxServerBinary` in `cmd/gui` drives `gitbox-server serve --stdio` with the real client.

### Embedding gitbox-server

Remote mode installs `gitbox-server` from inside GitboxApp and never downloads it. GitboxApp carries the server binaries, compiled from the same commit:

```bash
eval "$(scripts/stamp.sh)"
GITBOX_SERVER_TARGETS=linux/amd64,linux/arm64,darwin/arm64 scripts/build-server.sh
(cd cmd/gui && wails build -tags serverbin -ldflags "$LDFLAGS")   # Linux: -tags webkit2_41,serverbin
cmd/gui/build/bin/GitboxApp --list-server-targets   # macOS: inside GitboxApp.app/Contents/MacOS/
```

- `scripts/stamp.sh` stamps one version and full commit SHA into both binaries; a GitboxApp talks only to a `gitbox-server` with the same stamp. [releasing.md](releasing.md) explains how the version is chosen.
- `scripts/build-server.sh` leaves one gzip per target and a generated `zz_generated.go` in `cmd/gui/serverbin/`, ignored by git, pinning each binary by SHA-256. The default `all` means `linux/amd64`, `linux/arm64` and `darwin/arm64`.
- The `serverbin` tag embeds them; without it, `go vet` and `go test` work on a clean checkout.
- `--list-server-targets` lists each target with its size and SHA-256, and fails with `unstamped_build`, `server_target_missing` or `server_build_mismatch`.

Release builds, the gate and CI run `scripts/check-gui-artifact.sh`: exact stamp, requested targets, size under `scripts/size-ceilings.txt`. `wails build` rewrites whitespace in the generated bindings, so the next development stamp says `-dirty`; `git checkout -- cmd/gui/frontend/wailsjs` clears it.

## Design and code style

These rules hold for every change:

- `pkg/` holds the business logic. `cmd/gui` holds Wails bindings, locking, events and GUI-only concerns.
- `pkg/ops` never saves or locks. The caller in `cmd/gui` takes the config lock, runs the operation, saves and emits events.
- Git runs through the system `git` binary via `os/exec`, started through `pkg/git`; provider APIs use `net/http`.
- Every `exec.Command` in `cmd/gui/` calls `git.HideWindow(cmd)` before it runs, so Windows never flashes a console.
- Every new `App` method or event gets a row in `cmd/gui/classification.go`; a method that does work also goes on `Backend`.
- Code that calls the Wails runtime stays in `shell.go` or another `//go:build !gitboxserver` file.
- The server answers a closed list: a `Backend` method reaches a remote client only through `servedMethods` in `cmd/gui/server.go` plus a row in the table of `TestBackendContract`.
- Only `pkg/remote` runs `ssh`: one POSIX line behind `sh -c`, parsed output after the `\0GBX\0` marker.
- Every path that builds the GUI runs the same four steps: `stamp.sh`, `build-server.sh`, `wails build -tags serverbin` and `check-gui-artifact.sh`.
- An error text that reaches the window, an event or the config never holds a secret: `userMsg(err)` in `cmd/gui`, typed errors in `pkg/git` and `pkg/provider`.
- Every change passes the health check with no findings; I run `gofmt -s -w` on changed Go files.
- Errors are lowercase without trailing punctuation, exports have doc comments, cancellable operations take a `context.Context`.

## Tests and the health check

[testing.md](testing.md) covers the test levels, the fixture, `./scripts/health.sh` and the pre-PR checklist. A bold UI label in the docs must exist in the `i18n.ts` catalog of its language: `./scripts/health.sh ui-labels` checks it, and `docs/.ui-labels-ignore` lists the bold text that is not a Gitbox label. `uv run scripts/readability.py` prints the words, words per sentence and score of each page (Flesch in English, Fernández-Huerta in Spanish); it reports and never fails. [local-gate.md](local-gate.md) covers `./scripts/gate.sh`, the git hooks and the GitHub workflows.

## Adding a provider

Providers live in `pkg/provider/`:

1. Create `pkg/provider/newprovider.go` with a type that implements `Provider` (`ListRepos`, paginated) and the unexported `checkAuth`, which verifies a credential and returns the token's expiry. Add the optional interfaces it supports: `RepoCreator`, `OrgLister` and `PRLister` from `provider.go`, and `BranchHeadsProvider` from `branch_heads.go`. Callers detect each with a type assertion and skip the feature without it.
2. Add a `case "newprovider"` to `byName` in `provider.go`. `ByName` and `CheckAuth` both go through it.
3. Add the provider to the per-provider switches: `TokenCreationURL` and `TokenRequiredScopes` in `pkg/provider/guide.go`, `SSHPublicKeyURL` in `pkg/credential/validate.go`, `providerDisplayName` and `providerNeedsPATForAPI` in `pkg/credential/status.go`, and `GCMProviderFor` in `pkg/ops/credential.go` when GCM has a native provider for it.
4. Add `"newprovider"` to the `provider` enum in `json/gitbox.schema.json`, to the options in `AddAccountModal.svelte` and `EditAccountModal.svelte`, and to the default URL, colours and display name in `cmd/gui/frontend/src/lib/theme.ts`.
5. Write `httptest`-backed tests in `pkg/provider/`, following `provider_test.go`.

## Adding an operation to pkg/ops

A GUI action that touches several packages, such as config plus clones on disk, goes in `pkg/ops` behind a thin binding:

1. Add the function to the matching file in `pkg/ops/` (`account.go`, `credential.go`, `clone.go`, `discover.go`). It takes a `*config.Config`.
2. Do not save or lock inside `pkg/ops`.
3. Keep slow per-clone work, like `ReconfigureClones`, in a separate function the caller runs after a successful save.
4. Add a test in `pkg/ops/ops_test.go`, which isolates `XDG_CONFIG_HOME`, `GIT_CONFIG_GLOBAL` and the SSH folder.
5. Add the method in `cmd/gui` and classify it in `classification.go` as `LOCAL`, `REMOTE` or `MIXED`, marking it `Mutating` when it changes state on the host. For `REMOTE` and `MIXED`, put it on `Backend`, list it in `servedMethods` and add its row to `TestBackendContract`.
6. Call it from the frontend through `cmd/gui/frontend/src/lib/bridge.ts`.

## Config schema evolution

For a new optional key:

1. Add the field to `pkg/config/config.go` (`Account`, `Source` or `Repo`) with `omitempty`. Keys are snake_case, except names copied from another tool, such as `useHttpPath`.
2. Add it to `json/gitbox.schema.json` and `json/gitbox.jsonc`, update `pkg/config/crud.go` if needed, and test it in `pkg/config/config_test.go`.
3. Document it in [config-reference.md](config-reference.md).

Additive changes never bump `config.CurrentVersion`. A rename, removal or type change does:

1. Raise `CurrentVersion` in `pkg/config/config.go`.
2. Add the step to `decode` in `pkg/config/load.go`, gated on `from < N`, and list it in its doc comment. `decode` backs `Parse` and `LoadWithRepair`, so every loader migrates the same way in memory, and the next save writes the new version. A removed section needs no step: deleting its field lets `Unmarshal` drop it.
3. Update the `version` in `json/gitbox.schema.json`, `json/gitbox.jsonc` and `json/test-gitbox.json.example`.
4. Add a fixture under `pkg/config/testdata/migrations/` and cover it in `migration_golden_test.go`.
5. Update [config-reference.md](config-reference.md) and `ai/context/config-format.md`.

The backup ring keeps a copy written at the older version, so a user can return to a release that still reads it.

## The AI harness

Claude Code and Codex share one set of project instructions and skills. I edit only the neutral masters in `ai/` (`main.md`, `rules/`, `context/`, `skills/`), and `ai/scripts/sync.py` renders them into `.claude/` and `AGENTS.md`, `.codex/` and `.agents/skills/`:

```bash
uv run ai/scripts/sync.py diff   # what would change
uv run ai/scripts/sync.py sync   # render both harnesses, then verify
```

I commit the masters with both rendered trees. The health check fails when a rendered file drifts, so a hand edit never reaches `main`. I invoke a skill as `/work-issue 123` in Claude Code or `$work-issue 123` in Codex. [worktree-workflow.md](worktree-workflow.md) covers the issue and merge skills, and `ai/context/guideline_harness.md` the harness model.

## AI harness detection catalog

GitboxApp detects AI harnesses from one Markdown table, `pkg/harness/tools-directory.md`, embedded at build time and parsed by `pkg/harness`. I add or retire a harness by editing a row, never Go code. Its header explains the format; the parser reads five columns by position:

- **Tool Name**: the menu label and the `global.ai_harnesses` key.
- **Category**: only `Agentic CLI`, `AI Harness`, `Headless Harness`, `Agentic IDE` and `Agentic IDE / CLI` are detected. `Retired CLI` rows are never detected, and the next sync removes a config entry with that name.
- **Executable / CLI Command**: every backticked bare binary name, primary first, then alternates.
- **Well-known locations**: backticked install folders off the usual `PATH` (`~`, `$VAR`, `%VAR%` expand), or `_N/A_`.
- **Config folder variable**: the one backticked variable the vendor documents for the harness's configuration folder, or `_N/A_`. Only a harness with one can get a [per-account folder](customizing.md#per-account-harness-folders).

The probe checks the row's locations, the Homebrew prefixes on macOS, `PATH` and `~/.local/bin`; [customizing.md](customizing.md#ai-harnesses) describes when detection runs and how a missing harness hides. A harness gets a logo through `harnessLogo` in `BrandIcon.svelte`. I finish with `go test ./pkg/harness/`.

## Logos and icons

`assets/logo.svg` is the app logo's source, edited in [Boxy SVG](https://boxy-svg.com/), whose `<bx:export>` metadata exports `assets/appicon.png` at 1024×1024 (macOS and Linux icon). I convert that PNG to `assets/icon.ico` with sizes 256 to 16 for Windows. Every build copies both into `cmd/gui/build/`.

The documentation diagrams are `.drawio` sources in `docs/diagrams/`, next to their exported PNGs. I edit them in draw.io or its VS Code extension and export the PNG again.

### Tool logos and UI icons

Tool logos and UI icons are SVG files in `assets/svg/`, read at build time.

- `assets/svg/brand/logo-<name>.svg`: colour original for the light theme.
- `assets/svg/brand/logo-<name>-dark.svg`: single-colour version, repainted with the dark theme's text colour.
- `assets/svg/ui/<name>.svg`: single-colour UI icon.

`cmd/gui/frontend/vite-plugin-icons.ts` cleans each file with svgo; a single-colour file with a gradient, filter, mask, pattern or image fails the build. [`assets/svg/README.md`](../assets/svg/README.md) has the drawing rules. For a new tool logo I use the `preparing-brand-logos` skill: it downloads candidates into the ignored `tmp/` folder, fits each into the 150×150 template with `ai/skills/preparing-brand-logos/scripts/fit_logo.py` and writes `tmp/preview.html` for review before anything moves to `assets/svg/brand/`.

## Documentation screenshots

I never capture the docs images by hand. One command renders every image the docs use from the real frontend on a fake fleet, so no image shows my accounts, hosts or paths:

```bash
./scripts/demo-fleet/shots.sh
```

It builds the frontend when `cmd/gui/frontend/dist` is missing, builds `gitbox-server`, builds the fleet, starts the mock provider APIs and renders each image in English and Spanish. English images go to `assets/`, Spanish ones to `assets/es/`. It needs Git, Go, Node 22 or later, npm, [uv](https://docs.astral.sh/uv/) and Google Chrome; `CHROME=<path>` points at Chrome when it is not in the macOS default place. `--only <id,id>` renders some images, `--lang en` or `--lang es` one language, and `--out <dir>` writes elsewhere:

```bash
./scripts/demo-fleet/shots.sh --only history,annotated-history --lang en --out /tmp/shots
```

Nothing touches `~/.config/gitbox`, `~/.gitconfig` or the credential store.

### The fleet

The kit lives in `scripts/demo-fleet/`:

- `build.sh` creates four token accounts (`forge-homelab` on Forgejo, `github-alexdev`, a corporate GitHub account and a GitLab account with a broken credential) with real clones, bare upstreams and an isolated global Git config under `$DEMO_ROOT`, by default `/tmp/gitbox-demo` (`gbdemo` in the system temp folder under Git Bash). Authors are fake `@example.com` people and every date is fixed, so two builds give the same commit SHAs; `build.sh` writes them to `$DEMO_ROOT/fleet-shas.txt`.
- The fleet has several states, each with its own `home` and `gitbox.json` under `$DEMO_ROOT/states/<name>/`: `full` (every clone status, and `acme-corp/web-portal` with merges, a tag, branch labels, unpublished and incoming versions, unsaved changes and a linked worktree), `found` (`full` plus clones that match no account), `hero` (one account, all up to date) and `empty` (the first run).
- `mock.py` fakes the provider APIs on `127.0.0.1:3001-3004` with uv. Port 3004 rejects every API call, so the GitLab account shows in **Needs attention** while its fetches still work.
- `run.sh` starts the mock and launches the local build on a state (`DEMO_STATE=found`, `full` by default) with `XDG_CONFIG_HOME` and `GIT_CONFIG_GLOBAL` pointing at the demo. I close any running GitboxApp first, because its single-instance lock would focus that window instead.

### The manifest

`shots/manifest.json` lists every image: its fleet state, window size, clone layout, themes, the steps that reach the screen (click, type, wait), its numbered annotations and an optional clip. Steps name labels by their i18n key (`@nav.all`), so one entry serves both languages. To add an image, I add an entry and run it with `--only <id>`.

`shots/capture.mjs` renders the built frontend in headless Chrome against `gitbox-server`, at twice the pixel density, with a fixed page clock and time zone. `shots/shim.js` stands in for the window's own bindings with fake values (tools, the remote hosts `buildbox` and `nas-lab`); a binding it does not know fails the run. Before each image the fleet comes back from `$DEMO_ROOT/pristine.tar`. `shots/pngtool.py` then stores each PNG with a 256-colour palette, without dithering.

### Checking a run

`--verify` writes nothing to `assets/`. It builds the fleet twice and compares every commit SHA, checks that `web-portal` shows the states the History images need, then renders every image twice and compares them pixel by pixel:

```bash
./scripts/demo-fleet/shots.sh --verify
```

It exits non-zero on any difference. After a run I look at every changed image before I commit it.

### Native window capture

`shots.sh` regenerates the docs images. To capture the real GitboxApp window, for example to check a native control, I use the platform tools against `run.sh`. Every native shot uses the light theme (**Preferences → General → Theme → Light**) and never shows **Preferences → Tools → Terminals**, which lists real paths.

On Windows, `shot.ps1` resizes the window, clicks window-relative points (to open a menu, for example) and captures it with `PrintWindow`:

```bash
./scripts/demo-fleet/build.sh
./scripts/demo-fleet/run.sh &
pwsh scripts/demo-fleet/shot.ps1 -Out assets/screenshot-gui.png -Width 1360 -Height 1300
```

On macOS, I set the window size, find the window number and capture that window without its shadow:

```bash
osascript -e 'tell application "System Events" to tell process "GitboxApp" to set size of window 1 to {1360, 1300}'
id=$(osascript -l JavaScript -e 'ObjC.import("CoreGraphics"); ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly, 0))).find(w => w.kCGWindowOwnerName === "GitboxApp" && w.kCGWindowLayer === 0).kCGWindowNumber')
screencapture -o -l "$id" assets/screenshot-gui.png
```

The terminal needs Accessibility and Screen Recording permission. `assets/screenshot-gui.png` is also the AppImage's AppStream screenshot.

## Launching GitboxApp from Git Bash

Started from Git Bash or MSYS2, `GitboxApp.exe` inherits Windows variables in POSIX form (`LOCALAPPDATA=/c/Users/...`). Gitbox cleans the environment of the terminals it opens, but Windows Terminal's delegation can bypass that, and tools such as oh-my-posh fail with `not recognized as a cmdlet`. I launch from Explorer or the Start menu instead, or use a Windows Terminal profile that matches the shell ([customizing.md](customizing.md)).

## How to report a bug

A useful [GitHub issue](https://github.com/LuisPalacios/gitbox/issues) gives the steps, what I expected and what happened. When the problem shows in a local window, I open **Preferences → Tools → Diagnostics → System check → Export diagnostics…**, review the **Diagnostics preview** and attach the saved JSON; [customizing.md](customizing.md) lists what it holds. The config file, credentials and raw Git output stay private.

## Contributing

External changes come as pull requests from forks. I review them, and `./scripts/gate.sh` must pass on the PR head before I merge ([local-gate.md](local-gate.md)). I activate the hooks once per clone with `git config core.hooksPath .githooks`.
