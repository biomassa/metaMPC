// builtin_info: prints the brands built into metaMPC, how many modules each registers and their slugs, as JSON lines
// {"brand": "<slug>", "modules": <n>, "slugs": ["<module>", ...]}. Linked against the host engine objects (tools/build_engine.py host);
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
	for (auto b : MetaModule::ModuleFactory::getAllBrands()) {
		auto slugs = MetaModule::ModuleFactory::getAllModuleSlugs(b);
		printf("{\"brand\": \"%.*s\", \"modules\": %zu, \"slugs\": [", (int)b.size(), b.data(), slugs.size());
		for (size_t i = 0; i < slugs.size(); i++)
			printf("%s\"%.*s\"", i ? ", " : "", (int)slugs[i].size(), slugs[i].data());
		printf("]}\n");
	}
	e->destroy(in);
	return 0;
}
