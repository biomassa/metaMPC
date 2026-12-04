# metaMPC

**metaMPC** and **metaMPC FX** play 4ms MetaModule patches on Akai MPC Gen2 hardware.

> This software was developed with the assistance of a LLM.
>
> **The plugin is in a VERY EARLY DEVELOPMENT STAGE.** Expect bugs, missing features and changes that break saved projects. A plugin bug can freeze the MPC: save your work often.

## Made for the MPC Gen2

- metaMPC is for the Akai MPC **Gen2** standalone devices. These devices have a 64-bit ARM CPU (aarch64).
- It is tested on the **MPC One G2** with MPC OS 3.10.1. It is not tested on the other Gen2 devices (MPC Live III, MPC XL, MPC Key 37 G2).
- It is built with the official [MPC Plugin SDK](https://github.com/inmusic-software/mpc-plugin-builder-sdk) VST2 interface.
- It does not run on the Akai Force or on Gen1 MPCs (32-bit ARM). For those, use [Meta4MPCXXL](https://github.com/sunskiefer/Meta4MPCXXL) by L'Cronx.
- It does not run in MPC 3 Desktop.

## Credits

metaMPC is a modified version of **Meta4MPCXXL** by **L'Cronx** ([github.com/sunskiefer/Meta4MPCXXL](https://github.com/sunskiefer/Meta4MPCXXL), GPL-3.0). L'Cronx made the plugin: the engine around the patch player, the Q-Link pages, the patch library, Wi-Fi Receive, CV Out, MIDI to the hub inputs, the skin layout and the build tools. The git history of this repository keeps L'Cronx's commits.

The sound comes from the work of these people and companies:

- **4ms Company**: the MetaModule firmware's patch player, the 4ms core modules, the patch file reader and the VCV Rack interface layer ([github.com/4ms/metamodule](https://github.com/4ms/metamodule), GPL-3.0). The 23 factory patches are 4ms's default MetaModule patches (`patches/default` in 4ms/metamodule, unchanged). Also the FlatBuffers schema of the VCV hub's Wi-Fi upload ([github.com/4ms/4ms-vcv](https://github.com/4ms/4ms-vcv), GPL-3.0). Details: `third_party/metamodule/VENDORED.md`.
- **The module makers** whose modules are built in, through 4ms's ports: Befaco, Mutable Instruments (AudibleInstruments), HetrickCV, Nonlinear Circuits, Valley, eightfold and VCV (core modules). Each has its licence file in `third_party/metamodule/firmware/vcv_ports/`.
- **sd88me**: [mpc-vst-plugins](https://github.com/sd88me/mpc-vst-plugins) (MIT). Its skin generator (`gen_vst.py`, `shadow_skin.py` and the force-shadow renderer) makes the screen skin. `src/sdk_vst.cc` is a C++ port of its VST2 wrapper (`vst2_wrap.c`). The copied files are in `third_party/mpc-vst-plugins/`, with their licence.
- **inMusic Brands**: the MPC Plugin SDK headers `mpc_vst2_abi.h` and `mpc_resources.h` (MIT).
- **Google**: FlatBuffers headers (Apache-2.0).
- **Fonts**: the MPC draws the live text (knob names and values, the patch name, the status line) in its own Titillium Web. The words in the skin pictures (headings, help lines, captions, list options) and the browser tiles (`art/tile*.png`) are drawn with Helvetica on macOS, as in the blackdingus seqs. On Linux the build uses DejaVu Sans, so the pictures look a little different. The Helvetica font is not in this repository. Titillium Web (SIL OFL 1.1, `art/fonts`) measures the list titles.
- The other libraries in `third_party/metamodule` (for example CMSIS-DSP, gcem, rapidyaml, ThorVG): each has its licence file next to its source.

Each plugin folder has the licence texts of all these parts in `licenses/`.

metaMPC is not affiliated with or endorsed by 4ms Company, L'Cronx or inMusic (Akai Professional). The name "MetaModule" only tells which patch format the plugin plays.

### Changes from Meta4MPCXXL

- Built for the MPC Gen2 (aarch64) with the MPC Plugin SDK VST2 interface. The mpc-vst-plugins wrapper is not in the binary. The Force and Gen1 builds are removed.
- The audio is 32-bit float from the patch to the MPC. Meta4MPCXXL converted it to 16-bit and clipped it at 0 dBFS.
- The PATCH page has 12 knob slots for the 4 Q-Links of the MPC One G2.
- Helper threads sleep when they have no work. Meta4MPCXXL woke them every millisecond.
- FX: with host blocks other than 128 frames, the plugin reads each input sample before it writes the output sample at the same position.
- New name, vendor (blackdingus) and plugin IDs (`mtmd`, `mtfx`). Projects saved with Meta4MPCXXL do not load metaMPC.
- Rogan RB-67 style knobs (no skirt) replace the Davies 1900H style knobs.
- New browser tiles: the name in Helvetica and a band of stripes in the hub colours.
- The look of the blackdingus seqs: a dark grey page, amber for the selected option, grey options, square boxes. The knobs keep their design and colours.
- Lists open as a panel in the middle of the page: a title, an X and the options in columns of 8.
- The factory patch Djembe4verb is removed. Its output goes above 0 dBFS.

All changes are in `CHANGELOG.md` and in the git history.

## What it does

The 4ms MetaModule plays VCV Rack patches on a Eurorack module. metaMPC plays the same patches on an MPC track. You make a patch in VCV Rack around the MetaModule hub, export it or send it over Wi-Fi, and play it on the MPC. Every parameter of every module is on the Q-Links.

The patch player is 4ms's own code: the code of their firmware and of their headless simulator. A patch plays as it does on the MetaModule. 215 modules are built in.

- **metaMPC** is an instrument. The pads, the keyboard, the track's sequence and MIDI go into the patch.
- **metaMPC FX** is an effect. The track's audio goes into the hub's In 1 and In 2. Effects get no MIDI on the MPC (see `knownIssues.md`).

## Install

1. On the MPC, open Preferences > Enhancements (Beta). Enable **Enable Enhancements** and **External Plugin Support**. You need MPC OS 3.10.1 or later.
2. Copy the folders `blackdingus - VST - metaMPC` and `blackdingus - VST - metaMPC FX` into the `VST2 Plugins` folder of the MPC's internal storage. The SD card cannot load plugins.
3. Restart the MPC.

## Pages and Q-Links

The PATCH page has 12 knob slots in 3 rows of 4. On the MPC One G2:

- Q-Link bank 1 turns row 1, bank 2 turns row 2, bank 3 turns row 3.
- The top Q-Link of bank 4 turns the page. The tabs and the arrows next to the page number also turn the page.

The pages are in this order:

1. The patch's **knob sets**: the knobs that you mapped on the hub, with the names that you gave them. Each hub knob has its own slot and colour: A-F in slots 1-6, u-z in slots 7-12 (smaller knobs). One knob can move several parameters, as on the module.
2. **Every module** in the patch, with every parameter that it has, in the module's own order.

The knob names and values come from the module ("62.0Hz", "Saw", "35%").

A project keeps the patch name and every parameter that you changed. It finds the patch again when you add more patches.

## Patches

The plugin lists its factory patches and every `.yml` patch in a folder named **metaMPC** at the top of the internal storage, an SD card or a USB drive. Subfolders are permitted. You can put patches there in three ways:

1. **Wi-Fi from VCV Rack.** On the SETUP page, set **Wi-Fi Receive** to On. The page shows an address, for example `http://192.168.1.40:8045`. Type this address into the Wi-Fi address of the MetaModule hub in VCV Rack. Push the hub's Wi-Fi send button. The plugin saves the patch into the metaMPC folder (internal storage, or the card if the hub is set to Card or USB) and loads it. Wi-Fi Receive is Off by default. It accepts only patch uploads, up to 1 MB.
2. **USB from a computer.** Copy the files into the metaMPC folder. Then push **RESCAN** on the SETUP page.
3. **SD card or USB drive** with a metaMPC folder on it. Then push RESCAN.

## Brand packs (metaMPC only)

metaMPC can play the modules of more MetaModule brands as brand packs. A pack is in `/storage/metaMPC/packs/<Brand>/`. metaMPC loads it when a patch uses one of its modules. `tools/metapack` builds and installs packs from the MetaModule catalogue on macOS and Linux: see [tools/metapack/README.md](tools/metapack/README.md).

## SETUP page

The SETUP page has one row for each function:

- **OUTPUT**: the Level knob (Q-Link bank 1), RESCAN and PANIC.
- **MIDI TO PATCH INPUTS**: Off, Keys or Pads (see below).
- **CV OUT**: Off, Notes + CC, CC only or Direct (Direct: metaMPC only), and the CV Channel knob (Q-Link bank 2). In Direct mode the CV Channel knob is not shown.
- **WI-FI RECEIVE**: Off or On, the address and the status.

Under the rows, help lines tell where to put patches and show the Keys and Pads input maps.

## CV OUT page (metaMPC only)

The CV OUT page has the settings of the Direct CV mode. Direct CV sends the patch's hub Out 3-8 to the CV outputs of the MPC without MIDI.

- **CV TRACK**: AUTO (the first CV track of the project) or a track number from 1 to 32. The box at its right shows the track that metaMPC uses (`TRACK 2`), `NO CV TRACK`, or `DIRECT IS OFF` when the SETUP CV OUT mode is not Direct. metaMPC examines the track list again each second.
- One row for each CV jack (CV 1/5, CV 2/6, CV 3/7, CV 4/8), with two outputs in each row. For each output (CV 1 to CV 8):
  - **Source**: OFF or the hub output OUT 3 to OUT 8. The default is OUT 3-8 on CV 1-6. CV 7 and CV 8 are OFF.
  - **Map**: how the hub voltage becomes the jack voltage (0 to 5 V):
    - *1:1*: 0 to 5 V give 0 to 5 V. Lower and higher voltages are clipped.
    - *±5*: -5 to +5 V give 0 to 5 V.
    - *0-10*: 0 to 10 V give 0 to 5 V.
    - *±10*: -10 to +10 V give 0 to 5 V.
- Q-Links: bank 1 turns the sources of CV 1-4, bank 2 the sources of CV 5-8.

To use Direct CV:

1. Install [paramBridge](https://github.com/biomassa/mpc-plugins/tree/main/paramBridge) 0.3.4 or later on the MPC (`/data/mpc-addins/paramBridge/`). metaMPC loads it.
2. Add a CV track to the project (a project template with a CV track is easiest).
3. On the SETUP page, set CV OUT to Direct.

How it works: a CV track has the parameters "CV Out 1" to "CV Out 8". metaMPC sets them through paramBridge. The MPC writes the jacks once each 2.9 ms (128 samples at 44.1 kHz). metaMPC sends the values once after each audio block of the MPC, and for each output only a value that changed by 1 mV or more. An output that metaMPC does not drive (source OFF, another CV OUT mode, no patch) keeps its last value.

### The Direct CV module (VCV Rack)

Direct CV can use only 6 hub outputs (Out 3-8). You need the module only if you use more than 6 CV outputs. For 6 or fewer, set the Source of each CV output to a hub output. For more, use the module **Direct CV** of the VCV Rack plugin "metaMPC". It has 8 inputs, In 1 to In 8, one for each CV output.

- Connect a module output to In N. In Direct mode, metaMPC sends it to CV N. The Source setting of CV N then has no effect. The Map setting of CV N applies.
- A CV output with no cable at its input uses its Source setting.
- In the other CV OUT modes, the module does nothing.
- Each input has a light: green for a positive voltage, red for a negative voltage, full at 10 V.
- The module is for VCV Rack only. There is no MetaModule version of it. metaMPC does not show it as a missing module, and does not count it in `N MODULES`.
- `metapack rack` builds the plugin and adds it to the metaMPC profile of VCV Rack. See [tools/metapack/README.md](tools/metapack/README.md).

metaMPC does not load VCV Scope (Fundamental:Scope), even when a brand pack has it: it has no page, uses no CPU, is not shown as missing and is not counted. You can keep a Scope in a patch to look at signals in VCV Rack.

Limits: see `knownIssues.md`.

## MIDI, clock and CV

- **MIDI from the track** (instrument only) goes to the hub's MIDI sources as on the MetaModule: notes, gates, velocity, aftertouch, pitch bend, CCs and the patch's MIDI maps. The MPC's tempo and play/stop go to the patch as MIDI clock, start and stop.
- **MIDI To Patch Ins** (SETUP page), for patches that you play with CV and gates:
  - *Keys* (default): Gate In 1 is a gate while you hold a note. Gate In 2 is a trigger on each note. In 3 is the pitch (1 V/oct, 0 V = C4). In 4 is the velocity.
  - *Pads*: notes 36-43 (the first pad row) gate Gate In 1, Gate In 2, In 3, In 4, In 5, In 6, In 1 and In 2 (the last two on the instrument only).
- **CV Out** (SETUP page): the patch's Out 3-8 go out on a MIDI port of the plugin, named "metaMPC" ("CV Out").
  - *Notes + CC*: Out 3 is the pitch and Out 4 the gate, as notes. Out 5-8 are CC 16-19.
  - *CC only*: Out 3-8 are CC 16-21.
  - Enable the port in the MPC's MIDI preferences. Then set a CV track to this port to drive the CV/Gate jacks.
  - *Direct* (metaMPC only): Out 3-8 go to the CV outputs through a CV track and paramBridge, without MIDI. See "CV OUT page".
- Out 1 and Out 2 are the plugin's stereo audio. A patch that uses only one of them plays it on the two sides.

## Build and test

You need Python 3 with Pillow, a host C/C++ compiler, Zig and a checkout of the [MPC Plugin SDK](https://github.com/inmusic-software/mpc-plugin-builder-sdk).

- `python3 tools/make_art.py` (macOS only) draws the browser tiles `art/tile.png` and `art/tile_fx.png`. The tiles are committed. Run it only when they must change.
- `./build_sdk.sh` builds the two plugin folders for the MPC into `build/package-sdk/`, and native test builds into `build/sdk-native/`. Set `SDK=<path>` if the SDK is not at `../..`.
- `vcv/` is the source of the VCV Rack plugin "metaMPC" (the Direct CV module). `metapack rack` builds it.
- `test/run_tests.sh` runs the offline tests: every factory patch is loaded and played, every knob of every page is moved, a state round trip, a Wi-Fi upload as the hub sends it, a patch with the Direct CV module through the engine, and the SDK's host simulator on the two plugins.

Known problems: `knownIssues.md`.

## Licence

GPL-3.0-or-later. See `LICENSE`.

- Meta4MPCXXL: Copyright (C) 2026 L'Cronx.
- Changes for metaMPC: Copyright (C) 2026 Amos Troitski.
- The parts in `third_party/` keep their own copyright and licence.
