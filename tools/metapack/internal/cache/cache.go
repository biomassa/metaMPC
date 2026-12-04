// Package cache holds metapack's local files: the user cache folder (macOS ~/Library/Caches/metapack, Linux
// ~/.cache/metapack) with the downloaded catalogue, Zig, kits, brand sources, builds, packs, logs and config.json.
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Dir is metapack's cache folder (METAPACK_CACHE overrides it).
func Dir() (string, error) {
	if d := os.Getenv("METAPACK_CACHE"); d != "" {
		return d, os.MkdirAll(d, 0o755)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(base, "metapack")
	return d, os.MkdirAll(d, 0o755)
}

// Sub is a folder inside the cache, made if missing.
func Sub(parts ...string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(append([]string{d}, parts...)...)
	return p, os.MkdirAll(p, 0o755)
}

// Config is what metapack remembers between runs.
type Config struct {
	MPC        string            `json:"mpc,omitempty"`         // last MPC address
	KitCommit  string            `json:"kit_commit,omitempty"`  // metaMPC commit of the last kit read from the MPC
	KitVersion string            `json:"kit_version,omitempty"` // metaMPC version of that kit
	Hidden     []string          `json:"hidden,omitempty"`      // brand slugs the user hides (local list)
	Pending    map[string]string `json:"pending,omitempty"`     // brands built offline, not yet installed: slug -> version

	RackProfile string `json:"rack_profile,omitempty"` // the metaMPC profile of VCV Rack (a Rack user folder)
	RackUser    string `json:"rack_user,omitempty"`    // VCV Rack's own user folder, when it is not where Rack puts it
	RackApp     string `json:"rack_app,omitempty"`     // the Rack app, when it is not in /Applications
	RackAsked   bool   `json:"rack_asked,omitempty"`   // the profile folder question was asked at a start
}

func configPath() (string, error) {
	d, err := Dir()
	return filepath.Join(d, "config.json"), err
}

// LoadConfig reads config.json; a missing file gives an empty config.
func LoadConfig() (Config, error) {
	var c Config
	p, err := configPath()
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Save writes config.json.
func (c Config) Save() error {
	p, err := configPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}
