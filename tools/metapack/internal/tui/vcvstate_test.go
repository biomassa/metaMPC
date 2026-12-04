package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/mpc"
	"github.com/biomassa/metaMPC/tools/metapack/internal/rack"
)

// The catalogue's VCVSlug finds the brand in VCV Rack. "installed, VCV {version}": not cut at 28 characters; "installed," green, the rest amber.
func TestVCVState(t *testing.T) {
	t.Setenv("METAPACK_CACHE", t.TempDir())
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	m := New(Options{})
	m.width, m.height = 130, 12
	m.screen = scMain
	m.connected = true
	m.brands = []catalog.Brand{{Slug: "cutelab", Version: "2.1.1"}, {Slug: "Airwindows", VCVSlug: "Airwin2Rack", Version: "2.13.0"}, {Slug: "Nowhere", Version: "1.0"}}
	m.installed = map[string]mpc.Pack{
		"cutelab":    {Folder: "cutelab", Slug: "cutelab", Version: "2.1.1"},
		"airwindows": {Folder: "Airwindows", Slug: "Airwindows", Version: "2.13.0"},
		"nowhere":    {Folder: "Nowhere", Slug: "Nowhere", Version: "1.0"},
	}
	m.rackIdx = map[string]rack.Plugin{"cutelab": {Version: "2.1.0-rev.0"}, "airwin2rack": {Version: "2.13.0"}}
	m.rebuildRows()
	v := m.View()
	for _, r := range m.rows {
		if st, _ := m.rowState(r); r.slug == "Airwindows" && st != "installed" {
			t.Fatalf("Airwindows (VCV: Airwin2Rack): %q", st)
		}
	}
	if w := m.rackWants(); len(w) != 3 || w[0].Slug != "Airwin2Rack" {
		t.Fatalf("wants: %+v", w)
	}
	for _, want := range []string{
		stGreen.Render("installed,") + stYellow.Render(" VCV 2.1.0-rev.0"+strings.Repeat(" ", 2)),
		stGreen.Render("installed,") + stYellow.Render(" not in VCV"+strings.Repeat(" ", 7)),
	} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %q in\n%s", want, v)
		}
	}
}
