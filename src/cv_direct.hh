// metaMPC: Direct CV. The patch's hub Out 3-8 drive the MPC's CV outputs through a CV track, without MIDI.
//
// A CV track's program has the parameters "CV Out 1" .. "CV Out 8" (MPC parameter ids 1417-1424, value 0..1 = 0..5 V
// at the jack, measured on an MPC One G2). paramBridge (loaded in-process, /data/mpc-addins/paramBridge) sets them.
// The MPC writes the jacks once per audio block (2.9 ms at 128 frames and 44.1 kHz, measured), so a thread of this
// class's own sends one round after each audio block of metaMPC (block_done(), from the audio thread): for each output
// only a value that moved 1 mV or more since the last value sent.
// An output that is not driven (source OFF, mode not DIRECT, no patch) keeps its last value.
//
// Per output (CV Out 1-8): a source (Off, hub Out 3 .. Out 8) and a voltage map:
//   1:1      0..5 V in -> 0..5 V (clipped)
//   +-5      -5..+5 V  -> 0..5 V
//   0-10     0..10 V   -> 0..5 V
//   +-10     -10..+10 V -> 0..5 V
// The track: Auto (the first CV track of the project) or a track number; checked once per second.
// The audio thread only stores the latest hub output values (sample(), sample_inputs()) and wakes the thread
// (block_done(): a futex wake on Linux, never blocking); it never calls paramBridge.
//
// A patch can also hold the VCV module "metaMPC:DirectCV" (vcv/ in this repository; it has no MetaModule module). A
// cable into its In N drives CV Out N in place of the SOURCE setting, through CV Out N's map (sample_inputs()).
#pragma once
#include <atomic>
#include <chrono>
#include <thread>

namespace MetaMPC
{

// A wake-up counter: post() from any thread, the audio thread included (it never blocks or allocates); one waiting
// thread. wait_until() takes all posts at once.
class Wake {
public:
	Wake();
	~Wake();
	Wake(const Wake &) = delete;
	Wake &operator=(const Wake &) = delete;
	void post();
	// true: woken by post(); false: the time came first
	bool wait_until(std::chrono::steady_clock::time_point t);

private:
	std::atomic<int> n_{0};
#ifdef __APPLE__
	void *sem_; // dispatch_semaphore_t (host tests)
#endif
};

class CvDirect {
public:
	static constexpr int Outputs = 8, Sources = 6, Maps = 4, MaxTrack = 32;
	// found(): a track number, or one of these
	static constexpr int NotChecked = -2, NoBridge = -1, NoTrack = 0;

	CvDirect();
	~CvDirect();

	void set_active(bool on); // CV OUT mode DIRECT
	bool active() const {
		return active_.load(std::memory_order_relaxed);
	}
	void set_source(int out, int src); // src: 0 = Off, 1..6 = hub Out 3..8
	void set_map(int out, int map);
	void set_track(int t); // 0 = Auto, 1..MaxTrack
	int source(int out) const {
		return src_[out].load(std::memory_order_relaxed);
	}
	int map(int out) const {
		return map_[out].load(std::memory_order_relaxed);
	}
	int track() const {
		return track_.load(std::memory_order_relaxed);
	}
	int found() const {
		return found_.load(std::memory_order_relaxed);
	}

	// audio thread: hub Out 3..8 in volts
	void sample(const float *volts6) {
		for (int k = 0; k < Sources; k++)
			volts_[k].store(volts6[k], std::memory_order_relaxed);
	}

	// audio thread: the Direct CV module's In 1..8 in volts; bit N of mask = In N+1 has a cable (it then drives CV Out
	// N+1 in place of its source). mask 0 = the patch has no Direct CV module or no cable into it.
	void sample_inputs(const float *volts8, unsigned mask) {
		for (int o = 0; o < Outputs; o++)
			if (mask & (1u << o))
				in_[o].store(volts8[o], std::memory_order_relaxed);
		if (in_mask_.exchange(mask, std::memory_order_relaxed) != mask)
			settings_.fetch_add(1); // another patch or other cables: send every output afresh
	}
	unsigned input_mask() const {
		return in_mask_.load(std::memory_order_relaxed);
	}

	// audio thread, at the end of each block while active(): the thread sends one round
	void block_done() {
		wake_.post();
	}

private:
	std::atomic<float> volts_[Sources];
	std::atomic<float> in_[Outputs];
	std::atomic<unsigned> in_mask_{0};
	std::atomic<int> src_[Outputs], map_[Outputs];
	std::atomic<int> track_{0}, found_{NotChecked};
	std::atomic<bool> active_{false}, quit_{false};
	std::atomic<unsigned> settings_{0}; // bumped by every setting change: the thread sends every output afresh

	std::thread thr_;
	Wake wake_;
	void start();
	void notify();
	void run();
};

} // namespace MetaMPC
