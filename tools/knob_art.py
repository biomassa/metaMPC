#!/usr/bin/env python3
"""Replace the skin's knob filmstrips with metaMPC's knob: a Rogan RB-67 style knob (no skirt) seen from above.

    python3 tools/knob_art.py "<skin dir>/Plugin Skins"

gen_vst.py writes one filmstrip per knob radius (sh_knob_r<R>.png: 128 square frames of 2R+10 px, stacked down,
minimum first). layout.conf gives every Q-Link slot its own radius, and this redraws each strip in that slot's colour:
a fluted plastic body (FLUTES shallow cuts in its edge), a spun-aluminium cap on top with a black indicator line, a
soft shadow below it, and the 11-tick scale around it, on the panel's black. The line sweeps 300 degrees, the scale's
range. Keep R <= 58 (a 59 strip is 16384 px tall, which MPC draws misaligned).

Changed for metaMPC by Amos Troitski, 2026: the Rogan RB-67 style knob replaces L'Cronx's Davies 1900H knob.
"""
import math
import os
import sys

from PIL import Image, ImageDraw, ImageFilter

FRAMES = 128
SS = 4                      # supersampling
SWEEP = math.radians(300)   # -150 .. +150 degrees
PANEL = (0x1e, 0x1d, 0x1e)   # the page background (layout theme_bg)
TICK = (138, 138, 138)
FLUTES = 24
CAP = 0.72              # cap radius / body radius
LINE = (17, 17, 17)     # the indicator line on the cap

# radius in layout.conf -> (face colour, rim/notch shade, face radius px)
KNOBS = {
    58: ("#e5352b", "#a8221a", 45),   # Q-Link 1 red
    57: ("#f5843a", "#b8561a", 45),   # 2 orange
    56: ("#f2d11b", "#ad940c", 45),   # 3 yellow
    55: ("#3fb04a", "#267a2f", 45),   # 4 green
    54: ("#2f7de1", "#1d5aa8", 45),   # 5 blue
    53: ("#8a4fd8", "#6236a3", 45),   # 6 purple
    52: ("#e05aa0", "#a83a73", 45),   # 7 pink
    51: ("#e8e8e8", "#a8a8a8", 45),   # 8 light grey
    50: ("#ffffff", "#bdbdbd", 44),   # SETUP page
    46: ("#ffffff", "#bdbdbd", 34),   # Gen2 SETUP page (layout.gen2.conf): white, PATCH knob size
    # Gen2 layout (layout.gen2.conf): 12 smaller knobs in the MetaModule hub's colours, A-F and again u-z
    # (face 34 px in strips of 90-100 px, 22 px in strips of 70-80 px; the radius picks the colour)
    45: ("#e5352b", "#a8221a", 34),   # A / u red
    44: ("#f2d11b", "#ad940c", 34),   # B / v yellow
    43: ("#1fc3d6", "#138899", 34),   # C / w cyan
    42: ("#e05aa0", "#a83a73", 34),   # D / x pink
    41: ("#f5843a", "#b8561a", 34),   # E / y orange
    40: ("#3fb04a", "#267a2f", 34),   # F / z green
    # the hub's small knobs u-z on knob-set pages
    35: ("#e5352b", "#a8221a", 22),   # u red
    34: ("#f2d11b", "#ad940c", 22),   # v yellow
    33: ("#1fc3d6", "#138899", 22),   # w cyan
    32: ("#e05aa0", "#a83a73", 22),   # x pink
    31: ("#f5843a", "#b8561a", 22),   # y orange
    30: ("#3fb04a", "#267a2f", 22),   # z green
}


def fluted(cx, cy, r, rot):
    """The body outline: a circle with FLUTES shallow, rounded cuts."""
    pts = []
    dep = 0.06 * r
    for i in range(1440):
        t = i / 1440 * 2 * math.pi
        rr = r - dep * (0.5 - 0.5 * math.cos(FLUTES * (t - rot))) ** 4
        pts.append((cx + math.sin(t) * rr, cy - math.cos(t) * rr))
    return pts


def frame(size, face, rim, fr, value):
    S = size * SS
    c = S / 2
    r = fr * SS
    ang = -SWEEP / 2 + SWEEP * value
    im = Image.new("RGB", (S, S), PANEL)
    d = ImageDraw.Draw(im)
    # scale: 11 ticks, the 1st, 6th and 11th longer
    for j in range(11):
        a = -SWEEP / 2 + SWEEP * j / 10
        r0 = (fr + 4) * SS
        r1 = (fr + (10 if j % 5 == 0 else 8)) * SS
        r1 = min(r1, c - SS)
        d.line((c + math.sin(a) * r0, c - math.cos(a) * r0, c + math.sin(a) * r1, c - math.cos(a) * r1),
               fill=TICK, width=int((3 if j % 5 == 0 else 2) * SS))
    # shadow: a disc, offset down-right, blurred
    sh = Image.new("L", (S, S), 0)
    ImageDraw.Draw(sh).ellipse((c - r + 3 * SS, c - r + 4 * SS, c + r + 3 * SS, c + r + 4 * SS), fill=150)
    sh = sh.filter(ImageFilter.GaussianBlur(2.5 * SS))
    im = Image.composite(Image.new("RGB", (S, S), (0, 0, 0)), im, sh)
    d = ImageDraw.Draw(im)
    # fluted body, with a darker edge; the flutes turn with the knob
    d.polygon(fluted(c, c, r, ang), fill=rim)
    d.polygon(fluted(c, c, r - 1.5 * SS, ang), fill=face)
    # spun-aluminium cap: fine concentric rings, lighter towards the edge
    cr = r * CAP
    i = cr
    while i > 0:
        t = i / cr
        g = int(175 + 45 * t + 10 * math.sin(i * 0.9 / SS * 4))
        d.ellipse((c - i, c - i, c + i, c + i), fill=(g, g, min(255, g + 4)))
        i -= SS
    d.ellipse((c - cr, c - cr, c + cr, c + cr), outline=(110, 110, 115), width=SS)
    # indicator line on the cap
    s, k = math.sin(ang), -math.cos(ang)
    w = max(2.0, fr * 0.12) * SS
    d.line((c + s * cr * 0.15, c + k * cr * 0.15, c + s * (cr - 2 * SS), c + k * (cr - 2 * SS)), fill=LINE, width=int(w))
    return im.resize((size, size), Image.LANCZOS)


def build(path, radius):
    face, rim, fr = KNOBS[radius]
    old = Image.open(path)
    size = old.width
    if old.height != size * FRAMES:
        sys.exit("%s: expected %d frames of %d px" % (path, FRAMES, size))
    strip = Image.new("RGB", (size, size * FRAMES), PANEL)
    for i in range(FRAMES):
        strip.paste(frame(size, face, rim, fr, i / (FRAMES - 1)), (0, i * size))
    strip.save(path)


def main():
    skin = sys.argv[1]
    done = []
    for name in sorted(os.listdir(skin)):
        if name.startswith("sh_knob_r") and name.endswith(".png"):
            r = int(name[len("sh_knob_r"):-4])
            if r not in KNOBS:
                sys.exit("knob_art: no knob for radius %d (layout.conf radii pick the colour)" % r)
            build(os.path.join(skin, name), r)
            done.append(r)
    print("knob_art: radii", done)


if __name__ == "__main__":
    main()
