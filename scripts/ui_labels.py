#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["markdown-it-py==4.0.0"]
# ///
"""Check that every bold UI label in the docs exists in the app's catalog.

A bold span (`**…**` or `__…__`) in `readme.md` or `docs/*.md` must match a
value of the English catalog in `cmd/gui/frontend/src/lib/i18n.ts`; one in
`docs/es/*.md` must match the Spanish catalog. Code spans and code blocks are
never bold labels. Three kinds of span are not labels and are skipped:

- a run-in heading, whose text ends in `:`, `.` or `?` inside the bold;
- an icon, a span without letters (`✕`, `⋯`, `+`);
- a key or chord, such as `Esc`, `Tab`, `Ctrl+B`, `⌘B`, `Shift+→` or `Mayús+Tab`.

A span may quote a menu path (`A → B`, `A › B`) or a composed label
(`N local changes · protected`): each part must then be a label. Catalog
values are compared without a trailing ellipsis or colon; a `{placeholder}`
matches one to four words, such as `N`, and may be left out with its
brackets or colon when it ends the value. A tooltip such as
`Preferred — shown in the launcher submenu` also matches its part before
the dash.

`docs/.ui-labels-ignore` lists the bold texts that are not Gitbox labels,
one per line, and `file: <path>` lines exclude a whole file. An entry that
matches nothing is reported, so the list cannot go stale.
"""

import re
import sys
from argparse import ArgumentParser, Namespace
from dataclasses import dataclass, field
from io import TextIOWrapper
from pathlib import Path

from markdown_it import MarkdownIt

CATALOG = "cmd/gui/frontend/src/lib/i18n.ts"
IGNORE = "docs/.ui-labels-ignore"
LANGUAGE_NAMES = {"en": "English", "es": "Spanish"}

ENTRY = re.compile(r"""^\s+'([^']+)':\s+(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"),\s*$""")
BLOCK = re.compile(r"^  (en|es): \{$")
PLACEHOLDER = re.compile(r"\{[A-Za-z0-9_]+\}")
TRAILING_PLACEHOLDER = re.compile(r"\s*(?:\(\{[A-Za-z0-9_]+\}\)|:\s*\{[A-Za-z0-9_]+\}|\{[A-Za-z0-9_]+\})\s*$")
WORDS = r"\S+(?: \S+){0,3}"
PATH = re.compile(r" [→›] ")
PARTS = re.compile(r" · ")
KEY_NAMES = {
    "esc", "enter", "intro", "tab", "space", "espacio", "home", "inicio", "end", "fin", "mayús",
    "ctrl", "shift", "alt", "option", "cmd", "⌘", "click", "clic", "←", "→", "↑", "↓",
}


def normalize(text: str) -> str:
    text = re.sub(r"\s+", " ", text).strip()
    text = text.removeprefix("· ")
    while text and text[-1] in "…:." or text.endswith("..."):
        text = text.removesuffix("...").rstrip("…:.").rstrip()
    return text


def is_key(text: str) -> bool:
    parts = [part for part in re.split(r"[+-]|(?<=⌘)", text) if part]
    return bool(parts) and all(
        part.lower() in KEY_NAMES or re.fullmatch(r"F\d{1,2}|[A-Z0-9]", part) for part in parts
    )


@dataclass
class Catalog:
    exact: set[str] = field(default_factory=set)
    patterns: list[re.Pattern[str]] = field(default_factory=list)

    def add(self, value: str) -> None:
        value = value.replace("**", "").replace("`", "")
        variants = {value, TRAILING_PLACEHOLDER.sub("", value), value.partition(" — ")[0]}
        for variant in variants:
            text = normalize(variant)
            if not any(char.isalpha() for char in PLACEHOLDER.sub("", text)):
                continue
            if PLACEHOLDER.search(text) is None:
                self.exact.add(text)
            elif sum(char.isalpha() for char in PLACEHOLDER.sub("", text)) >= 3:
                literal = (re.escape(part) for part in PLACEHOLDER.split(text))
                self.patterns.append(re.compile("^" + WORDS.join(literal) + "$"))

    def has(self, text: str) -> bool:
        return text in self.exact or any(pattern.match(text) for pattern in self.patterns)

    def accepts(self, label: str) -> bool:
        for segment in PATH.split(label):
            segment = normalize(segment)
            if self.has(segment):
                continue
            if not all(self.has(normalize(part)) for part in PARTS.split(segment)):
                return False
        return True


