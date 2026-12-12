<h1 align="center">
  <img src="assets/logo.svg" width="64" alt="Gitbox logo"><br>
  Gitbox
</h1>

<p align="center">One desktop app for every Git account</p>

Gitbox keeps each of your Git accounts apart, with its own identity and credential, and shows every project you cloned from them, its state, its history and the next safe step, in one window.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshot-hero-dark.png">
    <img src="assets/screenshot-hero.png" alt="Gitbox with one GitHub account whose credential works and three projects, each marked Up to date, with buttons to open it in an AI harness, an editor or a terminal" width="720">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/LuisPalacios/gitbox/actions/workflows/ci.yml"><img src="https://github.com/LuisPalacios/gitbox/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/LuisPalacios/gitbox/releases/latest"><img src="https://img.shields.io/github/v/release/LuisPalacios/gitbox" alt="Latest release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/LuisPalacios/gitbox" alt="MIT license" /></a>
</p>

## What it does

I have a personal GitHub, a work GitLab and a Forgejo at home. Without care, they end in mixed-up sign-ins, versions saved under the wrong name, and the same setup done by hand on every computer.

Gitbox sets up each account once, with its own credential: a browser sign-in, a token or an SSH key. It finds the account's projects on the server and downloads them into a clear folder tree, always as that account. Each clone's `.git/config` shows the setup, so nothing is hidden.

The window then tells me which projects need me. **Needs attention** lists only the accounts and clones with something to do, and **Pull all** brings every clean clone up to date. Gitbox never touches a clone with unsaved work.

One click opens a project in an editor, a terminal, the file manager or an AI harness such as Claude Code. Another tab manages the clones of a Linux machine or a Mac over SSH.

Gitbox runs on Windows, macOS and Linux. It works with GitHub, GitLab, Gitea, Forgejo and Bitbucket, and it drives the `git`, `ssh` and Git Credential Manager already on the computer.

## See where each project stands

Open a clone to see its history as a graph: who saved each version, where the branches split and merge, where I am, and what is not published yet or still on its way in.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshot-history-dark.png">
    <img src="assets/screenshot-history.png" alt="The History tab of a project: a graph of versions by several authors with a merge, branch labels, the You are here mark on main, unsaved changes at the top, one version not published and one incoming from the server" width="720">
  </picture>
</p>

From the same page I switch to another branch, save a version of the files I pick and publish it. Gitbox saves every version as the account and only publishes when nothing on the server gets overwritten. Anything else, such as a merge or a rebase, stays in my terminal or editor.

## Install

Gitbox needs Git on the `PATH`. Accounts that sign in through the browser also need [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager). **Preferences → Tools → Diagnostics → System check** lists any missing tool with its install command.

### Download a release

Each [release](https://github.com/LuisPalacios/gitbox/releases/latest) ships these files:

| File | How to install |
| --- | --- |
| `gitbox-win-amd64-setup.exe` | Run it. It puts `GitboxApp.exe` in Program Files with Start menu shortcuts |
| `gitbox-macos-arm64.dmg`, `gitbox-macos-amd64.dmg` | macOS 13 or later. Open it and run `bash "/Volumes/gitbox/Install Gitbox.command"` in Terminal, which copies the app to `/Applications/` and clears quarantine |
| `gitbox-x86_64.AppImage` | Run `chmod +x` on it and start it on an X11 or Wayland desktop. It bundles GTK 3 and WebKitGTK |
| `gitbox-<platform>-<arch>.zip` | The app alone to place by hand. The Linux zip adds `register-gitbox.sh` and `appicon.png` |
| `checksums.sha256`, `.sig` | Checksums and their signature |

The builds are not signed by Apple or Microsoft, so the first launch may show a warning. [Unsigned builds](#unsigned-builds) explains why and what to do.

## Get started

[Getting started](docs/getting-started.md) goes from the first launch to a first project's history: pick a projects folder, connect an account, download a project and open it.

## More ways to install

### Install from a terminal

The bootstrap script installs the latest release on macOS, Linux or Windows (Git Bash). `--help` lists its options:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/LuisPalacios/gitbox/main/scripts/bootstrap.sh)
```

| Flag | Effect |
| --- | --- |
| `--version <tag>` | A specific release instead of the latest |
| `--prefix <dir>` | Install directory, `~/bin` by default. macOS always uses `/Applications/` |
| `--no-desktop` | Linux only: no Activities menu entry |

The script needs OpenSSH 8.2 or later (`ssh-keygen`). Before it unpacks anything, it checks the release signature and the archive's SHA-256. A missing signature, a wrong key or a changed download stops the install.

On Linux the script adds Gitbox to the Activities menu. To manage that entry later, for example after unpacking the zip, run `scripts/register-gitbox.sh` with `--bin <path to GitboxApp>` or `--uninstall`. Updates need no new entry.

On Windows, keep either the setup exe or the bootstrap install, not both. The script warns when a setup-exe copy exists, since the Start menu keeps launching it. It also prints cleanup commands for a half-removed install.

### Unsigned builds

> [!WARNING]
> The binaries are not code-signed or notarized, so macOS Gatekeeper and Windows SmartScreen flag them. In-app updates are never quarantined. The bootstrap script verifies the release first. Then it clears the flags (`xattr -cr`, `Unblock-File`) only for builds without a publisher signature, keeps them for valid signatures and refuses invalid ones. From a zip, run `xattr -cr GitboxApp.app` on macOS, or choose More info, then Run anyway, in SmartScreen. Installing means trusting unsigned code: audit the [source](https://github.com/LuisPalacios/gitbox) and the [bootstrap script](scripts/bootstrap.sh) first, or build it yourself.

### Verify a download

Check the signature with `ssh-keygen -Y verify` and the repository's `allowed_signers`, then run `sha256sum --check` ([commands](docs/releasing.md#verifying-a-release-by-hand)).

## Updating

Gitbox looks for a new release at launch and every six hours. The update pill in the logo bar checks the download and installs it. The Linux AppImage only shows a notice. See [updates and rollback](docs/customizing.md).

## Documentation

The [documentation index](docs/README.md) covers daily use, customizing, credentials, remote hosts and the config file, in English and Spanish.

## How it is built

Gitbox is one desktop binary, `GitboxApp`, written in Go. The window is a Svelte app compiled to plain HTML, CSS and JavaScript and embedded in the binary. Wails opens a native window and shows that UI in the webview the operating system already ships: WebView2 on Windows, WKWebView on macOS and WebKitGTK on Linux. The UI calls Go through Wails bindings, and Go pushes progress back as events. The Go library under `pkg/` runs the system `git` and calls each provider's API over HTTP.

<p align="center">
  <img src="docs/diagrams/tech-stack.png" alt="Gitbox tech stack. Inside the GitboxApp binary, a native Wails window holds the OS webview that renders the Svelte UI. The UI calls the Wails glue in cmd/gui through bindings and receives events from it. The glue calls the Go library in pkg/, which runs the system git and calls the provider APIs, both outside the binary." width="600" />
</p>

## Contributing

The [developer guide](docs/developer-guide.md) covers building from source, the design rules and the tests.

## Disclaimer

Gitbox is provided as is, without warranty. The author is not responsible for damage, data loss or security issues from using Gitbox or its installers.

## License

[MIT](LICENSE)
