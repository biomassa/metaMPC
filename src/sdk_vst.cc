// sdk_vst.cc: the VST2 layer of the SDK build of metaMPC and metaMPC FX (branch gen2-sdk).
//
// It replaces mpc-vst-plugins' wrapper/vst2_wrap.c. It is a C++ port of that file (MIT licence,
// Copyright (c) 2026 sd88me), on the MPC Plugin SDK's VST2 ABI header (framework/mpc_vst2_abi.h, MIT) and the
// SDK's plugin-folder finder (framework/mpc_resources.h, MIT). Differences from the wrapper:
//   - Audio is float both ways (meta4_render_f / meta4_process_f in engine.cc). No 16-bit step, no clipping.
//   - FX: the collecting path (host blocks other than 128 frames) reads each input sample before it writes the
//     output sample at the same position (in place); the wrapper wrote first.
//   - Only the features this plugin uses are ported: no MIDI CC/NRPN control, programs, display_rev, transport key,
//     lfo_bpm or sample-accurate MIDI (all off in vst.json / params.h).
//   - Popups (shadow_skin.py "popup"): the hidden "<key>__open" param (popup_of) is kept here, never sent to the engine,
//     and set back to 0 (reported to the host) when its option param is set.
//   - Only the patch knobs (k1, k2, ...) are automatable; every setting answers no to effCanBeAutomated.
// Everything else (parameter semantics, polling, throttles, the parameter-0 deferral, the chunk) works as in the
// wrapper, so a project saved with the wrapper build loads here and the other way round.
//
// The parameter table comes from params.h, which mpc-vst-plugins' gen_vst.py writes from vst.json (it also writes
// the skin). The engine (engine.cc) owns every value: the host's reads and writes go to the engine as text.
//
// SPDX-License-Identifier: GPL-3.0-or-later (this file, as part of metaMPC; ported code: MIT, see above)

#include <cctype>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <atomic>
#include <string>
#include <pthread.h>
#include <strings.h>

#include "mpc_vst2_abi.h"
#include "mpc_resources.h"
#include "params.h"
extern "C" {
#include "engine.h"
}

#if !HAS_SONG_POS
#error "sdk_vst.cc expects HAS_SONG_POS (vst.json defines)"
#endif
#ifndef PARAM_TEXT_MAX
#define PARAM_TEXT_MAX 24
#endif

extern "C" void meta4_render_f(void *inst, float *outl, float *outr, int frames);
extern "C" void meta4_process_f(void *inst, const float *inl, const float *inr, float *outl, float *outr, int frames);

