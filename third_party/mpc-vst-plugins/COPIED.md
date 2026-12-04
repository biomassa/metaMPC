# Copied: mpc-vst-plugins skin tools

From [sd88me/mpc-vst-plugins](https://github.com/sd88me/mpc-vst-plugins) at `3845bea9db227a01811f30fbe8d6bbd840b58c0f`,
MIT licence (`LICENSE`, Copyright (c) 2026 sd88me). Only the files that `build_sdk.sh` uses:

- `tools/gen_vst.py`, `tools/params.py`, `tools/shadow_skin.py`, `tools/skin_assets.py`, `tools/skin_check.py`,
  `tools/xpl.py`: the skin generator (it also writes `params.h`).
- `tools/shadow_art.c` and `tools/vendor/force-shadow/`: the skin artwork renderer (from sd88me/force-shadow, MIT; see
  its `README.md`).
- `wrapper/engine.h`: the engine interface that `src/engine.cc` and `src/sdk_vst.cc` use.

Local changes: `tools/shadow_skin.py` has the knob option `labels=side` and the list option `tcolor_on=` (made for the
Meta4MPCXXL Gen2 layout), the popup option `lead=N` (the first N options on a row of their own above a row-major grid)
and popup field text at 28 px (`POP_FIELD_PX`, was 26) (made for metaMPC's CV OUT page), and the popup options `panel=1`
and `title=` (the list opens as the blackdingus seqs' centred panel: title, X, options in columns of 8; `popup_seq_panel`).
With `qlink_bounds=column`, components leave `hideQLinkBounds` out (was `false`), and the panel takes focus for its
parts and turns off the coarse data wheel, as the seqs' panel. Before these three changes the panel's `true` did not hide
the Q-Link outline on an MPC One G2; after them it does (which change matters is not known). The panel title is a `Name` label with
`WithName[<title>]/Parameter <n>` (a `Text` label was not drawn on the G2). `tools/skin_check.py` follows every handle of a placed component (a panel's options are on its `Sel` handle), not only
`Data`. The other files are unchanged.
