# Credential setup

Each Gitbox account needs credentials to do two things (and optionally a third):

- **Operations** — git operations like clone, fetch, and pull.
- **Discovery** — calling your provider's REST API to list your repositories, create new ones, and check their sync status.
- **Mirrors** (optional) — a portable PAT that remote servers use to push/pull on your behalf.

You choose one credential type per account. Depending on the type — and the provider — Gitbox may need one or two secrets to cover all three.

<p align="center">
  <img src="diagrams/credential-types.png" alt="Credential Types" width="850" />
</p>

## Which type should I use?

| Type      | Secrets                                                           | Operations | Discovery / API                      | Mirrors     | Best for                                       |
| --------- | ----------------------------------------------------------------- | ---------- | ------------------------------------ | ----------- | ---------------------------------------------- |
| **GCM**   | 1 (credential that GCM stores in the OS credential store)         | Yes        | Depends on provider — see note below | Needs a PAT | Desktop users (Windows, macOS, Linux with GUI) |
| **Token** | 1 (PAT in `~/.config/gitbox/credentials/`)                        | Yes        | Yes                                  | Same PAT    | All platforms, CI/CD, Gitea/Forgejo            |
| **SSH**   | 2 (SSH key in `~/.ssh/` + PAT in `~/.config/gitbox/credentials/`) | Yes        | Needs the companion PAT              | Same PAT    | Users who prefer SSH keys                      |

### When do I need a PAT alongside GCM?

It depends on the provider:

- **GitHub, GitLab:** GCM stores an **OAuth token** that doubles as a valid API bearer. GCM alone covers discovery and repo creation. You only need a PAT for push/pull mirrors, where the token has to leave your machine.
- **Gitea, Forgejo, Bitbucket (basic auth):** GCM prompts you for a **username and password** and stores whatever you paste. These providers may refuse passwords at their REST API and accept only PATs. Pick one of two recovery paths:
  1. **Paste a PAT into GCM's password prompt** during setup. GCM stores it, and git and the API both work with a single credential. This is the easiest path.
  2. **Keep your password in GCM** (it works for `git push`/`pull`) and store a **separate PAT** in the Gitbox credential file for API operations. The **Setup API token** button in the account's Current-status panel does this.

Gitbox's credential check tells you which situation you're in. If the account reads **Credential works**, you're done. If it reads **Works, with a warning** and the API token row of the Current-status panel says _API rejected the GCM credential (HTTP 401)_, the API refuses your GCM credential: use one of the two recovery paths above.

## PAT storage

I keep each Personal Access Token (PAT) in one file per account, `~/.config/gitbox/credentials/<accountKey>`. On macOS and Linux, Gitbox creates the directory with mode `0700` and files with mode `0600`. On Windows, access-control lists (ACLs) determine access; the Unix mode does not establish who can read a file. Deleting an account removes its file, so a new account with the same key never inherits the old token.

Saving a PAT or renaming an account writes **git-credential-store format** (`https://user:token@host`):

- **Token accounts** let git read this file through `credential.helper = store --file <path>`. Gitbox reads the same file for API calls.
- **SSH and GCM accounts** use the file only for Gitbox API calls (discovery, repo creation) and mirror operations. SSH still authenticates with the keys in `~/.ssh/`, and GCM keeps its own git credential in the OS credential store.

Gitbox still reads existing raw-token files (the PAT string, one line). It parses the file as a URL first and falls back to a raw token.

For an update, Gitbox prepares a temporary file in the same directory, flushes and closes it, then replaces the destination. It preserves the previous file if preparation fails and avoids rewriting identical content. A normal write can restore Unix file mode `0600`; the permission audit below never changes permissions.

When Gitbox needs a token, it looks in this order:

1. Account-specific environment variable (`GITBOX_TOKEN_<ACCOUNT_KEY>`, the account key uppercased with hyphens turned into underscores)
2. Generic `GIT_TOKEN` env var (CI fallback)
3. Credential file (`~/.config/gitbox/credentials/<accountKey>`)

