// metapack builds MetaModule plugin brands as brand packs for metaMPC on the MPC.
//
//	metapack [--kit DIR] [--overrides FILE] [--mpc HOST] [-j N]   the full-screen program (TUI)
//	metapack build <brand> [--kit DIR] [--mpc HOST] [--overrides FILE] [--out DIR] [-j N]
//	metapack doctor [--mpc HOST]
//	metapack rack
//
// The full program (choose, build, install, update, remove packs) is the TUI; these commands are for scripts and CI.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/kit"
	"github.com/biomassa/metaMPC/tools/metapack/internal/mpc"
	"github.com/biomassa/metaMPC/tools/metapack/internal/overrides"
	"github.com/biomassa/metaMPC/tools/metapack/internal/pipeline"
	"github.com/biomassa/metaMPC/tools/metapack/internal/rack"
	"github.com/biomassa/metaMPC/tools/metapack/internal/tui"
	"github.com/biomassa/metaMPC/tools/metapack/internal/vcvplugin"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  metapack [--kit DIR] [--overrides FILE] [--mpc HOST] [-j N]
  metapack build <brand> [--kit DIR] [--mpc HOST] [--overrides FILE] [--out DIR] [-j N]
  metapack doctor [--mpc HOST]
  metapack rack`)
	os.Exit(2)
}

func say(s string) { fmt.Println(s) }

func die(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 || strings.HasPrefix(os.Args[1], "-") {
		fs := flag.NewFlagSet("metapack", flag.ExitOnError)
		var o tui.Options
		fs.StringVar(&o.KitDir, "kit", "", "kit folder (default: the kit that fits metaMPC on the MPC)")
		fs.StringVar(&o.Overrides, "overrides", "", "local overrides file (default: the one in the metaMPC repo)")
		fs.StringVar(&o.MPC, "mpc", "", "MPC address to try first (default: the last one used)")
		fs.IntVar(&o.Jobs, "j", 0, "parallel compile jobs")
		fs.Parse(os.Args[1:])
		if err := tui.Run(o); err != nil {
			die(err)
		}
		return
	}
	switch os.Args[1] {
	case "build":
		cmdBuild(os.Args[2:])
	case "doctor":
		cmdDoctor(os.Args[2:])
	case "rack":
		cmdRack(os.Args[2:])
	default:
		usage()
	}
}

// findKit returns the kit folder: --kit, else the kit of the metaMPC commit on the MPC, else the last one seen.
func findKit(kitDir, host string, cfg *cache.Config) (string, error) {
	if kitDir != "" {
		return filepath.Abs(kitDir)
	}
	base, err := cache.Sub("kits")
	if err != nil {
		return "", err
	}
	commit := ""
	if host != "" {
		b, err := mpc.MPC{Host: host}.KitJSON()
		if err == nil {
			info, perr := kit.Parse(b)
			if perr != nil {
				return "", fmt.Errorf("kit.json on the MPC: %w", perr)
			}
			if info.MetaMPCCommit == "" {
				return "", fmt.Errorf("kit.json on the MPC has no metampc_commit")
			}
			commit = info.MetaMPCCommit
			cfg.MPC, cfg.KitCommit = host, commit
			say(fmt.Sprintf("MPC %s: metaMPC %s (%s), pack ABI %d", host, info.MetaMPCVersion, short(commit), info.PackABI))
		} else {
			say(fmt.Sprintf("MPC %s not reached (%v)", host, err))
		}
	}
	if commit == "" {
		commit = cfg.KitCommit
		if commit == "" {
			return "", fmt.Errorf("no kit: give --kit, or --mpc with metaMPC installed on the MPC")
		}
		say("using the kit of the last MPC seen: metaMPC " + short(commit))
	}
	return kit.FromGitHub(commit, overrides.Token(), base, say)
}

func short(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

func loadOverrides(path string) (overrides.File, error) {
	if path != "" {
		return overrides.Load(path)
	}
	dir, err := cache.Dir()
	if err != nil {
		return overrides.File{}, err
	}
	p, err := overrides.Fetch(dir)
	if err != nil {
		return overrides.File{}, err
	}
	return overrides.Load(p)
}

func cmdBuild(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	kitDir := fs.String("kit", "", "kit folder (default: the kit that fits metaMPC on the MPC)")
	host := fs.String("mpc", "", "MPC address (default: the last one used)")
	ovPath := fs.String("overrides", "", "local overrides file (default: the one in the metaMPC repo)")
	out := fs.String("out", "", "put the pack into this folder (default: metapack's cache)")
	jobs := fs.Int("j", 0, "parallel compile jobs")
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		usage()
	}
	slug := args[0]
	fs.Parse(args[1:])

	cfg, err := cache.LoadConfig()
	if err != nil {
		die(err)
	}
	if *host == "" {
		*host = cfg.MPC
	}
	cdir, err := cache.Sub("catalogue")
	if err != nil {
		die(err)
	}
	cp, err := catalog.Fetch(cdir)
	if err != nil {
		die(err)
	}
	brands, err := catalog.Load(cp)
	if err != nil {
		die(err)
	}
	b, ok := catalog.Find(brands, slug)
	if !ok {
		die(fmt.Errorf("%s is not in the MetaModule catalogue (%s)", slug, catalog.URL))
	}
	ov, err := loadOverrides(*ovPath)
	if err != nil {
		die(err)
	}
	o := ov.For(b.Slug)
	if o.Exclude {
		die(fmt.Errorf("%s cannot be built: %s", b.Slug, o.Notes))
	}
	kd, err := findKit(*kitDir, *host, &cfg)
	if err != nil {
		die(err)
	}
	ki, err := kit.Read(kd)
	if err != nil {
		die(fmt.Errorf("kit %s: %w", kd, err))
	}
	say(fmt.Sprintf("kit %s: pack ABI %d, Zig %s", kd, ki.PackABI, ki.Zig))
	say(fmt.Sprintf("source %s at %s", b.Repo, firstNonEmpty(o.Commit, b.Tag(), "the default branch")))
	env := pipeline.Env{Kit: kd, KitInfo: ki, Overrides: ov, Out: *out, Jobs: *jobs}
	n := 0
	dir, err := pipeline.Build(env, b, func(e pipeline.Event) {
		switch {
		case e.Note != "":
			say("note: built from the default branch, not " + e.Note)
		case e.Patch:
			say("patching the source")
		case e.NoPatch:
			say("note: the patch does not fit this source, built without it")
		case e.Stage == pipeline.StageBuild && e.Message != "":
			say("building " + b.Slug + " (" + e.Message + ")")
		case e.Stage == pipeline.StageBuild && e.Of > 0:
			n++
			if n%50 == 0 {
				say(fmt.Sprintf("  [%d/%d] %s", e.N, e.Of, e.File))
			}
		case e.Message != "":
			say(e.Message)
		}
	})
	if err != nil {
		die(err)
	}
	if err := cfg.Save(); err != nil {
		die(err)
	}
	say("pack: " + dir)
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func cmdDoctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	host := fs.String("mpc", "", "MPC address (default: the last one used)")
	fs.Parse(args)
	cfg, _ := cache.LoadConfig()
	if *host == "" {
		*host = cfg.MPC
	}
	bad := 0
	check := func(name string, err error, ok string) {
		if err != nil {
			bad++
			fmt.Printf("  FAIL  %-8s %v\n", name, err)
		} else {
			fmt.Printf("  ok    %-8s %s\n", name, ok)
		}
	}
	for _, t := range []string{"git", "cmake", "ninja", "ssh", "scp", "tar", "make", "c++"} {
		p, err := exec.LookPath(t)
		check(t, err, p)
	}
	d, err := cache.Dir()
	check("cache", err, d)
	if tok := overrides.Token(); tok == "" {
		check("token", nil, "none (not needed)")
	} else {
		check("token", nil, "found")
	}
	if *host == "" {
		check("mpc", fmt.Errorf("no MPC address (use --mpc)"), "")
	} else if b, err := (mpc.MPC{Host: *host}).KitJSON(); err != nil {
		check("mpc", err, "")
	} else if ki, err := kit.Parse(b); err != nil {
		check("mpc", fmt.Errorf("kit.json on the MPC: %w", err), "")
	} else {
		check("mpc", nil, fmt.Sprintf("%s: metaMPC %s (%s), pack ABI %d", *host, ki.MetaMPCVersion, short(ki.MetaMPCCommit), ki.PackABI))
		zdir, _ := cache.Sub("zig")
		if _, err := os.Stat(filepath.Join(zdir, ki.Zig, "zig")); err != nil {
			fmt.Printf("  note  %-8s Zig %s is not downloaded yet (the first build does it)\n", "zig", ki.Zig)
		} else {
			check("zig", nil, filepath.Join(zdir, ki.Zig, "zig"))
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}

// cmdRack updates the metaMPC profile of VCV Rack (when the MPC answers) and starts Rack with it.
func cmdRack(args []string) {
	if len(args) > 0 {
		usage()
	}
	cfg, err := cache.LoadConfig()
	if err != nil {
		die(err)
	}
	if cfg.RackProfile == "" {
		die(fmt.Errorf("no VCV profile folder: start metapack once and set it"))
	}
	user := firstNonEmpty(cfg.RackUser, rack.DefaultUser())
	app := firstNonEmpty(cfg.RackApp, rack.DefaultApp())
	if user == "" {
		die(fmt.Errorf("VCV Rack's user folder is not found. Type its path."))
	}
	if app == "" {
		die(fmt.Errorf("VCV Rack is not found. Type the path of the Rack app."))
	}
	n := -1
	if cfg.MPC != "" {
		dev := mpc.MPC{Host: cfg.MPC}
		if st, b, err := dev.Probe(); err == nil && st == mpc.Ready {
			info, err := kit.Parse(b)
			packs, perr := dev.Packs()
			if err == nil && perr == nil {
				// VCV Rack slugs from the catalogue (Airwindows: Airwin2Rack); without a catalogue, the MetaModule slugs
				vs := map[string]string{}
				if cdir, err := cache.Sub("catalogue"); err == nil {
					if cp, err := catalog.Fetch(cdir); err == nil {
						brands, _ := catalog.Load(cp)
						builtin, _ := catalog.LoadBuiltin(cp)
						vs = catalog.VCVSlugs(brands, builtin)
					}
				}
				vcv := func(s string) string { return firstNonEmpty(vs[strings.ToLower(s)], s) }
				pm := map[string][]string{}
				for _, p := range packs {
					if p.Err == "" {
						pm[vcv(firstNonEmpty(p.Slug, p.Folder))] = p.Modules
					}
				}
				bm := map[string][]string{}
				for s, b := range info.Builtin {
					bm[vcv(s)] = b.Slugs
				}
				var own []string
				dir, err := vcvplugin.ForMPC(info.MetaMPCCommit, overrides.Token(), say)
				if err != nil {
					say("The metaMPC VCV plugin was not built: " + err.Error())
				}
				if dir != "" { // after a failed build: the last plugin that was built
					own = append(own, dir)
				}
				r, err := rack.Sync(cfg.RackProfile, user, rack.Wants(pm, bm), own)
				if err != nil {
					die(fmt.Errorf("The VCV profile was not updated: %w", err))
				}
				n = r.Brands
			}
		}
	}
	if n < 0 { // the MPC did not answer: the profile stays as it is
		n = rack.Count(cfg.RackProfile)
	}
	say(fmt.Sprintf("VCV profile: %s (%d brands)", cfg.RackProfile, n))
	if err := rack.Start(app, cfg.RackProfile); err != nil {
		die(fmt.Errorf("VCV Rack did not start: %w", err))
	}
}
