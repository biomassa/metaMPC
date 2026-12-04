#include "cv_direct.hh"
#include <chrono>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <dlfcn.h>

namespace MetaMPC
{

namespace
{

// The part of paramBridge's in-process API used here (sdk/plugins/common/param_bridge_api.h, API version 3; the
// struct only grows at its end), declared here so metaMPC builds without paramBridge's sources.
struct PbApi {
	int version;
	int (*set)(int track, int inst, int id, float value);								 // 1 = queued, 0 = queue full
	int (*get)(int track, int inst, int id, float *value);
	int (*track_count)(void);															 // 0 = no track list
	int (*track_info)(int track, char *type, int type_len, char *plugin, int plugin_len); // type "cv" = CV track
};
using PbGetApi = const PbApi *(*)(int version);
constexpr const char *PbLibrary = "/data/mpc-addins/paramBridge/param_bridge.so";
constexpr int PbApiVersion = 3;
constexpr int PbInstProg = 257;	   // a track's program
constexpr int CvOutFirstId = 1417; // "CV Out 1" .. "CV Out 8" = 1417 .. 1424

const PbApi *pb_load() {
	const char *lib = std::getenv("METAMPC_PARAM_BRIDGE"); // host tests only (test/test_direct_module.cc)
	void *h = dlopen(lib && *lib ? lib : PbLibrary, RTLD_NOW | RTLD_NODELETE);
	if (!h)
		return nullptr;
	auto f = (PbGetApi)dlsym(h, "paramBridge_api");
	return f ? f(PbApiVersion) : nullptr;
}

bool is_cv_track(const PbApi *pb, int t) {
	char type[16] = {}, plug[8] = {};
	return pb->track_info(t, type, sizeof type, plug, sizeof plug) == 0 && !std::strcmp(type, "cv");
}

// hub volts -> the CV Out value (0..1 = 0..5 V)
float map_volts(float v, int map) {
	float n;
	switch (map) {
	case 1: n = (v + 5.f) / 10.f; break;  // -5..+5 V
	case 2: n = v / 10.f; break;		  // 0..10 V
	case 3: n = (v + 10.f) / 20.f; break; // -10..+10 V
	default: n = v / 5.f; break;		  // 1:1
	}
	if (!(n > 0.f)) // also NaN
		return 0.f;
	return n > 1.f ? 1.f : n;
}

constexpr float MinStep = 0.001f / 5.f; // 1 mV at the jack
// one MPC audio block: 128 frames at 44.1 kHz
constexpr auto Slot = std::chrono::nanoseconds(2902494);
constexpr auto TrackCheck = std::chrono::seconds(1);

} // namespace

CvDirect::CvDirect() {
	for (int k = 0; k < Sources; k++)
		volts_[k].store(0.f);
	for (int o = 0; o < Outputs; o++) {
		src_[o].store(o < Sources ? o + 1 : 0); // Out 3-8 -> CV Out 1-6, CV Out 7-8 Off
		map_[o].store(0);
		in_[o].store(0.f);
	}
}

CvDirect::~CvDirect() {
	quit_.store(true);
	notify();
	if (thr_.joinable())
		thr_.join();
}

void CvDirect::notify() {
	std::lock_guard<std::mutex> g{mx_};
	wake_.notify_one();
}

// The thread starts with the first switch to DIRECT (metaMPC FX and instances that never use DIRECT have none).
// Host parameter writes only (the wrapper's message thread), never the audio thread.
void CvDirect::start() {
	if (!thr_.joinable())
		thr_ = std::thread([this] { run(); });
}

void CvDirect::set_active(bool on) {
	if (on == active_.load())
		return;
	if (on)
		start();
	settings_.fetch_add(1);
	active_.store(on);
	notify();
}

void CvDirect::set_source(int out, int src) {
	if (out < 0 || out >= Outputs)
		return;
	src = src < 0 || src > Sources ? 0 : src;
	if (src_[out].exchange(src) != src)
		settings_.fetch_add(1);
}

void CvDirect::set_map(int out, int m) {
	if (out < 0 || out >= Outputs)
		return;
	m = m < 0 || m >= Maps ? 0 : m;
	if (map_[out].exchange(m) != m)
		settings_.fetch_add(1);
}

void CvDirect::set_track(int t) {
	t = t < 0 || t > MaxTrack ? 0 : t;
	if (track_.exchange(t) != t) {
		settings_.fetch_add(1);
		notify(); // look the track up at once
	}
}

void CvDirect::run() {
	using clock = std::chrono::steady_clock;
	const PbApi *pb = nullptr;
	float last[Outputs];
	unsigned seen = ~0u;
	int checked_for = -1; // the CV TRACK setting the last check was for
	auto next_check = clock::now(), next_slot = clock::now();
	while (!quit_.load()) {
		if (!active_.load()) {
			found_.store(NotChecked);
			checked_for = -1;
			std::unique_lock<std::mutex> lk{mx_};
			wake_.wait(lk, [this] { return quit_.load() || active_.load(); });
			next_check = next_slot = clock::now();
			continue;
		}
		auto now = clock::now();
		const int want = track_.load();
		if (now >= next_check || want != checked_for) {
			// the track list: paramBridge may take up to about 1 s here after a project change
			if (!pb)
				pb = pb_load();
			int f = NoBridge;
			if (pb) {
				f = NoTrack;
				if (want > 0) {
					if (is_cv_track(pb, want))
						f = want;
				} else {
					const int n = pb->track_count();
					for (int t = 1; t <= n; t++)
						if (is_cv_track(pb, t)) {
							f = t;
							break;
						}
				}
			}
			if (f != found_.load())
				seen = ~0u; // another track: send every output afresh
			found_.store(f);
			checked_for = want;
			next_check = clock::now() + TrackCheck;
			now = clock::now();
			if (next_slot < now)
				next_slot = now;
		}
		const int t = found_.load();
		if (t > 0) {
			const unsigned s = settings_.load();
			if (s != seen) {
				seen = s;
				for (float &v : last)
					v = -1.f; // never sent
			}
			const unsigned mask = in_mask_.load(std::memory_order_relaxed);
			for (int o = 0; o < Outputs; o++) {
				float v;
				if (mask & (1u << o)) {
					v = in_[o].load(std::memory_order_relaxed); // a cable into the Direct CV module's In o+1
				} else {
					const int src = src_[o].load(std::memory_order_relaxed);
					if (!src)
						continue; // Off: the output keeps its value
					v = volts_[src - 1].load(std::memory_order_relaxed);
				}
				const float n = map_volts(v, map_[o].load(std::memory_order_relaxed));
				if (last[o] >= 0.f && std::fabs(n - last[o]) < MinStep)
					continue;
				if (pb->set(t, PbInstProg, CvOutFirstId + o, n))
					last[o] = n; // queue full: try again next slot
			}
		}
		next_slot += Slot;
		if (next_slot < clock::now() - Slot * 4)
			next_slot = clock::now(); // fell behind (track check, scheduling): do not catch up in a burst
		std::unique_lock<std::mutex> lk{mx_};
		wake_.wait_until(lk, next_slot, [this, want] {
			return quit_.load() || !active_.load() || track_.load() != want;
		});
	}
}

} // namespace MetaMPC
