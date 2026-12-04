// Package kit finds the metaMPC brand-pack kit that fits the metaMPC on the MPC: a local folder (--kit), or the kit/
// folder of the metaMPC repo at the commit that the MPC's kit.json names, from GitHub (cached per commit).
package kit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const Repo = "biomassa/metaMPC"

// Info is kit.json: the kit's own file, plus metampc_version and metampc_commit in the copy in metaMPC's plugin folder.
type Info struct {
	PackABI          int    `json:"pack_abi"`
	MetaModuleCommit string `json:"metamodule_commit"`
	SDKCommit        string `json:"metamodule_plugin_sdk_commit"`
	CpputilCommit    string `json:"cpputil_commit"`
	Zig              string `json:"zig"`
	Target           string `json:"target"`
	CPU              string `json:"cpu"`
	MetaMPCVersion   string `json:"metampc_version,omitempty"`
	MetaMPCCommit    string `json:"metampc_commit,omitempty"`
	// brands built into metaMPC: module count, and version where 4ms's sources give one (none: an older metaMPC)
	Builtin map[string]Builtin `json:"builtin,omitempty"`
}

type Builtin struct {
	Version string   `json:"version,omitempty"`
	Modules int      `json:"modules"`
	Slugs   []string `json:"slugs,omitempty"` // module slugs (none: an older metaMPC)
}

func Parse(b []byte) (Info, error) {
	var i Info
	err := json.Unmarshal(b, &i)
	if err == nil && (i.PackABI == 0 || i.Zig == "") {
		err = fmt.Errorf("kit.json has no pack_abi or zig")
	}
	return i, err
}

// Read reads <dir>/kit.json.
func Read(dir string) (Info, error) {
	b, err := os.ReadFile(filepath.Join(dir, "kit.json"))
	if err != nil {
		return Info{}, err
	}
	return Parse(b)
}

// FromGitHub returns base/<commit>/kit, downloading the repo tarball at that commit first if needed.
func FromGitHub(commit, token, base string, log func(string)) (string, error) {
	dir := filepath.Join(base, commit)
	kd := filepath.Join(dir, "kit")
	if _, err := os.Stat(filepath.Join(kd, "kit.json")); err == nil {
		return kd, SDKLinks(kd)
	}
	url := "https://api.github.com/repos/" + Repo + "/tarball/" + commit
	if log != nil {
		log("download " + url)
	}
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "token "+token)
	}
	c := http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %s", url, resp.Status)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(base, "kit-*.tar.gz")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, resp.Body)
	tmp.Close()
	if err != nil {
		return "", err
	}
	stage := dir + ".tmp"
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	// the tarball's top folder is <owner>-<repo>-<short commit>/; take only kit/
	if out, err := exec.Command("tar", "-xzf", tmp.Name(), "-C", stage, "--strip-components", "1", "--wildcards", "*/kit/*").CombinedOutput(); err != nil {
		// bsdtar (macOS) matches without --wildcards
		os.RemoveAll(stage)
		os.MkdirAll(stage, 0o755)
		if out2, err2 := exec.Command("tar", "-xzf", tmp.Name(), "-C", stage, "--strip-components", "1", "*/kit/*").CombinedOutput(); err2 != nil {
			os.RemoveAll(stage)
			return "", fmt.Errorf("tar: %v: %s %s", err2, out, out2)
		}
	}
	if _, err := os.Stat(filepath.Join(stage, "kit", "kit.json")); err != nil {
		os.RemoveAll(stage)
		return "", fmt.Errorf("the metaMPC repo at %s has no kit/kit.json", commit)
	}
	os.RemoveAll(dir)
	if err := os.Rename(stage, dir); err != nil {
		return "", err
	}
	return kd, SDKLinks(kd)
}

// SDKLinks links rack-interface, core-interface and cpputil at the kit's top folder (the kit has the SDK in
// metamodule-plugin-sdk/): some brands use ${METAMODULE_SDK_DIR}/rack-interface/..., the official SDK's layout
// (SurgeXTRack). Only for kits in metapack's cache.
func SDKLinks(kd string) error {
	for _, n := range []string{"rack-interface", "core-interface", "cpputil"} {
		p := filepath.Join(kd, n)
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(kd, "metamodule-plugin-sdk", n)); err != nil {
			continue
		}
		if err := os.Symlink(filepath.Join("metamodule-plugin-sdk", n), p); err != nil {
			return err
		}
	}
	return nil
}

// VCVFromGitHub returns base/<commit>/vcv, the source of the metaMPC VCV Rack plugin (the Direct CV module) at that
// commit, downloading the repo tarball first if needed. It returns "" and no error when the metaMPC at that commit has
// no vcv/ folder (an older metaMPC); base/<commit>/novcv remembers that, so the tarball is not downloaded again.
// base must not be the kits folder: FromGitHub replaces base/<commit> as a whole.
func VCVFromGitHub(commit, token, base string, log func(string)) (string, error) {
	dir := filepath.Join(base, commit)
	vd := filepath.Join(dir, "vcv")
	if _, err := os.Stat(filepath.Join(vd, "plugin.json")); err == nil {
		return vd, nil
	}
	if _, err := os.Stat(filepath.Join(dir, "novcv")); err == nil {
		return "", nil
	}
	url := "https://api.github.com/repos/" + Repo + "/tarball/" + commit
	if log != nil {
		log("download " + url)
	}
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "token "+token)
	}
	c := http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %s", url, resp.Status)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(base, "vcv-*.tar.gz")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, resp.Body)
	tmp.Close()
	if err != nil {
		return "", err
	}
	stage := vd + ".tmp"
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	// take only */vcv/*; tar fails when nothing matches (no vcv/ at this commit): then check the listing
	_, err1 := exec.Command("tar", "-xzf", tmp.Name(), "-C", stage, "--strip-components", "1", "--wildcards", "*/vcv/*").CombinedOutput()
	if err1 != nil {
		os.RemoveAll(stage)
		os.MkdirAll(stage, 0o755)
		exec.Command("tar", "-xzf", tmp.Name(), "-C", stage, "--strip-components", "1", "*/vcv/*").Run() // bsdtar
	}
	if _, err := os.Stat(filepath.Join(stage, "vcv", "plugin.json")); err != nil {
		os.RemoveAll(stage)
		list, lerr := exec.Command("tar", "-tzf", tmp.Name()).Output()
		if lerr != nil {
			return "", fmt.Errorf("tar: %v", lerr)
		}
		for _, l := range strings.Split(string(list), "\n") {
			if parts := strings.SplitN(l, "/", 3); len(parts) == 3 && parts[1] == "vcv" {
				return "", fmt.Errorf("the metaMPC repo at %s has vcv/, but it did not unpack", commit)
			}
		}
		return "", os.WriteFile(filepath.Join(dir, "novcv"), []byte("no vcv/ at this commit\n"), 0o644)
	}
	os.RemoveAll(vd)
	if err := os.Rename(filepath.Join(stage, "vcv"), vd); err != nil {
		return "", err
	}
	os.RemoveAll(stage)
	return vd, nil
}