namespace {

constexpr int DspBlock = 128;   // the engine renders in 128-frame blocks, as with the wrapper

struct Wrap {
	AEffect fx;
	audioMasterCallback master;
	void *dsp;
	float blockl[DspBlock], blockr[DspBlock];
	int pos;                           // read position in the block; DspBlock = empty
#ifdef PLUG_EFFECT
	float inl[DspBlock], inr[DspBlock]; // effect: the host audio being collected for the engine
	int inpos;
#endif
	volatile int holdFrames[NPARAMS];  // momentary params: frames left before reporting back to 0
	volatile char changed[NPARAMS];    // params the plugin changed itself (step_of on an option), to report
	float last_pos[NPARAMS];           // stepped params: the last position the host asked for (-1 = none yet)
	float qacc[NPARAMS];               // qlink_ticks: turn events counted toward the next step
	signed char last_on[NPARAMS];      // last "<key>_on" told to the host, +1 (0 = unknown, -1 = no such key)
	unsigned last_text[NPARAMS];       // hash of a readout's last text
	int on_poll, text_poll;            // frames until the next "<key>_on" poll / readout poll
	volatile char need_update_display; // deferred audioMasterUpdateDisplay
	float pend0, pend0_from;           // a host set of parameter 0 not applied yet, and where it was before
	std::atomic<int> has_pend0;
	char chunk[8192];
	pthread_mutex_t lock;              // one engine call at a time (see eng_set)
	volatile char cc_changed[NPARAMS]; // changed by the engine itself, reported at most every 1024 frames
	int cc_report;
	int update_wait;                   // frames until another audioMasterUpdateDisplay may be sent
	volatile char popup_open[NPARAMS]; // popup_of params: 1 while that popup's option list is shown
};

const mpc_engine_t *g_api;

Wrap *self(AEffect *e) { return static_cast<Wrap *>(e->object); }

// One engine call at a time per instance. MPC's host sets and reads parameters, chunks and displays on its message
// thread while audio runs on another, and the engine assumes a single caller. Recursive and priority-inheriting, as in
// the wrapper. The host is never called with it held.
void eng_set(Wrap *w, const char *k, const char *v) {
	pthread_mutex_lock(&w->lock);
	g_api->set_param(w->dsp, k, v);
	pthread_mutex_unlock(&w->lock);
}
int eng_get(Wrap *w, const char *k, char *buf, int n) {
	pthread_mutex_lock(&w->lock);
	int r = g_api->get_param(w->dsp, k, buf, n);
	pthread_mutex_unlock(&w->lock);
	return r;
}
void eng_midi(Wrap *w, const uint8_t *m, int n) {
	pthread_mutex_lock(&w->lock);
	g_api->midi(w->dsp, m, n);
	pthread_mutex_unlock(&w->lock);
}
void eng_render(Wrap *w) {
	pthread_mutex_lock(&w->lock);
	meta4_render_f(w->dsp, w->blockl, w->blockr, DspBlock);
	pthread_mutex_unlock(&w->lock);
}
#ifdef PLUG_EFFECT
void eng_process(Wrap *w) {
	pthread_mutex_lock(&w->lock);
	meta4_process_f(w->dsp, w->inl, w->inr, w->blockl, w->blockr, DspBlock);
	pthread_mutex_unlock(&w->lock);
}
#endif
void eng_song_pos(Wrap *w, double ppq, double bpm, int playing, int frames) {
	pthread_mutex_lock(&w->lock);
	g_api->song_pos(w->dsp, ppq, bpm, playing, frames);
	pthread_mutex_unlock(&w->lock);
}

// automatable: the patch knobs k1, k2, ... only (the settings are not automation targets)
bool automatable(int i) {
	const char *k = PARAMS[i].key;
	if (k[0] != 'k' || !k[1])
		return false;
	for (const char *c = k + 1; *c; c++)
		if (!std::isdigit((unsigned char)*c))
			return false;
	return true;
}

float clamp01(float v) { return v < 0 ? 0 : v > 1 ? 1 : v; }

void copy_str(void *dst, const char *src, size_t max) {
	std::strncpy(static_cast<char *>(dst), src, max - 1);
	static_cast<char *>(dst)[max - 1] = 0;
}

// normalised 0..1 -> the engine's value text
void norm_to_str(const param_t *p, float n, char *buf, int len) {
	if (p->nopts)
		std::snprintf(buf, len, "%d", (int)lroundf(clamp01(n) * (p->nopts - 1)));
	else if (p->int_display)
		std::snprintf(buf, len, "%ld", lroundf(p->min + (p->max - p->min) * clamp01(n)));
	else
		std::snprintf(buf, len, "%g", p->min + (p->max - p->min) * clamp01(n));
}

// the engine's value text (number or option label) -> normalised 0..1
float str_to_norm(const param_t *p, const char *s) {
	if (p->nopts) {
		int idx = -1;
		if (std::isdigit((unsigned char)s[0]))
			idx = std::atoi(s);
		else
			for (int i = 0; i < p->nopts; i++)
				if (!strcasecmp(s, p->opts[i]))
					idx = i;
		if (idx < 0)
			idx = 0;
		return p->nopts > 1 ? (float)idx / (p->nopts - 1) : 0;
	}
	return p->max > p->min ? clamp01((float)((std::atof(s) - p->min) / (p->max - p->min))) : 0;
}

float get_norm(Wrap *w, int i) {
	char buf[64];
	if (i < 0 || i >= NPARAMS)
		return 0;
	if (i == 0 && w->has_pend0.load(std::memory_order_acquire))
		return w->pend0;
	if (PARAMS[i].popup_of >= 0)
		return w->popup_open[i] ? 1.0f : 0.0f;
	if (PARAMS[i].string_display) {
		// a text param's value is not its text: the engine may expose "<key>_on" (list-tile selection)
		char k2[96];
		std::snprintf(k2, sizeof k2, "%s_on", PARAMS[i].key);
		if (eng_get(w, k2, buf, sizeof buf) > 0)
			return std::atoi(buf) ? 1.0f : 0.0f;
	}
	if (eng_get(w, PARAMS[i].key, buf, sizeof buf) <= 0)
		return PARAMS[i].def;
	return str_to_norm(&PARAMS[i], buf);
}

// Where a stepped param (option list, whole number) lands, in steps from its minimum: round toward the way it moves
// (see the wrapper's comment: data wheel nudges vs. continuous Q-Link sweeps).
float settle(float pos, float cur, float last) {
	if (std::fabs(pos - std::round(pos)) <= 0.001f)
		return std::round(pos);
	float dir = (last >= 0 && std::fabs(pos - last) < 0.5f) ? pos - last : pos - cur;
	if (dir == 0)
		return std::round(cur);
	return dir > 0 ? std::ceil(pos - 0.001f) : std::floor(pos + 0.001f);
}

void set_param_now(Wrap *w, int i, float n) {
	char buf[64];
	if (i < 0 || i >= NPARAMS)
		return;
	const param_t *p = &PARAMS[i];
	if (p->popup_of >= 0) {
		// a popup's open flag: the skin's field toggles it; it never goes to the engine
		w->popup_open[i] = n > 0.5f ? 1 : 0;
		return;
	}
	if (p->step_target >= 0) {
		// a momentary nudge of ANOTHER param (page_prev/next, patch_prev/next): read the target's current value
		// from the engine and step it. This trigger's own key never goes to the engine.
		if (n > 0.5f) {
			const param_t *tp = &PARAMS[p->step_target];
			if (tp->nopts > 1 && eng_get(w, tp->key, buf, sizeof buf) > 0) {
				int idx = (int)lroundf(str_to_norm(tp, buf) * (tp->nopts - 1)) + (int)lroundf(p->step_delta);
				idx = ((idx % tp->nopts) + tp->nopts) % tp->nopts;
				norm_to_str(tp, (float)idx / (tp->nopts - 1), buf, sizeof buf);
				eng_set(w, tp->key, buf);
				w->changed[p->step_target] = 1;
			} else if (eng_get(w, tp->key, buf, sizeof buf) > 0) {
				float cur = (float)std::atof(buf) + p->step_delta;
				if (cur < tp->min)
					cur = tp->min;
				if (cur > tp->max)
					cur = tp->max;
				std::snprintf(buf, sizeof buf, "%g", cur);
				eng_set(w, tp->key, buf);
			}
			w->holdFrames[i] = 1;
		}
		// readouts that show the target have no value change of their own: ask the host to re-read them
		w->need_update_display = 1;
		return;
	}
	if (p->nudge_gain > 1 && p->nopts <= 1 && p->max > p->min) {
		const float cur = get_norm(w, i), d = n - cur;
		if (d != 0 && std::fabs(d) < 0.02f)
			n = clamp01(cur + d * p->nudge_gain);
	}
	if (p->nopts > 1) {
		float pos = clamp01(n) * (p->nopts - 1), cur = get_norm(w, i) * (p->nopts - 1), idx;
		const bool nudge = std::fabs(pos - std::round(pos)) > 0.001f;
		if (p->qlink_ticks > 1 && nudge && std::fabs(pos - cur) < 0.5f) {
			float d = pos - cur;
			w->last_pos[i] = pos;
			if (d * w->qacc[i] < 0)
				w->qacc[i] = 0;
			w->qacc[i] += d > 0 ? 1 : -1;
			if (std::fabs(w->qacc[i]) < p->qlink_ticks)
				return;
			w->qacc[i] = 0;
			idx = std::round(cur) + (d > 0 ? 1 : -1);
		} else {
			w->qacc[i] = 0;
			idx = settle(pos, cur, w->last_pos[i]);
			w->last_pos[i] = pos;
		}
		n = clamp01(idx / (p->nopts - 1));
	} else if (p->int_display && p->max > p->min) {
		float span = p->max - p->min, pos = clamp01(n) * span, cur = get_norm(w, i) * span, steps;
		float tickmax = p->nudge_pct > 0 ? std::fmax(0.5f, span * p->nudge_pct / 100.0f) : 0.5f;
		bool edge = (pos < 0.001f || pos > span - 0.001f) && std::fabs(pos - cur) >= 0.5f;
		if ((p->qlink_ticks > 1 || p->nudge_pct > 0) && (std::fabs(pos - std::round(pos)) > 0.001f || edge) &&
			std::fabs(pos - cur) < tickmax) {
			float d = pos - cur;
			w->last_pos[i] = pos;
			if (p->qlink_ticks > 1) {
				if (d * w->qacc[i] < 0)
					w->qacc[i] = 0;
				w->qacc[i] += d > 0 ? 1 : -1;
				if (std::fabs(w->qacc[i]) < p->qlink_ticks)
					return;
				w->qacc[i] = 0;
			}
			steps = std::round(cur) + (d > 0 ? 1 : -1);
		} else {
			w->qacc[i] = 0;
			steps = settle(pos, cur, w->last_pos[i]);
			w->last_pos[i] = pos;
		}
		n = clamp01(steps / span);
	}
	// list tiles: the echo of our own "<key>_on" report must not re-select the row that just turned off
	if (p->string_display && w->last_on[i] >= 0) {
		int on = n > 0.5f ? 1 : 0;
		if (w->last_on[i] == on + 1)
			return;
		w->last_on[i] = (signed char)(on + 1);
	}
	norm_to_str(p, n, buf, sizeof buf);
	eng_set(w, p->key, buf);
	// an option picked in a popup's list: close the list (reported to the host in housekeeping)
	for (int j = 0; j < NPARAMS; j++)
		if (PARAMS[j].popup_of == i && w->popup_open[j]) {
			w->popup_open[j] = 0;
			w->changed[j] = 1;
		}
	if (p->momentary && n > 0.5f)
		w->holdFrames[i] = p->hold_ms > 0 ? (int)(p->hold_ms * 44.1f) : 1;
	// no UpdateDisplay for a plain host write (MPC rebuilds its screen on each one); "refresh_display" opts in
	if (p->refresh_display)
		w->need_update_display = 1;
}

// MPC's host sets parameter 0 to the end of its range and straight back whenever it gets ready to play. Hold a host
// set of parameter 0 until the next block (or a read of it, its text, the state, another parameter); only the last
// one counts, and a pair that ends where it started is dropped.
void flush_pend0(Wrap *w) {
	if (!w->has_pend0.exchange(0, std::memory_order_acq_rel))
		return;
	if (std::fabs(w->pend0 - w->pend0_from) > 1e-6f)
		set_param_now(w, 0, w->pend0);
}

void setParameter(AEffect *e, VstInt32 i, float n) {
	Wrap *w = self(e);
	if (i == 0) {
		if (!w->has_pend0.load(std::memory_order_acquire))
			w->pend0_from = get_norm(w, 0);
		w->pend0 = n;
		w->has_pend0.store(1, std::memory_order_release);
		return;
	}
	flush_pend0(w);
	set_param_now(w, i, n);
}

float getParameter(AEffect *e, VstInt32 i) {
	Wrap *w = self(e);
	if (i == 0)
		flush_pend0(w);
	return get_norm(w, i);
}

void update_song_pos(Wrap *w, VstInt32 n) {
	auto *ti = reinterpret_cast<VstTimeInfo *>(
		w->master(&w->fx, audioMasterGetTime, 0, kVstTempoValid | kVstPpqPosValid, nullptr, 0.0f));
	if (!ti)
		return;
	const bool ok = (ti->flags & kVstPpqPosValid) && (ti->flags & kVstTempoValid) && ti->tempo > 0;
	eng_song_pos(w, ok ? ti->ppqPos : -1.0, ok ? ti->tempo : 0.0, (ti->flags & kVstTransportPlaying) != 0, n);
}

void housekeeping(Wrap *w, VstInt32 n) {
	update_song_pos(w, n);
	// a momentary param fired: tell the host it is back to 0 (not from inside its own setParameter call)
	for (int i = 0; i < NPARAMS; i++)
		if (w->holdFrames[i] > 0 && (w->holdFrames[i] -= n) <= 0) {
			w->holdFrames[i] = 0;
			w->master(&w->fx, audioMasterAutomate, i, 0, nullptr, 0.0f);
		}
	for (int i = 0; i < NPARAMS; i++)
		if (w->changed[i]) {
			w->changed[i] = 0;
			w->master(&w->fx, audioMasterAutomate, i, 0, nullptr, get_norm(w, i));
		}
	// text params: "<key>_on" every 10 ms (pushed with audioMasterAutomate), readout text every 100 ms (an
	// UpdateDisplay when it changed)
	int poll_on = (w->on_poll -= n) <= 0, poll_text = (w->text_poll -= n) <= 0;
	if (poll_on && (w->on_poll += 441) <= 0)
		w->on_poll = 441;
	if (poll_text && (w->text_poll += 4410) <= 0)
		w->text_poll = 4410;
	for (int i = 0; (poll_on || poll_text) && i < NPARAMS; i++) {
		if (!PARAMS[i].string_display || PARAMS[i].no_poll)
			continue;
		char k2[96], b2[64];
		if (poll_on && w->last_on[i] >= 0) {
			std::snprintf(k2, sizeof k2, "%s_on", PARAMS[i].key);
			if (eng_get(w, k2, b2, sizeof b2) > 0) {
				int on = std::atoi(b2) ? 1 : 0;
				if (w->last_on[i] != on + 1) {
					w->last_on[i] = (signed char)(on + 1);
					w->master(&w->fx, audioMasterAutomate, i, 0, nullptr, (float)on);
					w->need_update_display = 1;
				}
			} else
				w->last_on[i] = -1;
		}
		if (poll_text && eng_get(w, PARAMS[i].key, b2, sizeof b2) > 0) {
			unsigned h = 2166136261u; // FNV-1a
			for (const char *s = b2; *s; s++)
				h = (h ^ (unsigned char)*s) * 16777619u;
			if (h != w->last_text[i]) {
				w->last_text[i] = h;
				w->need_update_display = 1;
			}
		}
	}
	// parameters the engine changed by itself (mpc_engine_changed): reported as a MIDI CC's change would be
	{
		char key[64];
		pthread_mutex_lock(&w->lock);
		for (int k = 0; k < NPARAMS && mpc_engine_changed(w->dsp, key, sizeof key) > 0; k++)
			for (int i = 0; i < NPARAMS; i++)
				if (!std::strcmp(PARAMS[i].key, key)) {
					w->last_pos[i] = -1;
					w->cc_changed[i] = 1;
					if (PARAMS[i].nopts > 1)
						w->need_update_display = 1;
					break;
				}
		pthread_mutex_unlock(&w->lock);
	}
	if ((w->cc_report -= n) <= 0) {
		w->cc_report = 1024;
		for (int i = 0; i < NPARAMS; i++)
			if (w->cc_changed[i]) {
				w->cc_changed[i] = 0;
				w->master(&w->fx, audioMasterAutomate, i, 0, nullptr, get_norm(w, i));
			}
	}
	// at most one UpdateDisplay per 50 ms (2205 frames); a request inside that window waits
	if (w->update_wait > 0)
		w->update_wait -= n;
	if (w->need_update_display && w->update_wait <= 0) {
		w->need_update_display = 0;
		w->update_wait = 2205;
		w->master(&w->fx, audioMasterUpdateDisplay, 0, 0, nullptr, 0.0f);
	}
}

#ifdef PLUG_EFFECT
// An effect: whole 128-frame host blocks go straight through the engine (MPC's period is 128, so no added latency);
// any other block size is collected and processed one block late. In place (the MPC passes the same buffers as
// inputs and outputs): every input sample is read before the output sample at the same position is written. (The
// wrapper's collecting path wrote first; fixed here.) A missing input (a scanner's probe) is silence.
void run_block(AEffect *e, float **in, float **out, VstInt32 n, bool accumulate) {
	Wrap *w = self(e);
	flush_pend0(w);
	housekeeping(w, n);
	const bool have_in = in && in[0] && in[1];
	VstInt32 i = 0;
	while (i < n) {
		if (w->inpos == 0 && w->pos >= DspBlock && n - i >= DspBlock) {
			for (int j = 0; j < DspBlock; j++) {
				w->inl[j] = have_in ? in[0][i + j] : 0.f;
				w->inr[j] = have_in ? in[1][i + j] : 0.f;
			}
			eng_process(w);
			for (int j = 0; j < DspBlock; j++) {
				if (accumulate) {
					out[0][i + j] += w->blockl[j];
					out[1][i + j] += w->blockr[j];
				} else {
					out[0][i + j] = w->blockl[j];
					out[1][i + j] = w->blockr[j];
				}
			}
			i += DspBlock;
			continue;
		}
		w->inl[w->inpos] = have_in ? in[0][i] : 0.f;
		w->inr[w->inpos] = have_in ? in[1][i] : 0.f;
		float l = 0, r = 0;
		if (w->pos < DspBlock) {
			l = w->blockl[w->pos];
			r = w->blockr[w->pos];
			w->pos++;
		}
		if (accumulate) {
			out[0][i] += l;
			out[1][i] += r;
		} else {
			out[0][i] = l;
			out[1][i] = r;
		}
		if (++w->inpos == DspBlock) {
			eng_process(w);
			w->pos = 0;
			w->inpos = 0;
		}
		i++;
	}
}

void processReplacing(AEffect *e, float **in, float **out, VstInt32 n) {
	run_block(e, in, out, n, false);
}
void process(AEffect *e, float **in, float **out, VstInt32 n) {
	run_block(e, in, out, n, true);
}
#else
// accumulate: VST2's legacy process(), which adds to the outputs
void run_block(AEffect *e, float **out, VstInt32 n, bool accumulate) {
	Wrap *w = self(e);
	flush_pend0(w);
	housekeeping(w, n);
	for (VstInt32 i = 0; i < n; i++) {
		if (w->pos >= DspBlock) {
			eng_render(w);
			w->pos = 0;
		}
		const float l = w->blockl[w->pos], r = w->blockr[w->pos];
		if (accumulate) {
			out[0][i] += l;
			out[1][i] += r;
		} else {
			out[0][i] = l;
			out[1][i] = r;
		}
		w->pos++;
	}
}

void processReplacing(AEffect *e, float **in, float **out, VstInt32 n) {
	(void)in;
	run_block(e, out, n, false);
}
void process(AEffect *e, float **in, float **out, VstInt32 n) {
	(void)in;
	run_block(e, out, n, true);
}
#endif

VstIntPtr dispatcher(AEffect *e, VstInt32 op, VstInt32 idx, VstIntPtr v, void *p, float o) {
	Wrap *w = self(e);
	(void)o;
	switch (op) {
	case effOpen:
		return 1;
	case effClose:
		g_api->destroy(w->dsp);
		pthread_mutex_destroy(&w->lock);
		w->~Wrap();
		std::free(w);
		return 1;
	case effGetPlugCategory:
#ifdef PLUG_EFFECT
		return kPlugCategEffect;
#else
		return kPlugCategSynth;
#endif
	case effGetEffectName:
	case effGetProductString:
		copy_str(p, PLUG_NAME, 32);
		return 1;
	case effGetVendorString:
		copy_str(p, PLUG_VENDOR, 32);
		return 1;
	case effGetVendorVersion:
		return PLUG_VERSION;
	case effGetVstVersion:
		return 2400;
	case effCanBeAutomated:
		return idx >= 0 && idx < NPARAMS && automatable(idx);
	case effGetParamName:
		if (idx >= 0 && idx < NPARAMS) {
			char buf[64], k2[96];
			std::snprintf(k2, sizeof k2, "%s_name", PARAMS[idx].key);
			if (PARAMS[idx].dynamic_name && eng_get(w, k2, buf, sizeof buf) > 0)
				copy_str(p, buf, 32);
			else
				copy_str(p, PARAMS[idx].name, 32);
		}
		return 1;
	case effGetParamLabel:
		if (idx >= 0 && idx < NPARAMS)
			copy_str(p, PARAMS[idx].unit, 8);
		return 1;
	case effGetParamDisplay: {
		char buf[PARAM_TEXT_MAX > 64 ? PARAM_TEXT_MAX : 64];
		if (idx < 0 || idx >= NPARAMS)
			return 0;
		if (idx == 0)
			flush_pend0(w);
		const param_t *pp = &PARAMS[idx];
		char k2[96];
		std::snprintf(k2, sizeof k2, "%s_display", pp->key);
		if (pp->dynamic_display && eng_get(w, k2, buf, sizeof buf) > 0) {
			copy_str(p, buf, PARAM_TEXT_MAX);
		} else if (pp->nopts) {
			int k = (int)lroundf(get_norm(w, idx) * (pp->nopts - 1));
			copy_str(p, pp->opts[k], PARAM_TEXT_MAX);
		} else if (eng_get(w, pp->key, buf, sizeof buf) > 0) {
			if (pp->string_display)
				copy_str(p, buf, PARAM_TEXT_MAX);
			else
				std::snprintf(static_cast<char *>(p), 24, "%.*f",
							  (pp->int_display || std::fabs(pp->max - pp->min) > 20) ? 0 : 1, std::atof(buf));
		}
		return 1;
	}
	case effSetSampleRate:
	case effSetBlockSize:
	case effMainsChanged:
		return 1;
	case effProcessEvents: {
		auto *ev = static_cast<VstEvents *>(p);
		for (int i = 0; i < ev->numEvents; i++)
			if (ev->events[i]->type == kVstMidiType) {
				auto *m = reinterpret_cast<VstMidiEvent *>(ev->events[i]);
				eng_midi(w, reinterpret_cast<const uint8_t *>(m->midiData), 3);
			}
		return 1;
	}
	case effSetProgram:
		flush_pend0(w);
		return 1;
	case effGetProgram:
		return 0;
	case effGetProgramName:
		static_cast<char *>(p)[0] = 0;
		return 1;
	case effGetProgramNameIndexed:
		static_cast<char *>(p)[0] = 0;
		return 0;
	case effCanDo:
		return (!std::strcmp(static_cast<const char *>(p), "receiveVstEvents") ||
				!std::strcmp(static_cast<const char *>(p), "receiveVstMidiEvent") ||
				!std::strcmp(static_cast<const char *>(p), "receiveVstTimeInfo"))
				   ? 1
				   : -1;
	case effGetChunk: {
		flush_pend0(w);
		int len = eng_get(w, "state", w->chunk, sizeof w->chunk);
		if (len <= 0)
			return 0;
		*static_cast<void **>(p) = w->chunk;
		return (VstIntPtr)std::strlen(w->chunk) + 1;
	}
	case effSetChunk: {
		if (v <= 0 || (size_t)v > sizeof w->chunk)
			return 0;
		std::memcpy(w->chunk, p, v);
		w->chunk[v - 1] = 0;
		w->has_pend0.store(0, std::memory_order_release); // a restore sets parameter 0 too
		eng_set(w, "state", w->chunk);
		// a restore shows every popup closed (the open flags are not part of the state)
		for (int i = 0; i < NPARAMS; i++)
			if (PARAMS[i].popup_of >= 0 && w->popup_open[i]) {
				w->popup_open[i] = 0;
				w->changed[i] = 1;
			}
		return 1;
	}
	default:
		return 0;
	}
}

} // namespace

