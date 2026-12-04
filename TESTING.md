# Testing metaMPC

## Offline (`test/run_tests.sh`), Unreleased (Direct CV)

Host: macOS (native build).

- **Engine** and **packs** (`test/test_engine.cc`, `test/test_packs.cc`): PASSED.
- **Direct CV** (`test/test_cv_direct.cc`, against `test/fake_param_bridge.cc`): PASSED. Nothing is sent while inactive. AUTO finds the CV track. The values, the ids (CV Out 1-6 = 1417-1422) and the program are correct. A change of 0.5 mV is not sent, a change of 1.2 mV is sent. The four maps are correct. A setting change sends all driven outputs again. A value that changes all the time is sent at most once each 2.9 ms. Source OFF sends nothing. A track number that is not a CV track sends nothing. AUTO finds a moved CV track within 1 s.
- **VST settings** (`test/test_vst_settings.cc`, native metaMPC): PASSED. Only K1-K12 are automatable. The CV OUT page defaults are correct. CV Track Found shows `DIRECT IS OFF` and, without paramBridge, `NO CV TRACK`. A popup list opens, closes on a pick and reports the close to the host. The Direct CV settings come back from the chunk.
- **SDK host simulator**: as in 0.1.0, metaMPC has 64 parameters and metaMPC FX 37. metaMPC also has a state round-trip FAIL on the popup list parameters: see `knownIssues.md`.
- Not on the MPC yet.

## Offline (`test/run_tests.sh`), 0.1.0

Host: macOS (native build).

- **Engine** (`test/test_engine.cc`): PASSED (0 failures). All 23 factory patches load with no missing module. Each plays 3 s with notes and the host transport running (MIDI clock). The output is finite, with no DC offset. Every page is selected and every knob on it is moved (names and value texts are present). Tabs select pages. State round trip: patch, page, a changed knob and the level come back on a new instance. Wi-Fi: an upload made as the VCV hub makes it (POST /action, FlatBuffers UploadPatch) is saved into `<drive>/metaMPC/`, answered with a success result, and loaded.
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
| 2 | Skin: the seqs' colours (amber selection, grey options, square boxes), the white text, the knob colours, the smaller u-z knobs, the tabs and the arrows | Pass |
| 3 | Q-Links: banks 1-3 turn the knob rows, the top Q-Link of bank 4 turns the page. The tabs and arrows also turn the page | To do (passed with the earlier 8-knob layout) |
| 4 | The patch arrows load the next patch | Pass |
| 5 | The FX on an audio track | Pass |
| 6 | Save and load a project: the same patch, the same changed knobs | Pass |
| 7 | Wi-Fi Receive: the VCV hub sends a patch | Pass |
| 8 | CV Out "Notes + CC" to the CV/Gate jacks | To do |
| 9 | Two instances at the same time, each with its own patch | To do |
| 10 | CV OUT list panels (CV TRACK, CV 1-8 SOURCE): the title, the options; a pick, the X and a tap outside close the panel; the Q-Link frame is hidden while it is open | Pass |
| 11 | Direct CV, CV TRACK with two CV tracks (2 and 3): AUTO finds track 2; 3 finds track 3; 1 (a plugin track) shows NO CV TRACK; back to AUTO finds track 2 | Pass |
| 12 | Direct CV, save and load a project: CV OUT, CV TRACK, the sources and the maps come back. The CV track keeps its last CV Out values (a value of 0.42 on CV Out 8 came back) | Pass |
| 13 | Q-Links on settings that are not automation targets: the first Q-Link of bank 1 changes CV 1 SOURCE on the CV OUT page | Pass |

### CPU

The MPC's CPU meter shows about 7 for an empty project, plus about 4-6 for any plugin track, plus the patch's own CPU figure (the "CPU x%" on the status line):

| Patch | Status line | MPC CPU meter |
|---|---|---|
| (empty patch) | 0 % | about 13 |
| Dual Env EnOsc | 7 % | 19 |
| Ensemble Wash | 13 % | 25 |

Ensemble Wash, per thread: the audio render uses 7.3 % of one core. The helper threads use about 0 % when they sleep (they used 2.4 % together before this change).
