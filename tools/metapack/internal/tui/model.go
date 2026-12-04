// Package tui is metapack's full-screen program: choose, build, install, update and remove brand packs on the MPC.
// All texts are in TEXTS.md (approved by the user); change them there first.
package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/kit"
	"github.com/biomassa/metaMPC/tools/metapack/internal/mpc"
	"github.com/biomassa/metaMPC/tools/metapack/internal/overrides"
	"github.com/biomassa/metaMPC/tools/metapack/internal/pipeline"
	"github.com/biomassa/metaMPC/tools/metapack/internal/rack"
)

// Options come from the command line.
type Options struct {
	KitDir    string // use this kit, not the one of the metaMPC on the MPC
	Overrides string // local overrides file
	MPC       string // MPC address to try first
	Jobs      int
}

const localName = "mpc-one.local"

type screen int

const (
	scStart screen = iota
	scMain
	scAddress
	scABI
	scConfirm
	scProgress
	scRestart
	scClean
	scHelp
	scQuit
	scRack // a folder question for the VCV Rack profile
)

// what the VCV Rack folder question asks for
type rackAsk int

const (
	askProfile rackAsk = iota
	askUser
	askApp
)

type action int

const (
	actNone action = iota
	actInstall
	actUpdate
	actRemove
)

// row is one line of the list: a catalogue brand, or an installed pack that the catalogue does not list.
type row struct {
	slug    string
	brand   *catalog.Brand
	inst    *mpc.Pack
	builtin bool // built into metaMPC (catalogue "builtin" section): shown grey, cannot be marked
}

// Model is the whole program state.
type Model struct {
	opt Options
	cfg cache.Config

	brands  []catalog.Brand
	builtin []catalog.Brand // the catalogue's built-in brands
	ov      overrides.File

	// MPC
	connected bool
	host      string
	mpcInfo   kit.Info // kit.json on the MPC
	installed map[string]mpc.Pack

	// kit used for builds
	kitDir  string
	kitInfo kit.Info
	haveKit bool

	rows     []row
	marks    map[string]action
	failed   map[string]string // slug -> row state: "build failed" or "install failed"
	cursor   int
	top      int
	filter   textinput.Model
	filterOn bool
	showHid  bool

	screen  screen
	notices []string // start-up messages, shown until a key is pressed
	status  string
	statAt  time.Time
	startAt string // "Looking for the MPC at ..." etc.

	addr    textinput.Model
	addrErr string

	abiList []string

	// apply
	jobs       []*job
	jobCh      chan tea.Msg
	errQueue   []buildErr
	changedMPC bool
	working    bool

	cancel    context.CancelFunc // stops the running job now
	stopAfter *atomic.Bool       // stop after the running job
	stopAsk   bool               // the stop popup is open
	stopped   bool               // the apply was stopped
	quitAfter bool               // ctrl+c: quit when the worker has stopped

	// VCV Rack profile
	rackIdx    map[string]rack.Plugin // brands in VCV Rack's own user folder; nil: not read
	rackField  textinput.Model
	rackAsk    rackAsk
	rackLaunch bool // start Rack when the questions are answered
	rackWant   bool // ask the profile question when the main screen shows

	restartMsg string
	restartKey bool // the restart popup was opened with R (not after an install)
	restarting bool

	clean    []cleanPart
	cleanCur int
	cleanSel map[int]bool
	width    int
	height   int
	fatal    string
	quitting bool
}

type buildErr struct {
	kind  string // "build", "install" or "remove"
	slug  string
	lines []string
	log   string
}

// New makes the model.
func New(o Options) Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 60
	ai := textinput.New()
	ai.Prompt = ""
	ai.CharLimit = 60
	ri := textinput.New()
	ri.Prompt = ""
	ri.CharLimit = 200
	return Model{opt: o, filter: ti, addr: ai, rackField: ri, marks: map[string]action{}, failed: map[string]string{},
		installed: map[string]mpc.Pack{}, screen: scStart, startAt: "", width: 100, height: 30}
}

// Run starts the program.
func Run(o Options) error {
	p := tea.NewProgram(New(o), tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// ---------------------------------------------------------------- start

type startStepMsg string
type startDoneMsg struct {
	cfg     cache.Config
	brands  []catalog.Brand
	builtin []catalog.Brand
	ov      overrides.File
	notices []string
	fatal   string
}
type connectMsg struct {
	host    string
	state   mpc.State
	info    kit.Info
	packs   []mpc.Pack
	err     error
	initial bool // part of the start: on failure, try the next address / ask
	tried   []string
}
type kitMsg struct {
	dir  string
	info kit.Info
	err  error
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.loadCmd())
}

func ago(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "?"
	}
	return st.ModTime().Format("2006-01-02")
}

