#!/usr/bin/env python3
"""Draw metaMPC's Instruments-browser tiles (270 x 110): art/tile.png and art/tile_fx.png.

    python3 tools/make_art.py        (macOS only: it uses the system's Helvetica)

Black, the plugin name in Helvetica Regular, and a band of six horizontal stripes across the full width at the bottom
edge, in the MetaModule hub's knob colours A-F (red, yellow, cyan, pink, orange, green, top to bottom).

Helvetica is a commercial font and is not in this repository. The tiles are committed PNGs, so build_sdk.sh does not
run this script and builds on any machine. Run it on a Mac when the tiles must change, and commit the PNGs.

Changed for metaMPC by Amos Troitski, 2026: Helvetica and the stripe band replace L'Cronx's Saira Stencil One name and
the row of knob-colour dots.
"""
import os

from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
HELVETICA = "/System/Library/Fonts/Helvetica.ttc"   # face 0 = Regular
HUB = ["#e5352b", "#f2d11b", "#1fc3d6", "#e05aa0", "#f5843a", "#3fb04a"]   # A-F, as tools/knob_art.py
STRIPE = 3   # px per stripe


def font(size):
    return ImageFont.truetype(HELVETICA, size, index=0)


def tile(name, sub, out):
    s = 4
    im = Image.new("RGB", (270 * s, 110 * s), "#0e0e0e")
    d = ImageDraw.Draw(im)
    size = 46 * s
    f = font(size)
    while d.textlength(name, font=f) > 250 * s:
        size -= s
        f = font(size)
    d.text((135 * s, 40 * s), name, font=f, fill="#ffffff", anchor="mm")
    if sub:
        d.text((135 * s, 72 * s), sub, font=font(20 * s), fill="#bdbdbd", anchor="mm")
    y0 = 110 - len(HUB) * STRIPE
    for i, c in enumerate(HUB):
        d.rectangle((0, (y0 + i * STRIPE) * s, 270 * s - 1, (y0 + (i + 1) * STRIPE) * s - 1), fill=c)
    im.resize((270, 110), Image.LANCZOS).save(out)


if __name__ == "__main__":
    if not os.path.exists(HELVETICA):
        raise SystemExit("make_art: %s not found (run this on macOS)" % HELVETICA)
    tile("metaMPC", "", os.path.join(ROOT, "art", "tile.png"))
    tile("metaMPC", "FX", os.path.join(ROOT, "art", "tile_fx.png"))
    print("art/tile.png, art/tile_fx.png")
