#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = [
#     "pillow==11.3.0",
# ]
# ///
"""PNG helpers for shots.sh.

Usage:
  uv run pngtool.py optimize <dir>          rewrite every PNG under <dir>, smaller
  uv run pngtool.py compare <dirA> <dirB>   fail unless both hold the same PNGs, pixel for pixel

optimize stores each image with a 256-colour palette, without dithering,
so the same capture always gives the same bytes. compare decodes both
sides and compares the pixels, so it does not depend on the encoder.
"""

import sys
from pathlib import Path

from PIL import Image, ImageChops


def pngs(root: Path) -> dict[str, Path]:
    return {str(p.relative_to(root)): p for p in sorted(root.rglob("*.png"))}


def optimize(root: Path) -> int:
    before = after = 0
    for name, path in pngs(root).items():
        before += path.stat().st_size
        with Image.open(path) as img:
            rgb = img.convert("RGB")
        small = rgb.quantize(colors=256, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE)
        small.save(path, optimize=True)
        after += path.stat().st_size
        print(f"  {name}: {path.stat().st_size // 1024} KiB")
    print(f"optimize: {before // 1024} KiB -> {after // 1024} KiB")
    return 0


def compare(a: Path, b: Path) -> int:
    left, right = pngs(a), pngs(b)
    problems = [f"only in {a}: {n}" for n in sorted(left.keys() - right.keys())]
    problems += [f"only in {b}: {n}" for n in sorted(right.keys() - left.keys())]
    for name in sorted(left.keys() & right.keys()):
        with Image.open(left[name]) as x, Image.open(right[name]) as y:
            x, y = x.convert("RGBA"), y.convert("RGBA")
            if x.size != y.size:
                problems.append(f"{name}: size {x.size} vs {y.size}")
                continue
            box = ImageChops.difference(x, y).getbbox(alpha_only=False)
            if box:
                problems.append(f"{name}: pixels differ in {box}")
    same = len(left.keys() & right.keys())
    for p in problems:
        print(f"  DIFF {p}")
    print(f"compare: {same - sum(1 for p in problems if not p.startswith('only'))} of {len(left.keys() | right.keys())} images identical")
    return 1 if problems else 0


def main() -> int:
    args = sys.argv[1:]
    if len(args) == 2 and args[0] == "optimize":
        return optimize(Path(args[1]))
    if len(args) == 3 and args[0] == "compare":
        return compare(Path(args[1]), Path(args[2]))
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
