#!/usr/bin/env python3
"""Finish the built skin: every baked word in Helvetica, in the blackdingus seqs' style.

    python3 tools/post_skin.py "<skin dir>/Plugin Skins" "<plugin name>"

The pages show no plugin name. MPC draws live text only in Titillium Web or Roboto (mpc-vst-plugins docs/NOTES.md "Skin fonts"); shadow_art bakes
static text in a small bitmap font. So this script draws, into the skin's images, in the seqs' picture font (Helvetica on
macOS, DejaVu Sans on Linux: sdk/plugins/common/skin_ui.py FONT_PATHS):
  - the SETUP and CV OUT pages' headings, labels and help lines (TEXTS below), in TEXT_C;
  - the option captions of every option row (sh_seg_<key>_<n>_<on|off>.png) and every button caption
    (sh_btn_<key>_<LABEL>_<on|off>.png) and every popup option (its images, found in TUI.json), CAPTION_PX or smaller to
    fit the box, on square boxes: selected amber ON_C with DARK_C text, else OFF_C with LIGHT_C text. A button with its
    own colour (PANIC, red) keeps it, a little lighter while pressed.
"""
import json
import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "third_party", "mpc-vst-plugins", "tools"))
import shadow_skin  # noqa: E402  (the layout parser and widget geometry)

from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
FONT_PATHS = ["/System/Library/Fonts/Helvetica.ttc", "/System/Library/Fonts/HelveticaNeue.ttc",
              "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"]   # the seqs' picture fonts
SANS = next((f for f in FONT_PATHS if os.path.exists(f)), FONT_PATHS[-1])
# the seqs' colours (sdk/plugins/common/skin_ui.py)
ON_C, OFF_C, DARK_C, LIGHT_C = (0xd9, 0xa6, 0x4d), (0x3a, 0x3a, 0x3c), (0x1e, 0x1d, 0x1e), (0xe4, 0xe4, 0xe6)
BOX_C, LINE_C = (0x26, 0x26, 0x28), (0x6a, 0x6a, 0x6c)   # fields and readouts: box, 2 px border
Y_OFF = 86   # layout y - skin y
TEXT_C = (0xff, 0xff, 0xff)   # headings and help lines
INK = LIGHT_C
DIM = TEXT_C
SS = 4
CAPTION_PX = 28   # option and button captions (SETUP)

# page index -> [(x, y, anchor, size, colour, text)], skin pixels (layout.conf y - 86)
# SETUP: the row headings (26 px) at the left of each row, then the help lines (24 px)
TEXTS = {
    1: [
        (24, 148, "lm", 26, DIM, "OUTPUT"),
        (24, 256, "lm", 26, DIM, "MIDI TO PATCH INPUTS", 276),   # 276: shrinks to end before the OFF option (x 308)
        (24, 364, "lm", 26, DIM, "CV OUT"),
        (24, 472, "lm", 26, DIM, "WI-FI RECEIVE"),
        (24, 552, "lm", 24, DIM, "Patches: a metaMPC folder on internal storage, an SD card or USB, then RESCAN."),
        (24, 578, "lm", 24, DIM, "KEYS: Gate In 1 gate, Gate In 2 trigger, In 3 pitch, In 4 velocity."),
        (24, 604, "lm", 24, DIM, "PADS: notes 36-43 gate Gate In 1-2, In 3-6, In 1-2."),
    ],
    # CV OUT (metaMPC only): CV TRACK, then per jack row its heading and the two output labels, then the help line
    2: [(24, 50, "lm", 26, DIM, "CV TRACK")]
       + [t for r in range(4) for t in (
           (24, 150 + 105 * r, "lm", 26, DIM, "CV %d/%d" % (r + 1, r + 5)),
           (128, 150 + 105 * r, "lm", 26, DIM, "CV %d" % (r + 1)),
           (678, 150 + 105 * r, "lm", 26, DIM, "CV %d" % (r + 5)))]
       + [(24, 610, "lm", 24, DIM, "Patch to the hub's Out 3-8 in VCV. The jacks give 0 to 5 V.")],
}


def font(path, px):
    return ImageFont.truetype(path, int(px * SS))


