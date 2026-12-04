// metaMPC: brand packs, extra module brands loaded from <internal drive>/metaMPC/packs (metaMPC instrument only).
//
// A pack is a folder packs/<Brand>/ with <Brand>.so (built by metapack for metaMPC) and pack.json (brand slug, pack ABI,
// 4ms commit, module list, source, licences, ...). At the first instance the pack.json files are read (packs_scan);
// a pack's .so is opened only when a patch needs one of its modules (packs_prepare), and stays loaded until the MPC app
// quits. The .so links against metampc.so (DT_NEEDED, soname metampc.so) for the 4ms module API that metampc.so exports.
#pragma once
#include <mutex>
#include <string>
#include <vector>

namespace MetaMPC
{

// Raised when the module API that metampc.so exports to packs changes in a way that breaks built packs. The number is
// in kit/kit.json (the build passes it as METAMPC_PACK_ABI), so metaMPC and the brand-pack kit always agree.
constexpr int PackAbi = METAMPC_PACK_ABI;

// Held while modules are registered (pack init) or created / looked up for a patch load, by every instance's worker.
std::mutex &factory_mutex();

// Once per process, before any patch loads: read every packs/<Brand>/pack.json; writes packs/packs.log (overwritten).
void packs_scan();

struct PackProblems {
	std::vector<std::string> failed; // brand slugs whose .so did not load
	std::vector<std::string> unfit;	 // brand slugs whose pack.json does not fit this metaMPC
	std::vector<std::string> needed; // brand slugs with no pack installed
	unsigned missing = 0;			 // modules missing for any other reason
	bool any() const {
		return !failed.empty() || !unfit.empty() || !needed.empty() || missing;
	}
};

// Load the packs a patch needs (call with factory_mutex() held). Returns nothing useful; call packs_problems after the
// patch is loaded.
void packs_prepare(std::vector<std::string> const &slugs);

// What is still wrong with these module slugs (call with factory_mutex() held, after packs_prepare).
PackProblems packs_problems(std::vector<std::string> const &slugs);

// Module slugs that are never counted as missing: VCV modules that a patch may hold but metaMPC does not play.
//   metaMPC:DirectCV   the Direct CV module (vcv/): only its cables count (engine.cc, cv_direct.hh)
//   Fundamental:Scope  VCV's scope: it only displays
constexpr const char *DirectCvSlug = "metaMPC:DirectCV";
bool is_ignored_module(std::string const &slug);
// the slug that takes the place of an ignored module other than Direct CV (VCV's Scope) when a patch loads: no module
// has it, so the patch player puts a NullModule there
constexpr const char *NotLoadedSlug = "metaMPC:NotLoaded";

// "PACK X FAILED TO LOAD + PACK Y DOES NOT FIT + NEEDS PACK Z + 1 MODULE MISSING" (worst first), upper case.
std::string problems_text(PackProblems const &p);

} // namespace MetaMPC
