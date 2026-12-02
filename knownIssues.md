# Known issues

## metaMPC FX gets no MIDI

The MPC sends no MIDI to effect plugins (MPC Plugin SDK documentation). In metaMPC FX, notes, CCs and MIDI To Hub Ins (Keys, Pads) do nothing. Patches that need notes stay silent unless they play on their own.

## Levels above 0 dBFS

The audio is not clipped. Some factory patches go above 0 dBFS: Djembe4verb peaks at +13.1 dBFS in an offline test. Set the track level on the MPC.

## MIDI modules hear all instances

A VCV MIDI module inside a patch receives MIDI from every metaMPC instance. 4ms's MIDI router is one per process.

## Missing modules

A patch that uses modules from MetaModule plugins that are not built in (for example Bogaudio) loads without those modules. The status line shows this.

## Host simulator results

The SDK host simulator (`host_sim`) reports these results. Meta4MPCXXL's wrapper build gives the same results.

- Silence: the test note comes before the patch has loaded on its worker thread.
- State round trip FAIL on Page and Patch: the plugin restores the patch and the page asynchronously, after the simulator reads them back.

## Not tested yet

- CV Out on the MPC One G2.
- Two or more instances at the same time.
- The other Gen2 devices (MPC Live III, MPC XL, MPC Key 37 G2).
