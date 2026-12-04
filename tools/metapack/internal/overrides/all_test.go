package overrides

import (
	"os"
	"strings"
	"testing"
)

// The patches in overrides.yml come out of YAML as the diffs they were made from (CR removed).
func TestPatchesRoundTrip(t *testing.T) {
	dir := os.Getenv("PATCH_DIR")
	if dir == "" {
		t.Skip("PATCH_DIR not set")
	}
	f, err := Load("../../overrides.yml")
	if err != nil {
		t.Fatal(err)
	}
	for slug, file := range map[string]string{"Bidoo": "bidoo2.patch", "KRTPluginA": "krt.patch", "MADZINE": "madzine.patch", "SurgeXTRack": "surge.patch"} {
		want, err := os.ReadFile(dir + "/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if f.For(slug).Patch != strings.ReplaceAll(string(want), "\r", "") {
			t.Fatalf("%s: patch differs", slug)
		}
	}
	if b := f.For("JWModules"); !b.Exclude || b.Notes != "the JW-Modules source is not in the repo, and its commit is unknown" {
		t.Fatalf("JWModules: %+v", b)
	}
	if n := f.For("KRTPluginA").Notes; n != "tanpif() clashes with the C library's tanpif: renamed to krt_tanpif" {
		t.Fatalf("KRTPluginA notes: %q", n)
	}
}
