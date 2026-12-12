// Package vcvplugin builds the metaMPC VCV Rack plugin (vcv/ in the metaMPC repo: the Direct CV module) for this
// computer, so that `metapack rack` can put it into the metaMPC profile. The module only tells metaMPC on the MPC
// which cables go to the MPC's CV outputs; it has no MetaModule counterpart and is never built for the MPC.
//
// The build uses the VCV Rack SDK (downloaded once into the cache and checked against the SHA-256 below), make and
// the computer's C++ compiler. The source comes from the metaMPC repo at the commit of the metaMPC on the MPC
// (kit.VCVFromGitHub), so the module always fits that metaMPC.
package vcvplugin

import (
	"archive/zip"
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
	"strconv"
	"strings"
	"time"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/kit"
)

// SDKVersion is the VCV Rack SDK that metapack builds with.
const SDKVersion = "2.6.6"

// SHA-256 of Rack-SDK-<SDKVersion>-<platform>.zip from vcvrack.com/downloads (measured 2026-12-04)
var sdkSHA = map[string]string{
	"mac-arm64": "29414e52417992cbafa47e30f947c3c0c7a34e5c424bb83c5a0af8c24840481f",
	"mac-x64":   "9b8b0d7582ca25fac879f8f64de40f2481df2fd903b65f3abb5d6801689060ec",
	"lin-x64":   "420da2452def7b195f98e3a0650c35f1e0f058a98a71840b4347d3d203618532",
}

// Platform is Rack's name for this computer (mac-arm64, mac-x64, lin-x64), or "" when there is no SDK for it.
func Platform() string {
	os_ := map[string]string{"darwin": "mac", "linux": "lin"}[runtime.GOOS]
	arch := map[string]string{"arm64": "arm64", "amd64": "x64"}[runtime.GOARCH]
	p := os_ + "-" + arch
	if _, ok := sdkSHA[p]; !ok {
		return ""
	}
	return p
}

// libName is the plugin library Rack loads on this computer.
func libName() string {
	if runtime.GOOS == "darwin" {
		return "plugin.dylib"
	}
	return "plugin.so"
}

// SDK returns <base>/<SDKVersion>-<platform>/Rack-SDK, downloading and unpacking the SDK first if needed.
func SDK(base string, log func(string)) (string, error) {
	plat := Platform()
	if plat == "" {
		return "", fmt.Errorf("there is no VCV Rack SDK for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dir := filepath.Join(base, SDKVersion+"-"+plat)
	sdk := filepath.Join(dir, "Rack-SDK")
	if _, err := os.Stat(filepath.Join(sdk, "plugin.mk")); err == nil {
		return sdk, nil
	}
	url := "https://vcvrack.com/downloads/Rack-SDK-" + SDKVersion + "-" + plat + ".zip"
	if log != nil {
		log("download " + url)
	}
	c := http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Get(url)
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
	tmp, err := os.CreateTemp(base, "sdk-*.zip")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), resp.Body)
	tmp.Close()
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sdkSHA[plat] {
		return "", fmt.Errorf("%s: SHA-256 %s, expected %s", url, got, sdkSHA[plat])
	}
	stage := dir + ".tmp"
	os.RemoveAll(stage)
	if err := unzip(tmp.Name(), stage); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	if _, err := os.Stat(filepath.Join(stage, "Rack-SDK", "plugin.mk")); err != nil {
		os.RemoveAll(stage)
		return "", fmt.Errorf("%s has no Rack-SDK/plugin.mk", url)
	}
	os.RemoveAll(dir)
	return sdk, os.Rename(stage, dir)
}

// unzip unpacks regular files and folders; it refuses paths that leave dst.
func unzip(zipPath, dst string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	root := filepath.Clean(dst) + string(os.PathSeparator)
	for _, f := range r.File {
		p := filepath.Join(dst, f.Name)
		if !strings.HasPrefix(p+string(os.PathSeparator), root) {
			return fmt.Errorf("zip entry outside the folder: %s", f.Name)
		}
		m := f.Mode()
		switch {
		case m.IsDir():
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case m.IsRegular():
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			out, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, m.Perm()|0o600)
			if err != nil {
				rc.Close()
				return err
			}
			_, err = io.Copy(out, rc)
			rc.Close()
			out.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("zip entry is not a file or folder: %s", f.Name)
		}
	}
	return nil
}

// stamp: what a built plugin folder was built from
const stamp = ".metapack-vcv"

