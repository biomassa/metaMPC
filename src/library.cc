#include "library.hh"
#include <algorithm>
#include <cctype>
#include <dirent.h>
#include <dlfcn.h>
#include <mutex>
#include <cstdio>
#include <cstdlib>
#include <sys/stat.h>

namespace MetaMPC
{

namespace
{

constexpr int MaxDepth = 4;
constexpr size_t MaxEntries = 2000;

bool has_patch_ext(std::string const &n) {
	auto dot = n.rfind('.');
	if (dot == std::string::npos)
		return false;
	std::string ext = n.substr(dot + 1);
	for (auto &c : ext)
		c = (char)std::tolower((unsigned char)c);
	return ext == "yml" || ext == "yaml";
}

void walk(std::string const &root, std::string const &sub, int depth, bool factory, std::vector<PatchEntry> &out) {
	if (depth > MaxDepth || out.size() >= MaxEntries)
		return;
	std::string dir = sub.empty() ? root : root + "/" + sub;
	DIR *d = opendir(dir.c_str());
	if (!d)
		return;
	std::vector<std::string> names;
	while (auto *e = readdir(d)) {
		if (e->d_name[0] == '.')
			continue;
		names.emplace_back(e->d_name);
	}
	closedir(d);
	std::sort(names.begin(), names.end());

	std::vector<std::string> dirs;
	for (auto &n : names) {
		std::string full = dir + "/" + n;
		struct stat st;
		if (lstat(full.c_str(), &st) != 0 || S_ISLNK(st.st_mode))
			continue;
		std::string rel = sub.empty() ? n : sub + "/" + n;
		if (S_ISDIR(st.st_mode)) {
			dirs.push_back(rel);
		} else if (S_ISREG(st.st_mode) && has_patch_ext(n) && st.st_size > 0 && st.st_size < 4 * 1024 * 1024) {
			PatchEntry pe;
			pe.path = full;
			pe.rel = rel;
			std::string stem = n.substr(0, n.rfind('.'));
			for (auto &c : stem)
				c = (char)std::toupper((unsigned char)c);
			pe.label = stem;
			pe.factory = factory;
			out.push_back(std::move(pe));
		}
	}
	for (auto &r : dirs)
		walk(root, r, depth + 1, factory, out);
}

} // namespace

std::vector<PatchEntry> scan_library(std::string const &factory_dir) {
	std::vector<PatchEntry> out;
	if (!factory_dir.empty())
		walk(factory_dir, "", 1, true, out);

	for (auto &drv : drives()) {
		std::string root = drv.path + "/metaMPC";
		struct stat st;
		if (stat(root.c_str(), &st) == 0 && S_ISDIR(st.st_mode))
			walk(root, "", 1, false, out);
	}
	return out;
}

int find_entry(std::vector<PatchEntry> const &lib, std::string const &rel, std::string const &label) {
	for (size_t i = 0; i < lib.size(); i++)
		if (!rel.empty() && lib[i].rel == rel)
			return (int)i;
	for (size_t i = 0; i < lib.size(); i++)
		if (!label.empty() && lib[i].label == label)
			return (int)i;
	return -1;
}

std::string media_root() {
	const char *e = std::getenv("METAMPC_MEDIA_ROOT");
	return e && *e ? e : "/media";
}

std::string internal_root() {
	const char *e = std::getenv("METAMPC_INTERNAL_ROOT");
	return e && *e ? e : "/storage";
}

std::vector<Drive> drives() {
	std::vector<Drive> out;
	struct stat st;
	std::string iroot = internal_root();
	if (stat(iroot.c_str(), &st) == 0 && S_ISDIR(st.st_mode))
		out.push_back({iroot, true});
	std::vector<std::string> names;
	std::string mroot = media_root();
	if (DIR *d = opendir(mroot.c_str())) {
		while (auto *e = readdir(d))
			if (e->d_name[0] != '.')
				names.emplace_back(e->d_name);
		closedir(d);
	}
	std::sort(names.begin(), names.end());
	for (auto &n : names) {
		std::string p = mroot + "/" + n;
		if (stat(p.c_str(), &st) != 0 || !S_ISDIR(st.st_mode))
			continue;
		std::string ln = n;
		for (auto &c : ln)
			c = (char)std::tolower((unsigned char)c);
		out.push_back({p, ln.find("internal") != std::string::npos});
	}
	return out;
}

std::string read_file(std::string const &path) {
	std::string s;
	FILE *f = fopen(path.c_str(), "rb");
	if (!f)
		return s;
	char buf[16384];
	size_t n;
	while ((n = fread(buf, 1, sizeof buf, f)) > 0)
		s.append(buf, n);
	fclose(f);
	return s;
}

std::vector<std::string> list_dirs(std::string const &dir) {
	std::vector<std::string> out;
	DIR *d = opendir(dir.c_str());
	if (!d)
		return out;
	while (auto *e = readdir(d)) {
		if (e->d_name[0] == '.')
			continue;
		std::string full = dir + "/" + e->d_name;
		struct stat st;
		if (lstat(full.c_str(), &st) == 0 && S_ISDIR(st.st_mode))
			out.emplace_back(e->d_name);
	}
	closedir(d);
	std::sort(out.begin(), out.end());
	return out;
}

bool file_exists(std::string const &path) {
	struct stat st;
	return stat(path.c_str(), &st) == 0 && S_ISREG(st.st_mode);
}

void *open_library(std::string const &path, std::string &err) {
	dlerror();
	void *h = dlopen(path.c_str(), RTLD_NOW | RTLD_LOCAL);
	if (!h) {
		const char *e = dlerror();
		err = e ? e : "dlopen failed";
	}
	return h;
}

void *library_symbol(void *lib, const char *name) {
	return lib ? dlsym(lib, name) : nullptr;
}

void write_text(std::string const &path, std::string const &text, bool append) {
	FILE *f = fopen(path.c_str(), append ? "ab" : "wb");
	if (!f)
		return;
	fwrite(text.data(), 1, text.size(), f);
	fclose(f);
}

namespace
{
std::mutex patch_path_mx;
std::string current_patch_path;
} // namespace

void set_patch_path(std::string const &path) {
	std::lock_guard<std::mutex> g{patch_path_mx};
	current_patch_path = path;
}

std::string patch_path() {
	std::lock_guard<std::mutex> g{patch_path_mx};
	return current_patch_path;
}

std::string patch_dir() {
	auto p = patch_path();
	auto slash = p.rfind('/');
	return slash == std::string::npos ? std::string{"/"} : p.substr(0, slash == 0 ? 1 : slash);
}

std::string user_files_dir(std::string const &brand) {
	std::string d = internal_root() + "/metaMPC";
	mkdir(d.c_str(), 0755);
	d += "/userFiles";
	mkdir(d.c_str(), 0755);
	if (!brand.empty()) {
		d += "/" + brand;
		mkdir(d.c_str(), 0755);
	}
	return d;
}

} // namespace MetaMPC
