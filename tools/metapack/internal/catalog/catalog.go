// Package catalog reads 4ms's list of MetaModule plugin brands (https://metamodule.info/dl/plugins.yml).
package catalog

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const URL = "https://metamodule.info/dl/plugins.yml"

// Brand is one entry of the "external" section: a brand that is not built into the MetaModule firmware.
type Brand struct {
	Slug       string `yaml:"Slug"`
	VCVSlug    string `yaml:"VCVSlug"` // the brand's slug in VCV Rack (Airwindows: Airwin2Rack)
	Name       string `yaml:"PluginName"`
	License    string `yaml:"License"`
	Author     string `yaml:"Author"`
	Version    string `yaml:"Version"`    // 4ms's version of the MetaModule package
	VCVVersion string `yaml:"VCVVersion"` // the brand's own (VCV Rack) version: "version" in its plugin.json
	SDKVersion string `yaml:"SDKVersion"`
	Repo       string `yaml:"GithubLink"`
	Download   string `yaml:"MetaModulePluginLink"`
	NumModules int    `yaml:"NumModules"`
	Commercial bool   `yaml:"MetaModulePluginCommercial"`
	Desc       string `yaml:"Description"`
}

// Ver is the brand's own version (VCVVersion), as in its plugin.json and in a pack's pack.json; Version if unknown.
func (b Brand) Ver() string {
	if b.VCVVersion != "" {
		return b.VCVVersion
	}
	return b.Version
}

// VCV is the brand's slug in VCV Rack: VCVSlug, else Slug.
func (b Brand) VCV() string {
	if b.VCVSlug != "" {
		return b.VCVSlug
	}
	return b.Slug
}

// VCVSlugs maps the MetaModule slugs of brands (lower case) to their VCV Rack slugs, where the two differ.
func VCVSlugs(lists ...[]Brand) map[string]string {
	out := map[string]string{}
	for _, l := range lists {
		for _, b := range l {
			if b.VCVSlug != "" && !strings.EqualFold(b.VCVSlug, b.Slug) {
				out[strings.ToLower(b.Slug)] = b.VCVSlug
			}
		}
	}
	return out
}

// Tag is the release tag of the catalogue's download link ("Bogaudio-v2.4.0", "v2.3.0"), or "" without one.
func (b Brand) Tag() string {
	const m = "/releases/download/"
	i := strings.Index(b.Download, m)
	if i < 0 {
		return ""
	}
	rest := b.Download[i+len(m):]
	if j := strings.Index(rest, "/"); j > 0 {
		return rest[:j]
	}
	return ""
}

// Monorepo is true for brands in 4ms's metamodule-plugin-examples, where each brand is a folder (a submodule).
func (b Brand) Monorepo() bool {
	return strings.TrimSuffix(strings.TrimSuffix(b.Repo, "/"), ".git") == "https://github.com/4ms/metamodule-plugin-examples"
}

type file struct {
	External map[string]Brand `yaml:"external"`
	Builtin  map[string]Brand `yaml:"builtin"`
}

// LoadBuiltin reads the "builtin" section: the brands built into the MetaModule firmware (and into metaMPC).
func LoadBuiltin(path string) ([]Brand, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f file
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make([]Brand, 0, len(f.Builtin))
	for k, v := range f.Builtin {
		if v.Slug == "" {
			v.Slug = k
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Slug) < strings.ToLower(out[j].Slug) })
	return out, nil
}

// Fetch downloads the catalogue into dir/plugins.yml and returns its path. On a network error the copy from an
// earlier run is used, if there is one.
func Fetch(dir string) (string, error) {
	p, _, err := FetchFresh(dir)
	return p, err
}

// FetchFresh is Fetch, and says if the file was downloaded now (false: the copy from an earlier run).
func FetchFresh(dir string) (string, bool, error) {
	p := filepath.Join(dir, "plugins.yml")
	c := http.Client{Timeout: 30 * time.Second}
	resp, err := c.Get(URL)
	if err == nil && resp.StatusCode == http.StatusOK {
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err == nil {
			return p, true, os.WriteFile(p, b, 0o644)
		}
	}
	if resp != nil && err == nil {
		resp.Body.Close()
		err = fmt.Errorf("HTTP %s", resp.Status)
	}
	if _, statErr := os.Stat(p); statErr == nil {
		return p, false, nil
	}
	return "", false, fmt.Errorf("download %s: %w", URL, err)
}

// Load reads a catalogue file; the brands are sorted by slug.
func Load(path string) ([]Brand, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f file
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make([]Brand, 0, len(f.External))
	for k, v := range f.External {
		if v.Slug == "" {
			v.Slug = k
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Slug) < strings.ToLower(out[j].Slug) })
	return out, nil
}

// Find returns the brand with this slug (case-insensitive).
func Find(brands []Brand, slug string) (Brand, bool) {
	for _, b := range brands {
		if strings.EqualFold(b.Slug, slug) {
			return b, true
		}
	}
	return Brand{}, false
}
