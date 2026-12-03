# Getting started

> For new users: how to go from the first launch of Gitbox to the history of a first project.

The first launch opens a short guided setup in three steps. I pick a folder for my projects, connect an account and download a first project. Then I open that project and read its history. This page walks through all of it.

Install Gitbox first, as the [README](../readme.md#install) explains. Signing in with the browser needs Git Credential Manager (GCM). A token or an SSH key works without it.

## Step 1: choose the projects folder

![The Welcome to gitbox screen at step 1 of 3: a field for the projects folder, a Browse button, a preview of where projects will go and the Guided setup button](../assets/screenshot-onboarding.png)

The **Welcome to gitbox** screen asks where my projects live.

1. Type a folder, such as `~/00.git` or `C:\repos`, or pick one with **Browse**.
2. Check the preview below the field. It shows the full path, the layout `account folder / organization / project`, and how many projects are already there.
3. Choose **Guided setup** to go on, or **Skip and open gitbox** to go straight to the main window.

Both choices save the folder. Gitbox puts every project it downloads inside it, and it never moves a project that is already there. The folder must be writable. I can add more folders later in [Preferences](customizing.md).

## Step 2: connect an account

The second step asks where my projects are stored and who the account belongs to.

1. Pick a tile: **GitHub**, **GitLab**, **Bitbucket**, or the **Forgejo** and **Gitea** tile. For the last one, choose which of the two and type the **Server address**.
2. Type the user name on that service, then the name and **Email**. Gitbox fills them in from the global Git identity when it finds one. It shows them as the author of each version saved with this account.
3. Check the **Account folder name** that Gitbox suggests, such as `github-alexdev`. Choose **Edit folder name** to change it. It takes letters, numbers and hyphens.

For Bitbucket, the field asks for the workspace instead of the user name. The workspace is the `<workspace>` in `bitbucket.org/<workspace>/<repo>`, and it can differ from the Bitbucket user name.

### Sign in with the browser or a token

Choose **Sign in with the browser** to open the provider's login page through GCM. Log in there. Gitbox waits and goes on to step 3 once the sign-in works.

To use a personal access token instead:

1. Choose **Use a token instead**, then **Continue with a token**.
2. Open the **Create a token** link. It opens the provider's token page, and Gitbox lists the permissions the token needs.
3. Create the token, paste it into **Token** and choose **Connect**.

When GCM is missing, the step says so and shows the command that installs it on this system. After installing it, choose **Check again**. **Use a token instead** works without GCM.

When the sign-in fails, Gitbox explains why. It offers **Try again**, **Use a token instead**, or **Change details** to go back to the form.

On a remote host, the setup asks for a token, because a browser sign-in cannot keep its secret there. See [Remote mode](remote-mode.md).

Each account keeps one kind of credential: a browser sign-in (GCM), a token or an SSH key. [Which type to use](credentials.md#which-type-to-use) helps me choose, and I can change it later.

## Step 3: download a first project

The last step confirms the provider, server and user name that connected. Then it offers two routes:

- **Download a project** lists the projects (repositories) the account can see on the provider.
- **Use an existing project** lists the projects already in my folder that belong to this account. The step starts here when it finds some.

Pick one project, then:

1. Check **Project folder**, which shows where the project goes or where it already is. A filter appears when the list is long.
2. Choose **Download** or **Use**, followed by the project name.
3. Wait until the project is ready, then choose **Done** to open the main window.

A downloaded project on my computer is a clone. When the download fails, the step names the cause and offers its fix. A failed Git sign-in reads **Sign-in needed** and offers **Fix credential**, which goes back to the credential.

**Skip for now**, in step 2 or 3, leaves the setup and opens the main window. Quitting after step 1 has the same effect. While no account exists, **Needs attention** offers **Add account**.

## Step 4: find my way around the window

![The main window with numbered callouts on the logo bar, the session tabs, the sidebar, an account card, a clone row and the status bar](../assets/annotated-window.png)

The main window shows every clone and what it needs. The numbers match the callouts in the image:

1. The logo bar holds **Pull all** and **Fetch all**, which update every clone, plus **Preferences**.
2. The session tabs start with **This computer**. Each remote host I connect gets its own tab.
3. The sidebar lists **Needs attention**, **All repos** and each account. **Needs attention** shows only what needs me.
4. The account card says whether the credential works. **Find** adds more projects from the account.
5. The clone row shows the clone's state, such as **Up to date** or **3 behind**, and buttons to open it in an AI harness, an editor or a terminal.
6. The status bar shows progress and errors on its first line, and clone counts on its second.

On later launches, Gitbox shows the clones from the last run at once. A spinner marks each clone it is still checking.

## Step 5: open the clone and read its history

![The first clone open beside the list: Back and its name on top, the Changes, History and Git configuration tabs, and its history as a graph with You are here on the current version](../assets/screenshot-clone-split.png)

Click the name of the new clone. Its page opens beside the list, on the **History** tab.

The history shows each saved version (commit) as a dot on a line, newest first. A few marks tell me where the clone stands:

- **You are here** marks the version my clone is on, with the branch name next to it.
- **Unsaved changes** sits on top when I changed files since my last version.
- **Not published** marks a version I saved that the server does not have yet.
- **Incoming** marks a version the server has that my clone does not.

A fresh clone has none of the last three, so the line above the graph reads **All up to date**. That line always names the next step, and offers it as a button when there is one.

**Back** or **Esc** returns to the list. [Using Gitbox](gui-guide.md#open-a-clone) explains the clone page, branches, and how to save and publish a version.

## Where to go next

- [Using Gitbox](gui-guide.md): keep clones up to date, read the history, save and publish, add accounts and projects.
- [Customizing Gitbox](customizing.md): preferences, project folders, editors, terminals, AI harnesses and updates.
- [Credentials](credentials.md): browser sign-in, tokens and SSH keys in depth, with troubleshooting.
- [Remote mode](remote-mode.md): manage the clones of another computer over SSH.
