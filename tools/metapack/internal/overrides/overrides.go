// Package overrides reads metapack's overrides file (tools/metapack/overrides.yml in the metaMPC repo): per brand,
// the things that the catalogue does not say or says wrong.
//
//	brands:
//	  Bogaudio:
//	    subdir: Bogaudio          # folder in 4ms's monorepo, if it is not the slug
//	    commit: ""                # build this commit instead of the release tag
//	    cmake_flags: ["-DCMAKE_CXX_FLAGS=-DMETAMODULE_BUILTIN"]
//	    patch: |                  # a unified diff (git diff), paths from the brand's git folder
//	      --- a/src/x.cpp
//	      ...
//	    notes: ""
//	  Battalion:
//	    exclude: true             # metapack does not offer this brand
//	    notes: binary only
package overrides

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// RawURL is the overrides file on GitHub, main branch (the repo is public: a token is optional).
const RawURL = "https://raw.githubusercontent.com/biomassa/metaMPC/main/tools/metapack/overrides.yml"

type Brand struct {
	Exclude    bool     `yaml:"exclude"`
	Subdir     string   `yaml:"subdir"`
	Commit     string   `yaml:"commit"`
	CMakeFlags []string `yaml:"cmake_flags"`
	Patch      string   `yaml:"patch"`
	Notes      string   `yaml:"notes"`
}

type File struct {
	Brands map[string]Brand `yaml:"brands"`
}

// For returns the overrides of a brand (case-insensitive slug).
func (f File) For(slug string) Brand {
	for k, v := range f.Brands {
		if strings.EqualFold(k, slug) {
			return v
		}
	}
	return Brand{}
}

func Parse(b []byte) (File, error) {
	var f File
	err := yaml.Unmarshal(b, &f)
	return f, err
}

func Load(path string) (File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	f, err := Parse(b)
	if err != nil {
		return f, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Token is a GitHub token: GITHUB_TOKEN, else `gh auth token`, else "". Optional: downloads work without one.
func Token() string {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Fetch downloads the overrides file into dir/overrides.yml and returns its path. On a network error the copy from
// an earlier run is used, if there is one.
func Fetch(dir string) (string, error) {
	p, _, err := FetchFresh(dir)
	return p, err
}

// FetchFresh is Fetch, and says if the file was downloaded now (false: the copy from an earlier run).
func FetchFresh(dir string) (string, bool, error) {
	p := filepath.Join(dir, "overrides.yml")
	req, _ := http.NewRequest("GET", RawURL, nil)
	if t := Token(); t != "" {
		req.Header.Set("Authorization", "token "+t)
	}
	c := http.Client{Timeout: 30 * time.Second}
	resp, err := c.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			b, rerr := io.ReadAll(resp.Body)
			if rerr == nil {
				if _, perr := Parse(b); perr != nil {
					return "", false, fmt.Errorf("%s: %w", RawURL, perr)
				}
				return p, true, os.WriteFile(p, b, 0o644)
			}
			err = rerr
		} else {
			err = fmt.Errorf("HTTP %s", resp.Status)
		}
	}
	if _, statErr := os.Stat(p); statErr == nil {
		return p, false, nil
	}
	return "", false, fmt.Errorf("download %s: %w", RawURL, err)
}