extern "C" __attribute__((visibility("default"))) AEffect *VSTPluginMain(audioMasterCallback master) {
	if (!g_api)
		g_api = mpc_engine();
	if (!g_api || !g_api->song_pos)
		return nullptr;
	void *mem = std::calloc(1, sizeof(Wrap));
	if (!mem)
		return nullptr;
	Wrap *w = new (mem) Wrap; // zeroed by calloc; the atomic is constructed here
	w->has_pend0.store(0);
	pthread_mutexattr_t ma;
	pthread_mutexattr_init(&ma);
	pthread_mutexattr_settype(&ma, PTHREAD_MUTEX_RECURSIVE);
	pthread_mutexattr_setprotocol(&ma, PTHREAD_PRIO_INHERIT);
	pthread_mutex_init(&w->lock, &ma);
	pthread_mutexattr_destroy(&ma);
	// factory patches: <plugin folder>/patches (the folder with plugin.json, found by the SDK's mpc_resources.h)
	const std::string folder = mpc::pluginFolder();
	const std::string data_dir = folder.empty() ? std::string() : folder + "/" MODULE_SUBDIR;
	w->dsp = g_api->create(data_dir.empty() ? nullptr : data_dir.c_str());
	if (!w->dsp) {
		pthread_mutex_destroy(&w->lock);
		w->~Wrap();
		std::free(w);
		return nullptr;
	}
	w->master = master;
	w->pos = DspBlock;
	for (int i = 0; i < NPARAMS; i++)
		w->last_pos[i] = -1;
	AEffect *e = &w->fx;
	e->magic = kEffectMagic;
	e->dispatcher = dispatcher;
	e->process = process;
	e->setParameter = setParameter;
	e->getParameter = getParameter;
	e->processReplacing = processReplacing;
	e->numParams = NPARAMS;
	e->numPrograms = 0;
	e->numOutputs = 2;
#ifdef PLUG_EFFECT
	e->numInputs = 2;
	e->flags = effFlagsCanReplacing | effFlagsProgramChunks;
#else
	e->numInputs = 0;
	e->flags = effFlagsCanReplacing | effFlagsIsSynth | effFlagsProgramChunks;
#endif
	e->uniqueID = PLUG_UID;
	e->version = PLUG_VERSION;
	e->object = w;
	return e;
}
