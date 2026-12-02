# Testing metaMPC

## Offline (`test/run_tests.sh`), 0.1.0

Host: macOS (native build).

- **Engine** (`test/test_engine.cc`): PASSED (0 failures). All 24 factory patches load with no missing module. Each plays 3 s with notes and the host transport running (MIDI clock). The output is finite, with no DC offset. Every page is selected and every knob on it is moved (names and value texts are present). Tabs select pages. State round trip: patch, page, a changed knob and the level come back on a new instance. Wi-Fi: an upload made as the VCV hub makes it (POST /action, FlatBuffers UploadPatch) is saved into `<drive>/metaMPC/`, answered with a success result, and loaded.
- **SDK host simulator** (`host_sim test`, metaMPC and metaMPC FX): load, MPC load sequence, prepare, block sizes 32 and 512, parameter sweep, invalid chunk data, no NaN/Inf, no denormals: PASS. uid `mtmd` / `mtfx`, 37 parameters, 0 programs, chunks. Silence and a state round-trip FAIL on Page and Patch: see `knownIssues.md`.

## Comparison with the mpc-vst-plugins wrapper build (offline)

The SDK VST2 layer (`src/sdk_vst.cc`) was compared with a native build of the wrapper, with the same engine and the same patches:

- Parameter names, value texts, set/get, nudges and chunks: the logs are identical (948 lines).
- Audio: the same within 1 LSB (16-bit) below 0 dBFS. Mixed host block sizes (32, 100, 512, 128): identical.
- Two threads (audio and screen) at the same time: no crash.
- FX: the same for patches that do not use the input. Patches that use the input differ only because the input is now float. With a 16-bit input they are the same within 1 LSB.

## On the MPC One G2 (MPC OS 3.10.1)

These results are from the build before the rename (Meta4MPCXXL 0.2.0, SDK build). metaMPC 0.1.0 has the same code, apart from the name, the plugin IDs, the patch folder name and the knob drawing. metaMPC 0.1.0 itself has not run on the MPC yet.

| # | Check | Result |
|---|---|---|
| 1 | Both plugins in the plugin list. The instrument on a track. The default patch plays from the pads | Pass |
| 2 | Skin: the name, the white text, the knob colours, the tabs and the arrows | Pass |
| 3 | Q-Links: banks 1-3 turn the knob rows, the top Q-Link of bank 4 turns the page. The tabs and arrows also turn the page | To do (passed with the earlier 8-knob layout) |
| 4 | The patch arrows load the next patch | Pass |
| 5 | The FX on an audio track | Pass |
| 6 | Save and load a project: the same patch, the same changed knobs | Pass |
| 7 | Wi-Fi Receive: the VCV hub sends a patch | Pass |
| 8 | CV Out "Notes + CC" to the CV/Gate jacks | To do |
| 9 | Two instances at the same time, each with its own patch | To do |

### CPU

The MPC's CPU meter shows about 7 for an empty project, plus about 4-6 for any plugin track, plus the patch's own CPU figure (the "CPU x%" on the status line):

| Patch | Status line | MPC CPU meter |
|---|---|---|
| (empty patch) | 0 % | about 13 |
| Dual Env EnOsc | 7 % | 19 |
| Ensemble Wash | 13 % | 25 |

Ensemble Wash, per thread: the audio render uses 7.3 % of one core. The helper threads use about 0 % when they sleep (they used 2.4 % together before this change).