### Credential file permissions

At startup, Gitbox audits the credential directory and its entries using metadata only: it does not read token contents. On macOS and Linux, it expects directory mode `0700` and file mode `0600`. On Windows, it inspects the directory and file ACLs and flags grants to identities other than the owner, SYSTEM or Administrators. It also reports permissions it cannot verify, symbolic links and unexpected entry types.

Open **Settings → System check → Run** to inspect the findings and their suggested actions. If the audit detects exposure, a warning appears above the dashboard. The warning opens the same report. A failed inspection appears as a finding rather than a successful check.

Review and change permissions with your operating system's tools, then click **Re-check** in System check to audit again. The audit never repairs permissions automatically.

## GCM (Git Credential Manager)

GCM handles everything through a single login. GCM stores one credential and uses it for git operations; whether it also works for the API depends on the provider (see [When do I need a PAT alongside GCM?](#when-do-i-need-a-pat-alongside-gcm)).

### Prerequisites

- **Windows:** already installed with Git for Windows.
- **macOS:** `brew install --cask git-credential-manager`
- **Linux:** see the [GCM install docs](https://github.com/git-ecosystem/git-credential-manager/blob/main/docs/install.md)

### How it works

1. Gitbox starts the GCM sign-in.
2. For GitHub and GitLab, GCM opens your browser for OAuth authentication.
3. For Gitea and Forgejo, GCM prompts for a username and password. To cover git and the API with one credential, paste a PAT into the password field.
4. GCM stores the credential in the OS credential store (Windows Credential Manager, macOS Keychain, or Secret Service on Linux).
5. Git operations use that credential, and Gitbox reads it through `git credential fill` for API calls.

GitboxApp always asks GCM for its own sign-in window, whatever your environment says. If the sign-in doesn't finish within 5 minutes, Gitbox stops waiting and names any `GCM_*` variables it found (see [Windows: GCM sign-in times out](#windows-gcm-sign-in-times-out)).

### Global gitconfig requirements

GCM needs two global entries in `~/.gitconfig`: a `credential.helper` that resolves to Git Credential Manager, and `credential.credentialStore = <keychain|wincredman|secretservice>`. Without them, `git credential fill` falls back to a terminal prompt, which fails in a GUI app with `fatal: could not read Password ... Device not configured`.

A helper resolves to GCM when it is `manager`, the legacy `manager-core`, or an absolute path to the `git-credential-manager` binary (the form `git-credential-manager configure` writes).

When at least one account uses GCM and these entries are missing or wrong, Gitbox shows an orange banner with a **Configure** button. It writes `credential.helper = manager` and the OS default `credential.credentialStore` to `~/.gitconfig`, and records the same defaults in `gitbox.json`. A helper chain that already resolves to GCM stays untouched. Browser sign-in during account setup runs the same fix first. Per-host overrides in `~/.gitconfig` (for example `[credential "https://github.com"]` pinning `gh auth git-credential`) still take precedence, so the fix is always safe.

### Browser detection

GCM opens a browser for OAuth sign-in (GitHub, GitLab). Whether a browser can open depends on your environment:

- **Windows:** always works — the system browser opens directly.
- **macOS:** always works, even via SSH — macOS's `open` command forwards to the desktop session.
- **Linux desktop:** works when a display server is available (X11 or Wayland).
- **Linux SSH / headless:** no browser available. GitboxApp itself needs a desktop session, so this only matters for a host you reach over SSH. GCM still prompts on the next `git clone` or `git fetch` from a terminal there. When browser sign-in isn't practical, switch the account to the Token credential type.

### Mirrors with GCM

GCM's OAuth tokens are machine-local, so remote servers can't use them for mirroring. If you need mirrors, store a separate PAT. When a mirror needs one, its row on the Mirrors tab shows a **Fix credentials** button that opens the API token setup for that account. When the GCM credential doesn't cover the API, the Current-status panel in the account's credential settings also offers **Setup API token**.

Gitbox stores this PAT in `~/.config/gitbox/credentials/`. The PAT handles mirror and API operations; GCM keeps handling git operations.

## Token (Personal Access Token)

A PAT is a password-like string you generate on your provider's website. One token handles both discovery and git operations.

### How to create a PAT

When you set up a Token credential, Gitbox shows the link to your provider's token page and the permissions to select:

1. Click the link Gitbox gives you (it opens your provider's token page).
2. Name the token something like `gitbox-<your-account>`.
3. Select the scopes for what you plan to do, as listed in [Token scopes by capability](#token-scopes-by-capability).
4. Copy the generated token.
5. Paste it into Gitbox.

After a successful token save, Gitbox clears the input before checking the credential. If saving fails, I keep the value in the form to correct it and retry. Closing the form also clears the value.

**Storage:** 1 secret → `~/.config/gitbox/credentials/<account>` (git-credential-store format, read by both Gitbox and git).

## SSH

SSH uses a key pair for git operations. Gitbox generates the key pair and configures everything for you.

SSH keys **cannot** call your provider's API, so discovery and repo creation need a separate PAT. This makes SSH a two-secret setup.

### Setup flow

1. Gitbox creates an ed25519 key pair in `~/.ssh/`.
2. It writes the `~/.ssh/config` entry, with the host alias `gitbox-<account-key>`.
3. It shows you the public key and a direct link to your provider's SSH key page.
4. You paste the public key there and click save.
5. Gitbox verifies the SSH connection.
6. You store a PAT for API access (discovery, repo creation, mirrors).

Deleting an account removes its key pair and its `Host` entry too, so a new account with the same key gets a new key.

### Connection reuse

On macOS and Linux, consecutive fetches and pulls to one SSH server reuse one authenticated connection. Gitbox starts the same `ssh` that git would start, with an OpenSSH control master (`ControlMaster=auto`) that stays for 60 seconds after its last command. The control sockets live in a private Gitbox folder, `$XDG_RUNTIME_DIR/gbx` or `/tmp/gbx-<uid>`, so a `git fetch` or `ssh` that I run from my terminal behaves as before. Gitbox never edits `~/.ssh/config` or the global git config for this.

- Each host alias gets its own connection, so two accounts on the same server never share one.
- The socket path must fit the system's limit of 103 bytes, so reuse applies to host aliases of up to about 30 characters; a clone with a longer alias fetches as before.
- A clone that sets `core.sshCommand` or `ssh.variant`, a clone with submodules, and an environment that sets `GIT_SSH_COMMAND`, `GIT_SSH` or `GIT_SSH_VARIANT` keep their SSH command unchanged.
- A socket left behind by a master that died is bypassed: `ssh` removes it and opens a new connection.
- Hooks that git runs during a fetch or pull inherit the reuse options in `GIT_SSH_COMMAND`, which is harmless.
- Windows keeps its plain `ssh`, because the OpenSSH that ships with it has no connection multiplexing.

### SSH companion PAT

The companion PAT covers:

- **Discovery** — listing repos from the provider API.
- **Repo creation** — creating new repos through the provider API.
- **Mirrors** — remote servers pushing/pulling on your behalf.

It needs the same scopes as a Token account's PAT: see [Token scopes by capability](#token-scopes-by-capability).

**Storage:** 2 secrets:

- **Operations** → SSH key pair in `~/.ssh/` (private key + public key + config entry).
- **API access** → PAT in `~/.config/gitbox/credentials/<account>` (git-credential-store format; existing raw-token files remain readable).

Without the PAT, the account works for git operations but can't discover repos, create repos, or set up mirrors.

## Token scopes by capability

This is the reference for every PAT Gitbox uses: Token accounts, SSH companion PATs, and the PAT a GCM account stores for mirrors or the API. The first column is the minimum every account needs. Each other column adds what one capability needs on top. Give each account only the scopes it needs.

| Provider        | Discovery + clone + fetch                | Owner pickers (orgs) | Create repo (**Create repo**) | Mirror                                  |
| --------------- | ---------------------------------------- | -------------------- | ----------------------------- | --------------------------------------- |
| GitHub          | `repo`                                   | `read:org`           | `repo`                        | `repo`                                  |
| GitLab          | `api`                                    | `api`                | `api`                         | `api`                                   |
| Gitea / Forgejo | `read:repository`, `read:user`           | `read:organization`  | `write:repository`            | `write:repository`                      |
| Bitbucket Cloud | Repositories: Read, Write, Account: Read | —                    | Repositories: Admin           | Not available through the Bitbucket API |

On a Gitea or Forgejo token page, these scopes appear as permission levels: **repository** Read and Write, **user** Read, and **organization** Read cover every column. On Bitbucket, Gitbox opens the app password page.

Gitbox suggests changing token scopes when the provider signals a missing permission. A rate limit means the server wants fewer requests, and an HTTP 403 without a scope signal means it denied access. For a missing scope, use the token page and permission list for the action above.

## Changing credentials

I use **Change credential…** to select the replacement. Gitbox prepares and verifies it with the provider before saving the new method, updates the existing clones, and then removes unused local artifacts from the old method. If I switch to SSH, I add the displayed public key at the provider and click **Retry** to verify it and complete the switch.

If preparation, verification or the account save fails, Gitbox keeps the previous method active. Both credentials can be usable from verification until cleanup. If Gitbox cannot update a clone or remove an old artifact, the dialog names the failed step. I resolve the problem and click **Retry**. I can reopen the account dialog after restarting Gitbox to resume a saved change. Any clone configured to use the old method keeps the credential it still needs.

Changing an account key in **Edit account** preserves the clone folders. Gitbox prepares copies of the account's managed credentials and changes the account key before updating clones and retiring the old copies. Custom SSH identities stay in place. If the rename stops partway through, I reopen **Edit account** and retry the pending rename.

Gitbox also repairs the identity, remote and credential settings of a clone before each fetch. If a Git include still overrides them, Gitbox warns and skips the fetch for that clone.

Gitbox trusts my global and system Git config. A global `core.hooksPath`, such as a personal folder of `commit-msg` and `pre-commit` hooks, works as usual. When a clone's own config sets `core.hooksPath` outside the clone, `core.fsmonitor` to a program, or a `url.*.insteadOf` rule that sends `origin` to another server, Gitbox pauses fetch and pull for that clone, changes nothing, and explains in the row where the setting lives and how to remove it.

## Fetch remotes

When Gitbox refreshes a clone, it fetches and prunes `origin`. To include every remote configured in a particular clone, I set `fetch_all_remotes` to `true` on that repo entry in `gitbox.json`. I check its remote destinations before enabling this option.

## Verifying credentials

You can verify credentials at any time:

- Each account's sidebar entry and card show its health in words next to a mark: green (working), orange (limited), or red (broken or offline). Broken accounts also head the Needs attention view, with their fix button.
- A GitHub or GitLab token that expires within 14 days turns the health words orange: "Token expires in N days". GitHub reads the expiry when it checks the authenticated user. On GitLab, reporting an expiry needs GitLab 15.5 or later and a personal access token. A Token account whose token the server rejects (HTTP 401, for example once it expires) shows as failing.
- Pick **Change credential…** from the account's ⋯ menu to open the Change Credential modal. Its Current-status panel shows the real status of the primary credential and of the API token, with the underlying error message (if any).
- Click **Re-check** in that panel to run the verification again.

In Advanced, I can also open [Why this account?](gui-guide.md#why-this-account) from a clone's details. It shows the helper chain after Git's last empty reset and the credential-file location for a matching token helper. The proof displays paths and credential-check timestamps from the clone's host and hides credential contents, arbitrary helper commands and URL credentials. Opening the panel reads local Git settings and uses the session's existing verification result. To check the credential again, I use **Fix credential** and **Re-check**.

## Missing tools on the host

Credential types rely on external binaries that may be missing on the current machine: GCM needs `git-credential-manager`, SSH needs `ssh`, `ssh-keygen` and `ssh-add`. Gitbox checks for them before it starts a setup:

- **Setup flows** — opening the add-account or change-credential modal runs a pre-flight check. If a required tool is missing, a yellow banner names it with the install command for your OS. The setup doesn't run automatically until you install it and click **Re-check**; you can still proceed manually.
- **System check** — open **Settings → System check → Run** for a full inventory at any time: every tool Gitbox may call (`git`, `git-credential-manager`, `ssh`, `ssh-keygen`, `ssh-add`, and `wsl` on Windows), where it's installed, its version, and whether your current config needs it. The same report also audits [credential file permissions](#credential-file-permissions).

Typical fix on each OS:

- macOS: `brew install --cask git-credential-manager` (`ssh` and `ssh-keygen` are preinstalled).
- Linux: install your distro's GCM package (see the [GCM install docs](https://github.com/git-ecosystem/git-credential-manager/blob/main/docs/install.md)); `sudo apt install openssh-client` for SSH.
- Windows: GCM comes with Git for Windows and doesn't need to be on `PATH`: Gitbox asks `git credential-manager --version` first, then checks the Git for Windows and standalone GCM install folders. The OpenSSH client is a built-in optional feature.

## Remote hosts

In a [remote window](remote-mode.md), the credentials live on the host, because the host clones, fetches and calls the provider. The token and SSH work there; GCM does not:

- **Token**: works. You paste the token in the remote window. It travels to the host once, inside the SSH connection, and the host stores it as on a desktop: `~/.config/gitbox/credentials/<accountKey>`, mode `0600` in a `0700` folder. It never comes back to the window, and no log, error or command line on either computer holds it. Right after the store, the window shows what the [permission audit](#credential-file-permissions) found on the host, never the file's contents.
- **GCM**: not offered. GCM signs in with a browser or a window on the computer that runs it, which on a host nobody sees, and it keeps the credential in a store an SSH session cannot use reliably. The host refuses it with `gcm_unsupported_remote` without trying, because whether GCM works there depends on the state of its keyring:
  - Linux: the Secret Service keyring (`secretservice`) needs an unlocked desktop session, which a headless server does not have.
  - macOS: the login keychain stays locked in an SSH session.
  - Windows: Windows Credential Manager (`wincredman`) does not work reliably over SSH.
- **SSH**: works. The host makes the key pair in its own `~/.ssh/`, next to its `Host gitbox-<accountKey>` entry, and keeps the private key: only the public key comes back to the window. **Copy to clipboard** puts it in this computer's clipboard, and the provider link opens in this computer's browser. Once I add the key on the provider, **Verify connection** tests it from the host. **Regenerate SSH key** replaces the key on the host, and I add the new one on the provider.

Linux hosts and Macs with Apple silicon are supported. On a Mac, the token file lives in the same place with the same modes, and the locked keychain is the reason GCM is refused. On a Windows host the token file will get an ACL that only my user can read, which comes with Windows host support.

### SSH agent forwarding and account keys

When my SSH connection to the host forwards this computer's agent (`ssh -A`, or `ForwardAgent yes` in my `~/.ssh/config`), git on the host can reach this computer's keys too. The SSH key setup and the **Change credential** status of an SSH account in a remote window say which key git uses there:

- The `Host` entry Gitbox writes says `IdentitiesOnly yes`, so ssh on the host offers only the account's key through the `gitbox-<accountKey>` alias, even when the agent holds others. The window says that this computer's keys reach the host and that git still uses the account's key.
- If someone edited the entry and removed `IdentitiesOnly yes`, ssh may offer a forwarded key first, and git reaches the provider as whoever owns that key. The window warns, and in Advanced mode it names the line to add back.
- If this computer's agent holds the account's key itself, git signs in as the account either way.

Gitbox compares SHA-256 fingerprints only: those `ssh-add -l` lists on the host and the one of the account's `.pub` file. No key material crosses the connection, and the agent's key comments stay on the host.

### Switching a GCM account to a token

An account that the host's `gitbox.json` already sets to GCM shows **Not supported on remote hosts** in the Change Credential modal, with the reason for the host's system and a **Switch to token** button. The button opens the token steps. Paste the token and click **Store token** to verify it and change the account. A new account on a remote host starts with a token, and onboarding connects with one.

## Troubleshooting

### Reading the GUI Current-status panel

Pick **Change credential…** from any account's ⋯ menu. The Current-status panel inside the Change Credential modal shows:

- **Primary (GCM/SSH/TOKEN):** the status of the primary credential (OK / Warning / Offline / Error / Not configured) and, below the row, the underlying error. That error text is the first place to look: it identifies the host and reports the HTTP status or a safe description of the connection failure.
- **API token (PAT):** the status of the companion PAT (GCM and SSH only). When GCM already covers the API, the row reads _Not created_ and its detail starts with _API via GCM_. When no PAT covers the API, a **Setup API token** button appears next to the row; when a stored PAT fails, a **Replace API token** button appears instead.
- A **Re-check** button re-runs the verification without leaving the modal.
- A blue hint appears under the panel when the error looks like the OS blocking network access, with a link to the matching section below.

Copy that error text as-is when you file a bug report.

### "Repository not found" on clone

**Symptom.** A clone fails with `Repository not found`.

**Cause.** The `org/repo` name is wrong, or the account has no access to that repo.

**Fix.**

- Check that the `org/repo` name matches the actual repo.
- Check your credentials from a shell: `git ls-remote <url>`.
- For repos in another organization, make sure your account has access.

### HTTP 401 from Forgejo or Gitea

**Symptom.** A GCM account reads **Works, with a warning**, and the API token row says _API rejected the GCM credential (HTTP 401)_.

**Cause.** Either the GCM credential is wrong, or your Forgejo or Gitea server refuses passwords at its REST API. A real account password works for `git push` / `pull` but not for `/api/v1/*`.

**Fix.** One of:

- Delete the current GCM credential and redo the credential setup, pasting a **PAT** into GCM's password prompt. GCM stores it the same way, and it works for the API too.
- Keep GCM as it is and click **Setup API token** in the Current-status panel to store a companion PAT in the Gitbox credential file. The API uses the PAT; git operations keep using GCM.

### GCM opens the wrong browser account

**Symptom.** GCM setup signs in with a different account than the one configured in Gitbox.

**Cause.** The browser already holds a session for another login, and GCM reuses it.

**Fix.** Clear the stored credentials for that host, sign out of the other account in the browser, and redo the credential setup:

- **Windows:** Control Panel > Credential Manager > remove `git:https://github.com` entries
- **macOS:** Keychain Access > search `github.com` > delete
- **Linux:** `secret-tool clear protocol https host github.com`

### SSH verification fails

**Symptom.** The credential check fails for an SSH account.

**Cause.** The public key isn't registered at the provider, `~/.ssh/config` points at the wrong key, or `ssh-agent` isn't running.

**Fix.** Test the connection from a shell with the account's host alias (`ssh.host` in the account, `gitbox-<account-key>` by default) and read the verbose output:

```bash
ssh -T git@gitbox-<account-key> -v
```

Check that the public key is registered at the provider, that the `IdentityFile` in `~/.ssh/config` points at the right key, and that `ssh-agent` is running.

### DNS errors

**Symptom.** The detail line contains `no such host`, `server misbehaving`, or `i/o timeout` during DNS lookup.

**Cause.** This machine can't resolve the hostname in the account URL: a typo in the URL, a VPN or split-horizon DNS that isn't up, or a private DNS resolver that isn't configured.

**Fix.** Try `dig +short <host>` or `nslookup <host>` from a shell. Fix your DNS, then re-check in Gitbox.

### TLS / certificate errors

**Symptom.** The detail line contains `x509:`, `certificate signed by unknown authority`, or `tls: failed to verify certificate`.

**Cause.** The server presents a certificate that the system can't validate: usually a self-signed certificate, one signed by an internal CA that isn't in the system trust store, or a hostname mismatch.

**Fix.** Add the internal CA certificate to your OS trust store (macOS Keychain, Windows certificate store, or Linux `/usr/local/share/ca-certificates/` + `update-ca-certificates`). Gitbox uses the system trust store and has no per-app bypass.

### "Connection refused" (any OS)

**Symptom.** The detail line contains `connect: connection refused`.

**Cause.** The server is reachable, but nothing listens on the target port: the service is down, or the host or port is wrong.

**Fix.** Check the server URL in the account settings (click the account name on its card), then check the service on the server side.

### macOS: local network permission

**Symptom.** An account whose server is on your LAN (`192.168.x.x`, `10.x.x.x`, or a `.local` hostname) shows _Offline_, and the detail line contains `connect: no route to host`. `curl` or `git` from Terminal reach the same server.

**Cause.** macOS gates connections to the local network behind the **Local Network** privacy permission, per app. GitboxApp hasn't been approved yet, was denied (common for ad-hoc builds), or was moved or renamed, so macOS no longer recognizes it. Short refusals right after launch are normal: Gitbox retries offline credential checks, and fetches refused within milliseconds, for up to 10 seconds before it marks the account offline.

**Fix.** Quit GitboxApp (⌘Q), then as the user who runs it:

```bash
xattr -dr com.apple.quarantine /Applications/GitboxApp.app
codesign --force --deep --sign - /Applications/GitboxApp.app   # ad-hoc signature
tccutil reset LocalNetwork                                     # forget existing decisions
open /Applications/GitboxApp.app
```

The ad-hoc signature needs no Apple Developer account; it gives macOS a stable identity to remember the permission by. On the first LAN connection, macOS asks _"GitboxApp would like to find and connect to devices on your local network"_. Click **Allow**.

**If `tccutil` fails.** It often prints `tccutil: Failed to reset LocalNetwork`. Run it as your normal user, not with `sudo`, from a terminal that has **Full Disk Access**. macOS may still ask for permission on the next LAN connection anyway. If it doesn't, open _System Settings → Privacy & Security → Local Network_ and turn GitboxApp on. If GitboxApp isn't listed, relaunch it and click **Re-check** on a LAN account so macOS adds it.

### Windows: firewall

**Symptom.** An account on your LAN shows _Offline_, and the detail line contains `A connection attempt failed` or `No route to host`.

**Cause.** Windows Defender Firewall, or a third-party endpoint product, blocks outbound connections from `GitboxApp.exe` to the LAN. The rule is per executable, so a browser or `git.exe` getting through says nothing about GitboxApp.

**Fix.**

1. Open _Windows Security → Firewall & network protection → Allow an app through firewall_.
2. Click _Change settings_ → _Allow another app_ → browse to the installed `GitboxApp.exe`.
3. Check the **Private** and **Public** columns for the network you use.
4. If corporate endpoint software is in place, ask IT for a rule, giving them the executable path and the target server.

Re-check in the GUI once the rule is live.

### Linux: network troubleshooting

**Symptom.** An account on your LAN or a private IP shows _Offline_, and the detail line contains `connect: no route to host`, `connect: network is unreachable`, or `connect: connection refused`.

**Cause.** Linux desktops usually have no OS-level network permission. Either the network is down (VPN off, wrong interface, wrong subnet) or a host firewall (`ufw`, `firewalld`, nftables) blocks the outbound connection.

**Fix.**

1. Try the same request from a shell: `curl -sSI https://<host>/`. If that also fails, the problem is the network, not the app.
2. Confirm the VPN is up (if needed) and the route exists: `ip route get <server-ip>`.
3. Inspect your firewall: `sudo ufw status verbose`, `sudo firewall-cmd --list-all`, or `sudo nft list ruleset`. Allow outbound TCP to the target server.
4. If the shell reaches the server but the GUI doesn't, a sandbox (Flatpak, Snap) may restrict the app. Launch it from a plain terminal to confirm.

### macOS: "Device not configured" during GCM setup

**Symptom.** Setting up a GCM credential returns `fatal: could not read Password ... Device not configured`.

**Cause.** `credential.helper` or `credential.credentialStore` is missing or wrong in `~/.gitconfig`, so git falls back to a terminal prompt, which a GUI app doesn't have (see [Global gitconfig requirements](#global-gitconfig-requirements)).

**Fix.** Click **Configure** on the credential helper banner, then redo the credential setup.

### Windows: GCM sign-in times out

**Symptom.** Setting up a GCM credential never shows the GCM window and stops after 5 minutes with a message that names `GCM_*` variables. Or the sign-in works, but GCM keeps the secret in clear text under `%USERPROFILE%\.gcm\store\`. Another Windows user on the same PC, with the same `~/.gitconfig`, doesn't have the problem.

**Cause.** Per-user `GCM_*` environment variables override `~/.gitconfig`. Setup scripts meant for SSH or headless use sometimes set them:

- `GCM_GUI_PROMPT=false` makes GCM ask on a terminal, which GitboxApp doesn't have.
- `GCM_INTERACTIVE=never` makes the sign-in fail instead of prompting.
- `GCM_CREDENTIAL_STORE=plaintext` (or `dpapi`, `cache`) wins over `credential.credentialStore = wincredman`, so GCM keeps secrets outside Windows Credential Manager.
- `GCM_GITHUB_AUTHMODES=device` forces the GitHub device-code flow, whose code shows only on a terminal.

Gitbox forces GCM's window during sign-in, but the variables still change where and how GCM stores the credential. Remove them.

**Check.** As the affected user, in PowerShell:

```powershell
[Environment]::GetEnvironmentVariables('User').Keys | Where-Object { $_ -like 'GCM_*' }
[Environment]::GetEnvironmentVariables('Machine').Keys | Where-Object { $_ -like 'GCM_*' }
```

**Fix as the affected user.** Delete the user-level variables, then sign out and back in, because Explorer reads the environment only at sign-in:

```powershell
'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES' |
  ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null, 'User') }
```

A `Machine` hit needs an elevated PowerShell with `'Machine'` in place of `'User'`, and affects every user on the PC.

**Fix from an administrator account.** While the affected user is signed out, load their registry hive, delete the values and unload it. Run elevated, replace `<user>`, and keep the user signed out until `reg unload` succeeds, or Windows gives them a temporary profile:

```powershell
reg load 'HKU\gbx_tmp' 'C:\Users\<user>\NTUSER.DAT'
foreach ($n in 'GCM_GUI_PROMPT','GCM_INTERACTIVE','GCM_CREDENTIAL_STORE','GCM_GITHUB_AUTHMODES') {
  Remove-ItemProperty -Path 'Registry::HKEY_USERS\gbx_tmp\Environment' -Name $n -ErrorAction SilentlyContinue
}
[GC]::Collect(); reg unload 'HKU\gbx_tmp'
```

**Afterwards.** Sign in as the user, redo the GCM setup in GitboxApp and confirm the GCM window appears. Once the credential lives in Windows Credential Manager, delete `%USERPROFILE%\.gcm\store\`, which still holds the old secrets in clear text.

### Reporting an unusual error

Gitbox shows the underlying error verbatim, without translating or summarizing it. Copy the exact string into an issue at [github.com/LuisPalacios/gitbox/issues](https://github.com/LuisPalacios/gitbox/issues) along with:

- The OS and version (e.g. "macOS 14.5 Sonoma").
- The credential type in use (GCM / SSH / Token) and the provider (GitHub / Forgejo / ...).
- The error text from the Current-status panel in the account's credential settings.
- Whether the same request works from `curl` in a shell on the same machine.
