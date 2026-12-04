// test_vst_settings.cc: the native metaMPC plugin through its VST2 entry point (argv[1] = metampc.dylib/.so).
// Checks: only K1-K12 are automatable; the CV OUT page defaults; the CV Track Found texts without paramBridge; a popup
// list opens, closes on a pick and reports the close; the Direct CV settings come back from the chunk.
#include "mpc_vst2_abi.h"
#include <dlfcn.h>
#include <cstdio>
#include <cstring>
#include <string>
#include <thread>
#include <chrono>
int fails=0; int autom[128]; float autov[128];
#define CHECK(c,...) do{ if(!(c)){fails++; std::printf("FAIL " __VA_ARGS__);} else std::printf("ok   " __VA_ARGS__); std::printf("\n"); }while(0)
VstIntPtr master(AEffect*,VstInt32 op,VstInt32 i,VstIntPtr,void*,float o){ if(op==audioMasterAutomate&&i<128){autom[i]++;autov[i]=o;} return 0; }
AEffect* e; char nm[64];
int idx(const char*n){ for(int i=0;i<e->numParams;i++){ e->dispatcher(e,effGetParamName,i,0,nm,0); if(!strcmp(nm,n)) return i;} return -1; }
std::string disp(int i){ char b[64]={0}; e->dispatcher(e,effGetParamDisplay,i,0,b,0); return b; }
void run(int blocks){ float l[128],r[128]; float*o[2]={l,r}; for(int i=0;i<blocks;i++) e->processReplacing(e,nullptr,o,128); }
int main(int,char**a){
  void*h=dlopen(a[1],RTLD_NOW); auto f=(AEffect*(*)(audioMasterCallback))dlsym(h,"VSTPluginMain"); e=f(master);
  e->dispatcher(e,effOpen,0,0,0,0);
  int nauto=0; for(int i=0;i<e->numParams;i++) if(e->dispatcher(e,effCanBeAutomated,i,0,0,0)){ nauto++; e->dispatcher(e,effGetParamName,i,0,nm,0); }
  CHECK(nauto==12, "12 automatable params (got %d)", nauto);
  int mode=idx("CV Out"), tr=idx("CV Track"), fnd=idx("CV Track Found"), s1=idx("CV1 Source"), s7=idx("CV7 Source"), m3=idx("CV3 Map"), o1=idx("CV1 Source List"), st=idx("Status");
  CHECK(disp(fnd)=="DIRECT IS OFF", "readout while not Direct: '%s'", disp(fnd).c_str());
  CHECK(disp(s1)=="OUT 3" && disp(s7)=="OFF" && disp(m3)=="1:1" && disp(tr)=="AUTO", "defaults: %s %s %s %s", disp(s1).c_str(), disp(s7).c_str(), disp(m3).c_str(), disp(tr).c_str());
  e->setParameter(e,mode,1.0f); run(2);
  CHECK(disp(mode)=="Direct", "mode Direct: '%s'", disp(mode).c_str());
  std::this_thread::sleep_for(std::chrono::milliseconds(100));
  CHECK(disp(fnd)=="NO CV TRACK", "readout without paramBridge: '%s'", disp(fnd).c_str());
  // popup: open, pick, closes and reports
  e->setParameter(e,o1,1.f); CHECK(e->getParameter(e,o1)==1.f, "popup opens");
  autom[o1]=0; e->setParameter(e,s1,3/6.f); run(1);
  CHECK(e->getParameter(e,o1)==0.f && autom[o1]==1 && autov[o1]==0.f, "pick closes the list and reports 0 (autom %d)", autom[o1]);
  CHECK(disp(s1)=="OUT 5", "picked OUT 5: '%s'", disp(s1).c_str());
  e->setParameter(e,m3,1.f); e->setParameter(e,tr,4/32.f); e->setParameter(e,s7,1/6.f);
  void*ch=nullptr; VstIntPtr n=e->dispatcher(e,effGetChunk,0,0,&ch,0); std::string saved((char*)ch,n);
  std::printf("chunk: %s\n", saved.c_str());
  e->setParameter(e,m3,0.f); e->setParameter(e,tr,0.f); e->setParameter(e,s1,0.f); e->setParameter(e,mode,0.f);
  e->dispatcher(e,effSetChunk,0,n,(void*)saved.data(),0);
  CHECK(disp(m3)=="±10" && disp(tr)=="4" && disp(s1)=="OUT 5" && disp(s7)=="OUT 3" && disp(mode)=="Direct", "state round-trip: %s %s %s %s %s", disp(m3).c_str(), disp(tr).c_str(), disp(s1).c_str(), disp(s7).c_str(), disp(mode).c_str());
  e->dispatcher(e,effClose,0,0,0,0);
  std::printf(fails?"RESULT FAIL %d\n":"RESULT PASS\n",fails); return fails;
}
