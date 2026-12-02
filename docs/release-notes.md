# Upcoming release notes

- **Host tabs come back after a restart.** When I quit Gitbox, the main window remembers the hosts open in its tabs, in their order, and the one on screen. The next launch shows **This computer** at once and reconnects those hosts in the background, then switches to the host I had on screen once it connects, unless I already chose another tab. A host that fails stays in its tab, ready to connect again, and a host I removed from the list is skipped. Works in tabs and pill view.
- **AI harness folders** in **Edit account** give Claude Code, Codex, GitHub Copilot CLI and Mistral Vibe a configuration folder per account, so each account keeps its own harness login.
- After a terminal or AI harness opens on a GitHub clone, a warning names the GitHub CLI account when `gh` acts as another one, with the `gh auth switch` command to copy.
- **Bitbucket Cloud uses API tokens.** Bitbucket retired app passwords, so the token link now opens the Atlassian API token page and lists the scopes to select, and Gitbox sends the token to the API as a Bearer token. An account that still holds an app password needs a new API token.
- A clone on a detached HEAD now shows **Detached HEAD** under **Local work** instead of staying on **Checking…**, and its details say it has no branch to compare with its upstream.
