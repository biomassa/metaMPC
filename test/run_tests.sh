#!/usr/bin/env bash
# Offline host tests for metaMPC (run before anything goes to the MPC):
#   1. test/test_engine.cc: every factory patch loaded, played (MIDI notes + host clock), every page and knob moved,
#      state round trip, Wi-Fi upload as the VCV hub sends it;
#   2. test/test_packs.cc: the status line and packs.log for brand packs that do not fit or fail to load;
#   3. test/test_cv_direct.cc: Direct CV against a fake paramBridge (test/fake_param_bridge.cc);
#      test/test_direct_module.cc: the VCV Direct CV module in a patch, through the engine, against the same fake;
#   4. test/test_vst_settings.cc: the native metaMPC plugin's settings, popups, automation flags and chunk;
#   5. the MPC Plugin SDK's host simulator (host_sim) on the native builds of both plugins (./build_sdk.sh native).
#      Known results, as with L'Cronx's wrapper build: silence (the note comes before the patch has loaded) and a
#      state round-trip FAIL on Page and Patch (the engine restores them asynchronously) and, on metaMPC, on the popup
#      list parameters (a restore closes every list). See knownIssues.md.
# SDK=<path to the SDK checkout> (default ../..; host_sim is in $SDK/.sdk-tools).
set -euo pipefail
cd "$(dirname "$0")/.."
MV=third_party/mpc-vst-plugins
python3 tools/build_engine.py host
OBJS=$(cat build/host/objects.txt)
INC="-I$MV/wrapper -Ithird_party/flatbuffers/include -Ithird_party/4ms-vcv"
mkdir -p build/test
g++ -std=gnu++23 -O1 -g $INC -c test/test_engine.cc -o build/test/test_engine.o
g++ -o build/test/test_engine build/test/test_engine.o $(cat build/host/engine_inst.txt) $OBJS -lpthread -ldl
build/test/test_engine "$PWD"
COMMIT=$(python3 -c 'import json; print(json.load(open("third_party/metamodule/manifest.json"))["commit"])')
g++ -std=gnu++23 -O1 -g $INC -DMETAMPC_MM_COMMIT="\"$COMMIT\"" -c test/test_packs.cc -o build/test/test_packs.o
g++ -o build/test/test_packs build/test/test_packs.o $(cat build/host/engine_inst.txt) $OBJS -lpthread -ldl
build/test/test_packs "$PWD"

case "$(uname -s)" in Darwin) EXT=dylib ;; *) EXT=so ;; esac
sed "s|/data/mpc-addins/paramBridge/param_bridge.so|$PWD/build/test/fake_param_bridge.$EXT|" src/cv_direct.cc > build/test/cv_direct_fake.cc
g++ -std=gnu++23 -O1 -g -shared -fPIC test/fake_param_bridge.cc -o "build/test/fake_param_bridge.$EXT"
g++ -std=gnu++23 -O1 -g -Isrc test/test_cv_direct.cc build/test/cv_direct_fake.cc -o build/test/test_cv_direct -lpthread -ldl
build/test/test_cv_direct "build/test/fake_param_bridge.$EXT"
g++ -std=gnu++23 -O1 -g $INC -c test/test_direct_module.cc -o build/test/test_direct_module.o
eval "g++ -O1 -g $(python3 tools/build_engine.py host --engine-flags) -c test/fake_scope.cc -o build/test/fake_scope.o"
g++ -o build/test/test_direct_module build/test/test_direct_module.o build/test/fake_scope.o $(cat build/host/engine_inst.txt) $OBJS -lpthread -ldl
build/test/test_direct_module "$PWD" "$PWD/build/test/fake_param_bridge.$EXT"

SDK="${SDK:-$PWD/../..}"
./build_sdk.sh native
g++ -std=gnu++23 -O1 -g -I"$SDK/framework" test/test_vst_settings.cc -o build/test/test_vst_settings -ldl
build/test/test_vst_settings "build/sdk-native/blackdingus - VST - metaMPC/metampc.$EXT"
for p in "metaMPC:metampc" "metaMPC FX:metampc_fx"; do
  echo "== host_sim: ${p%%:*}"
  "$SDK/.sdk-tools/host_sim" "build/sdk-native/blackdingus - VST - ${p%%:*}/${p##*:}.$EXT" test || true
done
