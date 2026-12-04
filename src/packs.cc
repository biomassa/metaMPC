// metaMPC: brand packs (see packs.hh).
#include "packs.hh"
#include "library.hh"

#include "CoreModules/moduleFactory.hh"
#include "plugin/Plugin.hpp"
#include <jansson.h>

#include <algorithm>
#include <cctype>
#include <ctime>
#include <list>
#include <map>

#if !defined(METAMPC_MM_COMMIT) || !defined(METAMPC_PACK_ABI)
#error "METAMPC_MM_COMMIT and METAMPC_PACK_ABI (from kit/kit.json) must be defined by the build"
#endif

// the MetaModule glue's global (vcv_ports/glue/plugin_instance.cc): the plugin a brand's init() registers its models in
extern rack::plugin::Plugin *pluginInstance;

namespace MetaMPC
{

using MetaModule::ModuleFactory;

namespace
{

enum class State { Unfit, Ready, Loaded, Failed };

struct Pack {
	std::string slug;	// brand slug = folder name = <slug>.so
	std::string dir;	// absolute
	std::string reason; // why it does not fit / failed (for the log)
	std::vector<std::string> modules;
	State state = State::Unfit;
};

std::vector<Pack> packs;
// the Plugin objects of loaded packs: never freed (see builtin_plugins in engine.cc)
std::list<rack::plugin::Plugin> *pack_plugins = nullptr;
std::string log_path;

std::string upper(std::string s) {
	for (auto &c : s)
		c = (char)std::toupper((unsigned char)c);
	return s;
}

bool same_ci(std::string_view a, std::string_view b) {
	return a.size() == b.size() && std::equal(a.begin(), a.end(), b.begin(), [](char x, char y) {
			   return std::tolower((unsigned char)x) == std::tolower((unsigned char)y);
		   });
}

void log(std::string const &line) {
	if (!log_path.empty())
		write_text(log_path, line + "\n", true);
}

std::string json_str(json_t *o, const char *key) {
	json_t *v = json_object_get(o, key);
	return json_is_string(v) ? json_string_value(v) : "";
}

// reads pack.json; returns "" when the pack fits, else the reason
std::string read_manifest(Pack &p) {
	auto text = read_file(p.dir + "/pack.json");
	if (text.empty())
		return "no pack.json";
	json_error_t err;
	json_t *root = json_loadb(text.data(), text.size(), 0, &err);
	if (!root || !json_is_object(root)) {
		if (root)
			json_decref(root);
		return std::string{"pack.json: "} + err.text;
	}
	std::string why;
	std::string slug = json_str(root, "slug");
	json_t *abi = json_object_get(root, "pack_abi");
	std::string commit = json_str(root, "metamodule_commit");
	if (slug != p.slug)
		why = "slug \"" + slug + "\" is not the folder name";
	else if (!json_is_integer(abi) || json_integer_value(abi) != PackAbi)
		why = "pack ABI " + (json_is_integer(abi) ? std::to_string((long long)json_integer_value(abi)) : "?") +
			  ", metaMPC needs " + std::to_string(PackAbi);
	else if (commit != METAMPC_MM_COMMIT)
		why = "built for MetaModule " + commit.substr(0, 7) + ", metaMPC has " + std::string{METAMPC_MM_COMMIT}.substr(0, 7);
	json_t *mods = json_object_get(root, "modules");
	if (json_is_array(mods)) {
		size_t i;
		json_t *m;
		json_array_foreach(mods, i, m) {
			if (json_is_string(m))
				p.modules.emplace_back(json_string_value(m));
		}
	} else if (why.empty())
		why = "pack.json has no module list";
	json_decref(root);
	if (why.empty() && !file_exists(p.dir + "/" + p.slug + ".so"))
		why = "no " + p.slug + ".so";
	if (why.empty() && ModuleFactory::isRegisteredBrand(p.slug))
		why = "brand " + p.slug + " is built into metaMPC";
	return why;
}

Pack *pack_for_brand(std::string_view brand) {
	for (auto &p : packs)
		if (same_ci(p.slug, brand))
			return &p;
	return nullptr;
}

Pack *pack_for_module(std::string_view module) {
	for (auto &p : packs)
		for (auto &m : p.modules)
			if (m == module)
				return &p;
	return nullptr;
}

// which pack (if any) a module slug belongs to; brand gets the brand part of "Brand:Module" (cleaned up), else ""
Pack *pack_for_slug(std::string_view slug, std::string &brand) {
	brand.clear();
	auto colon = slug.find(':');
	if (colon == std::string_view::npos)
		return pack_for_module(slug);
	brand = ModuleFactory::cleanupBrandName(slug.substr(0, colon));
	return pack_for_brand(brand);
}

void load(Pack &p) {
	if (p.state != State::Ready)
		return;
	std::string err;
	void *h = open_library(p.dir + "/" + p.slug + ".so", err);
	using InitFn = void (*)(rack::plugin::Plugin *);
	// extern "C" init() or C++ init(rack::plugin::Plugin *): the MetaModule loader takes either
	auto init = (InitFn)library_symbol(h, "init");
	if (!init)
		init = (InitFn)library_symbol(h, "_Z4initPN4rack6plugin6PluginE");
	if (!h || !init) {
		p.state = State::Failed;
		p.reason = h ? "no init() in " + p.slug + ".so" : err;
		log("FAILED " + p.slug + ": " + p.reason);
		return;
	}
	if (!pack_plugins)
		pack_plugins = new std::list<rack::plugin::Plugin>;
	auto &plugin = pack_plugins->emplace_back(p.slug);
	plugin.path = p.dir;
	plugin.handle = h;
	auto prev = pluginInstance;
	pluginInstance = &plugin;
	init(&plugin);
	pluginInstance = prev;
	p.state = State::Loaded;
	log("loaded " + p.slug + ": " + std::to_string(plugin.models.size()) + " models");
}

std::string join(std::vector<std::string> const &v) {
	std::string s;
	for (auto &x : v)
		s += (s.empty() ? "" : ", ") + upper(x);
	return s;
}

void add_unique(std::vector<std::string> &v, std::string const &s) {
	if (std::find(v.begin(), v.end(), s) == v.end())
		v.push_back(s);
}

} // namespace

std::mutex &factory_mutex() {
	static std::mutex m;
	return m;
}

void packs_scan() {
	std::lock_guard<std::mutex> g{factory_mutex()};
	std::string root = internal_root() + "/metaMPC/packs";
	auto names = list_dirs(root);
	log_path = root + "/packs.log"; // nothing is written when the folder does not exist
	char when[32] = "";
	std::time_t t = std::time(nullptr);
	if (auto *tm = std::localtime(&t))
		std::strftime(when, sizeof when, "%Y-%m-%d %H:%M:%S", tm);
	write_text(log_path,
			   std::string{"metaMPC packs, "} + when + ", pack ABI " + std::to_string(PackAbi) + ", MetaModule " +
				   std::string{METAMPC_MM_COMMIT}.substr(0, 7) + "\n",
			   false);
	for (auto &n : names) {
		Pack p;
		p.slug = n;
		p.dir = root + "/" + n;
		p.reason = read_manifest(p);
		p.state = p.reason.empty() ? State::Ready : State::Unfit;
		log(p.reason.empty() ? "found " + n + ": " + std::to_string(p.modules.size()) + " modules"
							 : "DOES NOT FIT " + n + ": " + p.reason);
		packs.push_back(std::move(p));
	}
}

bool is_ignored_module(std::string const &slug) {
	return slug == DirectCvSlug || slug == "Fundamental:Scope";
}

void packs_prepare(std::vector<std::string> const &slugs) {
	std::string brand;
	for (size_t i = 1; i < slugs.size(); i++) {
		if (is_ignored_module(slugs[i]) || ModuleFactory::isValidSlug(slugs[i]))
			continue;
		if (auto *p = pack_for_slug(slugs[i], brand))
			load(*p);
	}
}

PackProblems packs_problems(std::vector<std::string> const &slugs) {
	PackProblems r;
	std::string brand;
	for (size_t i = 1; i < slugs.size(); i++) {
		if (is_ignored_module(slugs[i]) || ModuleFactory::isValidSlug(slugs[i]))
			continue;
		auto *p = pack_for_slug(slugs[i], brand);
		if (p && p->state == State::Failed)
			add_unique(r.failed, p->slug);
		else if (p && p->state == State::Unfit)
			add_unique(r.unfit, p->slug);
		else if (!p && !brand.empty() && !ModuleFactory::isRegisteredBrand(brand))
			add_unique(r.needed, brand);
		else
			r.missing++;
	}
	return r;
}

std::string problems_text(PackProblems const &p) {
	std::vector<std::string> parts;
	if (p.failed.size() == 1)
		parts.push_back("PACK " + join(p.failed) + " FAILED TO LOAD");
	else if (p.failed.size() > 1)
		parts.push_back("PACKS " + join(p.failed) + " FAILED TO LOAD");
	if (p.unfit.size() == 1)
		parts.push_back("PACK " + join(p.unfit) + " DOES NOT FIT");
	else if (p.unfit.size() > 1)
		parts.push_back("PACKS " + join(p.unfit) + " DO NOT FIT");
	if (!p.needed.empty())
		parts.push_back((p.needed.size() > 1 ? "NEEDS PACKS " : "NEEDS PACK ") + join(p.needed));
	if (p.missing)
		parts.push_back(std::to_string(p.missing) + (p.missing > 1 ? " MODULES MISSING" : " MODULE MISSING"));
	std::string s;
	for (auto &x : parts)
		s += (s.empty() ? "" : " + ") + x;
	return s;
}

} // namespace MetaMPC
