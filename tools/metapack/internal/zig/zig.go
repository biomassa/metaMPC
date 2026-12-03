// Package zig gets the Zig version that the kit names (kit.json "zig") into metapack's cache, checked against the
// SHA-256 in https://ziglang.org/download/index.json.
package zig

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const IndexURL = "https://ziglang.org/download/index.json"

type entry struct {
	Tarball string `json:"tarball"`
	Shasum  string `json:"shasum"`
}

func hostKey() (string, error) {
	arch := map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[runtime.GOARCH]
	osn := map[string]string{"darwin": "macos", "linux": "linux"}[runtime.GOOS]
	if arch == "" || osn == "" {
		return "", fmt.Errorf("no Zig download for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return arch + "-" + osn, nil
}

// Path returns the zig binary of this version in base/<version>/, downloading it first if needed.
func Path(version, base string, log func(string)) (string, error) {
	dir := filepath.Join(base, version)
	bin := filepath.Join(dir, "zig")
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	key, err := hostKey()
	if err != nil {
		return "", err
	}
	c := http.Client{Timeout: 30 * time.Second}
	resp, err := c.Get(IndexURL)
	if err != nil {
		return "", err
	}
	var idx map[string]json.RawMessage
	err = json.NewDecoder(resp.Body).Decode(&idx)
	resp.Body.Close()
	if err != nil {
		return "", fmt.Errorf("%s: %w", IndexURL, err)
	}
	var rel map[string]json.RawMessage
	if err := json.Unmarshal(idx[version], &rel); err != nil || rel == nil {
		return "", fmt.Errorf("Zig %s is not in %s", version, IndexURL)
	}
	var e entry
	if err := json.Unmarshal(rel[key], &e); err != nil || e.Tarball == "" {
		return "", fmt.Errorf("Zig %s has no download for %s", version, key)
	}
	if log != nil {
		log("download " + e.Tarball)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(base, "zig-*.tar.xz")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	dl := http.Client{Timeout: 15 * time.Minute}
	r2, err := dl.Get(e.Tarball)
	if err != nil {
		tmp.Close()
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), r2.Body)
	r2.Body.Close()
	tmp.Close()
	if err != nil {
		return "", err
	}
	if r2.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %s", e.Tarball, r2.Status)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != e.Shasum {
		return "", fmt.Errorf("%s: SHA-256 %s, index says %s", e.Tarball, got, e.Shasum)
	}
	stage := dir + ".tmp"
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	if out, err := exec.Command("tar", "-xJf", tmp.Name(), "-C", stage, "--strip-components", "1").CombinedOutput(); err != nil {
		os.RemoveAll(stage)
		return "", fmt.Errorf("tar: %v: %s", err, out)
	}
	os.RemoveAll(dir)
	if err := os.Rename(stage, dir); err != nil {
		return "", err
	}
	return bin, nil
}
