#!/usr/bin/env python3
"""Write the linker version script that makes metampc.so (the instrument) export the 4ms plugin API to brand packs.

    python3 tools/export_list.py OUT.map OBJ... (or @objects.txt)

4ms lists the symbols a MetaModule plugin may use in firmware/metamodule-plugin-sdk/api-symbols.txt. Those names are
mangled for GCC's libstdc++ (std::__cxx11::basic_string, [abi:cxx11] tags, ...); metaMPC is built with Zig's libc++ (std::__1::...) for aarch64, where the integer types differ too.
So both sides are demangled, "std::__1::" and "std::__cxx11::" are reduced to "std::", "[abi:cxx11]" is dropped, and each API symbol is matched
against the global symbols the objects define. Symbols in namespace std and C library symbols are not exported: a pack
gets those from its own C++ runtime and the system's libc. VSTPluginMain is always exported. Prints a summary to stderr.
"""
import os
import re
import subprocess
import sys

ROOT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
API = os.path.join(ROOT, "third_party/metamodule/firmware/metamodule-plugin-sdk/api-symbols.txt")
NM = os.environ.get("NM", "nm").split()
# -n: keep the leading underscore (macOS c++filt strips one by default, as Mach-O names have an extra one)
CXXFILT = os.environ.get("CXXFILT", "c++filt -n").split()


def demangle(names):
    if not names:
        return []
    r = subprocess.run(CXXFILT, input="\n".join(names) + "\n", capture_output=True, text=True, check=True)
    out = r.stdout.splitlines()
    if len(out) != len(names):
        sys.exit("export_list: c++filt returned %d lines for %d names" % (len(out), len(names)))
    return out


def norm(d):
    d = d.replace("std::__1::", "std::").replace("std::__cxx11::", "std::").replace("[abi:cxx11]", "")
    d = re.sub(r"\b(18446744073709551615|4294967295)(ull|ul|u|ll|l)?\b", "DYN", d)  # std::dynamic_extent
    d = re.sub(r"\b(\d+)(ull|ul|u|ll|l)\b", r"\1", d)  # integer literal suffixes differ with the size_t type
    return re.sub(r"\s+", "", d)


def loose(d):
    # api-symbols.txt is for 32-bit ARM (arm-none-eabi), metaMPC for aarch64 Linux: uint32_t, size_t and int64_t are
    # spelled with different integer types there (unsigned long / unsigned int / long long against unsigned int /
    # unsigned long / long). So integer types are compared by signedness only. Where that matches several of metaMPC's
    # symbols, all are exported (an extra export is harmless).
    d = norm(d)
    d = re.sub(r"\bunsigned(int|long|longlong|short|char)?\b", "U", d.replace("unsignedlonglong", "unsigned").replace(
        "unsignedlong", "unsigned").replace("unsignedint", "unsigned"))
    d = re.sub(r"\b(longlong|long|int)\b", "I", d)
    # 4ms's fixed-size callables hold a buffer sized in pointers: CallbackSized<8> on 32-bit ARM is <16> on aarch64
    d = re.sub(r"\b(CallbackSized|FunctionSized)<\d+", r"\1<N", d)
    return d


# API names macOS's c++filt (llvm-cxxfilt) cannot demangle, with their demangled form
UNDEMANGLED = {
    "_ZNK4rack6string7VersioncvNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEEEv":
        "rack::string::Version::operator std::__cxx11::basic_string<char, std::char_traits<char>, std::allocator<char>>() const",
}


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    out = sys.argv[1]
    objs = []
    for a in sys.argv[2:]:
        if a.startswith("@"):
            objs += [l.strip() for l in open(a[1:]) if l.strip()]
        else:
            objs.append(a)

    defined = set()
    for i in range(0, len(objs), 200):
        r = subprocess.run(NM + ["-g", "--defined-only", "-j"] + objs[i:i + 200], cwd=ROOT, capture_output=True,
                           text=True)
        if r.returncode:
            # GNU nm has no -j: take the last column
            r = subprocess.run(NM + ["-g", "--defined-only"] + objs[i:i + 200], cwd=ROOT, capture_output=True,
                               text=True, check=True)
            defined.update(l.split()[-1] for l in r.stdout.splitlines() if len(l.split()) >= 3)
        else:
            defined.update(l.strip() for l in r.stdout.splitlines() if l.strip() and not l.endswith(":"))
    ours = sorted(defined)
    by_norm, by_loose = {}, {}
    for m, d in zip(ours, demangle(ours)):
        by_norm.setdefault(norm(d), []).append(m)
        by_loose.setdefault(loose(d), []).append(m)

    api = [l.strip() for l in open(API) if l.strip()]
    export, skipped_std, unmatched = set(), 0, []
    for m, d in zip(api, demangle(api)):
        if d == m and m in UNDEMANGLED:
            d = UNDEMANGLED[m]
        n = norm(d)
        if n.startswith("std::") or n.startswith("operatornew") or n.startswith("operatordelete"):
            skipped_std += 1
            continue
        if m in defined:
            export.add(m)
        elif n in by_norm:
            export.update(by_norm[n])
        elif loose(d) in by_loose:
            export.update(by_loose[loose(d)])
        else:
            unmatched.append(m)

    with open(out, "w") as f:
        f.write("{\n  global:\n    VSTPluginMain;\n")
        for m in sorted(export):
            f.write("    %s;\n" % m)
        f.write("  local: *;\n};\n")
    sys.stderr.write("export_list: %d API symbols, %d exported, %d std/new/delete skipped, %d not in metaMPC "
                     "(C library or unused)\n" % (len(api), len(export), skipped_std, len(unmatched)))
    if os.environ.get("EXPORT_LIST_VERBOSE"):
        for m in unmatched:
            sys.stderr.write("  not found: %s\n" % m)


if __name__ == "__main__":
    main()
