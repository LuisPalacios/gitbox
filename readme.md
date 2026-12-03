<p align="center">
  <img src="assets/logo.svg" width="128" alt="gitbox">
</p>

<h1 align="center">Gitbox</h1>

<p align="center"><strong>One desktop app for every Git account: identities, credentials and clones in one place.</strong></p>

<p align="center">
  <a href="https://github.com/LuisPalacios/gitbox/actions/workflows/ci.yml"><img src="https://github.com/LuisPalacios/gitbox/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/LuisPalacios/gitbox/releases/latest"><img src="https://img.shields.io/github/v/release/LuisPalacios/gitbox" alt="Latest release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/LuisPalacios/gitbox" alt="MIT license" /></a>
</p>

<p align="center">
  <img src="assets/screenshot-gui.png" alt="Gitbox: an account card listing its clones, each with its status and buttons to open it in an AI harness, an editor or a terminal" width="640">
</p>

## What it is

Several Git accounts, such as a personal GitHub, a work GitLab and a self-hosted Forgejo, end in tangled credentials, commits under the wrong identity and manual re-cloning on every machine.

Gitbox sets each account up once, with its own credential (GCM, SSH or token). It discovers the account's repositories through the provider API, clones them with the right identity into a predictable folder tree, and shows every clone's state in one window. The identity and credential setup stays visible in each clone's `.git/config`.

Gitbox runs on Windows, macOS and Linux, and works with GitHub, GitLab, Gitea, Forgejo and Bitbucket. It drives the `git`, `ssh` and Git Credential Manager already on the system.

Gitbox saves a version of the files you pick and publishes the current branch, on the happy path only and always under the account's identity. It does not stage parts of files, amend, force a push, rebase, merge or resolve conflicts: open the clone in a terminal or editor for that. Transfer a repository on the provider's website.

## Features

- **Accounts and credentials**: one isolated identity per account. Changing the credential type reconfigures its clones.
- **Needs attention**: account health and a view of only what needs action.
- **Safe sync**: fetch everything, pull fast-forward only, never touch clones with local changes or conflicts.
- **Pull requests**: badges for authored pull requests and pending reviews.
- **Launchers**: open a clone in a terminal, an editor, the file manager or an AI harness such as Claude Code. A multi-repo container opens its VS Code workspace.
- **Clones anywhere**: several clone roots, and adoption of clones found on disk.
- **Remote hosts**: manage the clones of a Linux machine or an Apple silicon Mac over SSH, in a tab. Windows hosts are not supported.
- **Self-healing setup**: a system check, one-click fixes for global Git settings that break per-account identity, and dated config backups.

## Install

Gitbox needs Git on the `PATH`, plus [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager) for GCM accounts. **Preferences → Tools → Diagnostics → System check** lists missing tools with their install commands.

### Download a release

Each [release](https://github.com/LuisPalacios/gitbox/releases/latest) ships:

| File | How to install |
| --- | --- |
| `gitbox-win-amd64-setup.exe` | Run it. It puts `GitboxApp.exe` in Program Files with Start menu shortcuts |
| `gitbox-macos-arm64.dmg`, `gitbox-macos-amd64.dmg` | macOS 13 or later. Open it and run `bash "/Volumes/gitbox/Install Gitbox.command"` in Terminal, which copies the app to `/Applications/` and clears quarantine |
| `gitbox-x86_64.AppImage` | Run `chmod +x` on it and start it on an X11 or Wayland desktop. It bundles GTK 3 and WebKitGTK |
| `gitbox-<platform>-<arch>.zip` | The app alone to place by hand. The Linux zip adds `register-gitbox.sh` and `appicon.png` |
| `checksums.sha256`, `.sig` | Checksums and their signature |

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
| `--cli-only` | The 1.x `gitbox` CLI for headless hosts, chosen automatically on Linux without `DISPLAY` or `WAYLAND_DISPLAY` |

The script needs OpenSSH 8.2 or later (`ssh-keygen`). Before extracting, it checks the tag-bound release signature and the archive's SHA-256. A missing signature, a wrong key or a changed download stops the install, 1.x releases included.

On Linux the script adds Gitbox to the Activities menu. To manage that entry later, for example after unpacking the zip, run `scripts/register-gitbox.sh` with `--bin <path to GitboxApp>` or `--uninstall`. Updates need no new registration.

On Windows, keep either the setup exe or the bootstrap install. The script warns when a setup-exe copy exists, since the Start menu keeps launching it, and prints cleanup commands for a half-removed install.

### Unsigned builds

> [!WARNING]
> The binaries are not code-signed or notarized, so macOS Gatekeeper and Windows SmartScreen flag them. In-app updates are never quarantined. After verifying the release, the bootstrap script clears the flags (`xattr -cr`, `Unblock-File`) only for builds without a publisher signature, keeps them for valid signatures and refuses invalid ones. From a zip, run `xattr -cr GitboxApp.app` on macOS, or choose **More info → Run anyway** in SmartScreen. Installing means trusting unsigned code: audit the [source](https://github.com/LuisPalacios/gitbox) and the [bootstrap script](scripts/bootstrap.sh) first, or build it.

### Verify a download

Check the signature with `ssh-keygen -Y verify` and the repository's `allowed_signers`, then run `sha256sum --check` ([commands](docs/releasing.md#verifying-a-release-by-hand)).

## Get started

Follow [Getting started](docs/getting-started.md) from the first launch to the first clone: pick a projects folder, connect an account and pull a project.

## Updating

Gitbox checks for releases at launch and every six hours; the update pill in the logo bar verifies and installs one. The Linux AppImage only notifies. See [updates and rollback](docs/customizing.md).

## Upgrading from v1

v2 is a desktop app only, with no `gitbox` CLI or TUI.

- **The config keeps working.** v2 reads the same `~/.config/gitbox/gitbox.json` and migrates it to [version 6](docs/config-reference.md) on load.
- **The app updates itself.** The v1 app offers v2 like any update, and the Windows installer removes the old CLI and its `PATH` entry.
- **The CLI lives on.** The [`release/v1`](https://github.com/LuisPalacios/gitbox/tree/release/v1) branch gets critical fixes as 1.x releases; `--cli-only` installs it.
- **Releases are signed from v2.2.0.** Older apps, v1 included, update to them normally ([Releasing](docs/releasing.md)).

## Documentation

The [documentation index](docs/README.md) covers daily use, customization, credentials, remote hosts and the config format.

## Contributing

The [developer guide](docs/developer-guide.md) covers building from source, testing and cross-platform checks.

## Disclaimer

Gitbox is provided **"as is"**, without warranty. The author is not responsible for damage, data loss or security issues from using Gitbox or its installers.

## License

[MIT](LICENSE)
