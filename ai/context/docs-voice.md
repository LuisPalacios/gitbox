---
read-when: Before writing or changing `readme.md`, a doc under `docs/` or `docs/es/`, or a UI label the docs quote.
---

# Documentation voice

Gitbox's docs serve two audiences. Each page names its reader in the opening line and keeps that reader's voice throughout. The general style rules (first person, sentence-case headings, hyphen lists, tagged code blocks, English source with Spanish parity) stay in the entry instructions; this file adds the voices, the label convention and the vocabulary. The plain and Git terms live in [docs-glossary.md](docs-glossary.md).

## Users

The reader uses Gitbox to keep several Git accounts and their projects in order, and may never have opened a terminal.

- Lead with the benefit, then the way to get it: "See which projects need attention" before the sidebar layout.
- Write continuous prose in short sentences, one idea each. A list holds steps, options or states, never a paragraph cut into bullets.
- Describe each element by what it lets the reader do, then by how it looks. Colours and shapes back up an explanation; they never replace it.
- Use the plain term first and give the Git term once, in parentheses, the way the History tab shows it with **Git terms** on: "save a version (commit)". Never use a Git term the glossary maps to a plain one without that introduction.
- Write steps in the imperative ("Choose **Save version**") and explanations in the first person ("I save the files I pick"). Never address the reader as "you".
- Show a screenshot for every screen the page explains, in the page's language, with alt text that says what the reader sees and what it means.
- Hand anything off the happy path to the terminal, editor or provider, and say so in one sentence without apology.

## Junior engineers

The reader builds, tests or changes Gitbox and knows Git and a shell, but not this repository.

- Explain each concept once, in the doc that owns it, and link to it from everywhere else.
- Define a term on first use in each doc: "the local gate (`./scripts/gate.sh`, the three-platform check that replaces the GitHub PR checks)".
- Show every command in a fenced block, run from the repository root unless the block says otherwise, followed by the result to expect: the last lines of output, the file it writes or the exit code.
- Prefer one working path over a list of alternatives. Put platform differences in a short list right after the command.
- Say why a rule exists in one sentence when breaking it would cost the reader time later.

## Bold means a UI label

- Bold is reserved for Gitbox UI labels. It quotes text the reader sees in Gitbox, exactly as the catalog of the page's language spells it: `readme.md` and `docs/` quote `catalogs.en`, `docs/es/` quotes `catalogs.es` in `cmd/gui/frontend/src/lib/i18n.ts`. A menu path joins its labels with an arrow (→), spaced on both sides.
- A count in a label becomes N: **N behind** for `{n} behind`. A label may drop a trailing count or name: **Hide forks** for `Hide forks ({count})`.
- Keys, chords and icons may be bold too: **Esc**, **Ctrl+B**, **⋯**.
- The one exception is the run-in heading of a troubleshooting or platform entry, such as **Fix.** or **Linux:**. It keeps its punctuation inside the bold, and the check skips it.
- Product names, platforms, feature run-in headings and emphasis stay plain text, in the README too. Until the rewrite removes them, the old ones sit in `docs/.ui-labels-ignore`, under the group that says why each is not a Gitbox label; I add an entry only for bold that has no plain alternative.
- `./scripts/health.sh ui-labels` runs `scripts/ui_labels.py`, which fails on a bold label missing from its catalog and on an ignore entry nothing uses. When it fails, I fix the doc label or, for a label the app changed, the doc text; I never add a real Gitbox label to the ignore file.
