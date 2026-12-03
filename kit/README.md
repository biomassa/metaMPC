# metaMPC brand-pack kit

This kit builds a MetaModule plugin brand as a brand pack for metaMPC. The brand is built from its own source and its own `CMakeLists.txt`. The kit replaces the MetaModule plugin SDK for this build.

metapack uses this kit. You can also use it by hand.

## Contents

| Item | Description |
|---|---|
| `plugin.cmake` | Replaces the SDK's `plugin.cmake`. It gives `create_plugin()`, which builds the pack. |
| `make_pack.cmake` | Puts the pack folder together and writes `pack.json`. `create_plugin()` calls it. |
| `toolchain-aarch64.cmake`, `bin/` | Zig as the compiler: aarch64 Linux, glibc 2.31 (MPC OS Gen2). |
| `lib/metampc.so` | A link stub of the module API that metampc.so exports. It has no code. `build_sdk.sh` writes it (`tools/make_stub.py`). |
| `metamodule-plugin-sdk/` | The headers of the 4ms MetaModule plugin SDK: `rack-interface`, `core-interface` and `cpputil`. |
| `kit.json` | The pack ABI number, the commits and the Zig version. metaMPC is built with the same pack ABI number. |

## Requirements

- CMake 3.22 or later, and Ninja.
- Zig 0.17.1. This is the version that metaMPC is built with. Set `ZIG` to the Zig command, for example `zig` or `python3 -m ziglang`.

## Build a pack

```bash
export ZIG=zig
cmake -S <brand source> -B <build dir> -G Ninja \
  -DMETAMODULE_SDK_DIR=<this kit> -DMETAMPC_PACK_OUT=<out dir> \
  -DPACK_SOURCE_REPO=<repo URL> -DPACK_SOURCE_COMMIT=<commit>
cmake --build <build dir>
```

The pack is in `<out dir>/<Brand>/`:

- `<Brand>.so`: the brand. It exports only `init()`. It names `metampc.so` as a needed library.
- `pack.json`: the brand slug, name, version, pack ABI, 4ms commit, source repo and commit, licences, module list (from the brand's `plugin.json`) and build date.
- The brand's assets, except images. metaMPC does not draw panels.
- The brand's `plugin.json` and `plugin-mm.json`.

Copy the folder to `/storage/metaMPC/packs/` on the MPC, then restart the MPC app.

Optional CMake variables: `PACK_VERSION` (default: `version` in `plugin.json`) and `PACK_LICENSES` (a `;` list; default: `license` in `plugin.json`).

## Differences from a MetaModule build

- The compiler is Zig (clang) with glibc and libc++, not GCC with the MetaModule's own C library.
- The code is compiled with `-O3 -fno-math-errno`, as for the MetaModule. Thread-safe statics stay on, because metaMPC makes modules on worker threads.
- The link checks every symbol: a pack that uses a function that metaMPC does not export does not link.
- The kit does not run 4ms's checks of `plugin-mm.json` and does not make a `.mmplugin` file.

## Known build problems

Some brands define names that the MetaModule's C library does not have, for example `std::mutex`. These names are already in libc++, so the build fails. metapack gives such brands extra build flags from its overrides file. For example, Bogaudio builds when `-DMETAMODULE_BUILTIN` is in `CMAKE_CXX_FLAGS`.
