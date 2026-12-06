# Multiplatform development

> For contributors: how I build, ship and smoke-test GitboxApp on Windows, macOS and Linux from one machine over SSH.

The GUI can't be cross-compiled: each platform needs its own native webview (WebView2 on Windows, WebKit on macOS, WebKitGTK on Linux). The scripts in `scripts/` send the source to each remote over SSH and run `wails build` there.

Without remotes, the tests and the local build still run here. The [local gate](local-gate.md) and the release builds cover macOS, Linux and Windows on my own machines; nothing runs on GitHub unless I start it.

## What I need

- The [build prerequisites](developer-guide.md#prerequisites) on this machine and on every remote that builds the GUI.
- Key-based SSH to every remote, with no password prompts.
- Git Bash on Windows (it comes with Git for Windows).
- `jq` and `curl` on every machine, for the credential setup.
- A desktop session on each machine where I launch the GUI interactively.
- For release builds, `create-dmg` on the Mac, Inno Setup 6 and Node 24 on Windows, and Docker or Podman on Linux ([build hosts](releasing.md#build-hosts)).

## SSH hosts

```bash
cp docs/.env.example .env
```

The scripts detect the local OS, so I leave its variable empty and set the others to `user@hostname`:

| Variable | Target | Platform |
| --- | --- | --- |
| `SSH_WIN_INTEL_HOST` | `win-intel` | Windows amd64 |
| `SSH_WIN_ARM_HOST` | `win-arm` | Windows arm64 |
| `SSH_MAC_ARM_HOST` | `mac-arm` | macOS Apple silicon |
| `SSH_MAC_INTEL_HOST` | `mac-intel` | macOS Intel |
| `SSH_LINUX_HOST` | `linux` | Linux amd64 |

An empty or missing variable skips that platform. `SSH_REMOTE_MAC_HOST` and `SSH_REMOTE_MAC_KNOWN_HOSTS` name the disposable macOS account of the remote mode tests. An older `.env` with a single `SSH_WIN_HOST` still works as `SSH_WIN_INTEL_HOST`. Each platform also takes an optional `CACHE_ROOT_*` key that moves the gate and release work folders to another disk on its host ([Local gate › Work folder on another disk](local-gate.md#work-folder-on-another-disk)). `docs/.env.example` lists more scenarios. A linked worktree uses the main clone's `.env`. I check each host first:

```bash
ssh -o ConnectTimeout=5 user@mac-arm-host 'echo ok'
```

## Test fixture and credentials

I create `test-gitbox.json` as [Testing › The test fixture](testing.md#the-test-fixture) describes, then set it up on every machine:

```bash
./scripts/setup-credentials.sh all
```

For each target the script copies the fixture and `scripts/test-setup-credentials.sh` there and:

1. Verifies the API token of each account with a `_test` key.
2. Generates an SSH key pair unique to that machine, `test-<hostname>-<account>-sshkey`, keeping existing keys.
3. Adds a `Host` entry per account to the SSH config in the fixture's `credential_ssh.ssh_folder`, never to `~/.ssh/config`.
4. Tests each SSH connection.

For each failing key it prints the provider page and the public key to paste. I register the keys and rerun it until every line shows a green `ok`.

## Ship

I build and launch here first ([Building from source](developer-guide.md#building-from-source)), then:

```bash
./scripts/ship.sh            # every configured remote, in parallel
./scripts/ship.sh myhost     # only the host whose short name matches
```

`ship.sh` builds the `gitbox-server` binaries here (`GITBOX_SERVER_TARGETS` overrides the set), so every remote embeds the same ones. Then for each remote it:

1. Sends the source with `tar | ssh` into `~/gitbox-remote-build`, without `.git`, `.env`, `node_modules` or build output.
2. Runs `wails build -s -tags serverbin` stamped with the local version and commit, and checks it with `scripts/check-gui-artifact.sh --no-size`.
3. Stages the app at `/tmp/GitboxApp.app` on macOS, `/tmp/GitboxApp` on Linux and `~/GitboxApp.exe` on Windows. The paths differ because `scp` and Git Bash disagree on where `/tmp` is.
4. Copies `test-gitbox.json` to `~/test-gitbox.json` when it exists.

Per-host logs go to `/tmp/gitbox-ship-<platform>.log`. After shipping to a Mac, `ship.sh` prints the one-time steps that let an app staged in `/tmp` reach servers on the local network; [credentials.md](credentials.md#macos-local-network-permission) explains why.

## Smoke test

```bash
./scripts/smoke.sh all
./scripts/smoke.sh remote-mac
```

`all` runs `GitboxApp --version` on the local build and on every staged copy. It prints `GitboxApp <version> (<sha>)` without opening a window, so it works over plain SSH, and exits non-zero on any failure. `remote-mac` runs the remote mode smoke against `SSH_REMOTE_MAC_HOST`, a disposable account set up as [Testing › Remote mode tests](testing.md#remote-mode-tests) describes; `all` includes it when that variable is set.

## Interactive testing

```bash
./scripts/test-commands.sh     # GitboxApp --test-mode on each platform
./scripts/run-commands.sh      # GitboxApp against the real config
```

The GUI needs each target's desktop session, so the scripts print the commands and I run each one in a terminal on that host. Test mode runs against `test-gitbox.json` in a throwaway directory and never touches the real config or clones. The app finds the fixture by walking up from its working directory, so the remote commands start with `cd ~`; the script warns when a remote has no `~/test-gitbox.json`. On macOS, `run-commands.sh` launches the bundle with `open`.

## Production config sync

```bash
./scripts/send-my-production-config.sh mac-arm
```

It copies my `~/.config/gitbox/gitbox.json` to one remote and overwrites the remote's config, so it shows a diff and asks first. It takes a single target and refuses `all`.

## A Dev Drive on Windows

On my Windows workstation the clone, the caches and Go's temporary files live on a Dev Drive: a ReFS volume that Microsoft Defender scans in the background instead of on every file it opens. It makes the steps that write many files faster. It does not make a process start faster, and process starts are what the Go tests spend their time on.

I create the volume in the Windows settings, under System, Storage, Disks & volumes, Create Dev Drive. Then I check it from an elevated terminal:

```powershell
fsutil devdrv query D:
```

It says whether the volume is trusted and which filters are attached to it. A Dev Drive that is not trusted keeps the real-time scan, so the check matters.

These user environment variables move the work there. I set each one once, and only new terminals see it:

```powershell
New-Item -ItemType Directory -Force 'D:\dev\.cache\go-tmp', 'D:\dev\.wt'
[Environment]::SetEnvironmentVariable('GOCACHE', 'D:\dev\.cache\go-build', 'User')
[Environment]::SetEnvironmentVariable('GOMODCACHE', 'D:\dev\.cache\go-mod', 'User')
[Environment]::SetEnvironmentVariable('GOTMPDIR', 'D:\dev\.cache\go-tmp', 'User')
[Environment]::SetEnvironmentVariable('npm_config_cache', 'D:\dev\.cache\npm', 'User')
[Environment]::SetEnvironmentVariable('GITBOX_WT_ROOT', 'D:\dev\.wt', 'User')
```

- `GOCACHE` holds Go's build and test cache, and `GOMODCACHE` the modules and the toolchains Go downloads.
- `GOTMPDIR` holds the folder Go compiles and links in, and the test binaries it runs. `go test` also hands it to the tests as their temporary folder. The folder must exist, and the value needs backslashes: with forward slashes, the tests that compare paths with what Windows reports fail.
- `npm_config_cache` holds the npm cache.
- `GITBOX_WT_ROOT` puts the worktrees of `/work-issue` there instead of under the home folder ([Worktree workflow](worktree-workflow.md)).

I leave `TEMP` and `TMP` alone, because every other program reads them. I also keep the clone itself on the Dev Drive and set `CACHE_ROOT_WIN_INTEL` in `.env`, so the win lane of the gate works there too ([Local gate › Work folder on another disk](local-gate.md#work-folder-on-another-disk)). An SSH session into the workstation gets the same user variables, which matters when another machine starts the gate:

```bash
ssh user@windows-host 'go env GOCACHE GOMODCACHE GOTMPDIR'
```

It prints the three Dev Drive paths.

I measured one commit with the clone, the caches and the temporary files all on NTFS, then all on the Dev Drive, on Windows 11 with Defender's real-time protection on. Seconds:

| Step | NTFS | Dev Drive |
| --- | --- | --- |
| `npm ci` | 3.7 | 1.9 |
| Frontend build | 3.3 | 2.7 |
| `wails build`, empty Go cache | 16.0 | 14.3 |
| `wails build`, warm | 3.1 | 2.5 |
| `go test -short ./...`, empty Go cache | 200 | 192 |
| `go test -short ./...`, every result cached | 40.1 | 17.5 |
| `go test -short -count=1 ./cmd/gui/` | 123 to 129 | 115 to 127 |
| `go test -short -count=1 ./pkg/git/` | 153 to 154 | 139 to 147 |

The file-heavy steps take about half the time. The test runs barely change, because they start Git thousands of times and each process start costs 35 to 47 ms on that machine whatever the disk: `git --version` takes 35 ms and `cmd /c exit` 40 ms. Go's test cache is what saves that time, so the gate keeps each lane's paths fixed from run to run ([Local gate › Work slots](local-gate.md#work-slots)).

## Scripts

| Script | What it does |
| --- | --- |
| `ship.sh [short-name]` | Build the GUI on each remote and stage it |
| `smoke.sh [target]` | `GitboxApp --version` everywhere, or `remote-mac` |
| `gate.sh` | Verify `HEAD` on every lane ([Local gate](local-gate.md)) |
| `release-local.sh <tag>` | Build every release asset and create the draft ([Releasing](releasing.md)) |
| `gh-as-owner.sh <gh args>` | Run one `gh` command as the owner of `origin`, without switching `gh`'s active account |
| `remote-it.sh` | sshd integration tests of remote mode (Docker on Linux) |
| `remote-host-it.sh [alias]` | Remote mode tests against a real macOS host |
| `test-commands.sh [target]` | Print the test-mode launch commands |
| `run-commands.sh [target]` | Print the production launch commands |
| `setup-credentials.sh [target]` | Verify tokens and set up SSH keys per target |
| `send-my-production-config.sh <target>` | Copy my production config to one remote |
| `test-setup-credentials.sh [path]` | The per-machine step `setup-credentials.sh` runs |

Targets are `win-intel`, `win-arm`, `mac-arm`, `mac-intel`, `linux` or `all`; `win` and `mac` mean `win-intel` and `mac-arm`. `[target]` defaults to `all` and skips platforms with no host. `ship.sh` takes a host short name instead, the host part of `user@host` without its domain; `ship.sh -h` prints its help.

`scripts/_common.sh` detects the local OS and loads `.env`. Non-login SSH shells skip the profile, so the scripts add the Go, Wails and Homebrew paths on remotes, and on Windows put Scoop's app folders ahead of its shims, which fail over SSH.

## Troubleshooting

- **"Permission denied" on SSH:** my public key must be in the remote's `~/.ssh/authorized_keys`.
- **"error in libcrypto" then "Permission denied" from Git Bash on Windows:** the keys live in an agent (1Password, Bitwarden or the Windows ssh-agent service) and only `.pub` files exist on disk. Git Bash's MSYS `ssh` can't reach the Windows named-pipe agent. The scripts prefer `C:\Windows\System32\OpenSSH`; by hand I run `PATH="/c/Windows/System32/OpenSSH:$PATH" ssh host`.
- **"command not found: jq" on a remote:** `apt install jq` on Debian or Ubuntu, `brew install jq` on macOS.
- **"wails: command not found" during ship:** I install the pinned CLI on the remote with `go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0` and check that `$HOME/go/bin` exists. The per-host log shows the exact error.
- **Test mode can't find `test-gitbox.json`:** `./scripts/ship.sh` or `./scripts/setup-credentials.sh <target>` copies it to `~/test-gitbox.json`; I launch from `~`.
- **SSH timeout:** I add `ConnectTimeout 10` to that host's entry in `~/.ssh/config`.
