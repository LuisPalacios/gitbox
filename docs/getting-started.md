# Getting started

> For new users: how to go from the first launch of Gitbox to a first clone, and how to read the main window afterwards.

The first launch opens a three-step guided setup: choose a projects folder, connect an account, and get a first project. This page walks through it, then covers adding more accounts, choosing a credential type and pulling more projects.

Install Gitbox first, as the [README](../readme.md#install) explains. Browser sign-in needs Git Credential Manager (GCM); a token or an SSH key works without it.

## Step 1: choose the projects folder

![The Welcome to gitbox screen at Step 1 of 3, asking for the projects folder, with a folder field, a Browse button, a preview of the folder layout and the Guided setup button](../assets/screenshot-onboarding.png)

The **Welcome to gitbox** screen asks where the projects live. Type a folder or pick one with **Browse**, such as `~/00.git` or `C:\repos`. This folder is the first clone root: Gitbox puts every downloaded project inside it.

Below the field, a preview shows the full path, the layout `account folder / organization / project`, and how many existing projects it found there. Existing clones never move. The folder must be writable.

Choose **Guided setup** to connect an account and get a first project, or **Skip and open gitbox** to go straight to the main window. Both save the folder. More clone roots can be added later in [Preferences](customizing.md).

## Step 2: connect an account

The second step asks where the projects are stored and who the account belongs to:

1. Pick a tile: **GitHub**, **GitLab**, **Bitbucket**, or the **Forgejo** and **Gitea** tile. For the last one, choose which of the two and type the **Server address**.
2. Type the username on that service, then the name and **Email**. For Bitbucket, the field asks for the workspace instead: the `<workspace>` in `bitbucket.org/<workspace>/<repo>`, which can differ from the Bitbucket user name. Gitbox prefills both from the global Git identity when one exists, and shows them as the author of the commits made under this account.
3. Check the **Account folder name** that Gitbox suggests, such as `github-alexdev`. Choose **Edit folder name** to change it, using letters, numbers and hyphens.

### Sign in with the browser or a token

**Sign in with the browser** opens the provider's login page through GCM. Log in there; Gitbox waits and goes on to step 3 once the sign-in works.

To use a personal access token instead, choose **Use a token instead**, then **Continue with a token**. Gitbox shows a **Create a token** link that opens the provider's token page and lists the permissions the token needs. Create it, paste it into **Token**, and choose **Connect**.

When GCM is missing, the step says so, shows the install command for this system and offers **Check again** after installing it. **Use a token instead** works without GCM.

When the sign-in fails, Gitbox explains why and offers **Try again**, **Use a token instead**, or **Change details** to go back to the form.

On a remote host the setup asks for a token, because browser sign-in cannot keep passwords there. See [Remote mode](remote-mode.md).

## Step 3: choose the first project

The last step confirms the provider, server and username that connected, then offers two routes:

- **Download a project** lists the repositories the account can see on the provider.
- **Use an existing project** lists clones already under the clone root that belong to this account. The step starts here when the root holds such clones.

Pick one project. A filter appears when the list is long. **Project folder** shows where the project goes or where it already is. Choose **Download** or **Use** followed by the project name, and wait for the project to be ready. **Done** opens the main window.

When the download fails, the step names the cause and offers its fix: a failed Git sign-in reads **Sign-in needed** and offers **Fix credential**, which goes back to the credential.

**Skip for now** in steps 2 and 3 leaves the setup and opens the main window. Quitting after step 1 has the same effect: the next launch opens the main window. While no account exists, the **Needs attention** view offers **Add account**.

On later launches, Gitbox shows the clones from the last run straight away and marks with a spinner each clone it is still checking.

## Add more accounts

Choose **Add account** under **More** in the sidebar. The form asks for:

- **Account key**: a short name using letters, numbers and hyphens only, such as `github-alexdev`. It also becomes the account's folder name on disk.
- **Provider**: GitHub, GitLab, Gitea, Forgejo or Bitbucket.
- **URL**: the server address, such as `https://github.com`.
- **Git username**: the login name on the provider, used for Git and API operations. For Bitbucket, the field reads **Bitbucket workspace** and takes the workspace whose repositories Gitbox lists.
- **Git commit author identity**: the **Name** and **Email** used only as the author of commits made under this account, never for authentication.
- **Credential type**: **GCM**, **SSH** or **Token**.

**Add account** creates the account and opens **Credential setup**:

- **GCM**: **Authenticate with GCM** opens the browser for the sign-in.
- **Token**: open the link, create a token with the listed **Required scopes**, paste it and choose **Store token**.
- **SSH**: **Generate SSH key** creates a key pair. Choose **Copy to clipboard**, add the public key in the provider's settings through the link shown, then choose **Verify connection**.

When the credential works, choose **Done**. The account's sidebar entry and card read **Credential works** next to a green mark.

## Choose a credential type

![A decision diagram: GCM for desktop sign-in with GitHub or GitLab, a token for remote hosts, Gitea, Forgejo and headless use, and SSH for SSH keys plus a companion API token](diagrams/credential-choice.png)

Each account has one credential type:

- **GCM** signs in through the browser and keeps the secret in the operating system's credential store. It suits desktop use with GitHub and GitLab, where the same sign-in also covers finding and creating repositories. Gitea, Forgejo and Bitbucket may refuse a password at their API: paste a token into GCM's password prompt, or store a companion API token. GCM is not available on remote hosts.
- **Token** stores a personal access token in `~/.config/gitbox/credentials/`. It works on every platform and provider, and on remote hosts.
- **SSH** generates a key pair for Git over SSH. Finding and creating repositories still need a companion API token.

The type can change later; Gitbox verifies the new credential and updates the clones. [Credentials](credentials.md) covers token scopes, where secrets live, switching types and troubleshooting.

## Find projects and pull them

![The Find projects dialog with owner badges, the Filter projects field, the Select all checkbox, a list of repositories where already added ones are dimmed, and the Add & Pull button](../assets/screenshot-find.png)

Select the account in the sidebar and choose **Find** on its card, or **Find projects** in the account's ⋯ menu. Gitbox asks the provider for every repository the account can see and lists them from A to Z:

- Owner badges, one per user or organization with its count, show or hide that owner's repositories. Their checkbox selects all of that owner's shown repositories.
- **Filter projects...** narrows the list as text is typed.
- **Hide forks** and **Hide archived**, shown when the list holds any, take those repositories out of the list. Both start off each time the dialog opens and are never saved. Turning one on also clears the selection of the repositories it hides.
- **Select all** selects every shown repository and respects the filter and both toggles.
- Repositories already in the config read **added** and cannot be selected again. Archived repositories and forks carry a tag.

Choose **Add & Pull**. Gitbox saves the selection and clones each repository into the account's clone root. With two or more clone roots, it first asks where they go: pick one and choose **Clone here**. Finding projects only adds repositories; it never removes any.

For an SSH account without an API token, **Find** opens a **Discovery token** dialog instead, because SSH credentials cannot reach the provider API. Paste a token there and choose **Store & discover**. **Find** stays disabled while the account has no working credential.

When the provider does not know the account's username or workspace, the dialog says so and leaves out **Open credential settings**, because the credential worked. Check the username, or the Bitbucket workspace, in **Edit account…**.

## Read the window

![The main window with numbered callouts on the logo bar, the session tabs, the sidebar, an account card, a clone row and the status bar](../assets/annotated-window.png)

The numbers match the callouts in the image:

1. **Logo bar.** The GitBox logo folds the sidebar (⌘B on macOS, Ctrl+B elsewhere). An update pill appears next to the title when a release is out. On the right sit **Pull all**, **Fetch all**, **Delete mode**, the theme button and **Preferences**.
2. **Session tabs.** **This computer** comes first, followed by one tab per connected remote host.
3. **Sidebar.** **Needs attention** lists only what needs action, **All repos** lists every clone, and each account follows with its health mark. **More** holds **Add account** and **Found on disk**.
4. **Account card.** The account's health in words, such as **Credential works** or **Credential failed**, with a fix button when needed. **Find** discovers projects, **New** creates a repository on the provider, and **Pull** updates this account's clones.
5. **Clone row.** The status, such as **Up to date**, **3 behind**, **2 local changes** or **Not cloned**, then the branch badge and buttons to open the clone in an AI harness, an editor or a terminal. The ⋯ menu holds the other actions.
6. **Status bar.** The first line shows progress, warnings and errors; the second shows live clone counts.

**Pull all** fast-forwards every clone that is behind and clones the missing ones. It skips any clone with local changes, conflicts or an operation in progress. Click a row to see its changes and Git configuration.

## Where to go next

- [Using Gitbox](gui-guide.md): every part of the window, statuses, messages and clone actions.
- [Customizing Gitbox](customizing.md): preferences, clone roots, editors, terminals, AI harnesses and updates.
- [Credentials](credentials.md): GCM, tokens and SSH in depth, with troubleshooting.
- [Remote mode](remote-mode.md): manage the clones of another machine over SSH.
