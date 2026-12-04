// test_cv_direct.cc: Direct CV (src/cv_direct.cc) against test/fake_param_bridge.cc. run_tests.sh builds a copy of
// cv_direct.cc that loads the fake library in place of /data/mpc-addins/paramBridge/param_bridge.so.
// Checks: nothing sent while inactive; AUTO finds the CV track; values, ids and the program; the 1 mV threshold; the
// four maps; a setting change sends again; a new value goes out only after an audio block (block_done()), one round
// per block; source OFF holds; a track number that is not a CV track sends nothing; AUTO follows the CV track within
// 1 s; inactive again sends nothing.
#include "cv_direct.hh"
#include <cstdio>
#include <thread>
#include <vector>
#include <dlfcn.h>
#include <cmath>
struct Rec { double t; int track, inst, id; float v; };
using namespace MetaMPC;
int fails=0;
static float last(std::vector<Rec> const&rec,int id){ float v=-1; for(auto&r:rec) if(r.id==id) v=r.v; return v; }
#define CHECK(c,...) do{ if(!(c)){fails++; std::printf("FAIL " __VA_ARGS__); std::printf("\n");} else {std::printf("ok   " __VA_ARGS__); std::printf("\n");} }while(0)
int main(int, char **argv){
  void*h=dlopen(argv[1],RTLD_NOW|RTLD_GLOBAL);
  auto rec=((std::vector<Rec>*(*)())dlsym(h,"fake_rec"))();
  auto setcv=(void(*)(int))dlsym(h,"fake_set_cv");
  using namespace std::chrono_literals;
  {
  CvDirect d;
  float v[6]={1,2,3,4,5,-1};
  d.sample(v);
  std::this_thread::sleep_for(50ms);
  CHECK(rec->empty(), "inactive: nothing sent");
  d.set_active(true);
  std::this_thread::sleep_for(50ms);
  CHECK(d.found()==3, "auto found CV track 3 (got %d)", d.found());
  // first slot: 6 outputs (7,8 Off)
  int n=0; for(auto&r:*rec) n++;
  CHECK(n==6, "first send: 6 values (got %d)", n);
  bool ok=true; for(int o=0;o<6;o++){ auto&r=(*rec)[o]; float want=std::fmin(std::fmax(v[o]/5.f,0.f),1.f); if(r.track!=3||r.inst!=257||r.id!=1417+o||std::fabs(r.v-want)>1e-6) ok=false; }
  CHECK(ok, "values 1:1, ids 1417-1422, prog, track 3");
  rec->clear();
  std::this_thread::sleep_for(100ms);
  CHECK(rec->empty(), "steady values: nothing more sent (%zu)", rec->size());
  float v2[6]={1.0005f,2,3,4,5,-1}; d.sample(v2); d.block_done(); std::this_thread::sleep_for(20ms);
  CHECK(rec->empty(), "0.5 mV change: not sent");
  float v3[6]={1.0012f,2,3,4,5,-1}; d.sample(v3); std::this_thread::sleep_for(50ms);
  CHECK(rec->empty(), "no audio block: the new value is not sent yet (%zu)", rec->size());
  d.block_done(); std::this_thread::sleep_for(20ms);
  CHECK(rec->size()==1 && (*rec)[0].id==1417, "1.2 mV change: one value (%zu)", rec->size());
  rec->clear();
  // maps
  d.set_map(0,1); d.set_map(1,2); d.set_map(2,3); std::this_thread::sleep_for(20ms);
  float m[3]={0}; for(auto&r:*rec) if(r.id<1420) m[r.id-1417]=r.v;
  CHECK(std::fabs(m[0]-(1.0012f+5)/10)<1e-5 && std::fabs(m[1]-0.2f)<1e-6 && std::fabs(m[2]-(3+10)/20.f)<1e-6, "maps ±5 / 0-10 / ±10: %g %g %g", m[0],m[1],m[2]);
  CHECK(rec->size()==6, "a setting change re-sends all driven outputs (%zu)", rec->size());
  rec->clear();
  // rate: a new value and a block every 1 ms for 290 blocks -> one send per block
  for(int i=0;i<290;i++){ float vv[6]={i*0.01f,2,3,4,5,-1}; d.sample(vv); d.block_done(); std::this_thread::sleep_for(1ms);}
  std::this_thread::sleep_for(20ms);
  int c=0; for(auto&r:*rec) if(r.id==1417) c++;
  CHECK(c <= 290 && c >= 290*0.9, "one send per block: %d sends for 290 blocks", c);
  rec->clear();
  // off source holds
  d.set_source(0,0); std::this_thread::sleep_for(20ms); rec->clear();
  float v4[6]={4,2,3,4,5,-1}; d.sample(v4); d.block_done(); std::this_thread::sleep_for(20ms);
  bool any1417=false; for(auto&r:*rec) if(r.id==1417) any1417=true;
  CHECK(!any1417, "source OFF: CV Out 1 not sent");
  // fixed track not CV
  d.set_track(2); std::this_thread::sleep_for(20ms);
  CHECK(d.found()==0, "track 2 (drum): NO CV TRACK (%d)", d.found());
  rec->clear(); d.sample(v3); d.block_done(); std::this_thread::sleep_for(20ms);
  CHECK(rec->empty(), "no CV track: nothing sent");
  d.set_track(0); setcv(5); std::this_thread::sleep_for(1200ms);
  CHECK(d.found()==5, "auto follows the CV track moving to 5 within 1 s (%d)", d.found());
  // the Direct CV module's inputs: In 8 drives CV Out 8 (source Off), In 2 replaces CV Out 2's source (hub Out 4)
  rec->clear();
  float in8[8]={0,1.5f,0,0,0,0,0,4.5f}; d.sample_inputs(in8,(1u<<7)|(1u<<1)); d.block_done(); std::this_thread::sleep_for(20ms);
  CHECK(std::fabs(last(*rec,1424)-0.9f)<1e-6 && std::fabs(last(*rec,1418)-0.15f)<1e-6, "module In 8 -> CV Out 8 (0.9), In 2 -> CV Out 2 through 0-10 (0.15): %g %g", last(*rec,1424), last(*rec,1418));
  rec->clear(); d.sample_inputs(in8,0); d.block_done(); std::this_thread::sleep_for(20ms);
  CHECK(std::fabs(last(*rec,1418)-0.2f)<1e-6 && last(*rec,1424)<0, "no cables: CV Out 2 back to hub Out 4 (0.2), CV Out 8 Off: %g %g", last(*rec,1418), last(*rec,1424));
  d.set_active(false); std::this_thread::sleep_for(20ms); rec->clear();
  d.sample(v); d.block_done(); std::this_thread::sleep_for(30ms);
  CHECK(rec->empty() && d.found()==CvDirect::NotChecked, "inactive again: nothing sent");
  }
  CHECK(true, "destructor joined");
  std::printf(fails? "RESULT FAIL %d\n":"RESULT PASS\n", fails);
  return fails!=0;
}
