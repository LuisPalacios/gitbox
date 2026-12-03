#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["markdown-it-py==4.0.0"]
# ///
"""Exercise the readability report with fixed words, pages and a temporary docs tree."""

import importlib.util
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase, main

SCRIPT = Path(__file__).with_name("readability.py")
_spec = importlib.util.spec_from_file_location("readability", SCRIPT)
assert _spec is not None and _spec.loader is not None
readability = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(readability)

ENGLISH_SYLLABLES = {
    "the": 1, "see": 1, "clone": 1, "window": 2, "opened": 2, "simple": 2,
    "update": 2, "every": 3, "credential": 3, "repository": 5,
}
SPANISH_SYLLABLES = {
    "muy": 1, "día": 2, "país": 2, "ciudad": 2, "bueno": 2, "aire": 2, "leer": 2,
    "guerra": 2, "queso": 2, "aquí": 2, "credenciales": 4, "configuración": 5, "repositorio": 5,
}
PAGE = """---
title: ignored
---

# A heading is not prose

The cat sat. It ran away! Did it come back?

- A list item without a stop
- `inline code` and [a link](https://example.org/page) count as prose

| Table | Cells |
| --- | --- |
| are | dropped |

```bash
echo "code is dropped"
```
"""


class ReadabilityTest(TestCase):
    def test_english_syllables(self) -> None:
        counted = {word: readability.syllables_en(word) for word in ENGLISH_SYLLABLES}
        self.assertEqual(counted, ENGLISH_SYLLABLES)

    def test_spanish_syllables(self) -> None:
        counted = {word: readability.syllables_es(word) for word in SPANISH_SYLLABLES}
        self.assertEqual(counted, SPANISH_SYLLABLES)

    def test_prose_words_and_sentences(self) -> None:
        self.assertEqual(readability.prose_blocks(PAGE), [
            "The cat sat. It ran away! Did it come back?",
            "A list item without a stop",
            "and a link count as prose",
        ])
        score = readability.measure(PAGE, "en")
        self.assertEqual((score.words, score.sentences), (22, 5))

    def test_formulas(self) -> None:
        english = readability.measure("The cat sat on the mat.", "en")
        self.assertEqual((english.words, english.sentences, english.syllables), (6, 1, 6))
        self.assertAlmostEqual(english.value, 206.835 - 1.015 * 6 - 84.6 * 1)
        spanish = readability.measure("El día es muy bueno.", "es")
        self.assertEqual((spanish.words, spanish.sentences, spanish.syllables), (5, 1, 7))
        self.assertAlmostEqual(spanish.value, 206.84 - 0.60 * 140 - 1.02 * 5)

    def test_report_picks_the_language_by_folder(self) -> None:
        with TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "docs/es").mkdir(parents=True)
            _ = (root / "readme.md").write_text("The cat sat on the mat.\n", encoding="utf-8")
            _ = (root / "docs/guide.md").write_text("The cat sat on the mat.\n", encoding="utf-8")
            _ = (root / "docs/es/guide.md").write_text("El día es muy bueno.\n", encoding="utf-8")
            result = subprocess.run(
                ["uv", "run", "-q", str(SCRIPT), "--root", str(root)],
                capture_output=True, encoding="utf-8", check=False,
            )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.splitlines(), [
            "| Page | Language | Words | Words/sentence | Score |",
            "| --- | --- | --- | --- | --- |",
            "| `readme.md` | en | 6 | 6.0 | 116.1 |",
            "| `docs/guide.md` | en | 6 | 6.0 | 116.1 |",
            "| `docs/es/guide.md` | es | 5 | 5.0 | 117.7 |",
        ])


if __name__ == "__main__":
    _ = main()
