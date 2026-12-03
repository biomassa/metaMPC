// metaMPC replacement for MetaModule's simulator/hardware_support/filesystem_helpers.cc (GPL-3.0, 4ms Company).
//
// Same API (MetaModule::Filesystem). Changes from 4ms: is_local_path() means "a path on a drive of this MPC"
// (4ms's simulator: "not a MetaModule path"), so a sample path saved on another machine is looked up in the folder of
// the patch, as the MetaModule does; and a Windows path is split at its \ separators (4ms converted them, then split
// the unconverted path).
#include <filesystem>
#include <string>
#include <string_view>

namespace MetaMPC
{
std::string internal_root(); // src/library.cc
std::string media_root();
} // namespace MetaMPC

namespace MetaModule::Filesystem
{

// true if the path is on a drive of this MPC (the internal drive or one under /media): those are used as they are.
// Any other path (a MetaModule "sdc:/..." path, a path on the computer that made the patch) is looked up next to the
// patch by translate_path_to_local().
bool is_local_path(std::string_view path) {
	auto under = [path](std::string const &root) {
		return !root.empty() && path.size() > root.size() && path.starts_with(root) && path[root.size()] == '/';
	};
	return under(MetaMPC::internal_root()) || under(MetaMPC::media_root());
}

std::string translate_path_to_local(std::string_view path, std::string_view local_path, unsigned num_subdirs) {
	std::string path_{path};

	if (is_local_path(path))
		return path_;

	// Convert windows \ to /
	for (auto &c : path_)
		if (c == '\\')
			c = '/';

	auto p = std::filesystem::path{path_}; // with / (4ms took the unconverted path)
	auto local = std::filesystem::path(local_path);

	// First subdir
	if ((num_subdirs > 0) && p.has_parent_path()) {
		local = local / p.parent_path().filename();

		// Second subdir
		if ((num_subdirs > 1) && p.parent_path().has_parent_path()) {
			local = local / p.parent_path().parent_path().filename();
		}
	}

	local = local / p.filename();

	return local.string();
}

} // namespace MetaModule::Filesystem
