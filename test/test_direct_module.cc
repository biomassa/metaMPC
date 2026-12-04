// test_direct_module.cc: the VCV module "metaMPC:DirectCV" in a patch, through the whole engine, against
// test/fake_param_bridge.cc (METAMPC_PARAM_BRIDGE points the engine's Direct CV at it).
// The patch: Befaco Voltio (a fixed 2 V) cabled into Direct CV In 3 and In 8, and VCV's Scope. test/fake_scope.cc
// registers a "Fundamental:Scope" module, as the Fundamental brand pack does on the MPC.
// Checks: the status line counts neither Direct CV nor Scope (not missing, not in N MODULES); metaMPC does not load
// Scope (no page: only Voltio's page); in DIRECT mode CV Out 3 and 8 get 2 V
// (CV Out 3 in place of its SOURCE, hub Out 5); CV Out 8 goes through its map (+-5); CV Out 1 still follows its
// SOURCE (hub Out 3, 0 V here).
extern "C" {
#include "engine.h"
}
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <dlfcn.h>
#include <string>
#include <thread>
#include <vector>

struct Rec {
	double t;
	int track, inst, id;
	float v;
};
static const mpc_engine_t *E;
extern "C" int fake_scope_register();
static int fails = 0;
#define CHECK(c, ...)                                                                                                  \
	do {                                                                                                               \
		if (!(c)) {                                                                                                    \
			fails++;                                                                                                   \
			std::printf("FAIL " __VA_ARGS__);                                                                          \
		} else                                                                                                         \
			std::printf("ok   " __VA_ARGS__);                                                                          \
		std::printf("\n");                                                                                             \
	} while (0)

static std::string get(void *in, const char *k) {
	char b[8192];
	int n = E->get_param(in, k, b, sizeof b);
	return n > 0 ? std::string(b) : std::string();
}

static void render(void *in, int blocks) {
	int16_t buf[256];
	for (int i = 0; i < blocks; i++) {
		E->render(in, buf, 128);
		std::this_thread::sleep_for(std::chrono::microseconds(500));
	}
}

// the last value sent to a CV Out parameter id, or -1
static float last(std::vector<Rec> const &rec, int id) {
	float v = -1.f;
	for (auto &r : rec)
		if (r.id == id)
			v = r.v;
	return v;
}

int main(int argc, char **argv) {
	std::string root = argv[1], fake = argv[2];
	void *h = dlopen(fake.c_str(), RTLD_NOW | RTLD_GLOBAL);
	auto rec = ((std::vector<Rec> * (*)()) dlsym(h, "fake_rec"))();
	setenv("METAMPC_PARAM_BRIDGE", fake.c_str(), 1);

	std::string t = root + "/build/test/direct_module";
	std::system(("rm -rf '" + t + "' && mkdir -p '" + t + "/storage/metaMPC/packs' '" + t + "/factory' '" + t + "/media'")
					.c_str());
	FILE *f = std::fopen((t + "/factory/DirectModule.yml").c_str(), "wb");
	std::fputs(R"(PatchData:
  patch_name: DirectModule
  module_slugs:
    0: HubMedium
    1: Befaco:Voltio
    2: metaMPC:DirectCV
    3: Fundamental:Scope
  int_cables:
    - out:
        module_id: 1
        jack_id: 0
      ins:
        - module_id: 2
          jack_id: 2
        - module_id: 2
          jack_id: 7
        - module_id: 3
          jack_id: 0
  static_knobs:
    - module_id: 1
      param_id: 0
      value: 0.2
)",
			   f);
	std::fclose(f);
	setenv("METAMPC_INTERNAL_ROOT", (t + "/storage").c_str(), 1);
	setenv("METAMPC_MEDIA_ROOT", (t + "/media").c_str(), 1);

	E = mpc_engine();
	// the first instance registers the built-in modules; Scope (a copy of Voltio) can only be registered after that
	std::system(("mkdir -p '" + t + "/empty'").c_str());
	E->destroy(E->create((t + "/empty").c_str()));
	CHECK(fake_scope_register(), "a Fundamental:Scope module is registered");
	void *in = E->create((t + "/factory").c_str());
	std::string st;
	auto t0 = std::chrono::steady_clock::now();
	while (std::chrono::steady_clock::now() - t0 < std::chrono::seconds(20)) {
		render(in, 1);
		st = get(in, "status");
		if (st.find("CPU") != std::string::npos)
			break;
	}
	std::printf("status: %s\n", st.c_str());
	CHECK(st.rfind("1 MODULES   CPU ", 0) == 0, "no missing module or pack; Direct CV and Scope not counted");
	CHECK(get(in, "page_pos") == "1 / 1", "Scope is not loaded: only Voltio's page (pages %s)", get(in, "page_pos").c_str());

	E->set_param(in, "cv8_map", "1"); // +-5
	E->set_param(in, "cv_mode", "3"); // DIRECT
	render(in, 300);				  // about 1 s
	std::printf("sent %zu values\n", rec->size());
	CHECK(std::fabs(last(*rec, 1419) - 0.4f) < 1e-4, "CV Out 3 = Voltio 2 V (0.4), got %g", last(*rec, 1419));
	CHECK(std::fabs(last(*rec, 1424) - 0.7f) < 1e-4, "CV Out 8 = Voltio 2 V through +-5 (0.7), got %g",
		  last(*rec, 1424));
	CHECK(std::fabs(last(*rec, 1417)) < 1e-4, "CV Out 1 follows its SOURCE (hub Out 3 = 0 V), got %g",
		  last(*rec, 1417));
	E->destroy(in);
	std::printf(fails ? "RESULT FAIL %d\n" : "RESULT PASS\n", fails);
	return fails != 0;
}
