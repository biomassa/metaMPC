#!/usr/bin/env python3
"""Write metaMPC FX's parameter list and layout from metaMPC's (one source for both plugins).

    python3 tools/fx_variant.py <out dir>

metaMPC FX has no Direct CV. From params.gen2.json it drops every parameter marked "inst_only" and gives a parameter
its "fx_options" in place of "options" (cv_mode: no "Direct"). From layout.gen2.conf it drops the [tab CV OUT] section
and gives the SETUP CV OUT option row its three-option size (FX_LINES).
Writes <out dir>/params.fx.json and <out dir>/layout.fx.conf (fx/gen2/vst.json names them).
"""
import json
import os
import re
import sys

ROOT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
INST_TABS = {"CV OUT"}
# layout lines that differ on FX: metaMPC's CV OUT row has 4 options (150 px each), metaMPC FX's 3 (210 px each)
FX_LINES = {'enum_h cx=613 cy=450 label="" key=cv_mode sw=150 sh=60': 'enum_h cx=625 cy=450 label="" key=cv_mode sw=210 sh=60'}


def main():
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    src = json.load(open(os.path.join(ROOT, "params.gen2.json"), encoding="utf-8"))
    params = []
    for p in src["params"]:
        if p.get("inst_only"):
            continue
        p = dict(p)
        if "fx_options" in p:
            p["options"] = p.pop("fx_options")
        params.append(p)
    src["params"] = params
    with open(os.path.join(out, "params.fx.json"), "w", encoding="utf-8") as f:
        json.dump(src, f, indent=2, ensure_ascii=False)
        f.write("\n")

    lines, keep = [], True
    for line in open(os.path.join(ROOT, "layout.gen2.conf"), encoding="utf-8"):
        m = re.match(r"\s*\[tab (.+)\]\s*$", line)
        if m:
            keep = m.group(1).strip() not in INST_TABS
        if keep:
            lines.append(FX_LINES.get(line.rstrip("\n"), line.rstrip("\n")) + "\n")
    with open(os.path.join(out, "layout.fx.conf"), "w", encoding="utf-8") as f:
        f.writelines(lines)
    missing = [k for k in FX_LINES if not any(l.rstrip("\n") == FX_LINES[k] for l in lines)]
    if missing:
        sys.exit("fx_variant: layout.gen2.conf no longer has: %s (update FX_LINES)" % "; ".join(missing))
    print("fx_variant: %d params, layout without %s" % (len(params), ", ".join(sorted(INST_TABS))))


if __name__ == "__main__":
    main()
