package rack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSync(t *testing.T) {
	user, profile := t.TempDir(), t.TempDir()
	pd := filepath.Join(user, PluginsDir())
	write(t, filepath.Join(pd, "Bogaudio", "plugin.json"), `{"slug":"Bogaudio","version":"2.6.47","modules":[{"slug":"Bogaudio-VCO"},{"slug":"Bogaudio-LFO","tags":["LFO"]}]}`)
	write(t, filepath.Join(pd, "Bogaudio", "plugin.dylib"), "x")
	write(t, filepath.Join(pd, "Bogaudio", "res", "a.svg"), "x")
	write(t, filepath.Join(pd, "Befaco", "plugin.json"), `{"slug":"Befaco","version":"2.11.0","modules":[{"slug":"EvenVCO"}]}`)
	write(t, filepath.Join(pd, "Other", "plugin.json"), `{"slug":"Other","version":"1","modules":[{"slug":"X"}]}`)
	write(t, filepath.Join(user, "settings.json"), `{"token":"SECRET","cableOpacity":0.5}`)
	// a folder in the profile that metapack did not make
	write(t, filepath.Join(profile, PluginsDir(), "Fundamental", "plugin.json"), `{"slug":"Fundamental"}`)

	r, err := Sync(profile, user, []Want{{Slug: "bogaudio", Modules: []string{"Bogaudio-VCO"}}, {Slug: "Befaco"}, {Slug: "NotInVCV"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 2 || r.Removed != 0 || r.Brands != 2 {
		t.Fatalf("first sync: %+v", r)
	}
	b := filepath.Join(profile, PluginsDir(), "Bogaudio")
	if fi, err := os.Lstat(filepath.Join(b, "plugin.dylib")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("plugin.dylib is not a symlink: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(b, "res")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("res is not a symlink: %v", err)
	}
	var pj struct {
		Slug    string
		Modules []map[string]any
	}
	raw, _ := os.ReadFile(filepath.Join(b, "plugin.json"))
	if err := json.Unmarshal(raw, &pj); err != nil {
		t.Fatal(err)
	}
	if pj.Slug != "Bogaudio" || pj.Modules[0]["hidden"] != nil || pj.Modules[1]["hidden"] != true || pj.Modules[1]["tags"] == nil {
		t.Fatalf("plugin.json: %s", raw)
	}
	// Befaco: no module list, nothing hidden
	raw, _ = os.ReadFile(filepath.Join(profile, PluginsDir(), "Befaco", "plugin.json"))
	if string(raw) != `{"slug":"Befaco","version":"2.11.0","modules":[{"slug":"EvenVCO"}]}` {
		t.Fatalf("Befaco plugin.json changed: %s", raw)
	}
	// settings: copied without the login
	raw, _ = os.ReadFile(filepath.Join(profile, "settings.json"))
	var s map[string]any
	json.Unmarshal(raw, &s)
	if _, ok := s["token"]; ok || s["cableOpacity"] != 0.5 {
		t.Fatalf("settings.json: %s", raw)
	}

	// second sync: Befaco gone, Bogaudio stays; Fundamental (not ours) untouched, the main folder untouched
	r, err = Sync(profile, user, []Want{{Slug: "Bogaudio", Modules: []string{"Bogaudio-VCO"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 0 || r.Removed != 1 || r.Brands != 1 {
		t.Fatalf("second sync: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(profile, PluginsDir(), "Befaco")); !os.IsNotExist(err) {
		t.Fatal("Befaco is still in the profile")
	}
	if _, err := os.Stat(filepath.Join(profile, PluginsDir(), "Fundamental", "plugin.json")); err != nil {
		t.Fatal("Fundamental was deleted")
	}
	for _, p := range []string{"Befaco/plugin.json", "Bogaudio/plugin.dylib", "Bogaudio/res/a.svg", "Bogaudio/plugin.json"} {
		if _, err := os.Stat(filepath.Join(pd, p)); err != nil {
			t.Fatalf("main folder lost %s", p)
		}
	}
	if _, err := Sync(user, user, nil, nil); err == nil {
		t.Fatal("a sync into the main user folder must fail")
	}
}

// metapack's own plugin folder (the metaMPC VCV plugin) goes in with its folder name, and goes again when not given.
func TestSyncOwn(t *testing.T) {
	user, profile, built := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(user, PluginsDir(), "Befaco", "plugin.json"), `{"slug":"Befaco","version":"2.11.0","modules":[{"slug":"EvenVCO"}]}`)
	own := filepath.Join(built, "metaMPC")
	write(t, filepath.Join(own, "plugin.json"), `{"slug":"metaMPC","version":"2.0.0","modules":[{"slug":"DirectCV"}]}`)
	write(t, filepath.Join(own, "plugin.dylib"), "x")
	write(t, filepath.Join(own, "res", "DirectCV.svg"), "x")
	r, err := Sync(profile, user, []Want{{Slug: "Befaco"}}, []string{own})
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 2 || r.Brands != 2 {
		t.Fatalf("added %d, brands %d; want 2, 2", r.Added, r.Brands)
	}
	dst := filepath.Join(profile, PluginsDir(), "metaMPC")
	if b, err := os.ReadFile(filepath.Join(dst, "plugin.json")); err != nil || string(b) == "" {
		t.Fatalf("plugin.json: %v", err)
	}
	if l, err := os.Readlink(filepath.Join(dst, "plugin.dylib")); err != nil || l != filepath.Join(own, "plugin.dylib") {
		t.Fatalf("plugin.dylib link: %q %v", l, err)
	}
	if _, err := os.Stat(filepath.Join(dst, marker)); err != nil {
		t.Fatal("no marker")
	}
	if Count(profile) != 2 {
		t.Fatalf("Count %d", Count(profile))
	}
	r, err = Sync(profile, user, []Want{{Slug: "Befaco"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) || r.Removed != 1 {
		t.Fatalf("metaMPC not removed (removed %d)", r.Removed)
	}
	if _, err := os.Stat(filepath.Join(own, "plugin.dylib")); err != nil {
		t.Fatal("the built plugin itself was removed")
	}
}
