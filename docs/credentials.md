# Credentials

> For anyone adding or fixing an account: which credential type to pick, where each secret lives, and how to fix a failing credential check.

Each account's credential covers git operations (clone, fetch, pull) and discovery, the provider API calls that list and create repositories. Some types need two secrets for that.

<p align="center">
  <img src="diagrams/credential-types.png" alt="GCM, Token and SSH side by side: where each secret lives, what git uses and what the provider API uses, the API token lookup order, and a remote-host lane where GCM is refused." width="850" />
</p>

## Which type to use

| Type | Secrets | Discovery | Best for |
| --- | --- | --- | --- |
| **GCM** | 1, in the OS credential store | GitHub, GitLab: yes. Gitea, Forgejo, Bitbucket: may need a companion PAT | Desktops with a graphical session |
| **Token** | 1, a PAT in `~/.config/gitbox/credentials/` | Yes | Every platform, headless and remote hosts |
| **SSH** | 2, a key pair in `~/.ssh/` and a companion PAT | Only with the PAT | People who prefer SSH keys |

On a [remote host](#remote-hosts), only Token and SSH work.

![Decision diagram from provider and place (desktop, headless Linux, remote host) to GCM, Token or SSH, marking when a companion PAT is needed.](diagrams/credential-choice.png)

## Where secrets live

Each PAT lives in its own file, `~/.config/gitbox/credentials/<accountKey>`, in plain text and git-credential-store format (`https://user:token@host`); older one-line token files still work. On macOS and Linux the folder has mode `0700` and each file `0600`. On Windows the access-control lists decide access.

- **Token**: git reads the file through `credential.helper = store --file <path>`, and Gitbox reads it for API calls.
- **GCM**: GCM keeps the git credential in Windows Credential Manager, the macOS Keychain or the Linux Secret Service. The file holds only an optional API PAT.
- **SSH**: the key pair lives in `~/.ssh/`; the file holds the companion PAT.

`gitbox.json` never holds a secret, and clone URLs and command lines never carry a token. A failed clone keeps what git left at the destination, reports its path and leaves `origin` alone. Deleting an account deletes its PAT file, key pair and `Host` entry.

### API token lookup order

A GCM account asks GCM first and falls back to this list when GCM has no usable token. Every other account goes straight to the list, and Gitbox uses the first token found:

1. `GITBOX_TOKEN_<ACCOUNT_KEY>`, the key upper-cased with hyphens as underscores (`GITBOX_TOKEN_GITHUB_ALEXDEV`).
2. `GIT_TOKEN`, a single-account fallback for CI.
3. The credential file.

### Credential file permissions

At startup, Gitbox audits the credential folder's metadata, never the tokens. It expects `0700` and `0600` on macOS and Linux; on Windows it flags grants to anyone but the owner, SYSTEM and Administrators. It also reports unverifiable permissions, symbolic links and unexpected entries. On exposure, the status bar shows **Review credential storage permissions**, whose **Review permissions** opens **Preferences → Tools → Diagnostics → System check**. Gitbox never repairs permissions: fix them with the OS tools, then click **Check again**.

## GCM (Git Credential Manager)

Install it on macOS with `brew install --cask git-credential-manager`, on Linux from the [GCM install guide](https://github.com/git-ecosystem/git-credential-manager/blob/main/docs/install.md). Git for Windows includes it.

For GitHub and GitLab, GCM signs in through the browser with OAuth. For Gitea, Forgejo and Bitbucket, it asks for a user name and password. It stores the result in the OS credential store; git uses it, and Gitbox reads it with `git credential fill` for API calls. GitboxApp always asks for GCM's own window. After 5 minutes without sign-in, it stops and names any `GCM_*` variable it found (see [Windows: GCM sign-in times out](#windows-gcm-sign-in-times-out)).

Browser sign-in works on Windows, on macOS (even over SSH) and on Linux with X11 or Wayland. On headless Linux, use a Token.

### Global gitconfig requirements

GCM needs two global entries in `~/.gitconfig`:

- `credential.helper` resolving to GCM: `manager`, the legacy `manager-core`, or a path to `git-credential-manager`, including the chain `git-credential-manager configure` writes.
- `credential.credentialStore`: `keychain` on macOS, `wincredman` on Windows, `secretservice` on Linux.

Without them, sign-in fails with `fatal: could not read Password ... Device not configured`. While any account uses GCM, a bad entry shows **Global Git Credential Manager settings need review** in the status bar. **Configure** writes `credential.helper = manager` and the OS store. It replaces a helper chain that misses GCM and keeps one that leads to it. It records the defaults in `global.credential_gcm`. Browser sign-in runs the same fix first, and ✕ dismisses the warning. Per-host `[credential "https://…"]` sections keep precedence.

### When GCM needs a companion PAT

GitHub and GitLab OAuth tokens also work for the API. Gitea, Forgejo and Bitbucket may refuse a password at the API. Then the account reads **Works, with a warning** and its API token row says _API rejected the GCM credential (HTTP 401)_. There are two fixes. Redo the setup and paste a PAT into GCM's password prompt, so one credential covers both. Or keep the password and click **Setup API token** in **Current status** to add a PAT for the API only.

## Token (Personal Access Token)

### How to create a PAT

Gitbox shows a link to the provider's token page and the scopes to select.

1. Click the link and sign in.
2. Name the token, for example `gitbox-github-alexdev`.
3. Select the scopes from [Token scopes by capability](#token-scopes-by-capability).
4. Copy the token, paste it into Gitbox and save.

A successful save clears the field before the check; a failed one keeps the value to correct. Closing the form clears it.

## Token scopes by capability

These apply to every PAT: a Token account's, an SSH companion's and a GCM API PAT. The first column is the minimum; each other column adds one capability.

| Provider | Discovery, clone and fetch | Owner pickers (organizations) | **Create repo** | **Publish** (push) |
| --- | --- | --- | --- | --- |
| GitHub | `repo` | `read:org` | `repo` | `repo`, plus `workflow` for changes under `.github/workflows` |
| GitLab | `api` | `api` | `api` | `write_repository` |
| Gitea / Forgejo | `read:repository`, `read:user` | `read:organization` | `write:repository` | `write:repository` |
| Bitbucket Cloud | `read:repository:bitbucket`, `read:user:bitbucket` | `read:workspace:bitbucket` | `admin:repository:bitbucket` | `write:repository:bitbucket` |

The **Publish** column applies where Git pushes over HTTPS with the token: Token accounts and GCM. An SSH account publishes with its key, which needs write access to the repository on the provider. A push the server refuses for lack of access shows **This account cannot publish here** with **Fix credential**.

On Gitea and Forgejo, **repository** Read and Write, **user** Read and **organization** Read cover every column. Bitbucket Cloud no longer accepts app passwords. For Bitbucket, the link opens the Atlassian API token page. Select **Create API token with scopes** and choose **Bitbucket** as the app. Then set an expiry date and select the scopes. Add `write:repository:bitbucket` so Git can also push with the token. Gitbox sends the token to the API as a Bearer token, and Git over HTTPS pairs it with the user `x-bitbucket-api-token-auth`, as Atlassian documents. The account's user name must be the workspace that holds the repositories, as in `bitbucket.org/<workspace>/<repo>`: discovery lists that workspace. The account forms label that field **Bitbucket workspace**, because it can differ from the Bitbucket user name. Gitbox suggests new scopes only when the provider signals a missing permission. A rate limit or a plain HTTP 403 means something else.

## SSH

### SSH setup

1. Gitbox creates an ed25519 key pair in `~/.ssh/` and a `Host gitbox-<accountKey>` entry with `IdentitiesOnly yes`.
2. It shows the public key and the provider's SSH key page. Add the key there.
3. Gitbox verifies the connection.
4. Store a companion PAT with the [usual scopes](#token-scopes-by-capability). Without it, the account cannot discover or create repositories.

### Connection reuse

On macOS and Linux, back-to-back fetches to one SSH alias share one connection for 60 seconds, with its socket in a private folder (`$XDG_RUNTIME_DIR/gbx` or `/tmp/gbx-<uid>`). Gitbox never edits `~/.ssh/config` for it. Clones with `core.sshCommand`, `ssh.variant`, submodules or several aliases, and `GIT_SSH*` variables, keep their own command. Windows OpenSSH cannot reuse connections.

## Changing credentials

Choose **Change credential…** in the account's ⋯ menu and pick the new type. Gitbox verifies the replacement with the provider, saves the account, updates every clone, then removes the old credential's leftovers. For SSH, add the shown key at the provider and click **Retry**.

If verification or the save fails, the old method stays. If a later step fails, the dialog names it; fix it and click **Retry**, even after a restart.

| Old type | PAT file | GCM cached credential | SSH key pair and `Host` entry |
| --- | --- | --- | --- |
| Token | Deleted | Not used | Not used |
| GCM | Deleted if present | Deleted (`git credential reject`) | Not used |
| SSH | Deleted if present | Not used | Deleted |

The red **Delete current {type} credential** button runs the same cleanup with no replacement; the account then reads **No credential set up**.

A new account key in **Edit account…** renames the account folder, with its clones, and moves the credentials Gitbox manages. Custom SSH identities stay in place. If the rename stops, retry it there. Before each fetch, Gitbox repairs each clone's identity, remote and credential settings. When a Git include overrides them, it warns and skips that clone.

## Fetch remotes

A refresh fetches and prunes `origin` only. To fetch every remote of a clone, set `fetch_all_remotes` to `true` on its repo in `gitbox.json`, after checking where those remotes point.

## Verifying credentials

Each account shows its health in words: **Credential works** (green), **Works, with a warning** (orange), **Credential failed** or **Offline · can't reach the server** (red). Broken accounts head **Needs attention** with a fix button. A GitHub or GitLab token expiring within 14 days shows **Token expires in {n} days** in orange; GitLab reports expiry from 15.5, for personal access tokens. A rejected token makes the account fail. **Re-check** in the **Current status** panel checks again. A clone's [Git configuration](gui-guide.md) panel shows its helper chain and credential file, never contents.

## Missing tools

GCM needs `git-credential-manager`; SSH needs `ssh`, `ssh-keygen` and `ssh-add`. The add-account and change-credential dialogs check first. A yellow banner names a missing tool with its install command: install it and click **Re-check**. [System check](customizing.md) lists every tool.

- **macOS**: `brew install --cask git-credential-manager`; SSH comes with the system.
- **Linux**: the distribution's GCM package and `openssh-client`.
- **Windows**: Gitbox finds GCM from Git for Windows off `PATH`, through `git credential-manager --version` and its install folders. OpenSSH is a built-in optional feature.

## Remote hosts

In a [remote session](remote-mode.md), credentials live on the host, which clones, fetches and calls the provider.

- **Token** works. It travels to the host once, inside SSH, into `~/.config/gitbox/credentials/<accountKey>` (`0600` in a `0700` folder). It never comes back, and no log, error or command line holds it. The window then shows the host's [permission audit](#credential-file-permissions).
- **GCM** is refused with `gcm_unsupported_remote`. Its sign-in window would show on nobody's screen. Linux needs an unlocked Secret Service keyring, and the macOS keychain stays locked over SSH.
- **SSH** works. The host keeps the key pair and its `Host` entry. **Copy to clipboard** copies the public key on this computer, and the provider link opens here. **Verify connection** tests from the host, and **Regenerate SSH key** replaces the key there.

Linux hosts and Macs with Apple silicon work. Windows hosts are not supported.

### SSH agent forwarding and account keys

With agent forwarding (`ssh -A`, `ForwardAgent yes`), git on the host can reach this computer's keys. The `IdentitiesOnly yes` line Gitbox writes keeps git on the account's key, and the window says so. Without it, ssh may offer a forwarded key first and reach the provider as its owner: the window warns and names the line. If the agent holds the account's key, either copy works. Only SHA-256 fingerprints cross the connection.

### Switching a GCM account to a token

An account set to GCM on a host shows **Not supported on remote hosts** with the reason and **Switch to token**. Paste a token and click **Store token**. New accounts on a host start with a token.

## Troubleshooting

### Reading the Current status panel

**Change credential…** shows it:

- **Primary ({type}):** **OK**, **Warning**, **Offline**, **Error** or **Not configured**, with the underlying error below. Start there: it names the host and the HTTP status or failure.
- **API token (PAT):** for GCM and SSH. **Not created** with _API via GCM_ means GCM covers the API. **Setup API token** adds a PAT; **Replace API token** replaces a failing one.
- **Re-check** runs the check again.
- A blue hint links to the OS section below when the OS seems to block the network.

![The Change credential dialog for a token account, annotated: the Primary row with its Error status, the underlying error, Re-check, the Type picker, Setup and Delete current TOKEN credential](../assets/annotated-credential.png)

### "Repository not found"

The `owner/repo` name is wrong or the account lacks access. Check the name and run `git ls-remote <url>`.

### "API rejected the GCM credential (HTTP 401)"

See [When GCM needs a companion PAT](#when-gcm-needs-a-companion-pat).

### GCM signs in as the wrong account

The browser reuses another login. Remove the stored credential, sign out in the browser and redo the setup:

- **Windows**: Credential Manager, remove `git:https://github.com` entries.
- **macOS**: Keychain Access, delete the `github.com` entries.
- **Linux**: `secret-tool clear protocol https host github.com`.

### SSH verification fails

The key is not at the provider, `~/.ssh/config` names the wrong key, or `ssh-agent` is not running. Test with the account's alias (`ssh.host`, `gitbox-<accountKey>` by default):

```bash
ssh -T git@gitbox-github-alexdev -v
```

### "no such host" or "server misbehaving"

The name does not resolve (typo, VPN down, private DNS missing). Test with `dig +short <host>`, fix DNS, click **Re-check**.

### "x509: certificate signed by unknown authority"

Add the internal CA to the OS trust store: Keychain, the Windows certificate store, or `/usr/local/share/ca-certificates/` plus `update-ca-certificates`. Gitbox has no per-app bypass.

### "connection refused"

Nothing listens on that port. Check the URL in **Edit account…**, then the service.

### macOS: local network permission

**Symptom.** A LAN account (`192.168.x.x`, `10.x.x.x`, `.local`) shows **Offline** with `connect: no route to host`, while Terminal reaches the server.

**Cause.** macOS asks each app for **Local Network** access. GitboxApp was not approved, was denied (common for unsigned builds), or was moved. Gitbox retries for 10 seconds before marking an account offline.

**Fix.** Quit GitboxApp (⌘Q), then as its user:

```bash
xattr -dr com.apple.quarantine /Applications/GitboxApp.app
codesign --force --deep --sign - /Applications/GitboxApp.app   # ad-hoc signature
tccutil reset LocalNetwork
open /Applications/GitboxApp.app
```

Click **Allow** when macOS asks. If `tccutil` fails, run it without `sudo` from a terminal with Full Disk Access. Otherwise turn GitboxApp on in **System Settings → Privacy & Security → Local Network**; if it is missing, relaunch and click **Re-check** on a LAN account.

### Windows: firewall

**Symptom.** A LAN account shows **Offline** with `A connection attempt failed` or `No route to host`.

**Cause.** The firewall blocks `GitboxApp.exe`; rules are per program.

**Fix.** Open **Windows Security → Firewall & network protection → Allow an app through firewall**, click **Change settings** and **Allow another app**, pick `GitboxApp.exe`, and tick **Private** and **Public**. With corporate endpoint software, ask IT for a rule. Then click **Re-check**.

### Linux: network troubleshooting

**Symptom.** A LAN account shows **Offline** with `no route to host`, `network is unreachable` or `connection refused`.

**Cause.** Linux has no per-app permission: the network or a host firewall blocks it.

**Fix.**

1. Run `curl -sSI https://<host>/`. If it fails, fix the network.
2. Check the VPN and `ip route get <server-ip>`.
3. Check `sudo ufw status verbose`, `sudo firewall-cmd --list-all` or `sudo nft list ruleset`.
4. If only the app fails, a Flatpak or Snap sandbox may block it.

### "Device not configured" during GCM setup

Click **Configure** on the status bar warning from [Global gitconfig requirements](#global-gitconfig-requirements), then redo the setup.

### Windows: GCM sign-in times out

**Symptom.** No GCM window and a stop after 5 minutes naming `GCM_*` variables, or secrets in clear text under `%USERPROFILE%\.gcm\store\`.

**Cause.** User `GCM_*` variables override `~/.gitconfig`: `GCM_GUI_PROMPT=false`, `GCM_INTERACTIVE=never`, `GCM_CREDENTIAL_STORE=plaintext` (or `dpapi`, `cache`) and `GCM_GITHUB_AUTHMODES=device`.

**Fix.** List them, as the user, in PowerShell:

```powershell
[Environment]::GetEnvironmentVariables('User').Keys | Where-Object { $_ -like 'GCM_*' }
[Environment]::GetEnvironmentVariables('Machine').Keys | Where-Object { $_ -like 'GCM_*' }
```

Delete them, then sign out and in. A `Machine` hit needs an elevated shell with `'Machine'`:

```powershell
'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES' |
  ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null, 'User') }
```

An administrator can fix a signed-out user's hive; keep them signed out until `reg unload` succeeds:

```powershell
reg load 'HKU\gbx_tmp' 'C:\Users\<user>\NTUSER.DAT'
foreach ($n in 'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES') {
  Remove-ItemProperty -Path 'Registry::HKEY_USERS\gbx_tmp\Environment' -Name $n -ErrorAction SilentlyContinue
}
[GC]::Collect(); reg unload 'HKU\gbx_tmp'
```

Redo the GCM setup, then delete `%USERPROFILE%\.gcm\store\`, which still holds old secrets in clear text.

### Reporting an unusual error

Open an issue at [github.com/LuisPalacios/gitbox/issues](https://github.com/LuisPalacios/gitbox/issues) with the **Current status** error, OS version, credential type, provider and whether `curl` works. Attach **Export diagnostics…** from **System check** (see [customizing.md](customizing.md)).