def read_catalogs(path: Path) -> dict[str, Catalog]:
    catalogs: dict[str, Catalog] = {}
    current: str | None = None
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if block := BLOCK.match(line):
            current = block.group(1)
            catalogs[current] = Catalog()
        elif current is not None and line.startswith("  }"):
            current = None
        elif current is not None:
            if entry := ENTRY.match(line):
                value = entry.group(2) if entry.group(2) is not None else entry.group(3)
                catalogs[current].add(re.sub(r"\\(.)", r"\1", value))
            elif line.strip() and not line.strip().startswith("//"):
                raise ValueError(f"{path.name}:{number}: unreadable catalog line; update {Path(__file__).name}")
    for language in LANGUAGE_NAMES:
        if language not in catalogs or not catalogs[language].exact:
            raise ValueError(f"{path.name}: the {LANGUAGE_NAMES[language]} catalog is missing or empty")
    return catalogs


def bold_spans(source: str, parser: MarkdownIt) -> list[tuple[str, int]]:
    spans: list[tuple[str, int]] = []
    for token in parser.parse(source):
        if token.type != "inline" or token.map is None:
            continue
        line, depth, start, parts = token.map[0] + 1, 0, 0, list[str]()
        for child in token.children or []:
            if child.type == "strong_open":
                if depth == 0:
                    start, parts = line, []
                depth += 1
            elif child.type == "strong_close":
                depth -= 1
                if depth == 0:
                    spans.append((re.sub(r"\s+", " ", "".join(parts)).strip(), start))
            elif child.type in {"softbreak", "hardbreak"}:
                line += 1
                if depth:
                    parts.append(" ")
            elif depth and child.type in {"text", "code_inline"}:
                parts.append(child.content)
    return spans


def is_label(text: str) -> bool:
    if text.endswith(("…", "...")):
        return True
    if text[-1:] in {":", ".", "?"}:
        return False
    return any(char.isalpha() for char in text) and not is_key(text)


def read_ignore(path: Path) -> tuple[dict[str, int], dict[str, int]]:
    texts: dict[str, int] = {}
    files: dict[str, int] = {}
    if not path.is_file():
        return texts, files
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        entry = line.strip()
        if not entry or entry.startswith("#"):
            continue
        if entry.startswith("file:"):
            files[entry.removeprefix("file:").strip()] = number
        else:
            texts[entry] = number
    return texts, files


def check(root: Path) -> list[str]:
    catalogs = read_catalogs(root / CATALOG)
    ignored, skipped = read_ignore(root / IGNORE)
    documents = [(root / "readme.md", "en")] if (root / "readme.md").is_file() else []
    documents += [(path, "en") for path in sorted((root / "docs").glob("*.md"))]
    documents += [(path, "es") for path in sorted((root / "docs/es").glob("*.md"))]
    parser = MarkdownIt().enable(["table", "strikethrough"])
    findings: list[str] = []
    used: set[str] = set()
    paths = {path.relative_to(root).as_posix() for path, _ in documents}
    for path, language in documents:
        name = path.relative_to(root).as_posix()
        if name in skipped:
            continue
        for text, line in bold_spans(path.read_text(encoding="utf-8"), parser):
            if not is_label(text):
                continue
            if text in ignored:
                used.add(text)
            elif not catalogs[language].accepts(text):
                findings.append(f"{name}:{line}: bold label not in the {LANGUAGE_NAMES[language]} catalog: {text}")
    findings.extend(
        f"{IGNORE}:{number}: stale entry, no bold label uses it: {text}"
        for text, number in ignored.items() if text not in used
    )
    findings.extend(
        f"{IGNORE}:{number}: stale entry, no such document: {name}"
        for name, number in skipped.items() if name not in paths
    )
    return findings


class Options(Namespace):
    root: Path = Path(__file__).resolve().parents[1]


def main() -> int:
    if isinstance(sys.stdout, TextIOWrapper):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = ArgumentParser(description=__doc__.splitlines()[0])
    _ = parser.add_argument("--root", type=Path, help="repository root (default: this checkout)")
    args = Options()
    _ = parser.parse_args(namespace=args)
    try:
        findings = check(args.root)
    except (OSError, ValueError) as error:
        parser.exit(1, f"{error}\n")
    for finding in findings:
        print(finding)
    return int(bool(findings))


if __name__ == "__main__":
    raise SystemExit(main())
