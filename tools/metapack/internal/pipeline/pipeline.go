// Package pipeline builds a brand pack: source at the release tag, Zig, the kit build. The CLI and the TUI use it.
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/biomassa/metaMPC/tools/metapack/internal/build"
	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/kit"
	"github.com/biomassa/metaMPC/tools/metapack/internal/overrides"
	"github.com/biomassa/metaMPC/tools/metapack/internal/source"
	"github.com/biomassa/metaMPC/tools/metapack/internal/zig"
)

// Stage of a build, for progress display.
type Stage int

const (
	StageSource Stage = iota
	StageZig
	StageBuild
)

// Event is progress from Build.
type Event struct {
	Stage   Stage
	N, Of   int    // StageBuild: Ninja's [N/Of]
	File    string // StageBuild: the file being compiled
	Note    string // e.g. the tag was not found
	ZigVer  string // StageZig
	Patch   bool   // StageSource: the overrides patch is being applied
	NoPatch bool   // StageSource: the patch does not fit this source; the build goes on without it
	Message string // a plain log line (CLI)
}

// Env is what every build needs.
type Env struct {
	Kit       string // kit folder
	KitInfo   kit.Info
	Overrides overrides.File
	Out       string // packs go to Out/<slug>/ ("" = cache packs/)
	Jobs      int
	Ctx       context.Context // cancelling it stops the build (nil: never)
}

// PackInfo is the part of pack.json that metapack compares.
type PackInfo struct {
	Slug             string `json:"slug"`
	Version          string `json:"version"`
	PackABI          int    `json:"pack_abi"`
	MetaModuleCommit string `json:"metamodule_commit"`
	Built            string `json:"built"`
	Source           struct {
		Repo   string `json:"repo"`
		Commit string `json:"commit"`
	} `json:"source"`
}

func ReadPack(dir string) (PackInfo, error) {
	var p PackInfo
	b, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	return p, err
}

// Fits says if a pack fits the kit (the metaMPC it was made for).
func Fits(p PackInfo, k kit.Info) bool {
	return p.PackABI == k.PackABI && p.MetaModuleCommit == k.MetaModuleCommit
}

// OutDir is where packs are put.
func (e Env) OutDir() (string, error) {
	if e.Out != "" {
		return filepath.Abs(e.Out)
	}
	return cache.Sub("packs")
}

// Cached returns the folder of a built pack of this brand version that fits the kit, or "".
func (e Env) Cached(b catalog.Brand) string {
	out, err := e.OutDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(out, b.Slug)
	p, err := ReadPack(dir)
	if err != nil || p.Version != b.Ver() || !Fits(p, e.KitInfo) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(dir, b.Slug+".so")); err != nil {
		return ""
	}
	return dir
}

var ninjaRe = regexp.MustCompile(`^\[(\d+)/(\d+)\] (.*)$`)

func lastField(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	x := f[len(f)-1]
	return strings.TrimSuffix(x, ".o")
}

// LogPath is the build log of a brand.
func LogPath(slug string) string {
	d, _ := cache.Sub("logs")
	return filepath.Join(d, slug+".log")
}

// Build builds the pack and returns its folder.
func Build(e Env, b catalog.Brand, ev func(Event)) (string, error) {
	if ev == nil {
		ev = func(Event) {}
	}
	o := e.Overrides.For(b.Slug)
	if o.Exclude {
		return "", fmt.Errorf("%s cannot be built: %s", b.Slug, o.Notes)
	}
	zdir, err := cache.Sub("zig")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(zdir, e.KitInfo.Zig, "zig")); err != nil {
		ev(Event{Stage: StageZig, ZigVer: e.KitInfo.Zig})
	}
	zbin, err := zig.Path(e.KitInfo.Zig, zdir, func(s string) { ev(Event{Stage: StageZig, ZigVer: e.KitInfo.Zig, Message: s}) })
	if err != nil {
		return "", err
	}
	if e.Ctx != nil && e.Ctx.Err() != nil {
		return "", e.Ctx.Err()
	}
	ev(Event{Stage: StageSource})
	sdir, err := cache.Sub("sources", b.Slug)
	if err != nil {
		return "", err
	}
	spec := source.Spec{Repo: b.Repo, Tag: b.Tag(), Commit: o.Commit, Subdir: o.Subdir, Slug: b.Slug, Monorepo: b.Monorepo(), Ctx: e.Ctx}
	src, err := source.Fetch(spec, sdir, func(s string) { ev(Event{Stage: StageSource, Message: s}) })
	if err != nil {
		return "", err
	}
	if o.Commit == "" && spec.Tag != "" && src.Ref == "default" {
		ev(Event{Stage: StageSource, Note: spec.Tag})
	}
	if o.Patch != "" {
		ev(Event{Stage: StageSource, Patch: true})
		ok, err := source.Patch(e.Ctx, src.Top, o.Patch, func(s string) { ev(Event{Stage: StageSource, Message: s}) })
		if err != nil {
			return "", err
		}
		if !ok {
			ev(Event{Stage: StageSource, NoPatch: true})
		}
	}
	if err := linkSDK(src.Root, e.Kit); err != nil {
		return "", err
	}
	repo := b.Repo
	if b.Monorepo() {
		repo = strings.TrimSuffix(b.Repo, "/") + " (" + filepath.Base(src.Root) + ")"
	}
	out, err := e.OutDir()
	if err != nil {
		return "", err
	}
	bdir, err := cache.Sub("builds")
	if err != nil {
		return "", err
	}
	s := build.Spec{
		Source: src.Root, Kit: e.Kit, Zig: zbin, BuildDir: filepath.Join(bdir, b.Slug), Out: out,
		Repo: repo, Commit: src.Commit, CMakeFlags: o.CMakeFlags, Log: LogPath(b.Slug), Jobs: e.Jobs, Ctx: e.Ctx,
	}
	ev(Event{Stage: StageBuild, Message: "log: " + s.Log})
	err = build.Run(s, func(line string) {
		if m := ninjaRe.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			of, _ := strconv.Atoi(m[2])
			ev(Event{Stage: StageBuild, N: n, Of: of, File: lastField(m[3])})
		}
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(out, b.Slug), nil
}

// linkSDK puts a link to the kit at <source>/metamodule-plugin-sdk when that folder is missing or empty: some brands
// include metamodule-plugin-sdk/plugin.cmake from their own folder (the SDK as a git submodule; kocmoc).
func linkSDK(root, kit string) error {
	p := filepath.Join(root, "metamodule-plugin-sdk")
	if fi, err := os.Lstat(p); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			if t, _ := os.Readlink(p); t == kit {
				return nil
			}
		} else if ents, err := os.ReadDir(p); err != nil || len(ents) > 0 {
			return nil // the brand's own SDK folder
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return os.Symlink(kit, p)
}

// Clean deletes the source and build folders of a brand (after a successful install).
func Clean(slug string) {
	if d, err := cache.Sub("sources"); err == nil {
		os.RemoveAll(filepath.Join(d, slug))
	}
	if d, err := cache.Sub("builds"); err == nil {
		os.RemoveAll(filepath.Join(d, slug))
	}
}

// ErrorLines returns the lines of a log that contain "error:".
func ErrorLines(log string) []string {
	b, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "error:") {
			out = append(out, l)
		}
	}
	return out
}

// Newer is true if catalogue version a is newer than installed version b (numeric parts compared; else differs).
func Newer(a, b string) bool {
	if a == "" || b == "" || a == b {
		return false
	}
	pa, pb := parts(a), parts(b)
	if pa == nil || pb == nil {
		return a != b
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}