func (m Model) loadCmd() tea.Cmd {
	o := m.opt
	return func() tea.Msg {
		var d startDoneMsg
		cfg, err := cache.LoadConfig()
		if err != nil {
			d.fatal = err.Error()
			return d
		}
		d.cfg = cfg
		cdir, err := cache.Sub("catalogue")
		if err != nil {
			d.fatal = err.Error()
			return d
		}
		cp, fresh, err := catalog.FetchFresh(cdir)
		if err != nil {
			d.fatal = "The catalogue cannot be downloaded, and there is no earlier copy. Check the internet connection."
			return d
		}
		if !fresh {
			d.notices = append(d.notices, fmt.Sprintf("The catalogue cannot be downloaded. metapack uses the copy from %s.", ago(cp)))
		}
		d.brands, err = catalog.Load(cp)
		if err != nil {
			d.fatal = err.Error()
			return d
		}
		d.builtin, _ = catalog.LoadBuiltin(cp)
		if overrides.Token() == "" {
			d.notices = append(d.notices, `No GitHub token. Set GITHUB_TOKEN, or run "gh auth login".`)
		}
		if o.Overrides != "" {
			d.ov, err = overrides.Load(o.Overrides)
			if err != nil {
				d.fatal = err.Error()
				return d
			}
		} else {
			dir, _ := cache.Dir()
			p, fresh, err := overrides.FetchFresh(dir)
			if err != nil {
				d.notices = append(d.notices, "The overrides file cannot be downloaded. "+err.Error())
			} else {
				if !fresh {
					d.notices = append(d.notices, fmt.Sprintf("The overrides file cannot be downloaded. metapack uses the copy from %s.", ago(p)))
				}
				d.ov, _ = overrides.Load(p)
			}
		}
		return d
	}
}

func connectCmd(host string, initial bool, tried []string) tea.Cmd {
	return func() tea.Msg {
		c := connectMsg{host: host, initial: initial, tried: append(append([]string{}, tried...), host)}
		m := mpc.MPC{Host: host}
		st, b, err := m.Probe()
		c.state, c.err = st, err
		if st == mpc.NoAnswer {
			return c
		}
		if st == mpc.Ready {
			c.info, c.err = kit.Parse(b)
		}
		c.packs, err = m.Packs()
		if c.err == nil {
			c.err = err
		}
		return c
	}
}

func (m *Model) kitCmd() tea.Cmd {
	o := m.opt
	commit := m.cfg.KitCommit
	return func() tea.Msg {
		var dir string
		var err error
		if o.KitDir != "" {
			dir, err = filepath.Abs(o.KitDir)
		} else if commit != "" {
			base, e := cache.Sub("kits")
			if e != nil {
				return kitMsg{err: e}
			}
			dir, err = kit.FromGitHub(commit, overrides.Token(), base, nil)
		} else {
			return kitMsg{}
		}
		if err != nil {
			return kitMsg{err: err}
		}
		info, err := kit.Read(dir)
		return kitMsg{dir: dir, info: info, err: err}
	}
}

// ---------------------------------------------------------------- rows

func (m *Model) hidden(slug string) bool {
	for _, h := range m.cfg.Hidden {
		if strings.EqualFold(h, slug) {
			return true
		}
	}
	return false
}

func (m *Model) rebuildRows() {
	cur := ""
	if m.cursor < len(m.rows) {
		cur = m.rows[m.cursor].slug
	}
	var rows []row
	seen := map[string]bool{}
	for i := range m.brands {
		b := &m.brands[i]
		r := row{slug: b.Slug, brand: b}
		if p, ok := m.installed[strings.ToLower(b.Slug)]; ok {
			pp := p
			r.inst = &pp
		}
		seen[strings.ToLower(b.Slug)] = true
		rows = append(rows, r)
	}
	for i := range m.builtin {
		b := &m.builtin[i]
		if !seen[strings.ToLower(b.Slug)] {
			seen[strings.ToLower(b.Slug)] = true
			rows = append(rows, row{slug: b.Slug, brand: b, builtin: true})
		}
	}
	for k, p := range m.installed {
		if !seen[k] {
			pp := p
			rows = append(rows, row{slug: p.Folder, inst: &pp})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].slug) < strings.ToLower(rows[j].slug) })
	f := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	m.rows = m.rows[:0]
	for _, r := range rows {
		if m.hidden(r.slug) && !m.showHid {
			continue
		}
		if f != "" {
			name := ""
			if r.brand != nil {
				name = r.brand.Name
			}
			if !strings.Contains(strings.ToLower(r.slug), f) && !strings.Contains(strings.ToLower(name), f) {
				continue
			}
		}
		m.rows = append(m.rows, r)
	}
	m.cursor = 0
	for i, r := range m.rows {
		if r.slug == cur {
			m.cursor = i
		}
	}
}

