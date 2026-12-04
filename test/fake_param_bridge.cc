// fake_param_bridge.cc: a stand-in for paramBridge's in-process API (version 3 prefix) for test/test_cv_direct.cc.
// It records every set(); track 3 of 5 is the CV track until fake_set_cv() moves it.
#include <cstring>
#include <cstdio>
#include <chrono>
#include <vector>
struct Rec { double t; int track, inst, id; float v; };
std::vector<Rec> g_rec; int g_cv_track = 3; int g_ntracks = 5;
static auto t0 = std::chrono::steady_clock::now();
extern "C" {
int fset(int t,int i,int id,float v){ g_rec.push_back({std::chrono::duration<double>(std::chrono::steady_clock::now()-t0).count(),t,i,id,v}); return 1;}
int fget(int,int,int,float*){return -1;}
int fcount(){return g_ntracks;}
int finfo(int t,char*ty,int tl,char*p,int pl){ std::snprintf(ty,tl,"%s", t==g_cv_track?"cv":"drum"); if(pl)p[0]=0; return t>=1&&t<=g_ntracks?0:-1;}
struct Api{int v; void*a,*b,*c,*d;} api{3,(void*)fset,(void*)fget,(void*)fcount,(void*)finfo};
const void* paramBridge_api(int){return &api;}
std::vector<Rec>* fake_rec(){return &g_rec;}
void fake_set_cv(int t){g_cv_track=t;}
}
