#!/usr/bin/env bash
# Build the SDK version of Meta4MPCXXL (instrument only, for now): no mpc-vst-plugins wrapper in the binary.
#   ./build_sdk.sh            Gen2 (aarch64) plugin folder + native test build
#   ./build_sdk.sh native     native test build only (for the SDK's host_sim and the offline tests)
# The VST2 layer is src/sdk_vst.cc, on the MPC Plugin SDK's framework/mpc_vst2_abi.h and mpc_resources.h
# (SDK=<path to the SDK checkout>, default ../..). The skin still comes from mpc-vst-plugins' gen_vst.py at build time
# (it also writes params.h), then tools/knob_art.py and tools/post_skin.py, as in build.sh aarch64.
# Output:
#   build/package-sdk/L'Cronx - VST - Meta4MPCXXL/   same layout as build.sh aarch64 (meta4mpcxxl.so at the root)
#   build/sdk-native/L'Cronx - VST - Meta4MPCXXL/    plugin.json, patches/ and the native library, for host_sim
# Needs: python3 + Pillow, a host C/C++ compiler, and Zig (ZIG="python3 -m ziglang" or the SDK's .sdk-tools zigenv).
set -euo pipefail
cd "$(dirname "$0")"
MPC_VST="${MPC_VST:-$PWD/third_party/mpc-vst-plugins}"
SDK="${SDK:-$PWD/../..}"
ZIG="${ZIG:-python3 -m ziglang}"
WHAT="${1:-all}"
NAME="Meta4MPCXXL"
FOLDER="L'Cronx - VST - $NAME"
GI=gen2
CXXFLAGS_COMMON=(-std=c++17 -O2 -fPIC -fvisibility=hidden -w -I"$SDK/framework" -I"$GI/build" -I"$MPC_VST/wrapper")
[ -f "$SDK/framework/mpc_vst2_abi.h" ] || { echo "build_sdk.sh: no SDK at $SDK (set SDK=)" >&2; exit 2; }

# 1. params.h and the skin (gen_vst.py), then our knobs and lettering
mkdir -p build/hosttools build/sdk
[ -x build/hosttools/shadow_art ] || gcc -O2 -w -I"$MPC_VST/tools/vendor/force-shadow/tools" -x c -o build/hosttools/shadow_art "$MPC_VST/tools/shadow_art.c" -lm
python3 tools/make_art.py
rm -rf "$GI/build/skin"
SHADOW_ART="$PWD/build/hosttools/shadow_art" python3 "$MPC_VST/tools/gen_vst.py" "$GI/vst.json"
python3 tools/knob_art.py "$GI/build/skin/$FOLDER/Plugin Skins"
python3 tools/post_skin.py "$GI/build/skin/$FOLDER/Plugin Skins" "$NAME" --name-font sans

package() {   # package <dir> <library file> <library name in plugin.json>
  local PKG="$1/$FOLDER"
  rm -rf "$1"
  mkdir -p "$PKG/patches" "$PKG/licenses"
  cp -r "$GI/build/skin/$FOLDER/." "$PKG/"
  cp "$2" "$PKG/$3"
  cp patches/*.yml "$PKG/patches/"
  cp LICENSE "$PKG/licenses/GPL-3.0.txt"
  cp art/fonts/OFL-*.txt "$PKG/licenses/"
  cat > "$PKG/plugin.json" <<EOF
{
  "name": "$NAME",
  "manufacturer": "L'Cronx",
  "version": "$(tr -d ' \n' < RELEASE)",
  "format": "vst2",
  "kind": "instrument",
  "uid": "M4Pi",
  "numInputs": 0,
  "numOutputs": 2,
  "file64": "$3",
  "license": "GPL-3.0-or-later"
}
EOF
  echo "-> $PKG"
}

# 2. native: engine objects for the host (12 knob slots, as on Gen2), the VST2 layer, one library
ENGINE_DEFINES="-DMETA4MPC_SLOTS=12" python3 tools/build_engine.py host
case "$(uname -s)" in Darwin) EXT=dylib; SHARED=(-dynamiclib) ;; *) EXT=so; SHARED=(-shared) ;; esac
c++ "${CXXFLAGS_COMMON[@]}" -c src/sdk_vst.cc -o build/sdk/sdk_vst_host.o
c++ "${SHARED[@]}" $(cat build/host/objects.txt) $(cat build/host/engine_inst.txt) build/sdk/sdk_vst_host.o -lpthread -o "build/sdk/meta4mpcxxl.$EXT"
package build/sdk-native "build/sdk/meta4mpcxxl.$EXT" "meta4mpcxxl.$EXT"
[ "$WHAT" = native ] && exit 0

# 3. Gen2: aarch64, glibc <= 2.31, C++ runtime linked in by Zig
TGT=(-target aarch64-linux-gnu.2.31 -mcpu=cortex_a55)
python3 tools/build_engine.py aarch64
printf '{\n  global: VSTPluginMain;\n  local: *;\n};\n' > build/sdk/exports.map
$ZIG c++ "${TGT[@]}" "${CXXFLAGS_COMMON[@]}" -ffunction-sections -fdata-sections -c src/sdk_vst.cc -o build/sdk/sdk_vst_aarch64.o
$ZIG c++ "${TGT[@]}" -shared -fPIC -Wl,--no-undefined -Wl,--version-script=build/sdk/exports.map -Wl,--gc-sections -Wl,-s \
  $(cat build/aarch64/objects.txt) $(cat build/aarch64/engine_inst.txt) build/sdk/sdk_vst_aarch64.o -lm -ldl -lpthread \
  -o build/sdk/meta4mpcxxl.so
package build/package-sdk build/sdk/meta4mpcxxl.so meta4mpcxxl.so
