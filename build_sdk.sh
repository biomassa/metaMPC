#!/usr/bin/env bash
# Build metaMPC and metaMPC FX for the MPC Gen2 (aarch64) with the MPC Plugin SDK's VST2 ABI.
#   ./build_sdk.sh            Gen2 (aarch64) plugin folders + native test builds
#   ./build_sdk.sh native     native test build only (for the SDK's host_sim and the offline tests)
# The VST2 layer is src/sdk_vst.cc, on the MPC Plugin SDK's framework/mpc_vst2_abi.h and mpc_resources.h
# (SDK=<path to the SDK checkout>, default ../..). The skin comes from mpc-vst-plugins' gen_vst.py (copied into
# third_party/mpc-vst-plugins; it also writes params.h), then tools/knob_art.py and tools/post_skin.py.
# Output:
#   build/package-sdk/blackdingus - VST - metaMPC[ FX]/   the plugin folders for the MPC (the .so at the root)
#   build/sdk-native/blackdingus - VST - metaMPC[ FX]/    plugin.json, patches/ and the native library, for host_sim
# Needs: python3 + Pillow, a host C/C++ compiler, and Zig (ZIG="python3 -m ziglang" or the SDK's .sdk-tools zigenv).
set -euo pipefail
cd "$(dirname "$0")"
MPC_VST="${MPC_VST:-$PWD/third_party/mpc-vst-plugins}"
SDK="${SDK:-$PWD/../..}"
ZIG="${ZIG:-python3 -m ziglang}"
WHAT="${1:-all}"
# one line per plugin: name, gen_vst.py dir (params.h + skin), engine variant, uid, kind, inputs, library base name
PLUGINS=("metaMPC:gen2:inst:mtmd:instrument:0:metampc" "metaMPC FX:fx/gen2:fx:mtfx:effect:2:metampc_fx")
CXXFLAGS_COMMON=(-std=c++17 -O2 -fPIC -fvisibility=hidden -w -I"$SDK/framework" -I"$MPC_VST/wrapper")
[ -f "$SDK/framework/mpc_vst2_abi.h" ] || { echo "build_sdk.sh: no SDK at $SDK (set SDK=)" >&2; exit 2; }

# 1. params.h and the skin (gen_vst.py), then our knobs and lettering
mkdir -p build/hosttools build/sdk
# metaMPC FX: its params and layout from metaMPC's, without Direct CV (fx/gen2/vst.json names them)
python3 tools/fx_variant.py fx/gen2/build
[ -x build/hosttools/shadow_art ] || gcc -O2 -w -I"$MPC_VST/tools/vendor/force-shadow/tools" -x c -o build/hosttools/shadow_art "$MPC_VST/tools/shadow_art.c" -lm
for p in "${PLUGINS[@]}"; do
  IFS=: read -r name gdir _ _ _ _ _ <<<"$p"
  rm -rf "$gdir/build/skin"
  SHADOW_ART="$PWD/build/hosttools/shadow_art" python3 "$MPC_VST/tools/gen_vst.py" "$gdir/vst.json"
  python3 tools/knob_art.py "$gdir/build/skin/blackdingus - VST - $name/Plugin Skins"
  python3 tools/post_skin.py "$gdir/build/skin/blackdingus - VST - $name/Plugin Skins" "$name"
done

package() {   # package <dir> <library file> <library name in plugin.json>  (uses name gdir uid kind ins)
  local PKG="$1/blackdingus - VST - $name"
  rm -rf "$PKG"
  mkdir -p "$PKG/patches" "$PKG/licenses"
  cp -r "$gdir/build/skin/blackdingus - VST - $name/." "$PKG/"
  cp "$2" "$PKG/$3"
  cp patches/*.yml "$PKG/patches/"
  cp LICENSE "$PKG/licenses/GPL-3.0.txt"
  cp art/fonts/OFL-*.txt "$PKG/licenses/"
  # the licence of every third-party part, at its path under third_party/, and the SDK's
  find third_party -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' \) | while read -r f; do
    mkdir -p "$PKG/licenses/$(dirname "$f")"; cp "$f" "$PKG/licenses/$f"
  done
  mkdir -p "$PKG/licenses/mpc-plugin-builder-sdk"; cp "$SDK/LICENSE" "$PKG/licenses/mpc-plugin-builder-sdk/LICENSE"
  cat > "$PKG/plugin.json" <<EOF
{
  "name": "$name",
  "manufacturer": "blackdingus",
  "version": "$(tr -d ' \n' < RELEASE)",
  "format": "vst2",
  "kind": "$kind",
  "uid": "$uid",
  "numInputs": $ins,
  "numOutputs": 2,
  "file64": "$3",
  "license": "GPL-3.0-or-later"
}
EOF
  # metaMPC (the instrument) loads brand packs: kit.json tells metapack which kit builds packs that fit this build
  if [ "$kind" = instrument ]; then
    python3 - "$PKG/kit.json" "$(tr -d ' \n' < RELEASE)" "$(git rev-parse HEAD 2>/dev/null || echo unknown)" <<'PY'
import json, sys
import glob
k = json.load(open("kit/kit.json"))
k["metampc_version"], k["metampc_commit"] = sys.argv[2], sys.argv[3]
# built-in brands: module count and module slugs from the engine (builtin_info), version from the brand's plugin.json
# where 4ms's sources have one (4msCompany and RackCore have none). metapack hides the other modules in its VCV profile.
versions = {}
for pj in glob.glob("third_party/metamodule/firmware/vcv_ports/*/plugin.json"):
    d = json.load(open(pj))
    versions[d["slug"]] = d["version"]
builtin = {}
for line in open("build/sdk/builtin_modules.jsonl"):
    b = json.loads(line)
    builtin[b["brand"]] = {"modules": b["modules"], "slugs": b["slugs"]}
    if b["brand"] in versions:
        builtin[b["brand"]]["version"] = versions[b["brand"]]
k["builtin"] = builtin
json.dump(k, open(sys.argv[1], "w"), indent=2)
open(sys.argv[1], "a").write("\n")
PY
  fi
  echo "-> $PKG"
}

