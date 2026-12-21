# Known issues

## metaMPC FX gets no MIDI

The MPC sends no MIDI to effect plugins (MPC Plugin SDK documentation). In metaMPC FX, notes, CCs and MIDI To Patch Ins (Keys, Pads) do nothing. Patches that need notes stay silent unless they play on their own.

## Levels above 0 dBFS

The audio is not clipped. A patch can go above 0 dBFS. In a 3 s offline test with notes, the factory patches stay below 0 dBFS (the highest is Orcas_Heart_Octo_Djembe at -0.2 dBFS). Your own patches can go higher. Set the track level on the MPC.

## MIDI modules hear all instances

A VCV MIDI module inside a patch receives MIDI from every metaMPC instance. 4ms's MIDI router is one per process.

## Missing modules

A patch that uses modules from MetaModule plugins that are not built in (for example Bogaudio) loads without those modules, if no brand pack of that brand is installed or the pack does not fit. The status line shows this (for example `NEEDS PACK BOGAUDIO` or `N MODULES MISSING`). metaMPC FX does not load brand packs.

## Direct CV module: limits

- metaMPC sees only cables from a module output into Direct CV. A cable from a hub jack or from a MIDI module into Direct CV has no effect.
- If a patch has more than one Direct CV module, only the first one is used.

## Host simulator results

The SDK host simulator (`host_sim`) reports these results. Meta4MPCXXL's wrapper build gives the same results.

- Silence: the test note comes before the patch has loaded on its worker thread.
- State round trip FAIL on Page and Patch: the plugin restores the patch and the page asynchronously, after the simulator reads them back.
- State round trip FAIL on popup list parameters ("CV1 Source List" and others, metaMPC only): the project does not keep an open list. A restore closes all lists.

## Not tested yet

- CV Out (MIDI modes) on the MPC One G2.
- Direct CV on the MPC: the CPU load and the time from a hub output change to the jack.
- Direct CV with all 8 outputs changing in each 2.9 ms slot (about 2750 values each second): paramBridge queue overflow, the load on the panel MIDI connection, and the response of the MPC screen.
- Whether a value that metaMPC sets marks the project as changed.
- Two or more instances at the same time.
- The other Gen2 devices (MPC Live III, MPC XL, MPC Key 37 G2).
- metapack on Linux.
- The Direct CV module on the MPC.
- Direct CV at audio buffer sizes other than 128 frames.
- The build of the metaMPC VCV plugin on Linux and on Intel Macs.
