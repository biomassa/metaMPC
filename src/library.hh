// metaMPC: the list of patch files the plugin can load.
//
// Scanned on the instance's worker thread, never on the audio thread:
//   1. the factory patches in the plugin's own folder (<plugin dir>/patches),
//   2. a folder named "metaMPC" at the top of any drive: the Gen2 internal storage (/storage) and every drive
//      under /media (the Force's internal storage, SD cards, USB drives), so patches exported from VCV Rack are copied
//      there and show up after a rescan.
// Up to 4 folder levels deep, no symlinks, sorted (factory first, then by folder, then by name), so a position in the
// list always means the same patch. The plugin state stores the chosen patch by its path relative to the folder it was
// found in, and by name, and finds it again by either when the list changes.
#pragma once
#include <string>
#include <vector>

namespace MetaMPC
{

struct PatchEntry {
	std::string path;  // absolute
	std::string rel;   // relative to its library root, e.g. "Drums/QuadDrum.yml"
	std::string label; // shown on screen: the file name without .yml, upper case
	bool factory = false;
};

std::vector<PatchEntry> scan_library(std::string const &factory_dir);

// index of the entry matching a saved rel path (or, failing that, label); -1 when not found
int find_entry(std::vector<PatchEntry> const &lib, std::string const &rel, std::string const &label);

std::string read_file(std::string const &path);

// where drives are mounted: /media (METAMPC_MEDIA_ROOT overrides it, for the offline tests)
std::string media_root();

// the Gen2 internal drive: /storage (METAMPC_INTERNAL_ROOT overrides it, for the offline tests)
std::string internal_root();

struct Drive {
	std::string path;	   // e.g. "/storage", "/media/Internal", "/media/SD-CARD"
	bool internal = false; // the device's internal storage
};

// the drives to look on, sorted: the Gen2 internal drive first (when it exists), then those under media_root()
std::vector<Drive> drives();

// --- plain C library helpers for packs.cc (MetaModule's include dirs shadow dirent.h and dlfcn.h there)

// names of the sub-folders of dir, sorted, without hidden ones and symlinks
std::vector<std::string> list_dirs(std::string const &dir);

bool file_exists(std::string const &path);

// dlopen(RTLD_NOW | RTLD_LOCAL); on failure returns nullptr and puts dlerror() in err
void *open_library(std::string const &path, std::string &err);
void *library_symbol(void *lib, const char *name);

// overwrite (append = false) or append to a text file; errors are ignored
void write_text(std::string const &path, std::string const &text, bool append);

// --- paths that MetaModule's file interface asks for (src/replaced/asset.cc, gui_stubs.cc, filesystem_helpers.cc)

// the patch file being loaded (absolute), and its folder: a module looks for its samples there
void set_patch_path(std::string const &path);
std::string patch_path();
std::string patch_dir();

// <internal drive>/metaMPC/userFiles/<brand> (made if missing): where a brand keeps the files it writes (asset::user)
std::string user_files_dir(std::string const &brand);

} // namespace MetaMPC