def draw_text(im, x, y, anchor, size, colour, text, path=SANS, room=None):
    """Text drawn 4x larger on a transparent layer, scaled down and composited (smooth edges). Shrinks to stay
    inside the page (a left-anchored line may not pass the right edge less 12 px)."""
    d0 = ImageDraw.Draw(im)
    room = min(room or im.width, (im.width - 12 - x) if anchor == "lm" else min(x, im.width - x) * 2 - 24)
    while size > 14 and d0.textlength(text, font=font(path, size)) / SS > room:
        size -= 1
    f = font(path, size)
    w = int(d0.textlength(text, font=f) / SS) + 8
    h = int(size * 1.6) + 8
    layer = Image.new("RGBA", (w * SS, h * SS), (0, 0, 0, 0))
    ImageDraw.Draw(layer).text((w * SS // 2, h * SS // 2), text, font=f, fill=colour + (255,), anchor="mm")
    layer = layer.resize((w, h), Image.LANCZOS)
    if anchor == "lm":
        ox = x
    else:
        ox = x - w // 2
    im.alpha_composite(layer, (int(ox - (4 if anchor == "lm" else 0)), int(y - h // 2)))


def fit_size(texts, w, h):
    """The caption size at which every text of a selector fits a w x h button (user 2026-12-16: one size per row)."""
    d = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    size = min(h * 0.58, CAPTION_PX)
    while any(d.textlength(t, font=font(SANS, size)) > (w - 16) * SS for t in texts) and size > 12:
        size -= 1
    return size


def caption(path, text, fill, ink, size=None):
    """size: the selector's common size (fit_size); None = fit this text alone (single buttons)."""
    im = Image.open(path).convert("RGBA")
    w, h = im.size
    plate = Image.new("RGBA", (w * SS, h * SS), (0, 0, 0, 0))
    d = ImageDraw.Draw(plate)
    d.rectangle((0, 0, w * SS - 1, h * SS - 1), fill=fill + (255,))
    if size is None:
        size = fit_size([text], w, h)
    d.text((w * SS // 2, h * SS // 2), text, font=font(SANS, size), fill=ink + (255,), anchor="mm")
    base = Image.new("RGBA", (w, h), im.getpixel((0, 0))[:3] + (255,))
    base.alpha_composite(plate.resize((w, h), Image.LANCZOS))
    base.convert("RGB").save(path)


def box(d, x, y, w, h):
    d.rectangle((x, y, x + w - 1, y + h - 1), fill=BOX_C, outline=LINE_C, width=2)


def triangle(d, cx, cy, size, right, colour):
    """A filled triangle pointing left or right (the stepper arrows), size = its height."""
    hw = size * 0.45
    pts = [(cx - hw / 2, cy - size / 2), (cx + hw / 2, cy), (cx - hw / 2, cy + size / 2)] if right else \
          [(cx + hw / 2, cy - size / 2), (cx - hw / 2, cy), (cx + hw / 2, cy + size / 2)]
    d.polygon(pts, fill=colour)


def boxes(skin, name):
    """The seqs' square boxes in place of shadow_art's: field and readout boxes on each page (with the popup field's
    triangle), the stepper arrow buttons, the list tiles."""
    layout = os.path.join(ROOT, "fx", "gen2", "build", "layout.fx.conf") if name.endswith(" FX") else \
        os.path.join(ROOT, "layout.gen2.conf")
    tabs, _ = shadow_skin.parse_layout(layout)
    for t, tab in enumerate(tabs):
        p = os.path.join(skin, "sh_bg_%d.png" % t)
        im = Image.open(p).convert("RGBA")
        d = ImageDraw.Draw(im)
        for w in tab["widgets"]:
            k = w["kind"]
            if k in ("readout", "popup"):
                x, y = w["cx"] - w["w"] // 2, w["cy"] - w["h"] // 2 - Y_OFF
                box(d, x, y, w["w"], w["h"])
                if k == "popup":   # the "opens a list" triangle (shadow_skin draws it in accent=)
                    a = w.get("accent", "e4e4e6")
                    tx, ty = w["cx"] + w["w"] // 2 - 22, w["cy"] - Y_OFF
                    d.polygon([(tx - 8, ty - 4), (tx + 8, ty - 4), (tx, ty + 5)], fill="#" + a)
            elif k == "stepper":
                (ax, ay, aw, ah), (bx, _, _, _) = shadow_skin.stepper_arrows(w)
                box(d, ax + aw, ay - Y_OFF, bx - ax - aw, ah)
                for side, (sx, sy, sw, sh) in zip(("prev", "next"), shadow_skin.stepper_arrows(w)):
                    ap = os.path.join(skin, "sh_arrow_%d_%s_%s.png" % (t, w["key"], side))
                    if os.path.exists(ap):
                        a = Image.new("RGB", Image.open(ap).size, OFF_C)
                        triangle(ImageDraw.Draw(a), a.width / 2, a.height / 2, a.height * 0.42, side == "next", LIGHT_C)
                        a.save(ap)
        im.convert("RGB").save(p)
    for f in os.listdir(skin):
        m = re.fullmatch(r"sh_tile_(\d+)x(\d+)_(on|off)\.png", f)
        if m:
            w, h = int(m.group(1)), int(m.group(2))
            a = Image.new("RGB", (w, h), ON_C if m.group(3) == "on" else BOX_C)
            if m.group(3) == "off":
                box(ImageDraw.Draw(a), 0, 0, w, h)
            a.save(os.path.join(skin, f))


def main():
    skin, name = sys.argv[1], sys.argv[2]
    boxes(skin, name)
    params = {p["key"]: p for p in json.load(open(os.path.join(ROOT, "params.gen2.json")))["params"]}
    files = sorted(os.listdir(skin))

    pages = [f for f in files if re.fullmatch(r"sh_bg_\d+\.png", f)]
    if not pages:
        sys.exit("post_skin: no page backgrounds in %s" % skin)
    for f in pages:
        n = int(f[6:-4])
        p = os.path.join(skin, f)
        im = Image.open(p).convert("RGBA")
        for (x, y, anchor, size, colour, text, *room) in TEXTS.get(n, []):
            draw_text(im, x, y, anchor, size, colour, text, room=room[0] if room else None)
        im.convert("RGB").save(p)

    segs = btns = 0
    for f in files:
        m = re.fullmatch(r"sh_seg_(.+)_(\d+)_(on|off)\.png", f)
        if m and m.group(1) in params:
            opts = params[m.group(1)].get("options") or []
            i = int(m.group(2))
            if i < len(opts):
                on = m.group(3) == "on"
                w, h = Image.open(os.path.join(skin, f)).size
                caption(os.path.join(skin, f), opts[i].upper(), ON_C if on else OFF_C, DARK_C if on else INK,
                        fit_size([o.upper() for o in opts], w, h))   # one size for the whole row
                segs += 1
            continue
        m = re.fullmatch(r"sh_btn_(.+?)_([A-Z0-9_]+)_(on|off)\.png", f)
        if m:
            p = os.path.join(skin, f)
            im = Image.open(p).convert("RGB")
            fill = im.getpixel((im.width // 2, 4))
            own = fill[0] > fill[1] + 60   # a button with its own colour (color=, PANIC red)
            on = m.group(3) == "on"
            if own:
                caption(p, m.group(2).replace("_", " "), tuple(min(255, c + 50) for c in fill) if on else fill, INK)
            else:
                caption(p, m.group(2).replace("_", " "), ON_C if on else OFF_C, DARK_C if on else INK)
            btns += 1
    # popup options: TUI.json's "shPopOpt_<tab>_<key>_<n>" components hold a Button with the option's on/off images
    pops = 0
    tui = json.load(open(os.path.join(skin, "TUI.json"), encoding="utf-8"))   # duplicate "version" keys: last wins, fine
    done = set()

    def buttons(o):
        if isinstance(o, dict):
            if "onImage" in o and "offImage" in o:
                yield o["onImage"], o["offImage"]
            for v in o.values():
                yield from buttons(v)
        elif isinstance(o, list):
            for v in o:
                yield from buttons(v)

    for d in tui["pageData"]["componentDefinitions"]["localComponentDefinitions"]:
        m = re.fullmatch(r"shPopOpt_\d+_(.+)_(\d+)", d["key"])
        if not m:
            continue
        opts = params.get(m.group(1), {}).get("options") or []
        i = int(m.group(2))
        for on_img, off_img in buttons(d["value"]):
            if i >= len(opts) or on_img in done:
                continue
            done.add(on_img)
            w, h = Image.open(os.path.join(skin, on_img)).size
            sz = fit_size([o.upper() for o in opts], w, h)   # one size for the whole list
            caption(os.path.join(skin, on_img), opts[i].upper(), ON_C, DARK_C, sz)
            caption(os.path.join(skin, off_img), opts[i].upper(), OFF_C, INK, sz)
            pops += 1
    print("post_skin: %s; %d option, %d button and %d popup captions" % (", ".join(pages), segs, btns, pops))


if __name__ == "__main__":
    main()
