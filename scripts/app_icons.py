#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["resvg-py==0.5.0", "pillow>=11"]
# ///
"""Render the app icons from assets/appicon.svg.

Writes three files:

- assets/appicon.png: 1024x1024, the macOS and Linux icon. The tile sits on
  Apple's icon grid (824 px, centred), so it matches other apps in the Dock.
- assets/icon.ico: the Windows icon, with the tile edge to edge at every size
  Windows asks for, each rendered from the SVG rather than downscaled.
- scripts/appimage/gitbox.png: 512x512, the AppImage icon, same layout as
  appicon.png.

Usage: uv run scripts/app_icons.py
"""

import io
import sys
from pathlib import Path

import resvg_py
from PIL import Image

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "assets" / "appicon.svg"
APPICON = ROOT / "assets" / "appicon.png"
ICO = ROOT / "assets" / "icon.ico"
APPIMAGE = ROOT / "scripts" / "appimage" / "gitbox.png"

ICO_SIZES = (16, 20, 24, 32, 40, 48, 64, 128, 256)
APPLE_TILE = 824 / 1024  # macOS icon grid: the tile's share of the canvas


def render(svg: str, size: int) -> Image.Image:
    png = resvg_py.svg_to_bytes(svg_string=svg, width=size, height=size)
    return Image.open(io.BytesIO(bytes(png))).convert("RGBA")


def on_grid(svg: str, size: int) -> Image.Image:
    tile = round(size * APPLE_TILE)
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    offset = (size - tile) // 2
    canvas.alpha_composite(render(svg, tile), (offset, offset))
    return canvas


def main() -> None:
    if not SOURCE.is_file():
        sys.exit(f"missing {SOURCE}")
    svg = SOURCE.read_text(encoding="utf-8")

    on_grid(svg, 1024).save(APPICON, optimize=True)
    on_grid(svg, 512).save(APPIMAGE, optimize=True)

    frames = [render(svg, s) for s in ICO_SIZES]
    largest = frames[-1]
    largest.save(ICO, format="ICO", sizes=[(s, s) for s in ICO_SIZES], append_images=frames[:-1])

    for path in (APPICON, APPIMAGE, ICO):
        print(f"wrote {path.relative_to(ROOT).as_posix()}")


if __name__ == "__main__":
    main()
