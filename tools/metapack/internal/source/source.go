// Package source gets a brand's source code at its release tag (or a pinned commit) with git.
package source

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/biomassa/metaMPC/tools/metapack/internal/proc"
)

// Spec says what to fetch.
type Spec struct {
	Repo     string // git URL
	Tag      string // release tag, "" = default branch
	Commit   string // pinned commit; replaces Tag
	Subdir   string // monorepo: the brand's folder ("" = the top-level folder named like Slug)
	Slug     string
	Monorepo bool
	Ctx      context.Context // cancelling it stops git (nil: never)
}

// Result is the fetched source.
type Result struct {
	Root   string // the folder with the brand's CMakeLists.txt
	Top    string // the brand's git folder (the repo, or the monorepo submodule): patch paths start here
	Commit string // the commit that was built (the submodule's commit for a monorepo brand)
	Ref    string // tag or commit actually used
}

func run(ctx context.Context, log func(string), dir string, args ...string) (string, error) {
	if log != nil {
		log("$ " + strings.Join(args, " "))
	}
	cmd := proc.Command(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if log != nil && len(out) > 0 {
		log(strings.TrimRight(string(out), "\n"))
	}
	if err != nil {
		return string(out), fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

func safe(s string) string {
	r := strings.NewReplacer("/", "_", ":", "_", " ", "_")
	return r.Replace(s)
}

// Fetch puts the source into base/<ref>/ (kept between runs: an existing checkout is used again) and finds the
// folder with the brand's CMakeLists.txt: its metamodule/ subfolder, else the root.
func Fetch(s Spec, base string, log func(string)) (Result, error) {
	ref := s.Tag
	if s.Commit != "" {
		ref = s.Commit
	}
	if ref == "" {
		ref = "default"
	}
	dir := filepath.Join(base, safe(ref))
	done := filepath.Join(dir, ".metapack-done")
	if b, err := os.ReadFile(done); err == nil {
		ref = strings.TrimSpace(string(b))
	} else {
		os.RemoveAll(dir)
		if err := os.MkdirAll(base, 0o755); err != nil {
			return Result{}, err
		}
		used, err := clone(s, dir, log)
		if err != nil {
			os.RemoveAll(dir)
			return Result{}, err
		}
		if s.Monorepo {
			sub, err := findSubdir(dir, s.Subdir, s.Slug)
			if err != nil {
				os.RemoveAll(dir)
				return Result{}, err
			}
			s.Subdir = sub
			if err := os.WriteFile(filepath.Join(dir, ".metapack-subdir"), []byte(sub+"\n"), 0o644); err != nil {
				return Result{}, err
			}
			if _, err := run(s.Ctx, log, dir, "git", "submodule", "update", "--init", "--recursive", "--depth", "1", "--", s.Subdir); err != nil {
				os.RemoveAll(dir)
				return Result{}, err
			}
		} else if _, err := os.Stat(filepath.Join(dir, ".gitmodules")); err == nil {
			if _, err := run(s.Ctx, log, dir, "git", "submodule", "update", "--init", "--recursive", "--depth", "1"); err != nil {
				os.RemoveAll(dir)
				return Result{}, err
			}
		}
		ref = used
		if err := os.WriteFile(done, []byte(ref+"\n"), 0o644); err != nil {
			return Result{}, err
		}
	}
	top := dir
	if s.Monorepo {
		if b, err := os.ReadFile(filepath.Join(dir, ".metapack-subdir")); err == nil {
			s.Subdir = strings.TrimSpace(string(b))
		}
		top = filepath.Join(dir, s.Subdir)
	}
	root := ""
	// metamodule/ first: a repo with both has the VCV Rack build at the top (SurgeXTRack)
	for _, c := range []string{filepath.Join(top, "metamodule"), top} {
		if _, err := os.Stat(filepath.Join(c, "CMakeLists.txt")); err == nil {
			root = c
			break
		}
	}
	if root == "" {
		return Result{}, fmt.Errorf("no CMakeLists.txt in %s or its metamodule/ folder", top)
	}
	commit, err := run(s.Ctx, nil, top, "git", "rev-parse", "HEAD")
	if err != nil {
		return Result{}, err
	}
	return Result{Root: root, Top: top, Commit: strings.TrimSpace(commit), Ref: ref}, nil
}

// Patch applies a unified diff to the source in top with git apply. It returns false (and no error) when the diff
// does not fit this source. --ignore-whitespace: the diff comes from YAML, which turns CR LF line ends into LF, and
// some sources have CR LF (Bidoo's BISTROT.cpp).
func Patch(ctx context.Context, top, diff string, log func(string)) (bool, error) {
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}
	apply := func(args ...string) error {
		if log != nil {
			log("$ git " + strings.Join(args, " "))
		}
		cmd := proc.Command(ctx, "git", args...)
		cmd.Dir = top
		cmd.Stdin = strings.NewReader(diff)
		out, err := cmd.CombinedOutput()
		if log != nil && len(out) > 0 {
			log(strings.TrimRight(string(out), "\n"))
		}
		return err
	}
	// a kept checkout may hold an earlier patch: start from the committed files, submodules too (untracked files stay)
	if _, err := run(ctx, log, top, "git", "checkout", "-q", "--", "."); err != nil {
		return false, err
	}
	if _, err := run(ctx, log, top, "git", "submodule", "foreach", "--quiet", "--recursive", "git checkout -q -- ."); err != nil {
		return false, err
	}
	if apply("apply", "--ignore-whitespace", "--check", "-") != nil {
		if proc.Stopped(ctx) {
			return false, ctx.Err()
		}
		return false, nil
	}
	if err := apply("apply", "--ignore-whitespace", "-"); err != nil {
		return false, err
	}
	return true, nil
}

// clone returns the ref it used: the commit, the tag, or "default" (the default branch).
func clone(s Spec, dir string, log func(string)) (string, error) {
	if s.Commit != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		for _, a := range [][]string{
			{"git", "init", "-q"},
			{"git", "remote", "add", "origin", s.Repo},
			{"git", "fetch", "--depth", "1", "origin", s.Commit},
			{"git", "checkout", "-q", "FETCH_HEAD"},
		} {
			if _, err := run(s.Ctx, log, dir, a...); err != nil {
				return "", err
			}
		}
		return s.Commit, nil
	}
	args := []string{"git", "clone", "-q", "--depth", "1"}
	if s.Tag != "" {
		args = append(args, "--branch", s.Tag)
	}
	args = append(args, s.Repo, dir)
	used := s.Tag
	if used == "" {
		used = "default"
	}
	_, err := run(s.Ctx, log, "", args...)
	if err != nil && s.Tag != "" {
		// the tag is not in the repo: use the default branch
		if log != nil {
			log(fmt.Sprintf("tag %s not found, using the default branch", s.Tag))
		}
		os.RemoveAll(dir)
		used = "default"
		_, err = run(s.Ctx, log, "", "git", "clone", "-q", "--depth", "1", s.Repo, dir)
	}
	return used, err
}

// findSubdir returns the brand's folder in the monorepo: want if given, else the top-level folder whose name equals
// the slug (case-insensitive). The folder may hold the brand's CMakeLists.txt and submodules, or be a submodule itself.
func findSubdir(dir, want, slug string) (string, error) {
	if want != "" {
		if st, err := os.Stat(filepath.Join(dir, want)); err != nil || !st.IsDir() {
			return "", fmt.Errorf("the monorepo has no folder %q", want)
		}
		return want, nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if e.IsDir() && strings.EqualFold(e.Name(), slug) {
			return e.Name(), nil
		}
	}
	return "", fmt.Errorf("the monorepo has no folder named %q (set subdir in the overrides file)", slug)
}
