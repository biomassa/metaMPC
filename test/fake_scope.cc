// fake_scope.cc: registers a module "Fundamental:Scope" for test/test_direct_module.cc, as the Fundamental brand pack
// does on the MPC. It is Befaco Voltio under another name (three knobs, so it would get a page). metaMPC must not load
// it: VCV's Scope is only for looking at signals in VCV Rack.
#include "CoreModules/moduleFactory.hh"

extern "C" int fake_scope_register() {
	using MetaModule::ModuleFactory;
	return ModuleFactory::registerModuleType(
		"Fundamental", "Scope", [] { return ModuleFactory::create("Befaco:Voltio"); },
		ModuleFactory::getModuleInfo("Befaco:Voltio"), "");
}
