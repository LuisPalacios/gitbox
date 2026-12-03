#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["markdown-it-py==4.0.0"]
# ///
"""Report the readability of the docs: Flesch in English, Fernández-Huerta in Spanish.

Report-only: it prints one Markdown table row per page and always exits 0
unless a file cannot be read. With no files it measures `readme.md`,
`docs/*.md` and `docs/es/*.md`; a page under `docs/es/` is Spanish.

Only prose counts: paragraphs, list items and blockquotes. Front matter,
headings, fenced and indented code, tables, HTML, inline code, images and
URLs are dropped; link text stays. A sentence ends at `.`, `!` or `?`
followed by a space or the end, and at the end of every paragraph or list
item. A word is a run of letters, with inner apostrophes or hyphens;
numbers are not words.

English: Flesch Reading Ease
    206.835 - 1.015 * (words / sentences) - 84.6 * (syllables / words)
    Syllables are vowel groups ([aeiouy]+) minus a silent final e (not
    -le, -ee, -ye) and a silent -ed (not -ted, -ded), at least one.
Spanish: Fernández-Huerta, in the corrected form of Law (2011) and textstat
    206.84 - 0.60 * P - 1.02 * (words / sentences), P = syllables per 100 words
    The 1959 paper printed the last term as sentences per 100 words, which
    rewards long sentences. Syllables are vowel nuclei: two strong vowels
    (a, e, o or an accented vowel) side by side form a hiatus, the u of que,
    qui, gue and gui is silent, and in a word that ends in y every y counts
    as i.

Higher is easier on both scales. The scores measure sentence and word
length, not clarity.
"""

import re
import sys
from argparse import ArgumentParser, Namespace
from dataclasses import dataclass
from io import TextIOWrapper
from pathlib import Path

from markdown_it import MarkdownIt

WORD = re.compile(r"[A-Za-zÀ-ÖØ-öø-ÿ]+(?:['’-][A-Za-zÀ-ÖØ-öø-ÿ]+)*")
STRONG = set("aeoáéóíú")  # an accented í or ú breaks a diphthong like a strong vowel
VOWELS = set("aeiouáéíóúü")


def prose_blocks(source: str) -> list[str]:
    if source.startswith("---\n"):
        end = source.find("\n---\n", 4)
        if end != -1:
            source = source[end + 5:]
    blocks: list[str] = []
    skip = 0
    for token in MarkdownIt().enable(["table", "strikethrough"]).parse(source):
        if token.type in {"table_open", "heading_open"}:
            skip += 1
        elif token.type in {"table_close", "heading_close"}:
            skip -= 1
        elif token.type == "inline" and not skip:
            parts: list[str] = []
            for child in token.children or []:
                if child.type == "text":
                    parts.append(child.content)
                elif child.type in {"softbreak", "hardbreak"}:
                    parts.append(" ")
            text = re.sub(r"https?://\S+", " ", "".join(parts)).strip()
            if text:
                blocks.append(text)
    return blocks


def sentences_in(block: str) -> int:
    ends = len(re.findall(r"[.!?]+(?=\s|$)", block))
    return ends + (0 if re.search(r"[.!?][\"')\]]*\s*$", block) else 1)


def syllables_en(word: str) -> int:
    w = word.lower().replace("’", "'").replace("'", "")
    count = len(re.findall(r"[aeiouy]+", w))
    if w.endswith("e") and not w.endswith(("le", "ee", "ye")) and count > 1:
        count -= 1
    if re.search(r"[^aeiouy]ed$", w) and not re.search(r"[td]ed$", w) and count > 1:
        count -= 1
    return max(1, count)


def syllables_es(word: str) -> int:
    w = re.sub(r"([qg])u([eiéí])", r"\1\2", word.lower())
    if w.endswith("y"):
        w = w.replace("y", "i")
    count = 0
    previous = ""
    for char in w:
        if char in VOWELS:
            if not previous or (previous in STRONG and char in STRONG):
                count += 1
            previous = char
        else:
            previous = ""
    return max(1, count)


@dataclass
class Score:
    words: int
    sentences: int
    syllables: int
    value: float

    @property
    def words_per_sentence(self) -> float:
        return self.words / self.sentences


def measure(source: str, language: str) -> Score:
    blocks = prose_blocks(source)
    words = [word for block in blocks for word in WORD.findall(block)]
    sentences = max(1, sum(sentences_in(block) for block in blocks))
    counter = syllables_es if language == "es" else syllables_en
    syllables = sum(counter(word) for word in words)
    count = max(1, len(words))
    if language == "es":
        value = 206.84 - 0.60 * (100 * syllables / count) - 1.02 * (count / sentences)
    else:
        value = 206.835 - 1.015 * (count / sentences) - 84.6 * (syllables / count)
    return Score(count, sentences, syllables, value)


class Options(Namespace):
    root: Path = Path(__file__).resolve().parents[1]
    files: list[str] = []


def main() -> int:
    if isinstance(sys.stdout, TextIOWrapper):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = ArgumentParser(description=(__doc__ or "").splitlines()[0])
    _ = parser.add_argument("--root", type=Path, help="repository root (default: this checkout)")
    _ = parser.add_argument("files", nargs="*", help="pages relative to the root (default: every doc)")
    args = Options()
    _ = parser.parse_args(namespace=args)
    files = args.files or [
        *(["readme.md"] if (args.root / "readme.md").is_file() else []),
        *(f"docs/{path.name}" for path in sorted((args.root / "docs").glob("*.md"))),
        *(f"docs/es/{path.name}" for path in sorted((args.root / "docs/es").glob("*.md"))),
    ]
    print("| Page | Language | Words | Words/sentence | Score |")
    print("| --- | --- | --- | --- | --- |")
    for name in files:
        language = "es" if name.startswith("docs/es/") else "en"
        try:
            score = measure((args.root / name).read_text(encoding="utf-8"), language)
        except OSError as error:
            parser.exit(1, f"{error}\n")
        print(f"| `{name}` | {language} | {score.words} | {score.words_per_sentence:.1f} | {score.value:.1f} |")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
