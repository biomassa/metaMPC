// metaMPC offline pack test (host): the status line and packs.log for packs that cannot be used, without the MPC.
//
//   test/run_tests.sh   (builds this against build/host objects and runs it)
//
// A temporary internal drive holds metaMPC/packs/ with
//   Unfit/   pack.json with a wrong pack ABI                  -> "PACK UNFIT DOES NOT FIT"
//   Broken/  pack.json that fits, Broken.so is not a library  -> "PACK BROKEN FAILED TO LOAD"
// and the factory folder one patch that uses those brands, a brand with no pack (Venom), a module that its built-in
// brand does not have, and a slug without a brand that no pack lists. Loading a pack that works is tested on the MPC
// (the host build does not export the module API).
// Also the path rules: samples are looked up next to the patch, brand files written to userFiles/<Brand>.
extern "C" {
#include "engine.h"
}
#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <string>
#include <string_view>
#include <sys/stat.h>
#include <thread>

// metaMPC's path rules (src/library.cc, src/replaced/filesystem_helpers.cc), linked from the engine objects
namespace MetaModule::Filesystem
{
std::string translate_path_to_local(std::string_view path, std::string_view local_path, unsigned num_subdirs);
}
namespace MetaMPC
{
void set_patch_path(std::string const &path);
std::string patch_dir();
std::string user_files_dir(std::string const &brand);
} // namespace MetaMPC

static const mpc_engine_t *E;
static int failures = 0;
#define CHECK(c, ...)                                                                                                  \
	do {                                                                                                               \
		if (!(c)) {                                                                                                    \
			failures++;                                                                                                \
			printf("  FAIL: " __VA_ARGS__);                                                                           \
			printf("\n");                                                                                              \
		}                                                                                                              \
	} while (0)

static std::string get(void *in, const char *k) {
	char b[8192];
	int n = E->get_param(in, k, b, sizeof b);
	return n > 0 ? std::string(b) : std::string();
}

static void put(std::string const &path, std::string const &text) {
	FILE *f = fopen(path.c_str(), "wb");
	if (f) {
		fwrite(text.data(), 1, text.size(), f);
		fclose(f);
	}
}

static std::string slurp(std::string const &path) {
	std::string s;
	FILE *f = fopen(path.c_str(), "rb");
	if (!f)
		return s;
	char b[4096];
	size_t n;
	while ((n = fread(b, 1, sizeof b, f)) > 0)
		s.append(b, n);
	fclose(f);
	return s;
}

int main(int argc, char **argv) {
	std::string root = argc > 1 ? argv[1] : ".";
	std::string t = root + "/build/test/packs";
	std::string packs = t + "/storage/metaMPC/packs";
	system(("rm -rf '" + t + "' && mkdir -p '" + packs + "/Unfit' '" + packs + "/Broken' '" + t + "/factory' '" + t +
			"/media'")
			   .c_str());
	std::string commit = METAMPC_MM_COMMIT;
	put(packs + "/Unfit/pack.json", "{\"slug\": \"Unfit\", \"pack_abi\": 99, \"metamodule_commit\": \"" + commit +
										"\", \"modules\": [\"X\"]}");
	put(packs + "/Unfit/Unfit.so", "not a library");
	put(packs + "/Broken/pack.json", "{\"slug\": \"Broken\", \"pack_abi\": 1, \"metamodule_commit\": \"" + commit +
										 "\", \"modules\": [\"Y\", \"Broken-Z\"]}");
	put(packs + "/Broken/Broken.so", "not a library");
	put(t + "/factory/PackTest.yml", R"(PatchData:
  patch_name: PackTest
  module_slugs:
    0: HubMedium
    1: Befaco:EvenVCO
    2: Venom:Foo
    3: Unfit:X
    4: broken:Y
    5: Befaco:NoSuchModule
    6: Mystery-Module
    7: Broken-Z
)");
	setenv("METAMPC_INTERNAL_ROOT", (t + "/storage").c_str(), 1);
	setenv("METAMPC_MEDIA_ROOT", (t + "/media").c_str(), 1);

	E = mpc_engine();
	void *in = E->create((t + "/factory").c_str());
	std::string st;
	int16_t buf[256];
	auto t0 = std::chrono::steady_clock::now();
	while (std::chrono::steady_clock::now() - t0 < std::chrono::seconds(20)) {
		E->render(in, buf, 128);
		st = get(in, "status");
		if (st.find("CPU") != std::string::npos)
			break;
		std::this_thread::sleep_for(std::chrono::milliseconds(5));
	}
	printf("status: %s\n", st.c_str());
	std::string want = "PACK BROKEN FAILED TO LOAD + PACK UNFIT DOES NOT FIT + NEEDS PACK VENOM + 2 MODULES MISSING";
	CHECK(st.rfind(want + "   CPU ", 0) == 0, "status is not \"%s   CPU ...\"", want.c_str());
	CHECK(st.size() > 4 && st.substr(st.size() - 6) == "CV OFF", "status does not end in CV OFF");
	E->destroy(in);

	std::string log = slurp(packs + "/packs.log");
	printf("packs.log:\n%s", log.c_str());
	CHECK(log.find("metaMPC packs, ") == 0, "log header missing");
	CHECK(log.find("DOES NOT FIT Unfit: pack ABI 99, metaMPC needs 1") != std::string::npos, "log: Unfit line");
	CHECK(log.find("found Broken: 2 modules") != std::string::npos, "log: Broken found line");
	CHECK(log.find("FAILED Broken: ") != std::string::npos, "log: Broken failed line");

	// samples: a path on an MPC drive stays; any other is looked up in the patch's folder
	std::string st_root = t + "/storage";
	MetaMPC::set_patch_path(st_root + "/metaMPC/Drums/Kit.yml");
	std::string pd = MetaMPC::patch_dir();
	CHECK(pd == st_root + "/metaMPC/Drums", "patch_dir is %s", pd.c_str());
	auto tr = [&](const char *p) { return MetaModule::Filesystem::translate_path_to_local(p, pd, 0); };
	CHECK(tr("sdc:/samples/kick.wav") == pd + "/kick.wav", "sdc path: %s", tr("sdc:/samples/kick.wav").c_str());
	CHECK(tr("/Users/me/Samples/kick.wav") == pd + "/kick.wav", "computer path: %s",
		  tr("/Users/me/Samples/kick.wav").c_str());
	CHECK(tr("C:\\Samples\\kick.wav") == pd + "/kick.wav", "Windows path: %s", tr("C:\\Samples\\kick.wav").c_str());
	std::string on_mpc = st_root + "/Samples/kick.wav";
	CHECK(tr(on_mpc.c_str()) == on_mpc, "MPC path changed: %s", tr(on_mpc.c_str()).c_str());
	std::string on_media = t + "/media/SD/kick.wav";
	CHECK(tr(on_media.c_str()) == on_media, "media path changed: %s", tr(on_media.c_str()).c_str());
	// brand files: <internal drive>/metaMPC/userFiles/<Brand>, made when asked for
	std::string uf = MetaMPC::user_files_dir("Voxglitch");
	struct stat sb;
	CHECK(uf == st_root + "/metaMPC/userFiles/Voxglitch" && stat(uf.c_str(), &sb) == 0 && S_ISDIR(sb.st_mode),
		  "userFiles: %s", uf.c_str());

	printf("\n%s (%d failure%s)\n", failures ? "FAILED" : "PASSED", failures, failures == 1 ? "" : "s");
	return failures ? 1 : 0;
}
