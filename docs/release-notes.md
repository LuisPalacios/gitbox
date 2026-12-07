# Upcoming release notes

- I can pick a default AI tool, and every clone's, worktree's and account's quick button opens it. Until now the quick button always offered the first tool of the list.
- **Preferences › AI tools › Manager** opens an AI tools page, next to the Terminals manager. On it I set or clear the default, hide or show a tool, add, edit and delete my own tools, and re-detect, with no hand edit of `gitbox.json`.
- Gitbox detects AI desktop apps, ChatGPT (which ships Codex) and Claude Desktop, and lists them in their own group. With one as the default, the quick button opens it: on Windows and macOS ChatGPT starts a new thread and Claude Desktop a new Claude Code session on the clone's folder, and an app that cannot take a folder opens or comes to the front, with a notice that says so. Desktop apps run only on this computer and never show in a remote host's window.
- Gitbox no longer checks which account the GitHub CLI (`gh`) acts as after a launch, so its warning no longer stacks up in the status bar. Each terminal or AI tool is responsible for its own `gh` account.
- Every icon, status mark and badge is now an image instead of a symbol character, so it looks the same on Windows, macOS and Linux. A Linux desktop without an emoji font showed empty boxes in some buttons and marks.
