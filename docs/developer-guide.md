# Developer guide

> For contributors: how I build Gitbox from source, follow its design rules, extend it, retake the screenshots and send a change.

This guide assumes Git and a shell, but not this repository. Every command runs from the repository root unless its block says otherwise. [architecture.md](architecture.md) explains the design, [testing.md](testing.md) the tests and the health check, and [releasing.md](releasing.md) versions, assets and signing.

## Prerequisites

I need these tools on `PATH`:

- Go 1.26 or newer ([install](https://go.dev/doc/install)).
- Node.js 20.19, or 22.12 and newer, as Vite 8 requires. CI builds on Node 24.
- The Wails CLI at the version CI and the release scripts pin. Wails is the framework that wraps the Svelte frontend in a native window.
- The platform tools: Git for Windows on Windows, the Xcode Command Line Tools on macOS (`xcode-select --install`), and `libwebkit2gtk-4.1-dev` and `libgtk-3-dev` on Linux.
- The checker tools for the health check: shellcheck, actionlint, uv and pnpm. The Go analyzers, markdownlint and Prettier need no install.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
brew install shellcheck actionlint uv pnpm          # macOS; scoop on Windows, apt or dnf on Linux
go version && node --version && wails version
```

Expected result: `go version go1.26` or newer, `v20.19` or `v22.12` or newer, and `v2.16.0` among the lines Wails prints.

[multiplatform.md](multiplatform.md) covers building and testing on other machines over SSH, and [releasing.md](releasing.md#build-hosts) what each machine needs to build a release.

## Building from source

Gitbox builds one binary, the `GitboxApp` desktop app.

The Go code embeds the compiled frontend from `cmd/gui/frontend/dist`. So `go vet ./...`, `go test ./...` and `go build ./...` need that folder first. `wails build` creates it; without a full build I create it alone:

```bash
(cd cmd/gui/frontend && npm ci && npm run build)
```

Expected result: `cmd/gui/frontend/dist/index.html` exists.

A full build needs a stamp, the icons and Wails. The stamp is the version and commit that `scripts/stamp.sh` prints for both GitboxApp and `gitbox-server`:

```bash
eval "$(scripts/stamp.sh)"                          # sets VERSION, COMMIT and LDFLAGS
cp assets/appicon.png cmd/gui/build/appicon.png     # icons are not checked in under build/
mkdir -p cmd/gui/build/windows
cp assets/icon.ico cmd/gui/build/windows/icon.ico   # Windows only
cd cmd/gui
export CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0   # macOS only
wails build -ldflags "$LDFLAGS"                     # Linux: add -tags webkit2_41
build/bin/GitboxApp --version                       # macOS: build/bin/GitboxApp.app/Contents/MacOS/GitboxApp
```

Expected result: `echo "$VERSION"` prints something like `v2.17.0-14-g73cc053e-dev`, and the last command prints `GitboxApp <version> (<short sha>)`. `wails dev`, run in `cmd/gui`, starts a development window with hot reload instead.

- The macOS flags target macOS 13, the Go runtime's minimum.
- `wails build` cannot cross-compile, because each target needs its native webview. I build on each platform; `scripts/ship.sh` does that over SSH ([multiplatform.md](multiplatform.md)).
- `wails build` rewrites whitespace in the generated bindings, so the next stamp ends in `-dirty`. `git checkout -- cmd/gui/frontend/wailsjs` clears it.

`gitbox-server` is the backend that remote mode runs on another host. It is the same package with a build tag and no cgo, so it cross-compiles without Wails or the frontend:

```bash
CGO_ENABLED=0 go build -tags gitboxserver -o gitbox-server ./cmd/gui
./gitbox-server --version
./gitbox-server --doctor
```

Expected result: `--version` prints `<version> <commit>`, such as `dev none` for an unstamped build. `--doctor` prints a JSON report about this host that starts with `"version"`, `"commit"`, `"os"` and `"arch"`. `TestGitboxServerBinary` in `cmd/gui` drives `gitbox-server serve --stdio` with the real client.

### Embedding gitbox-server

Remote mode installs `gitbox-server` from inside GitboxApp and never downloads it. GitboxApp carries the server binaries, built from the same commit:

```bash
eval "$(scripts/stamp.sh)"
GITBOX_SERVER_TARGETS=linux/amd64,linux/arm64,darwin/arm64 scripts/build-server.sh
(cd cmd/gui && wails build -tags serverbin -ldflags "$LDFLAGS")   # Linux: -tags webkit2_41,serverbin
cmd/gui/build/bin/GitboxApp --list-server-targets                 # macOS: inside GitboxApp.app/Contents/MacOS/
```

Expected result: the last command prints `commit <sha> version <version>`, then one line per target with its name, size and SHA-256, and exits 0.

- `scripts/stamp.sh` stamps one version and the full commit SHA into both binaries. A GitboxApp talks only to a `gitbox-server` with the same stamp. [releasing.md](releasing.md) explains how the version is chosen.
- `scripts/build-server.sh` leaves one gzip per target and a generated `zz_generated.go` in `cmd/gui/serverbin/`, ignored by Git, that pins each binary by SHA-256. The default `all` means `linux/amd64`, `linux/arm64` and `darwin/arm64`.
- The `serverbin` tag embeds them. Without it, `go vet` and `go test` work on a clean checkout.
- `--list-server-targets` fails with `unstamped_build`, `server_target_missing` or `server_build_mismatch` when the build cannot serve remote mode.

Release builds, the gate and CI then run `scripts/check-gui-artifact.sh`. It checks the exact stamp, the requested targets and the size against `scripts/size-ceilings.txt`, and ends with `check-gui-artifact: <target> ok`.

## Design and code style

These rules hold for every change:

- `pkg/` holds the business logic. `cmd/gui` holds the Wails bindings, locking, events and what only the window needs.
- `pkg/ops` never saves or locks. The caller in `cmd/gui` takes the config lock, runs the operation, saves and emits events.
- Git runs through the system `git` binary, started only through `pkg/git`. Provider APIs use `net/http`.
- Every `exec.Command` in `cmd/gui/` calls `git.HideWindow(cmd)` before it runs, so Windows never flashes a console.
- Every new `App` method or event gets a row in `cmd/gui/classification.go`. A method that does work also goes on `Backend`.
- Code that calls the Wails runtime stays in `shell.go` or another `//go:build !gitboxserver` file.
- The server answers a closed list. A `Backend` method reaches a remote client only through `servedMethods` in `cmd/gui/server.go`, plus a row in the table of `TestBackendContract`.
- Only `pkg/remote` runs `ssh`: one POSIX line behind `sh -c`, with the output parsed after the `\0GBX\0` marker.
- Every path that builds the window runs the same four steps: `stamp.sh`, `build-server.sh`, `wails build -tags serverbin` and `check-gui-artifact.sh`.
- An error text that reaches the window, an event or the config never holds a secret. `cmd/gui` uses `userMsg(err)`, and `pkg/git` and `pkg/provider` use typed errors.
- Errors are lowercase without trailing punctuation, exports have doc comments, and cancellable operations take a `context.Context`.
- I run `gofmt -s -w` on changed Go files, and every change passes the health check with no findings.

## Tests and the health check

The health check is `./scripts/health.sh`: every linter, analyzer and test suite of the repository, read-only, in one run. The local gate is `./scripts/gate.sh`: the health check, the tests and the build on macOS, Linux and Windows at once, which replaces the GitHub PR checks. [testing.md](testing.md) explains both, the test levels and the checklists, and [local-gate.md](local-gate.md) the gate, the git hooks and the GitHub workflows.

## Adding a provider

Providers live in `pkg/provider/`:

1. Create `pkg/provider/newprovider.go` with a type that implements `Provider` (`ListRepos`, paginated) and the unexported `checkAuth`, which verifies a credential and returns the token's expiry. Add the optional interfaces it supports: `RepoCreator`, `OrgLister` and `PRLister` from `provider.go`, and `BranchHeadsProvider` from `branch_heads.go`. Callers detect each one with a type assertion and skip the feature without it.
2. Add a `case "newprovider"` to `byName` in `provider.go`. `ByName` and `CheckAuth` both go through it.
3. Add the provider to the per-provider switches: `TokenCreationURL` and `TokenRequiredScopes` in `pkg/provider/guide.go`, `SSHPublicKeyURL` in `pkg/credential/validate.go`, `providerDisplayName` and `providerNeedsPATForAPI` in `pkg/credential/status.go`, and `GCMProviderFor` in `pkg/ops/credential.go` when GCM has a native provider for it.
4. Add `"newprovider"` to the `provider` enum in `json/gitbox.schema.json`, to the options in `AddAccountModal.svelte` and `EditAccountModal.svelte`, and to the default URL, colours and display name in `cmd/gui/frontend/src/lib/theme.ts`.
5. Write `httptest`-backed tests in `pkg/provider/`, following `provider_test.go`, and run them:

```bash
go test ./pkg/provider/
```

Expected result: `ok  github.com/LuisPalacios/gitbox/pkg/provider` and exit code 0.

## Adding an operation to pkg/ops

A window action that touches several packages, such as the config plus clones on disk, goes in `pkg/ops` behind a thin binding:

1. Add the function to the matching file in `pkg/ops/` (`account.go`, `credential.go`, `clone.go`, `discover.go`). It takes a `*config.Config`.
2. Do not save or lock inside `pkg/ops`.
3. Keep slow per-clone work, like `ReconfigureClones`, in a separate function the caller runs after a successful save.
4. Add a test in `pkg/ops/ops_test.go`, which isolates `XDG_CONFIG_HOME`, `GIT_CONFIG_GLOBAL` and the SSH folder.
5. Add the method in `cmd/gui` and classify it in `classification.go` as `LOCAL`, `REMOTE` or `MIXED`. Mark it `Mutating` when it changes state on the host. For `REMOTE` and `MIXED`, put it on `Backend`, list it in `servedMethods` and add its row to `TestBackendContract`.
6. Call it from the frontend through `cmd/gui/frontend/src/lib/bridge.ts`.

```bash
go test ./pkg/ops/ ./cmd/gui/ -run 'TestBackendContract|TestBoundSurface'
```

Expected result: `ok` for both packages. `TestBoundSurface` fails when a bound method has no generated binding, and `TestBackendContract` when a served method has no row.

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

```bash
go test ./pkg/config/
```

Expected result: `ok  github.com/LuisPalacios/gitbox/pkg/config`. The backup ring keeps a copy written at the older version, so a user can go back to a release that still reads it.

## The AI harness

The AI harness is the set of instructions, rules and skills that Claude Code and Codex read in this repository. I edit only the neutral masters in `ai/` (`main.md`, `rules/`, `context/`, `skills/`). `ai/scripts/sync.py` renders them into `.claude/` and `AGENTS.md`, `.codex/` and `.agents/skills/`:

```bash
uv run ai/scripts/sync.py diff   # what would change
uv run ai/scripts/sync.py sync   # render both harnesses, then verify
```

Expected result: with nothing to render, `diff` prints `Both harnesses are in sync with ai/.`

I commit the masters with both rendered trees. The health check fails when a rendered file drifts from its master, so a hand edit never reaches `main`. A skill runs as `/work-issue 123` in Claude Code or `$work-issue 123` in Codex. [worktree-workflow.md](worktree-workflow.md) covers the issue and merge skills, and `ai/context/guideline_harness.md` the harness model.

## AI harness detection catalog

GitboxApp detects AI harnesses, such as Claude Code, from one Markdown table, `pkg/harness/tools-directory.md`. The table is embedded at build time and parsed by `pkg/harness`. I add or retire a harness by editing a row, never Go code. The file's header explains the format, and the parser reads five columns by position:

1. The Tool Name column gives the menu label and the `global.ai_harnesses` key.
2. The Category column decides detection. Only `Agentic CLI`, `AI Harness`, `Headless Harness`, `Agentic IDE` and `Agentic IDE / CLI` are detected. `Retired CLI` rows never are, and the next sync removes a config entry with that name.
3. The Executable / CLI Command column lists every backticked bare binary name, the primary one first.
4. The Well-known locations column lists backticked install folders off the usual `PATH` (`~`, `$VAR` and `%VAR%` expand), or `_N/A_`.
5. The Config folder variable column names the one backticked variable the vendor documents for the harness's configuration folder, or `_N/A_`. Only a harness with one can get a [per-account folder](customizing.md#per-account-harness-folders).

The probe checks the row's locations, the Homebrew prefixes on macOS, `PATH` and `~/.local/bin`. [customizing.md](customizing.md#ai-harnesses) describes when detection runs and how a missing harness hides. A harness gets a logo through `harnessLogo` in `BrandIcon.svelte`.

```bash
go test ./pkg/harness/
```

Expected result: `ok  github.com/LuisPalacios/gitbox/pkg/harness`.

## Logos and icons

`assets/logo.svg` is the source of the app logo, edited in [Boxy SVG](https://boxy-svg.com/). The readme shows it. `assets/appicon.svg` is the app icon: that logo in white on a rounded cyan-to-cobalt tile, so it keeps its contrast on any taskbar or Dock. `Logo.svelte` draws the same tile inside the window, with the gradient pulled a little toward each theme's chrome (`--logo-tile-from` and `--logo-tile-to` in `style.css`). After every change to it I run `uv run scripts/app_icons.py`, which renders three files. `assets/appicon.png` is the 1024×1024 macOS and Linux icon, with the tile on Apple's icon grid. `assets/icon.ico` is the Windows icon, with the tile edge to edge at sizes 16 to 256. `scripts/appimage/gitbox.png` is the AppImage icon. Every build copies `appicon.png` and `icon.ico` into `cmd/gui/build/`.

The documentation diagrams are `.drawio` sources in `docs/diagrams/`, next to their exported PNGs. I edit them in draw.io or its VS Code extension and export the PNG again.

### Tool logos and UI icons

Tool logos and UI icons are SVG files in `assets/svg/`, read at build time:

- `assets/svg/brand/logo-<name>.svg`: the colour original, for the light theme.
- `assets/svg/brand/logo-<name>-dark.svg`: a single-colour version, repainted with the dark theme's text colour.
- `assets/svg/ui/<name>.svg`: a single-colour UI icon.

`cmd/gui/frontend/vite-plugin-icons.ts` cleans each file with svgo. A single-colour file with a gradient, filter, mask, pattern or image fails the build. [`assets/svg/README.md`](../assets/svg/README.md) has the drawing rules.

Every small picture the app shows is one of these SVGs: icons, status marks and badges, never an emoji or a symbol character. A character depends on the fonts the OS has, and a Linux desktop without an emoji font draws an empty box where the picture should be. In a component I draw a UI icon with `lib/UIIcon.svelte`:

```svelte
<button class="icon-btn" title={$t('common.delete')} aria-label={$t('common.delete')}><UIIcon name="trash" /></button>
<p><UIIcon name="check" size={13} inline /> {$t('publish.done', { upstream })}</p>
```

An icon-only button keeps its `title` and `aria-label`, and centres the icon with `display: inline-flex`. `inline` sits the icon on a line of text. The status shapes come from `statusIcon` and `rowIcon` in `lib/status.ts`, and the branch pill's from `STATE_ICON` in `lib/segment.ts`; both return icon names.

`src/lib/no-pictographs.test.mjs`, part of `npm test`, keeps it that way. It fails on any character in a `.svelte`, `.ts` or `.css` source that is not ASCII, a letter or a typographic character in its `ALLOWED` list, whether written literally, as an HTML entity or as a JavaScript escape, and names the file and line. Comments don't count. Typography in running text stays text: punctuation, the → of a settings path, the › breadcrumb, and the ⌘ of a macOS shortcut. A new one goes in `ALLOWED` with the reason it is safe on every OS.

For a new tool logo I use the `preparing-brand-logos` skill. It downloads candidates into the ignored `tmp/` folder and fits each into the 150×150 template with `ai/skills/preparing-brand-logos/scripts/fit_logo.py`. It writes `tmp/preview.html` for review before anything moves to `assets/svg/brand/`.

## Documentation screenshots

I never capture the docs images by hand. One command renders every image the docs use, from the real frontend, on a demo fleet: fake accounts, clones and provider servers, so no image shows my accounts, hosts or paths.

```bash
./scripts/demo-fleet/shots.sh
```

Expected result: the run ends with `images written to <repo>/assets`. English images go to `assets/`, Spanish ones to `assets/es/`, and `git status` lists only the images that changed.

The script builds the frontend when `cmd/gui/frontend/dist` is missing, builds `gitbox-server`, builds the fleet and starts the fake provider APIs. Then it renders each image in English and Spanish. It needs Git, Go, Node 22 or later, npm, [uv](https://docs.astral.sh/uv/) and Google Chrome. `CHROME=<path>` points at Chrome when it is not in the macOS default place. Nothing touches `~/.config/gitbox`, `~/.gitconfig` or the credential store.

`--only <id,id>` renders some images, `--lang en` or `--lang es` one language, and `--out <dir>` writes elsewhere:

```bash
./scripts/demo-fleet/shots.sh --only history,annotated-history --lang en --out /tmp/shots
```

Expected result: the run lists `screenshot-history.png`, `screenshot-history-dark.png` and `annotated-history.png`, and writes them to `/tmp/shots`.

### The fleet

The kit lives in `scripts/demo-fleet/`:

- `build.sh` creates four token accounts with real clones, bare upstreams and an isolated global Git config under `$DEMO_ROOT`. The accounts are `forge-homelab` on Forgejo, `github-alexdev`, a corporate GitHub account and a GitLab account with a broken credential. `$DEMO_ROOT` is `/tmp/gitbox-demo` by default, or `gbdemo` in the system temp folder under Git Bash.
- Authors are fake `@example.com` people and every date is fixed, so two builds give the same commit SHAs. `build.sh` writes them to `$DEMO_ROOT/fleet-shas.txt`.
- Each fleet state has its own `home` and `gitbox.json` under `$DEMO_ROOT/states/<name>/`. `full` holds every clone state: `acme-corp/web-portal` has merges, a tag, branch labels, unpublished and incoming versions, unsaved changes and a linked worktree; `tools/dotfiles` has 240 versions; and `infra/ansible` is only behind. `found` is `full` plus clones that match no account, `hero` is one account with every clone up to date, and `empty` is the first run.
- `mock.py` fakes the provider APIs on `127.0.0.1:3001-3004`, run with uv. Port 3004 rejects every API call, so the GitLab account shows in **Needs attention** while its fetches still work.
- `run.sh` starts the mock and launches the local build on a state (`DEMO_STATE=found`, `full` by default), with `XDG_CONFIG_HOME` and `GIT_CONFIG_GLOBAL` pointing at the demo. I close any running GitboxApp first, because its single-instance lock would focus that window instead.

```bash
./scripts/demo-fleet/build.sh
```

Expected result: `demo fleet ready in /tmp/gitbox-demo (<N> refs)`.

### The manifest

`shots/manifest.json` lists every image: its fleet state, window size, clone layout, themes, the steps that reach the screen (click, type, wait, scroll), its numbered annotations and an optional clip. Steps name labels by their i18n key (`@nav.all`), so one entry serves both languages. To add an image, I add an entry and render it with `--only <id>`.

`shots/capture.mjs` renders the built frontend in headless Chrome against `gitbox-server`, at twice the pixel density, with a fixed page clock and time zone. `shots/shim.js` stands in for the window's own bindings with fake values, such as the tools and the remote hosts `buildbox` and `nas-lab`. A binding it does not know fails the run. Before each image, the fleet comes back from `$DEMO_ROOT/pristine.tar`. `shots/pngtool.py` then stores each PNG with a 256-colour palette, without dithering.

### Checking a run

`--verify` writes nothing to `assets/`. It builds the fleet twice and compares every commit SHA. It checks that the fleet shows the states the History images need. Then it renders every image twice and compares them pixel by pixel:

```bash
./scripts/demo-fleet/shots.sh --verify
```

Expected result: the run ends with `verify: passed` and exit code 0. Any difference exits non-zero. After a run I look at every changed image before I commit it.

### Native window capture

`shots.sh` regenerates the docs images. To capture the real GitboxApp window, for example to check a native control, I use the platform tools against `run.sh`. Every native shot uses the light theme (**Preferences → General → Theme → Light**) and never shows **Preferences → Tools → Terminals**, which lists real paths.

On Windows, `shot.ps1` resizes the window, clicks points relative to it (to open a menu, for example) and captures it with `PrintWindow`:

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

Expected result on both: `assets/screenshot-gui.png` holds the window. On macOS the terminal needs Accessibility and Screen Recording permission. `assets/screenshot-gui.png` is also the AppImage's AppStream screenshot.

## Launching GitboxApp from Git Bash

Started from Git Bash or MSYS2, `GitboxApp.exe` inherits Windows variables in POSIX form, such as `LOCALAPPDATA=/c/Users/...`. Gitbox cleans the environment of the terminals it opens, but Windows Terminal's delegation can bypass that. Tools such as oh-my-posh then fail with `not recognized as a cmdlet`. I launch from Explorer or the Start menu instead, or use a Windows Terminal profile that matches the shell ([customizing.md](customizing.md)).

## How to report a bug

A useful [GitHub issue](https://github.com/LuisPalacios/gitbox/issues) gives the steps, what I expected and what happened. When the problem shows in a local window, I open **Preferences → Tools → Diagnostics → System check → Export diagnostics…**. I review the **Diagnostics preview** and attach the saved JSON; [customizing.md](customizing.md) lists what it holds. The config file, credentials and raw Git output stay private.

## Contributing

External changes come as pull requests from forks. I review them, and `./scripts/gate.sh` must pass on the PR head before I merge ([local-gate.md](local-gate.md)). I turn on the repository's git hooks once per clone:

```bash
git config core.hooksPath .githooks
```

Expected result: `git config core.hooksPath` prints `.githooks`, and the next commit and push run the hooks.
