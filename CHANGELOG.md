# Changelog

This file records all notable changes to metaMPC and metaMPC FX.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

The history before 0.1.0 is the history of Meta4MPCXXL by L'Cronx. It is in the git history of this repository.

## [Unreleased]

## [0.2.0] - 2026-12-21

### Added

- Brand packs (metaMPC only): metaMPC loads more module brands from `/storage/metaMPC/packs/<Brand>/` (`<Brand>.so` and `pack.json`). It reads each `pack.json` when the MPC app starts. It loads a pack only when a patch uses one of its modules. A loaded pack stays in memory until the MPC app stops.
- The status line names the packs that a patch needs: `PACK X FAILED TO LOAD`, `PACK X DOES NOT FIT`, `NEEDS PACK X`. These come before `N MODULES MISSING`, joined with ` + `.
- metaMPC writes `/storage/metaMPC/packs/packs.log` at each start of the MPC app. The log shows the packs found, loaded, not fitting and failed, with the reason.
- `tools/export_list.py`: makes the list of 4ms plugin API symbols that metampc.so exports to packs.
- Offline test `test/test_packs.cc`: status line and log for packs that do not fit or do not load, and the file path rules.
- `kit/`: the brand-pack kit. It builds a MetaModule brand from its own source as a pack for metaMPC (Zig, aarch64, 4ms plugin SDK headers, a link stub of metampc.so). See `kit/README.md`.
- `tools/make_stub.py`: makes the link stub `kit/lib/metampc.so`. `build_sdk.sh` runs it.
- `tools/metapack`: builds MetaModule brands as brand packs and installs them on the MPC (macOS, Linux). See `tools/metapack/README.md`.
- A brand pack finds its own files in its pack folder (`asset::plugin()`).
- A brand writes its own files (`asset::user()`) to `/storage/metaMPC/userFiles/<Brand>/`.
- A module looks for its samples in the folder of the patch file, as on the MetaModule. A path on a drive of the MPC is used as it is.
- Direct CV (metaMPC only): the CV OUT mode Direct sends the hub Out 3-8 to the CV outputs of the MPC through a CV track and paramBridge, without MIDI. One round of values after each audio block, only for outputs that changed by 1 mV or more.
- CV OUT page (metaMPC only): CV TRACK (AUTO or 1-32) with the track found, and for each output CV 1-8 a source (OFF, OUT 3-8) and a map (1:1, ±5, 0-10, ±10). New parameters at the end of the list: CV1 Source to CV8 Source, CV1 Map to CV8 Map, CV Track, CV Track Found. The project keeps the settings.
- The VST2 layer (`src/sdk_vst.cc`) supports popup lists. A pick closes the list. A project restore closes all lists.
- `tools/fx_variant.py`: makes the parameter list and the layout of metaMPC FX from those of metaMPC. `build_sdk.sh` runs it.
- VCV Rack plugin "metaMPC" 2.0.0 (`vcv/`), with the module Direct CV (metaMPC only). In Direct mode, In 1-8 go to CV 1-8 through the Map of each output. An output with no cable uses its Source. The lights are green for +, red for −. The module has no MetaModule version.
- `tools/metapack`: `metapack rack` builds the metaMPC VCV plugin from `vcv/`, at the commit of the metaMPC on the MPC, and adds it to the profile. It builds again only when that commit changes. It uses the VCV Rack SDK 2.6.6, make and the computer's C++ compiler. If the build fails, or if the MPC reports no metaMPC commit, the profile keeps the plugin that was built last. The status line of metapack tells why. `doctor` also checks make and c++.
- Offline test `test/test_direct_module.cc`: a patch with Direct CV through the whole engine, against the fake paramBridge.

### Changed

