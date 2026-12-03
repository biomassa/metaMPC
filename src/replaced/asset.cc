// metaMPC replacement for MetaModule's firmware/vcv_plugin/export/src/asset.cc (GPL-3.0, 4ms Company).
//
// Same API (rack::asset). Changes from 4ms, because inside MPC a brand's files are in ordinary folders:
//  - asset::plugin() of a brand pack gives the full path into its pack folder (Plugin::path, set by src/packs.cc):
//    "res/x.wav" -> /storage/metaMPC/packs/<Brand>/x.wav. Built-in brands keep 4ms's relative "<Brand>/x" (unchanged).
//  - asset::user() gives <internal drive>/metaMPC/userFiles/<Brand>/<file> (was "ram:/usr/<file>"), for the brand that
//    is registering or creating modules at the time (pluginInstance), as 4ms does for asset::plugin().
#include <asset.hpp>
#include <plugin/Plugin.hpp>
#include <string_view>

extern rack::plugin::Plugin *pluginInstance;

namespace MetaMPC
{
std::string user_files_dir(std::string const &brand); // src/library.cc
}

namespace rack::asset
{

static void svg_to_png(std::string &path) {
	if (auto svg_pos = path.find(".svg"); svg_pos != std::string::npos) {
		path.replace(svg_pos, 4, ".png");
	}
}

static void set_drive(std::string &path) {
}

std::string system(std::string filename) {
	auto path = std::string(filename);
	svg_to_png(path);

	{
		const std::string_view prefix{"res/ComponentLibrary/"};
		if (path.starts_with(prefix)) {
			path = path.substr(prefix.length());
			path = std::string("rack-lib/") + path;
		}
	}

	{
		const std::string_view prefix{"res/fonts/"};
		if (path.starts_with(prefix)) {
			path = path.substr(prefix.length());
			path = std::string("rack-lib/fonts/") + path;
		}
	}

	{
		const std::string_view rcprefix{"res/Core/"};
		if (path.starts_with(rcprefix)) {
			path = path.substr(rcprefix.length());
			path = std::string("RackCore/") + path;
		}
	}

	set_drive(path);
	return path;
}

std::string user(std::string filename) {
	std::string brand = pluginInstance ? pluginInstance->slug : std::string{};
	auto path = MetaMPC::user_files_dir(brand) + "/" + filename;
	svg_to_png(path);
	set_drive(path);
	return path;
}

std::string plugin(plugin::Plugin *plugin, std::string filename) {
	std::string path{filename};

	// Strip the res/
	if (path.substr(0, 4) == "res/") {
		path = path.substr(4);
	}

	// A brand pack: its folder. Else plugin/ if it exists
	if (plugin && !plugin->path.empty())
		path = plugin->path + std::string("/") + path;
	else if (plugin)
		path = plugin->slug + std::string("/") + path;
	else
		printf("No plugin slug\n");

	// .svg => .png
	svg_to_png(path);

	set_drive(path);

	return path;
}

std::string systemDir = "";
std::string userDir = "";
std::string bundlePath = "";

} // namespace rack::asset
