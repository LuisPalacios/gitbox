#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = []
# ///
"""Exercise the UI-label check with an isolated catalog and documents."""

import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase, main


CHECKER = Path(__file__).with_name("ui_labels.py")
CATALOG = """import { writable } from 'svelte/store';

const catalogs: Record<Language, Record<string, string>> = {
  en: {
    'app.pullAll': 'Pull all',
    'app.prefs': 'Preferences',
    'settings.roots': 'Clone roots',
    'status.localChanges': '{n} local changes',
    'status.protected': '· protected',
    'discover.hideForks': 'Hide forks ({count})',
    'sweep.merged': 'Merged: {n}',
    'terminals.preferredTip': 'Preferred — shown in the launcher submenu',
    'status.checking': 'Checking…',
    'cred.scopes': '**Required scopes:** {scopes}',
    'any.value': '{n}',
    // A comment inside the catalog.
    'quote.escaped': 'Can\\'t reach',
  },
  es: {
    'app.pullAll': 'Pull de todo',
    'app.prefs': 'Preferencias',
    'settings.roots': 'Raíces de clonado',
    'status.localChanges': '{n} cambios locales',
    'status.protected': '· protegidos',
    'discover.hideForks': 'Ocultar forks ({count})',
    'sweep.merged': 'Fusionadas: {n}',
    'terminals.preferredTip': 'Preferido — aparece en el submenú del lanzador',
    'status.checking': 'Comprobando…',
    'cred.scopes': '**Permisos requeridos:** {scopes}',
    'any.value': '{n}',
    'quote.escaped': "No se alcanza",
  },
};
"""
ENGLISH = """# Guide

**Pull all** and **Preferences → Clone roots**; a row reads **N local changes · protected**.
**Hide forks**, **Merged**, **Preferred**, **Checking…**, **Required scopes** and **Can't reach**.

**Fix.** A run-in heading. **Symptom:** another. **Why?** a question.
Press **Esc**, **Ctrl+B**, **⌘B** or **Shift+→**, or click **✕** and **+**.
`**Not checked**` in code, and **GitHub** from the ignore file.

```text
**Ignored in a block**
```
"""
SPANISH = """# Guía

**Pull de todo** y **Preferencias › Raíces de clonado**; una fila dice **N cambios locales · protegidos**.
**Ocultar forks**, **Fusionadas**, **Preferido**, **Comprobando…**, **Permisos requeridos** y **No se alcanza**.
Pulsa **Esc**, **Intro** o **Mayús+Tab**, y **GitHub**.
"""
IGNORE = """# Names the app shows verbatim.
GitHub

# Historical labels.
file: docs/release-notes.md
"""


class UiLabelsTest(TestCase):
    root: Path  # pyright: ignore[reportUninitializedInstanceVariable]

    def setUp(self) -> None:  # pyright: ignore[reportImplicitOverride]
        directory = TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        (self.root / "docs/es").mkdir(parents=True)
        (self.root / "cmd/gui/frontend/src/lib").mkdir(parents=True)
        self.write("cmd/gui/frontend/src/lib/i18n.ts", CATALOG)
        self.write("readme.md", "# Gitbox\n\nChoose **Pull all**.\n")
        self.write("docs/guide.md", ENGLISH)
        self.write("docs/es/guide.md", SPANISH)
        self.write("docs/release-notes.md", "**Renamed long ago**\n")
        self.write("docs/.ui-labels-ignore", IGNORE)

    def write(self, path: str, content: str) -> None:
        _ = (self.root / path).write_text(content, encoding="utf-8")

    def append(self, path: str, content: str) -> None:
        self.write(path, (self.root / path).read_text(encoding="utf-8") + content)

    def run_checker(self) -> subprocess.CompletedProcess[str]:
        original = {path: path.read_bytes() for path in self.root.rglob("*") if path.is_file()}
        result = subprocess.run(
            ["uv", "run", "-q", str(CHECKER), "--root", str(self.root)],
            capture_output=True,
            encoding="utf-8",
            check=False,
        )
        self.assertEqual(original, {path: path.read_bytes() for path in self.root.rglob("*") if path.is_file()})
        return result

    def assert_findings(self, *expected: str) -> None:
        result = self.run_checker()
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertEqual(result.stdout.splitlines(), list(expected))

    def test_labels_skips_and_ignore_entries_pass(self) -> None:
        result = self.run_checker()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(result.stdout + result.stderr, "")

    def test_wrong_label_in_english_docs(self) -> None:
        self.append("docs/guide.md", "\nThen **Pul all**.\n")
        self.assert_findings("docs/guide.md:14: bold label not in the English catalog: Pul all")

    def test_wrong_label_in_spanish_docs(self) -> None:
        self.append("docs/es/guide.md", "\nLuego **Pul de todo**.\n")
        self.assert_findings("docs/es/guide.md:7: bold label not in the Spanish catalog: Pul de todo")

    def test_wrong_label_in_readme(self) -> None:
        self.write("readme.md", "# Gitbox\n\nChoose **Pul all**.\n")
        self.assert_findings("readme.md:3: bold label not in the English catalog: Pul all")

    def test_language_of_the_catalog_follows_the_folder(self) -> None:
        self.append("docs/guide.md", "\n**Pull de todo**\n")
        self.append("docs/es/guide.md", "\n**Pull all**\n")
        self.assert_findings(
            "docs/guide.md:14: bold label not in the English catalog: Pull de todo",
            "docs/es/guide.md:7: bold label not in the Spanish catalog: Pull all",
        )

    def test_every_part_of_a_path_or_composite_is_a_label(self) -> None:
        self.append("docs/guide.md", "\n**Preferences → Roots** and **N local changes · guarded**\n")
        self.assert_findings(
            "docs/guide.md:14: bold label not in the English catalog: Preferences → Roots",
            "docs/guide.md:14: bold label not in the English catalog: N local changes · guarded",
        )

    def test_placeholder_needs_literal_text(self) -> None:
        self.append("docs/guide.md", "\n**Anything at all** and **Pull five things**\n")
        self.assert_findings(
            "docs/guide.md:14: bold label not in the English catalog: Anything at all",
            "docs/guide.md:14: bold label not in the English catalog: Pull five things",
        )

    def test_stale_ignore_entries_are_reported(self) -> None:
        self.append("docs/.ui-labels-ignore", "Never used\nfile: docs/gone.md\n")
        self.assert_findings(
            "docs/.ui-labels-ignore:6: stale entry, no bold label uses it: Never used",
            "docs/.ui-labels-ignore:7: stale entry, no such document: docs/gone.md",
        )

    def test_excluded_file_is_not_checked_but_others_are(self) -> None:
        self.write("docs/es/release-notes.md", "**Renombrada hace tiempo**\n")
        self.assert_findings(
            "docs/es/release-notes.md:1: bold label not in the Spanish catalog: Renombrada hace tiempo"
        )

    def test_unreadable_catalog_line_fails_loudly(self) -> None:
        self.write("cmd/gui/frontend/src/lib/i18n.ts", CATALOG.replace("'app.prefs': 'Preferences',", "'app.prefs': `Preferences`,"))
        result = self.run_checker()
        self.assertEqual(result.returncode, 1)
        self.assertIn("i18n.ts:6: unreadable catalog line", result.stderr)

    def test_missing_catalog_fails(self) -> None:
        self.write("cmd/gui/frontend/src/lib/i18n.ts", CATALOG.replace("  es: {", "  fr: {"))
        result = self.run_checker()
        self.assertEqual(result.returncode, 1)
        self.assertIn("the Spanish catalog is missing or empty", result.stderr)


if __name__ == "__main__":
    _ = main()
