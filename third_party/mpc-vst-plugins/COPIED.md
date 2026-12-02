# Copied: mpc-vst-plugins skin tools

From [sd88me/mpc-vst-plugins](https://github.com/sd88me/mpc-vst-plugins) at `3845bea9db227a01811f30fbe8d6bbd840b58c0f`,
MIT licence (`LICENSE`, Copyright (c) 2026 sd88me). Only the files that `build_sdk.sh` uses:

- `tools/gen_vst.py`, `tools/params.py`, `tools/shadow_skin.py`, `tools/skin_assets.py`, `tools/skin_check.py`,
  `tools/xpl.py`: the skin generator (it also writes `params.h`).
- `tools/shadow_art.c` and `tools/vendor/force-shadow/`: the skin artwork renderer (from sd88me/force-shadow, MIT; see
  its `README.md`).
- `wrapper/engine.h`: the engine interface that `src/engine.cc` and `src/sdk_vst.cc` use.

Local change: `tools/shadow_skin.py` has the knob option `labels=side` and the list option `tcolor_on=` (made for the
Meta4MPCXXL Gen2 layout). The other files are unchanged.