// state of a row, without marks: text and style name
func (m *Model) rowState(r row) (string, string) {
	if r.builtin {
		return "built in", "blue"
	}
	if r.inst != nil {
		switch {
		case r.inst.Err != "":
			return "damaged", "red"
		case m.connected && !m.fits(*r.inst):
			return "does not fit", "red"
		case r.brand == nil:
			return "not in catalogue", ""
		case pipeline.Newer(r.brand.Ver(), r.inst.Version):
			return fmt.Sprintf("update %s → %s", r.inst.Version, r.brand.Ver()), "yellow"
		}
		if m.rackIdx != nil {
			p, ok := m.rackIdx[strings.ToLower(m.vcvSlug(packSlug(*r.inst)))]
			switch {
			case !ok:
				return "installed, not in VCV", "vcv"
			case p.Version != r.inst.Version:
				return "installed, VCV " + p.Version, "vcv"
			}
		}
		return "installed", "green"
	}
	if r.brand != nil {
		if _, ok := m.cfg.Pending[r.slug]; ok {
			return "built, not installed", "yellow"
		}
	}
	if f := m.failed[r.slug]; f != "" {
		return f, "red"
	}
	if r.brand != nil && m.ov.For(r.slug).Exclude {
		return "cannot build", "grey"
	}
	if m.hidden(r.slug) {
		return "hidden", "grey"
	}
	return "", ""
}

func (m *Model) fits(p mpc.Pack) bool {
	return p.PackABI == m.mpcInfo.PackABI && p.MetaModuleCommit == m.mpcInfo.MetaModuleCommit
}

func (m *Model) excluded(r row) bool {
	return !r.builtin && r.inst == nil && r.brand != nil && m.ov.For(r.slug).Exclude
}

// next mark for space
func (m *Model) cycle(r row) action {
	cur := m.marks[r.slug]
	if r.inst == nil {
		if cur == actNone {
			return actInstall
		}
		return actNone
	}
	st, _ := m.rowState(r)
	canUpdate := r.brand != nil && !m.ov.For(r.slug).Exclude &&
		(strings.HasPrefix(st, "update") || st == "does not fit" || st == "damaged")
	switch cur {
	case actNone:
		if canUpdate {
			return actUpdate
		}
		return actRemove
	case actUpdate:
		return actRemove
	}
	return actNone
}

func (m *Model) setStatus(s string) {
	m.status = s
	m.statAt = time.Now()
}

func (m *Model) brand(slug string) *catalog.Brand {
	for i := range m.brands {
		if strings.EqualFold(m.brands[i].Slug, slug) {
			return &m.brands[i]
		}
	}
	return nil
}

func (m *Model) markedSlugs() []string {
	var s []string
	for k, a := range m.marks {
		if a != actNone {
			s = append(s, k)
		}
	}
	sort.Slice(s, func(i, j int) bool { return strings.ToLower(s[i]) < strings.ToLower(s[j]) })
	return s
}

// newerBuiltin lists the built-in brands that the MetaModule catalogue has newer than the metaMPC on the MPC: a newer
// version, or more modules. Empty when metaMPC's kit.json has no built-in brand list (older metaMPC).
func (m *Model) newerBuiltin() []string {
	if !m.connected || m.mpcInfo.Builtin == nil {
		return nil
	}
	var out []string
	for _, b := range m.builtin {
		ours, ok := m.mpcInfo.Builtin[b.Slug]
		newer := !ok ||
			(ours.Version != "" && pipeline.Newer(b.Ver(), ours.Version)) ||
			b.NumModules > ours.Modules
		if newer {
			out = append(out, strings.TrimSpace(b.Slug+" "+b.Ver()))
		}
	}
	return out
}
