#!/usr/bin/env bash
# Build Meta4MPCXXL and Meta4MPCXXL FX for MPC OS.
#   ./build.sh            Gen1 / Akai Force: armv7-a hard-float, NEON, glibc <= 2.31 -> build/arm, build/package
#   ./build.sh aarch64    Gen2 (MPC One G2, Live III ...): aarch64, glibc <= 2.31 -> build/aarch64, build/package-aarch64
#   (MPC_VST=<path> to use another mpc-vst-plugins checkout)
# Needs: python3 + Pillow, a host gcc (for the skin renderer and the offline tests), and Zig (pip install ziglang).
# No Docker. Output, one folder per plugin, ready for tools/release.py:
#   build/package/L'Cronx - VST - Meta4MPCXXL/      (skin, meta4mpcxxl.so, patches/)
#   build/package/L'Cronx - VST - Meta4MPCXXL FX/   (skin, meta4mpcxxl_fx.so, patches/)
set -euo pipefail
cd "$(dirname "$0")"
MPC_VST="${MPC_VST:-$PWD/third_party/mpc-vst-plugins}"
ZIG="${ZIG:-python3 -m ziglang}"
ARCH="${1:-armv7}"
case "$ARCH" in
  armv7)   TGT="-target arm-linux-gnueabihf.2.31 -mcpu=cortex_a17"; OBJ=arm; PKGROOT=build/package; GI=.; GF=fx; NAMEFONT= ;;
  # Gen2: gen2/vst.json + fx/gen2/vst.json (params.gen2.json, layout.gen2.conf: 12 knobs per page)
  aarch64) TGT="-target aarch64-linux-gnu.2.31 -mcpu=cortex_a55"; OBJ=aarch64; PKGROOT=build/package-aarch64; GI=gen2; GF=fx/gen2; NAMEFONT="--name-font sans" ;;
  *) echo "build.sh: unknown target $ARCH (armv7 or aarch64)" >&2; exit 2 ;;
esac

mkdir -p build/hosttools "build/$OBJ"
[ -x build/hosttools/shadow_art ] || gcc -O2 -w -I"$MPC_VST/tools/vendor/force-shadow/tools" -x c -o build/hosttools/shadow_art "$MPC_VST/tools/shadow_art.c" -lm
python3 tools/make_art.py

# 1. params.h, skin and plugin-list entry for each plugin, then our knobs and lettering
rm -rf "$GI/build/skin" "$GF/build/skin"
for d in "$GI" "$GF"; do
  SHADOW_ART="$PWD/build/hosttools/shadow_art" python3 "$MPC_VST/tools/gen_vst.py" "$d/vst.json"
done
python3 tools/knob_art.py "$GI/build/skin/L'Cronx - VST - Meta4MPCXXL/Plugin Skins"
python3 tools/post_skin.py "$GI/build/skin/L'Cronx - VST - Meta4MPCXXL/Plugin Skins" "Meta4MPCXXL" $NAMEFONT
python3 tools/knob_art.py "$GF/build/skin/L'Cronx - VST - Meta4MPCXXL FX/Plugin Skins"
python3 tools/post_skin.py "$GF/build/skin/L'Cronx - VST - Meta4MPCXXL FX/Plugin Skins" "Meta4MPCXXL FX" $NAMEFONT

# 2. the 4ms patch player + Meta4MPCXXL's engine, for the Force
python3 tools/build_engine.py "$OBJ"

# 3. link each plugin: the shared engine objects, its own engine variant, the wrapper with its own params.h
printf '{\n  global: VSTPluginMain;\n  local: *;\n};\n' > build/$OBJ/exports.map
link() {   # link <variant> <params.h dir> <so name>
  $ZIG cc $TGT -O2 -fPIC -fvisibility=hidden -ffunction-sections -fdata-sections -std=gnu11 -w -I"$2" -I"$MPC_VST/wrapper" \
    -c "$MPC_VST/wrapper/vst2_wrap.c" -o "build/$OBJ/vst2_wrap_$1.o"
  $ZIG c++ $TGT -shared -fPIC -Wl,--no-undefined -Wl,--version-script=build/$OBJ/exports.map -Wl,--gc-sections -Wl,-s \
    $(cat build/$OBJ/objects.txt) $(cat "build/$OBJ/engine_$1.txt") "build/$OBJ/vst2_wrap_$1.o" -lm -ldl -lpthread -o "build/$OBJ/$3"
  echo "$3: $(du -h "build/$OBJ/$3" | cut -f1), exports: $(readelf --dyn-syms -W "build/$OBJ/$3" | awk '$5=="GLOBAL" && $7!="UND" {print $8}' | tr '\n' ' ')"
  echo "  highest glibc: $(readelf -V "build/$OBJ/$3" | grep -o 'GLIBC_[0-9.]*' | sort -uV | tail -1)"
}
link inst "$GI/build" meta4mpcxxl.so
link fx "$GF/build" meta4mpcxxl_fx.so

# 4. one folder per plugin: skin, .so, factory patches, licences
rm -rf "$PKGROOT"
VERSION="$(tr -d ' \n' < RELEASE)"
for p in "Meta4MPCXXL:meta4mpcxxl.so:$GI/build:M4Pi:instrument:0" "Meta4MPCXXL FX:meta4mpcxxl_fx.so:$GF/build:M4Pf:effect:2"; do
  IFS=: read -r name so gen uid kind ins <<<"$p"
  PKG="$PKGROOT/L'Cronx - VST - $name"
  mkdir -p "$PKG/patches" "$PKG/licenses"
  cp -r "$gen/skin/L'Cronx - VST - $name/." "$PKG/"
  cp "build/$OBJ/$so" "$PKG/"
  cp patches/*.yml "$PKG/patches/"
  cp LICENSE "$PKG/licenses/GPL-3.0.txt"
  cp art/fonts/OFL-*.txt "$PKG/licenses/"
  if [ "$ARCH" = aarch64 ]; then
    # Gen2 MPC OS 3.10.1+ lists a plugin in a "VST2 Plugins" folder from its plugin.json (64-bit binary: file64)
    cat > "$PKG/plugin.json" <<EOF
{
  "name": "$name",
  "manufacturer": "L'Cronx",
  "version": "$VERSION",
  "format": "vst2",
  "kind": "$kind",
  "uid": "$uid",
  "numInputs": $ins,
  "numOutputs": 2,
  "file64": "$so",
  "license": "GPL-3.0-or-later"
}
EOF
  fi
  echo "-> $PKG"
done