// Ensure returns <out>/<commit>/metaMPC, the plugin folder for Rack (plugin.json, the library, res/), built from src
// (the vcv/ folder at that commit) unless it is already built from the same commit with the same SDK. The build log is
// logFile.
func Ensure(src, commit, sdkBase, out, logFile string, jobs int, log func(string)) (string, error) {
	plug := filepath.Join(out, commit, "metaMPC")
	want := commit + " " + SDKVersion + "-" + Platform() + "\n"
	if b, err := os.ReadFile(filepath.Join(plug, stamp)); err == nil && string(b) == want {
		return plug, nil
	}
	sdk, err := SDK(sdkBase, log)
	if err != nil {
		return "", err
	}
	var pj struct {
		Slug    string `json:"slug"`
		Version string `json:"version"`
	}
	b, err := os.ReadFile(filepath.Join(src, "plugin.json"))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(b, &pj); err != nil || pj.Slug == "" || pj.Version == "" {
		return "", fmt.Errorf("%s/plugin.json has no slug or version", src)
	}
	// build in a copy, so the cached source stays clean
	work := filepath.Join(out, commit, "build")
	os.RemoveAll(work)
	if err := copyTree(src, work); err != nil {
		return "", err
	}
	if jobs < 1 {
		jobs = runtime.NumCPU()
	}
	lf, err := os.Create(logFile)
	if err != nil {
		return "", err
	}
	defer lf.Close()
	if log != nil {
		log("build the metaMPC VCV plugin")
	}
	cmd := exec.Command("make", "-j", strconv.Itoa(jobs), "RACK_DIR="+sdk, "SLUG="+pj.Slug, "VERSION="+pj.Version)
	cmd.Dir = work
	cmd.Stdout, cmd.Stderr = lf, lf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("make: %v (log: %s)", err, logFile)
	}
	stage := plug + ".tmp"
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	for _, n := range []string{"plugin.json", libName()} {
		if err := copyFile(filepath.Join(work, n), filepath.Join(stage, n)); err != nil {
			os.RemoveAll(stage)
			return "", err
		}
	}
	if err := copyTree(filepath.Join(work, "res"), filepath.Join(stage, "res")); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(stage, stamp), []byte(want), 0o644); err != nil {
		return "", err
	}
	os.RemoveAll(plug)
	if err := os.Rename(stage, plug); err != nil {
		return "", err
	}
	os.RemoveAll(work)
	return plug, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, st.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// copyTree copies regular files and folders (no links).
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		t := filepath.Join(dst, rel)
		switch {
		case fi.IsDir():
			return os.MkdirAll(t, 0o755)
		case fi.Mode().IsRegular():
			return copyFile(p, t)
		}
		return nil
	})
}

// ForMPC is the metaMPC VCV plugin folder for the metaMPC on the MPC (its commit), built if needed, using metapack's
// cache: vcvsrc/<commit>/vcv (the source), racksdk/ (the SDK), vcv/<commit>/metaMPC (the plugin), logs/vcv-metaMPC.log.
// It returns "" and no error when that metaMPC has no VCV plugin. When the build fails, or when the MPC reported no
// commit, it returns the last plugin that was built (vcv/last), or "" if there is none, so that the profile keeps a
// Direct CV module; a failed build also returns its error. log (may be nil) says why the plugin is left out or old.
func ForMPC(commit, token string, log func(string)) (string, error) {
	say := func(m string) {
		if log != nil {
			log(m)
		}
	}
	out, err := cache.Sub("vcv")
	if err != nil {
		return "", err
	}
	if commit == "" {
		l := last(out)
		if l == "" {
			say("The MPC reported no metaMPC commit and no metaMPC VCV plugin was built before: the profile has no Direct CV module")
		} else {
			say("The MPC reported no metaMPC commit: the last metaMPC VCV plugin that was built is used (" + l + ")")
		}
		return l, nil
	}
	plug, err := forMPC(commit, token, out, log)
	if err != nil {
		l := last(out)
		if l == "" {
			say("The metaMPC VCV plugin was not built and none was built before: the profile has no Direct CV module")
		} else {
			say("The metaMPC VCV plugin was not built: the last one that was built is used (" + l + ")")
		}
		return l, err
	}
	if plug == "" {
		say("The metaMPC on the MPC (" + commit + ") has no VCV plugin")
	}
	if plug != "" {
		os.WriteFile(filepath.Join(out, lastFile), []byte(plug), 0o644)
	}
	return plug, nil
}

// lastFile, in the vcv/ cache folder, holds the path of the last plugin folder that was built.
const lastFile = "last"

// last is the plugin folder named in <out>/last if it is still a complete build, else "".
func last(out string) string {
	b, err := os.ReadFile(filepath.Join(out, lastFile))
	if err != nil {
		return ""
	}
	plug := strings.TrimSpace(string(b))
	for _, n := range []string{"plugin.json", libName(), stamp} {
		if _, err := os.Stat(filepath.Join(plug, n)); err != nil {
			return ""
		}
	}
	return plug
}

func forMPC(commit, token, out string, log func(string)) (string, error) {
	srcs, err := cache.Sub("vcvsrc")
	if err != nil {
		return "", err
	}
	src, err := kit.VCVFromGitHub(commit, token, srcs, log)
	if err != nil || src == "" {
		return "", err
	}
	sdks, err := cache.Sub("racksdk")
	if err != nil {
		return "", err
	}
	logs, err := cache.Sub("logs")
	if err != nil {
		return "", err
	}
	return Ensure(src, commit, sdks, out, filepath.Join(logs, "vcv-metaMPC.log"), 0, log)
}
