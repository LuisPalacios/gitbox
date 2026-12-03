# Documentation

> For everyone: which doc answers which question, and how long each one takes to read.

[Leer la documentación en español](es/README.md)

New to Gitbox? Read the [README](../readme.md) to install it. Then follow [Getting started](getting-started.md) to the history of a first project. Both take about 10 minutes.

To do one thing, go straight to it:

- See which projects need me: [Using Gitbox](gui-guide.md#see-which-clones-need-me).
- Read a project's history: [Read a clone's history](gui-guide.md#read-a-clones-history).
- Save a version and publish it: [Save a version](gui-guide.md#save-a-version).
- Fix an account whose sign-in stopped working: [Credentials](credentials.md).

## For users

| Doc | Answers | Reading time |
| --- | --- | --- |
| [Getting started](getting-started.md) | How do I go from the first launch to the history of a first project? | 5 min |
| [Using Gitbox](gui-guide.md) | How do I keep clones up to date, read their history, switch branches, and save and publish a version? | 20 min |
| [Customizing](customizing.md) | Where are the preferences, editors, terminals, AI harnesses, workspaces and updates? | 15 min |
| [Credentials](credentials.md) | Which credential type fits an account, and how do I fix one that fails? | 13 min |
| [Remote mode](remote-mode.md) | How do I manage the clones of another computer over SSH? | 14 min |
| [Config reference](config-reference.md) | What does each key of `gitbox.json` mean, and how are versions and backups handled? | 8 min |
| [Upcoming release notes](release-notes.md) | What changes in the next release? | 1 min |

The [annotated example](../json/gitbox.jsonc) shows a complete `gitbox.json`, and the [JSON Schema](../json/gitbox.schema.json) gives editors validation and completion.

## For contributors

| Doc | Answers | Reading time |
| --- | --- | --- |
| [Developer guide](developer-guide.md) | How do I build Gitbox, follow its design rules and extend it? | 10 min |
| [Architecture](architecture.md) | How is Gitbox built, package by package, locally and on a remote host? | 23 min |
| [Testing](testing.md) | Which tests exist, how do I run them, and what must pass before a PR or a release? | 12 min |
| [Multiplatform](multiplatform.md) | How do I build, ship and smoke-test on my macOS, Linux and Windows hosts? | 6 min |
| [Worktree workflow](worktree-workflow.md) | How do I work issues in parallel worktrees and merge them? | 6 min |

## For maintainers

| Doc | Answers | Reading time |
| --- | --- | --- |
| [Local gate](local-gate.md) | How does a commit get verified on three platforms before it merges, and what still runs on GitHub? | 6 min |
| [Releasing](releasing.md) | How do I version, sign, notarize and publish a release? | 8 min |
