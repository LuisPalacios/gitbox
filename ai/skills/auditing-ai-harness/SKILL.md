---
name: auditing-ai-harness
description: Audits the repository's instruction system when asked to assess or improve the active harness. Traces instructions to fresh-session behavior and checks the impact on the other client before editing.
---

# Audit the active harness

Run `{{INVOKE}}auditing-ai-harness` from the checkout under review. Inspect the complete system. Use the invoking session to identify the active client and apply the same approval criteria whichever client invokes the skill.

## Establish the baseline

- Record the checkout, worktree, revision, client version and the session's effective tools, sandbox, writable roots, network access, delegation and approval settings. Check the actual session when configuration and available capabilities differ.
- Read `{{CONTEXT}}/guideline_harness.md`, `{{CONTEXT}}/guideline_skills.md` and `{{RULES}}/ai-harness.md`. Use `{{INVOKE}}syncing-ai-harness` for render commands and checks.
- Before rendering, capture staged, unstaged and untracked changes in the masters, render map, native settings and both destinations. Save enough local evidence to compare file contents, additions and deletions later. Run the read-only `list`, `verify` and `diff` commands and record existing drift. If a sync would overwrite local work or mix an unrelated repair into the audit, preserve the original checkout and test in a disposable copy carrying its current contents. Consult the user before reconciling overlapping changes.

## Trace instructions to behavior

For each area below, follow a representative instruction from its master through `ai/harness.yaml` and the generated file to what the client sees, then probe what it does in a fresh session. For native settings, start at their effective configuration source. Record the prompt, working directory, expected and observed behavior, and any missing link.

- Check startup instructions, precedence and truncation. Exercise path rules with a matching and an unrelated path.
- Check the native skill catalog for name, description and source. Invoke a skill in a harmless case and verify that the session loads the intended procedure.
- Check instruction discovery from a linked worktree. Probe delegation with a bounded task and inspect the delegate's effective context and permissions when available.
- Exercise permission and publication decisions with isolated fixtures and hypothetical actions. Stop at the decision before a consequential operation. Keep raw native diagnostics private and local. Report observations and identify unavailable evidence.

<!-- harness:claude -->
Use Claude Code's session diagnostics where available, including `/memory` for instruction sources, `/context` for context usage and `/permissions` for effective rules. Check path-rule activation when the matching file is accessed.
<!-- /harness -->
<!-- harness:codex -->
Use `codex debug prompt-input` when available to inspect model-visible startup instructions and skill metadata. Check that the session follows the rules index in `AGENTS.md` to the applicable Markdown rule.
<!-- /harness -->

## Define the evidence and decide before editing

1. State the observable problem, the smallest proposed change and its success criterion. Reproduce a failure on the baseline. For a context saving, record the client, model, prompt, inputs, metric and collection method. Measure startup input and total context consumed to complete the same task separately, including on-demand reads. Label proxies and missing measurements. For deferred guidance, run two tasks before and after the change, one that needs to retrieve and follow the rule and one that can finish without loading it.
2. Predict the exact changed destinations before editing any master or native file. Inspect block boundaries, frontmatter, whole-file filters, generated indexes and byte-for-byte copies. If needed, compare a hypothetical render in memory with the baseline render. Keep a proposal pending if its impact is uncertain.
3. Describe the benefit and affected paths. For an improvement exclusive to the active client, explain it to the user and proceed when the predicted diff preserves the other tree. For common policy, the engine, the other client's native configuration, or **any** master whose render changes an inactive-client file, ask for approval covering the proposal and destinations **before editing**. A helper copied to both clients crosses this boundary even if only one client exposed the defect. While awaiting a decision, continue independent authorized checks and changes.

## Verify and report

Edit approved masters or the relevant native setting. Review the renderer's read-only diff before syncing. If it exceeds the agreed scope or includes pre-existing drift, resolve the scope before applying it to the checkout. Render via `{{INVOKE}}syncing-ai-harness`, run its verification and the tests relevant to the finding. Compare both trees with the recorded baseline, including local changes. For an exclusive change, verify that every inactive destination retains its original contents.

Repeat the behavioral probe in a fresh active-client session. For an authorized shared change, repeat it in fresh sessions of both clients. Report findings, edits, before/after measurements, impact on the other tree, reproduction steps and pending decisions. Identify what remains unverified. Close with the evidence alone when no improvement meets its criterion.
