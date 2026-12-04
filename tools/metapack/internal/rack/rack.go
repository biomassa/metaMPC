// Package rack keeps a VCV Rack user folder ("the metaMPC profile") that has only the brands metaMPC has: the packs
// installed on the MPC and the brands built into metaMPC. Each brand is a folder of symlinks to the brand's folder in
// the main VCV Rack user folder, with its own copy of plugin.json in which the modules that metaMPC lacks are
// "hidden" (Rack's module browser does not list them; patches that use them still load). Rack starts with
// `-u <profile>`. Core and Fundamental come with Rack itself.
package rack

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// marker: a brand folder in the profile that metapack made (only these are ever deleted)
const marker = ".metapack"

// PluginsDir is the name of Rack 2's plugin folder for this computer, e.g. plugins-mac-arm64.
func PluginsDir() string {
	os_ := map[string]string{"darwin": "mac", "linux": "lin", "windows": "win"}[runtime.GOOS]
	arch := map[string]string{"arm64": "arm64", "amd64": "x64"}[runtime.GOARCH]
	return "plugins-" + os_ + "-" + arch
}

// DefaultUser is VCV Rack 2's own user folder on this computer, if it is where Rack puts it on macOS; else "".
func DefaultUser() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	home, _ := os.UserHomeDir()
	d := filepath.Join(home, "Library", "Application Support", "Rack2")
	if st, err := os.Stat(filepath.Join(d, PluginsDir())); err == nil && st.IsDir() {
		return d
	}
	return ""
}

// DefaultApp is the VCV Rack 2 app in /Applications (Free or Pro) on macOS; else "".
func DefaultApp() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	for _, n := range []string{"VCV Rack 2 Pro.app", "VCV Rack 2 Free.app"} {
		p := filepath.Join("/Applications", n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// DefaultProfile is the folder proposed for the metaMPC profile.
func DefaultProfile() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Rack2-metaMPC")
	}
	return filepath.Join(home, ".Rack2-metaMPC")
}

// Expand turns a leading ~ into the home folder.
func Expand(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

// Plugin is a brand in the main VCV Rack user folder.
type Plugin struct {
	Folder  string // folder name
	Slug    string
	Version string
	Modules []string
}

// Index reads the plugin.json of every brand folder in the main user folder: lower-case slug -> plugin.
func Index(user string) (map[string]Plugin, error) {
	dir := filepath.Join(user, PluginsDir())
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]Plugin{}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		var pj struct {
			Slug    string `json:"slug"`
			Version string `json:"version"`
			Modules []struct {
				Slug string `json:"slug"`
			} `json:"modules"`
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "plugin.json"))
		if err != nil || json.Unmarshal(b, &pj) != nil || pj.Slug == "" {
			continue
		}
		p := Plugin{Folder: e.Name(), Slug: pj.Slug, Version: pj.Version}
		for _, m := range pj.Modules {
			p.Modules = append(p.Modules, m.Slug)
		}
		out[strings.ToLower(pj.Slug)] = p
	}
	return out, nil
}

// Want is one brand that the profile must have: its slug and the module slugs metaMPC has (nil: all modules).
type Want struct {
	Slug    string
	Modules []string
}

// Result of a Sync.
type Result struct {
	Added, Removed int
	Brands         int // brands in the profile after the sync
}

// Sync makes the profile's brand folders match want. Brands that the main user folder does not have are left out.
// own are plugin folders that metapack built itself (the metaMPC VCV plugin): each goes into the profile under its
// folder name, whatever the main user folder has. On the first sync it copies the main settings.json without the VCV
// login ("token").
func Sync(profile, user string, want []Want, own []string) (Result, error) {
	var r Result
	if profile == "" || user == "" {
		return r, fmt.Errorf("no profile or VCV Rack user folder")
	}
	if filepath.Clean(profile) == filepath.Clean(user) {
		return r, fmt.Errorf("the profile folder is VCV Rack's own user folder")
	}
	idx, err := Index(user)
	if err != nil {
		return r, err
	}
	pdir := filepath.Join(profile, PluginsDir())
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		return r, err
	}
	if err := copySettings(user, profile); err != nil {
		return r, err
	}
	// what metapack made before
	before := map[string]bool{}
	if ents, err := os.ReadDir(pdir); err == nil {
		for _, e := range ents {
			if _, err := os.Stat(filepath.Join(pdir, e.Name(), marker)); err == nil {
				before[e.Name()] = true
			}
		}
	}
	after := map[string]bool{}
	for _, src := range own {
		f := filepath.Base(src)
		dst := filepath.Join(pdir, f)
		if _, err := os.Lstat(dst); err == nil && !before[f] {
			continue // a folder metapack did not make: leave it
		}
		if err := link(src, dst, nil); err != nil {
			return r, fmt.Errorf("%s: %w", f, err)
		}
		after[f] = true
	}
	for _, w := range want {
		p, ok := idx[strings.ToLower(w.Slug)]
		if !ok || after[p.Folder] {
			continue
		}
		dst := filepath.Join(pdir, p.Folder)
		if _, err := os.Lstat(dst); err == nil && !before[p.Folder] {
			continue // a folder metapack did not make (e.g. Fundamental, which Rack extracts): leave it
		}
		if err := link(filepath.Join(user, PluginsDir(), p.Folder), dst, w.Modules); err != nil {
			return r, fmt.Errorf("%s: %w", p.Slug, err)
		}
		after[p.Folder] = true
	}
	for f := range before {
		if !after[f] {
			if err := os.RemoveAll(filepath.Join(pdir, f)); err != nil { // removes the links, not what they point to
				return r, err
			}
			r.Removed++
		}
	}
	for f := range after {
		if !before[f] {
			r.Added++
		}
	}
	r.Brands = len(after)
	return r, nil
}