# 2. native: engine objects for the host (12 knob slots, as on Gen2), the VST2 layer, one library
ENGINE_DEFINES="-DMETAMPC_SLOTS=12" python3 tools/build_engine.py host
# the built-in brands, their module counts and slugs, from the engine's own registry (for kit.json; metapack compares them)
c++ -std=gnu++23 -O1 -I"$MPC_VST/wrapper" -c tools/builtin_info/builtin_info.cc -o build/sdk/builtin_info.o
c++ -o build/hosttools/builtin_info build/sdk/builtin_info.o $(cat build/host/objects.txt) $(cat build/host/engine_inst.txt) -lpthread -ldl
build/hosttools/builtin_info > build/sdk/builtin_modules.jsonl
case "$(uname -s)" in Darwin) EXT=dylib; SHARED=(-dynamiclib) ;; *) EXT=so; SHARED=(-shared) ;; esac
rm -rf build/sdk-native
for p in "${PLUGINS[@]}"; do
  IFS=: read -r name gdir var uid kind ins lib <<<"$p"
  c++ "${CXXFLAGS_COMMON[@]}" -I"$gdir/build" -c src/sdk_vst.cc -o "build/sdk/sdk_vst_${var}_host.o"
  c++ "${SHARED[@]}" $(cat build/host/objects.txt) $(cat "build/host/engine_$var.txt") "build/sdk/sdk_vst_${var}_host.o" -lpthread -o "build/sdk/$lib.$EXT"
  package build/sdk-native "build/sdk/$lib.$EXT" "$lib.$EXT"
done
[ "$WHAT" = native ] && exit 0

# 3. Gen2: aarch64, glibc <= 2.31, C++ runtime linked in by Zig
TGT=(-target aarch64-linux-gnu.2.31 -mcpu=cortex_a55)
python3 tools/build_engine.py aarch64
printf '{\n  global: VSTPluginMain;\n  local: *;\n};\n' > build/sdk/exports.map
rm -rf build/package-sdk
for p in "${PLUGINS[@]}"; do
  IFS=: read -r name gdir var uid kind ins lib <<<"$p"
  $ZIG c++ "${TGT[@]}" "${CXXFLAGS_COMMON[@]}" -I"$gdir/build" -ffunction-sections -fdata-sections -c src/sdk_vst.cc -o "build/sdk/sdk_vst_${var}_aarch64.o"
  # metaMPC (the instrument) loads brand packs: it exports the 4ms plugin API to them (tools/export_list.py), under the
  # soname the packs name as DT_NEEDED, and binds its own references to its own copies (-Bsymbolic). metaMPC FX
  # loads no packs and exports only VSTPluginMain.
  MAP=build/sdk/exports.map LINK_EXTRA=()
  if [ "$var" = inst ]; then
    MAP=build/sdk/exports_inst.map
    python3 tools/export_list.py "$MAP" @build/aarch64/objects.txt @"build/aarch64/engine_$var.txt"
    LINK_EXTRA=(-Wl,-soname,"$lib.so" -Wl,-Bsymbolic)
  fi
  $ZIG c++ "${TGT[@]}" -shared -fPIC -Wl,--no-undefined -Wl,--version-script="$MAP" -Wl,--gc-sections -Wl,-s ${LINK_EXTRA[@]+"${LINK_EXTRA[@]}"} \
    $(cat build/aarch64/objects.txt) $(cat "build/aarch64/engine_$var.txt") "build/sdk/sdk_vst_${var}_aarch64.o" -lm -ldl -lpthread \
    -o "build/sdk/$lib.so"
  package build/package-sdk "build/sdk/$lib.so" "$lib.so"
  # the brand-pack kit links packs against a stub of metaMPC's exported API (kit/README.md)
  if [ "$var" = inst ]; then ZIG="$ZIG" python3 tools/make_stub.py "build/sdk/$lib.so" kit/lib/metampc.so; fi
done
