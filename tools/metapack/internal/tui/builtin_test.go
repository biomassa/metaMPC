package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/kit"
)

// The built-in brand check: the catalogue's "builtin" section against metaMPC's kit.json "builtin".
// METAPACK_TEST_CATALOGUE = a plugins.yml, METAPACK_TEST_KIT = a metaMPC plugin folder with kit.json.
func TestNewerBuiltin(t *testing.T) {
	cp, kd := os.Getenv("METAPACK_TEST_CATALOGUE"), os.Getenv("METAPACK_TEST_KIT")
	if cp == "" || kd == "" {
		t.Skip("METAPACK_TEST_CATALOGUE and METAPACK_TEST_KIT not set")
	}
	bi, err := catalog.LoadBuiltin(cp)
	if err != nil || len(bi) == 0 {
		t.Fatalf("catalogue: %v (%d built-in brands)", err, len(bi))
	}
	info, err := kit.Read(kd)
	if err != nil {
		t.Fatal(err)
	}
	if info.Builtin == nil {
		t.Fatalf("%s has no builtin part", filepath.Join(kd, "kit.json"))
	}
	m := Model{connected: true, mpcInfo: info, builtin: bi}
	if got := m.newerBuiltin(); len(got) != 0 {
		t.Errorf("real catalogue: want nothing newer, got %v", got)
	}
	set := func(slug string, f func(*catalog.Brand)) []catalog.Brand {
		c := append([]catalog.Brand{}, bi...)
		for i := range c {
			if c[i].Slug == slug {
				f(&c[i])
			}
		}
		return c
	}
	cases := []struct {
		name string
		cat  []catalog.Brand
		want []string
	}{
		{"newer version", set("Befaco", func(b *catalog.Brand) { b.VCVVersion = "2.13.0" }), []string{"Befaco 2.13.0"}},
		{"more modules", set("Valley", func(b *catalog.Brand) { b.NumModules = 7 }), []string{"Valley 2.4.5"}},
		{"more modules, no version in metaMPC", set("4msCompany", func(b *catalog.Brand) { b.NumModules = 60 }), []string{"4msCompany 2.1.1"}},
		{"new built-in brand", append(append([]catalog.Brand{}, bi...), catalog.Brand{Slug: "NewBrand", VCVVersion: "1.0.0", NumModules: 2}), []string{"NewBrand 1.0.0"}},
		{"older version", set("Befaco", func(b *catalog.Brand) { b.VCVVersion = "2.10.0" }), nil},
	}
	for _, c := range cases {
		m.builtin = c.cat
		if got := m.newerBuiltin(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: want %v, got %v", c.name, c.want, got)
		}
	}
	// an older metaMPC (no builtin part): no check
	m.mpcInfo.Builtin = nil
	if got := m.newerBuiltin(); got != nil {
		t.Errorf("older metaMPC: want no check, got %v", got)
	}
}