// Count is the number of brands metapack put into the profile.
func Count(profile string) int {
	n := 0
	pdir := filepath.Join(profile, PluginsDir())
	ents, _ := os.ReadDir(pdir)
	for _, e := range ents {
		if _, err := os.Stat(filepath.Join(pdir, e.Name(), marker)); err == nil {
			n++
		}
	}
	return n
}

// link makes dst: symlinks to every entry of src except plugin.json, a plugin.json with the modules not in keep
// hidden, and the marker.
func link(src, dst string, keep []string) error {
	tmp := dst + ".metapack-new"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.Name() == "plugin.json" {
			continue
		}
		if err := os.Symlink(filepath.Join(src, e.Name()), filepath.Join(tmp, e.Name())); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(filepath.Join(src, "plugin.json"))
	if err != nil {
		return err
	}
	if keep != nil {
		if b, err = hide(b, keep); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "plugin.json"), b, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, marker), []byte("made by metapack\n"), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// hide sets "hidden": true on every module of plugin.json whose slug is not in keep. Other keys are kept as they are.
func hide(b []byte, keep []string) ([]byte, error) {
	var pj map[string]json.RawMessage
	if err := json.Unmarshal(b, &pj); err != nil {
		return nil, err
	}
	var mods []map[string]json.RawMessage
	if err := json.Unmarshal(pj["modules"], &mods); err != nil {
		return nil, err
	}
	k := map[string]bool{}
	for _, s := range keep {
		k[s] = true
	}
	for _, m := range mods {
		var slug string
		json.Unmarshal(m["slug"], &slug)
		if !k[slug] {
			m["hidden"] = json.RawMessage("true")
		}
	}
	mb, err := json.Marshal(mods)
	if err != nil {
		return nil, err
	}
	pj["modules"] = mb
	return json.MarshalIndent(pj, "", "  ")
}

// copySettings copies the main settings.json into the profile once, without the VCV login ("token").
func copySettings(user, profile string) error {
	dst := filepath.Join(profile, "settings.json")
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(user, "settings.json"))
	if err != nil {
		return nil // no main settings: Rack uses its defaults
	}
	var s map[string]json.RawMessage
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	delete(s, "token")
	out, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(dst, out, 0o600)
}

// Command is the command line that starts Rack with the profile, for the help screen and the README.
func Command(app, profile string) string {
	if strings.HasSuffix(app, ".app") {
		return fmt.Sprintf(`open -n -a "%s" --args -u "%s"`, app, profile)
	}
	return fmt.Sprintf(`"%s" -u "%s"`, app, profile)
}

// Start starts Rack with the profile and does not wait for it.
func Start(app, profile string) error {
	var c *exec.Cmd
	if strings.HasSuffix(app, ".app") {
		c = exec.Command("open", "-n", "-a", app, "--args", "-u", profile)
		out, err := c.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	c = exec.Command(app, "-u", profile)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

// Wants lists what the profile must have: every installed pack (its modules) and every built-in brand (its modules;
// nil when the metaMPC on the MPC has no module list), sorted. RackCore is Rack's own Core.
func Wants(packs map[string][]string, builtin map[string][]string) []Want {
	var w []Want
	for s, m := range packs {
		w = append(w, Want{Slug: s, Modules: m})
	}
	for s, m := range builtin {
		if s == "RackCore" {
			continue
		}
		w = append(w, Want{Slug: s, Modules: m})
	}
	sort.Slice(w, func(i, j int) bool { return strings.ToLower(w[i].Slug) < strings.ToLower(w[j].Slug) })
	return w
}
