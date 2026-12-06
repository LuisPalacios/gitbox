# Worktree workflow

> For contributors who work with Claude Code or Codex: what I type, approve and merge when agent sessions work on several issues at once, each in its own worktree.

Each issue gets its own session, branch and worktree under `~/.wt/<repo>/<N>-<slug>` (`%USERPROFILE%\.wt` on Windows). The `GITBOX_WT_ROOT` environment variable moves that root to another absolute folder, such as one on a [Dev Drive](multiplatform.md#a-dev-drive-on-windows); it must be a real folder, with no link or junction on the way. The skills run each `gh` command as the account that owns `origin` through `scripts/gh-as-owner.sh`, without switching `gh`'s active account for other sessions, pause before every push, PR and merge, and hold the mechanics. I type `/skill` in Claude Code and `$skill` in Codex.

## Independent issues and work units

Work is an independent issue, or a work unit (label `work-unit`) whose tasks are its direct GitHub sub-issues, with no deeper levels.

- `/wu-container <description>` drafts a work unit with its purpose, problem, high-level requirements and acceptance criteria. `/wu-container --independent <description>` drafts a standalone issue.
- `/wu-tasks <N>` proposes tasks that cover the work unit's acceptance criteria, with dependencies and order, and links the ones I approve as native sub-issues.

Both show me the drafts before anything reaches GitHub.

## One issue per session

In a fresh session in the main clone I type `/work-issue 42`. The skill shows the title, labels, branch (`fix`, `feat` or `chore` from the label, then `/<N>-<slug>`) and worktree path, and after my confirmation creates the worktree from `origin/main`. Issue 43 gets a second session. Running `/work-issue <N>` again resumes at the right phase.

An existing plan goes in the second argument: a file path, a URL, or `issue` for a `Plan`, `Implementation`, `Approach` or `Proposed solution` section. A plan naming files, verification and key decisions is adopted; a partial one is completed with me. I approve the plan before any code changes.

## One-time access

`~/.wt` lies outside the session's folder, so each tool needs a grant once per machine. With `GITBOX_WT_ROOT` set, the grant names that folder instead. The skill shows the exact change and applies it only on my yes:

- **Claude Code:** `~/.wt` in `permissions.additionalDirectories` and `Edit(~/.wt/**)` in `~/.claude/settings.json`. Claude Code asks me to confirm that write.
- **Codex:** with full filesystem access nothing is needed. In `workspace-write` mode, `~/.wt` and the Go caches go in `writable_roots` of `~/.codex/config.toml`, plus allow rules in `~/.codex/rules/default.rules` for `git add`, `git fetch origin` and a hook-free commit. I relaunch Codex after the grant.

When I decline, it uses a session grant (`/add-dir <worktree>` in Claude Code, `--add-dir <worktree>` in Codex), then probes writes, git, Go and the build tools and asks for anything missing in one request. No allow rule covers a push, a PR, a rebase or a `gh` command.

## Unattended runs

When the session never asks for permissions (Claude Code in auto mode or `claude --dangerously-skip-permissions`, Codex with `codex -a never`), or I add `unattended` after the number, the run asks nothing. It writes its plan into the conversation, implements, verifies, runs the gate and stops with one report: commits, results, the smoke check and the publish command. A decision it cannot make ends the run with that report. It never applies the one-time grant itself.

## The gates I answer

In an attended run the skill stops for me here:

1. **Issue and path:** I confirm the issue, branch and worktree.
2. **Plan:** I confirm the summary, then approve the plan.
3. **Smoke test:** once `go vet`, the focused tests, the GUI build and `./scripts/gate.sh` pass, it gives me the binary, one concrete check and the push command. I reply "push it", or report what broke.
4. **Sync:** when `origin/main` moved, it offers `git rebase origin/main`, which repeats verification and the smoke test.
5. **Push:** it pushes the branch and reports the gate result on the commit.
6. **PR:** it shows an anonymized title and body with `Closes #<N>`, and opens the PR after my approval.

It never merges.

## A batch of tasks

`/wu-coordinate-tasks <N>` turns the current session into a supervisor for one work unit's direct tasks:

```text
/wu-coordinate-tasks <N>
/wu-coordinate-tasks <N> --count 30 --concurrency 20 --active <issues>
/wu-coordinate-tasks <N> --resume <owner>
```

The work-unit number is mandatory, also on resume. Alone, it means `--count 3 --concurrency 3 --active none`; concurrency caps at 25 and drops with capacity, dependencies and file conflicts. The supervisor announces the effective options first. `--active` names issues other sessions own. The invocation authorizes local work only; `--publish` adds pushes and PRs, `--update-work-unit` adds container checkbox updates, and nothing authorizes a merge. Reservations cover one clone and its worktrees, not other machines, and GUI smoke tests run one at a time.

## Shared state between worktrees

The source trees are isolated, but these are not:

- `~/.config/gitbox/gitbox.json`, the SSH agent, Git Credential Manager and the global git config. I never run credential setup or first-run flows in two sessions at once.
- The provider fixture: `go test -short ./...` runs fine in parallel, but the scenario test in `go test ./...` runs in one session at a time.
- Branches: git refuses the same branch in two worktrees, and I never push one remote branch from two worktrees.

A worktree inside a clone root shows in GitboxApp under **Unmatched clones** as **a git worktree of another clone**. Gitbox never adopts it; I leave it, click **Ignore**, or keep `~/.wt` outside every clone root.

## Merging

`/merge-pr <PR#>` runs in any session. It stops on uncommitted or unpushed work in the worktree, offers a rebase when `main` moved, and requires a passing gate on the head commit and no failed GitHub check. It shows me `gh pr merge <PR#> --squash` and waits for my go-ahead. Afterwards it deletes the remote branch, removes the worktree and local branch, and tells me how far the main clone's `main` is behind, with the command to update it. It never checks out, pulls or resets anything in the main clone.

### Merging several PRs on one gate

`/merge-pr 14 12 13` infers the order (stacked PRs after their base, the rest by number), stacks them on `origin/main` in a scratch worktree and runs one gate on the tip. It then force-pushes each branch at its stack position and squash-merges in order, so each merge lands a tree the gate tested. Naming several PRs is my go-ahead for all of it. An unusable PR, an unresolvable conflict, a failed lane or a moved head makes it fall back to one gate per PR.

## Cleanup

For abandoned work or a crashed session:

```bash
git worktree remove ~/.wt/gitbox/42-my-slug           # refuses when dirty; add --force to override
git worktree prune                                     # forget worktrees deleted from disk
git branch -D fix/42-my-slug
git worktree list
```

## FAQ

**Can I work without an issue?** No. For exploratory work I open a short `chore` issue first.

**What if I abandon work mid-flow?** I leave the worktree; `/work-issue <N>` resumes later.

**How do I continue on another machine?** I push the branch and check it out there.

**What if `/merge-pr` stops after the merge?** I run it again; it sees the merged PR and goes straight to cleanup.
