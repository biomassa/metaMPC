// builtin_info: prints the brands built into metaMPC and how many modules each registers, as JSON lines
// {"brand": "<slug>", "modules": <n>}. Linked against the host engine objects (tools/build_engine.py host);
// build_sdk.sh runs it to write the "builtin" part of kit.json.
extern "C" {
#include "engine.h"
}
#include <cstdio>
#include <cstdlib>
#include <string>
#include <string_view>
#include <vector>

// the two ModuleFactory functions used here (CoreModules/moduleFactory.hh), declared alone to keep the include path short
namespace MetaModule
{
struct ModuleFactory {
	static std::vector<std::string_view> getAllModuleSlugs(std::string_view brand);
	static std::vector<std::string_view> getAllBrands();
};
} // namespace MetaModule

int main() {
	const mpc_engine_t *e = mpc_engine();
	// an instance registers the built-in brands (once per process); no patch folder is needed
	std::string none = "/nonexistent";
	setenv("METAMPC_INTERNAL_ROOT", none.c_str(), 1);
	void *in = e->create(none.c_str());
	for (auto b : MetaModule::ModuleFactory::getAllBrands())
		printf("{\"brand\": \"%.*s\", \"modules\": %zu}\n", (int)b.size(), b.data(),
			   MetaModule::ModuleFactory::getAllModuleSlugs(b).size());
	e->destroy(in);
	return 0;
}