- New look for metaMPC and metaMPC FX, as the blackdingus seqs: page `1e1d1e`; the selected option, button and list tile amber `d9a64d` with dark text; other options and buttons `3a3a3c` with light text; fields and readouts `262628` with a 2 px `6a6a6c` border; square corners. The words in the pictures are in Helvetica (DejaVu Sans on Linux). PANIC stays red. The knobs keep their design and colours.
- The hub's small knobs u-z on the PATCH page have a 22 px face (was 24 px).
- The lists of the CV OUT page (CV TRACK, CV 1-8 source) open as a panel in the middle of the page, as in the seqs: a title (`CV TRACK`, `CV 1 SOURCE` to `CV 8 SOURCE`), an X, and the options in columns of 8. A pick, the X or a tap outside the panel closes it. The Q-Link frame is hidden while a panel is open. A one-column panel is as wide as its title.
- The SETUP page of metaMPC and metaMPC FX has one row for each function: OUTPUT, MIDI TO PATCH INPUTS, CV OUT, WI-FI RECEIVE. The text is smaller: row headings 26 px, option and button captions 28 px, help lines 24 px. The Level and CV Channel knobs are smaller and show their name and value at their right. Level is on Q-Link bank 1, CV Channel on bank 2.
- The pages of metaMPC and metaMPC FX do not show the plugin name.
- All option captions of one row, and all options of one list panel, have the same text size: the largest size (28 px or less) at which all of them fit. Before, each caption had its own size.
- The status line does not show Direct CV (`metaMPC:DirectCV`) and VCV Scope (`Fundamental:Scope`) as missing modules. `N MODULES` does not count them.
- metaMPC does not load VCV Scope (`Fundamental:Scope`), even when a brand pack has it. It has no page and uses no CPU.
- The status line in Direct mode shows `CV TRACK n`, `CV: NO CV TRACK` or `CV: NO PARAMBRIDGE`.
- Only the patch knobs (K1-K12) are automation targets. The settings are not.
- In Direct mode, the SETUP page does not show the CV Channel knob.
- The parameter "MIDI To Hub Ins" is now "MIDI To Patch Ins". Its id does not change, so projects keep its value.
- The SETUP help lines show the Keys and Pads input maps. The CV Out help line is removed.
- The pack ABI number is in `kit/kit.json`. The build stops if the 4ms commit in `kit/kit.json` is not the vendored commit.
- The Gen2 engine is compiled with default symbol visibility. metampc.so exports the 4ms plugin API, has the soname `metampc.so` and is linked with `-Bsymbolic`. metaMPC FX still exports only `VSTPluginMain`. CPU on the MPC One G2 is the same as 0.1.0 within the measurement noise.

### Removed

- `TESTING.md` is not in the repository. The README does not refer to it.

### Fixed

- `tools/build_engine.py`: a change to the target's common compiler flags did not rebuild the objects.

## [0.1.0] - 2026-12-03

First version of metaMPC, a modified version of Meta4MPCXXL 0.1.2 by L'Cronx.

### Added

- Build for the MPC Gen2 (aarch64): `build_sdk.sh`. It uses the MPC Plugin SDK VST2 interface (`mpc_vst2_abi.h`, `mpc_resources.h`).
- `src/sdk_vst.cc`: the VST2 layer, a C++ port of the mpc-vst-plugins wrapper (`vst2_wrap.c`, MIT, sd88me).
- PATCH page with 12 knob slots in 3 rows of 4, for the 4 Q-Links of the MPC One G2. Q-Link banks 1-3 turn the rows. The top Q-Link of bank 4 turns the page.
- Knob set pages show each hub knob in its own slot and colour: A-F in slots 1-6, u-z in slots 7-12 (smaller knobs).
- The patch library reads the Gen2 internal storage (`/storage`).
- Each plugin folder has the licence texts of all third-party parts in `licenses/`.
- Offline tests run the MPC Plugin SDK host simulator (`host_sim`) on the two plugins.

### Changed

- New name: metaMPC and metaMPC FX (was Meta4MPCXXL and Meta4MPCXXL FX). New vendor: blackdingus (was L'Cronx). New plugin IDs: `mtmd` and `mtfx` (were `M4Pi` and `M4Pf`). Projects saved with Meta4MPCXXL do not load metaMPC.
- The patch folder on each drive is `metaMPC` (was `Meta4MPCXXL`).
- The audio is 32-bit float from the patch to the MPC. It is not clipped (was 16-bit, clipped at 0 dBFS).
- Rogan RB-67 style knobs without a skirt: a fluted body in the slot's colour, a spun-aluminium cap and a black line (were Davies 1900H style knobs). The PATCH page knobs have a 34 px face (12 big knobs) and a 24 px face (the small u-z knobs). All have the full 11-tick scale.
- The plugin name on the panel is in Titillium Web SemiBold (was Saira Stencil One).
- Browser tiles: the name in Helvetica Regular, and a band of six horizontal stripes at the bottom in the hub colours A-F (were the name in Saira Stencil One and a row of eight colour dots). The tiles are committed PNGs. `build_sdk.sh` does not draw them.
- Helper threads (CV Out, the MetaModule task runner) sleep when they have no work (they woke every millisecond). On the MPC One G2 this saves about 2.4 % of one CPU core per instance.
- The 4ms MetaModule code is updated to 4ms/metamodule `3b7e404` (was `8c0922d`, Meta4MPCXXL 0.1.2). This adds Befaco 2.12.0 (Noise Plethora banks D, E and F with 30 new algorithms and a stereo mode, fixes for memory bugs and race conditions, Mixer fixes) and fixes the QPLFO divide-by-zero.
- The copied skin tools of mpc-vst-plugins are in `third_party/mpc-vst-plugins/` (was a git submodule).

### Fixed

- FX: with host blocks other than 128 frames, the plugin reads each input sample before it writes the output sample at the same position. The wrapper wrote the output first, which changed the input when the host processes in place.

### Removed

- The font Saira Stencil One (no longer used).
- The factory patch Djembe4verb (a 4ms default patch). Its output peaks at +13.1 dBFS. 23 factory patches remain.
- The Force and Gen1 (armv7) builds, the mpc-vst-plugins wrapper build, the release script and the release workflow. They are in the git history.
