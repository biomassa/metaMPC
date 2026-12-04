package tui

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/mpc"
	"github.com/biomassa/metaMPC/tools/metapack/internal/pipeline"
	"github.com/biomassa/metaMPC/tools/metapack/internal/proc"
)

type tickMsg time.Time

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }

// Update handles a message, then keeps the list's scroll position so that the cursor is visible.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	mm, cmd := m.update(msg)
	if x, ok := mm.(Model); ok {
		x.keepTop()
		return x, cmd
	}
	return mm, cmd
}

// keepTop moves the list's window only when the cursor leaves it (and not past the end of the list).
func (m *Model) keepTop() {
	h := m.listHeight()
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	if m.top > len(m.rows)-h {
		m.top = len(m.rows) - h
	}
	if m.top < 0 {
		m.top = 0
	}
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		if m.status != "" && time.Since(m.statAt) > 5*time.Second {
			m.status = ""
		}
		return m, tick()
	case startDoneMsg:
		if msg.fatal != "" {
			m.fatal = msg.fatal
			return m, nil
		}
		m.cfg, m.brands, m.ov, m.notices = msg.cfg, msg.brands, msg.ov, msg.notices
		m.builtin = msg.builtin
		m.rackWant = m.cfg.RackProfile == "" && !m.cfg.RackAsked
		host := m.opt.MPC
		if host == "" {
			host = m.cfg.MPC
		}
		if host == "" {
			host = localName
		}
		m.startAt = fmt.Sprintf("Looking for the MPC at %s ...", host)
		return m, tea.Batch(connectCmd(host, true, nil), tick(), rackIndexCmd(m.rackUser()))
	case rackIndexMsg:
		if msg != nil {
			m.rackIdx = msg
		}
		return m, nil
	case rackSyncMsg:
		return m.onRackSync(msg)
	case rackStartMsg:
		m.setStatus("VCV Rack did not start: " + msg.err.Error())
		return m, nil
	case connectMsg:
		return m.onConnect(msg)
	case kitMsg:
		return m.onKit(msg)
	case jobMsg:
		j := m.jobs[msg.i]
		if msg.state != "" {
			j.state = msg.state
		}
		j.n, j.of, j.file = msg.n, msg.of, msg.file
		if msg.note != "" {
			j.note = msg.note
		}
		return m, waitCmd(m.jobCh)
	case jobDoneMsg:
		return m.onJobDone(msg)
	case applyDoneMsg:
		m.working = false
		m.stopAsk = false
		if m.cancel != nil {
			m.cancel()
			m.cancel = nil
		}
		if msg.packs != nil {
			m.setInstalled(msg.packs)
		}
		if m.quitAfter {
			return m, tea.Quit
		}
		if m.stopped {
			// unfinished brands stay marked
			n := 0
			for _, j := range m.jobs {
				if !j.done {
					j.state = "stopped"
					m.marks[j.slug] = j.act
					n++
				}
			}
			m.setStatus(fmt.Sprintf("Stopped. %d brand(s) are still marked.", n))
		}
		m.rebuildRows()
		mm, cmd := m.afterApply()
		m2 := mm.(Model)
		return m2, tea.Batch(cmd, m2.rackSyncCmd(false))
	case restartDoneMsg:
		m.restarting = false
		m.screen = scMain
		if msg.err != nil {
			m.setStatus("The MPC app did not start again in 60 s. Check the MPC.")
		} else {
			m.setStatus("The MPC app runs again.")
		}
		return m, nil
	case cleanSizesMsg:
		m.clean = msg
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			if m.working && !m.quitAfter && m.cancel != nil {
				// stop the running job cleanly, then quit (a second ctrl+c quits at once)
				m.quitAfter = true
				m.stopped = true
				m.stopAfter.Store(true)
				m.cancel()
				return m, nil
			}
			return m, tea.Quit
		}
		if m.fatal != "" {
			return m, tea.Quit
		}
		m.notices = nil
		return m.onKey(msg)
	}
	var cmd tea.Cmd
	if m.screen == scAddress {
		m.addr, cmd = m.addr.Update(msg)
	} else if m.screen == scRack {
		m.rackField, cmd = m.rackField.Update(msg)
	} else if m.filterOn {
		m.filter, cmd = m.filter.Update(msg)
	}
	return m, cmd
}

func (m *Model) setInstalled(packs []mpc.Pack) {
	m.installed = map[string]mpc.Pack{}
	for _, p := range packs {
		m.installed[strings.ToLower(p.Folder)] = p
	}
}

func (m Model) onConnect(c connectMsg) (tea.Model, tea.Cmd) {
	if c.state == mpc.NoAnswer {
		if c.initial {
			tried := strings.Join(c.tried, " ")
			if !strings.Contains(tried, localName) {
				m.startAt = fmt.Sprintf("Looking for the MPC at %s ...", localName)
				return m, connectCmd(localName, true, c.tried)
			}
			m.screen = scAddress
			m.addr.SetValue(m.cfg.MPC)
			m.addr.Focus()
			return m, m.kitCmd()
		}
		if m.screen == scAddress {
			m.addrErr = fmt.Sprintf("The MPC does not answer at %s.", c.host)
			return m, nil
		}
		m.setStatus(fmt.Sprintf("The MPC does not answer at %s.", c.host))
		return m, nil
	}
	if m.screen == scAddress || m.screen == scStart {
		m.screen = scMain
	}
	switch c.state {
	case mpc.NoMetaMPC:
		m.notices = append(m.notices, "metaMPC is not installed on the MPC.")
		m.rebuildRows()
		return m, m.kitCmd()
	case mpc.TooOld:
		m.notices = append(m.notices, "The metaMPC on the MPC is too old for packs. Install metaMPC {min version} or later.")
		m.rebuildRows()
		return m, m.kitCmd()
	}
	if c.err != nil {
		m.notices = append(m.notices, c.err.Error())
		m.rebuildRows()
		return m, m.kitCmd()
	}
	m.connected, m.host, m.mpcInfo = true, c.host, c.info
	m.setInstalled(c.packs)
	m.cfg.MPC, m.cfg.KitCommit, m.cfg.KitVersion = c.host, c.info.MetaMPCCommit, c.info.MetaMPCVersion
	m.cfg.Save()
	if !c.initial {
		m.setStatus(fmt.Sprintf("Connected to the MPC at %s.", c.host))
	}
	m.rebuildRows()
	// packs that do not fit: popup
	m.abiList = nil
	for _, p := range c.packs {
		if p.Err == "" && !m.fits(p) {
			m.abiList = append(m.abiList, fmt.Sprintf("  %s  (pack ABI %d, metaMPC needs %d)", p.Folder, p.PackABI, c.info.PackABI))
		}
	}
	if len(m.abiList) > 0 {
		m.screen = scABI
	}
	return m, tea.Batch(m.kitCmd(), m.rackSyncCmd(false))
}

func (m Model) onKit(k kitMsg) (tea.Model, tea.Cmd) {
	if k.err != nil {
		m.notices = append(m.notices, k.err.Error())
		m.maybeAskRack()
		return m, nil
	}
	if k.dir == "" {
		m.maybeAskRack()
		return m, nil
	}
	m.kitDir, m.kitInfo, m.haveKit = k.dir, k.info, true
	// brands built offline: install them now that the MPC is connected
	if m.connected && len(m.cfg.Pending) > 0 && !m.working && m.screen == scMain {
		for s := range m.cfg.Pending {
			if m.brand(s) != nil {
				m.marks[s] = actInstall
			}
		}
		return m.startApply()
	}
	m.maybeAskRack()
	return m, nil
}

// ---------------------------------------------------------------- keys

func (m Model) onKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	switch m.screen {
	case scStart:
		if key == "q" {
			return m, tea.Quit
		}
		return m, nil
	case scAddress:
		switch key {
		case "enter":
			h := strings.TrimSpace(m.addr.Value())
			if h == "" {
				return m, nil
			}
			m.addrErr = ""
			return m, connectCmd(h, false, nil)
		case "esc":
			m.screen = scMain
			m.addr.Blur()
			m.rebuildRows()
			m.maybeAskRack()
			return m, nil
		}
		var cmd tea.Cmd
		m.addr, cmd = m.addr.Update(k)
		return m, cmd
	case scABI:
		switch key {
		case "enter":
			for _, r := range m.rows {
				if r.inst != nil && r.brand != nil && r.inst.Err == "" && !m.fits(*r.inst) && !m.ov.For(r.slug).Exclude {
					m.marks[r.slug] = actUpdate
				}
			}
			m.screen = scMain
			return m.startApply()
		case "esc":
			m.screen = scMain
		}
		return m, nil
	case scConfirm:
		switch key {
		case "enter":
			return m.startApply()
		case "esc":
			m.screen = scMain
		}
		return m, nil
	case scProgress:
		if len(m.errQueue) > 0 {
			if key == "enter" {
				m.errQueue = m.errQueue[1:]
				if !m.working {
					return m.afterApply()
				}
			}
			return m, nil
		}
		if !m.working || m.stopped {
			return m, nil
		}
		if m.stopAsk {
			switch key {
			case "f":
				m.stopAsk = false
				m.stopped = true
				m.stopAfter.Store(true)
			case "s":
				m.stopAsk = false
				m.stopped = true
				m.stopAfter.Store(true)
				m.cancel()
			case "esc":
				m.stopAsk = false
			}
			return m, nil
		}
		if key == "esc" && m.runningJob() >= 0 {
			m.stopAsk = true
		}
		return m, nil
	case scRack:
		return m.rackKey(k)
	case scRestart:
		if m.restarting {
			return m, nil
		}
		switch key {
		case "enter":
			m.restarting = true
			h := m.host
			return m, func() tea.Msg { return restartDoneMsg{err: mpc.MPC{Host: h}.Restart()} }
		case "esc":
			m.screen = scMain
			if !m.restartKey {
				m.setStatus("Restart the MPC app to use the new packs.")
			}
		}
		return m, nil
	case scClean:
		return m.cleanKey(key)
	case scHelp:
		if key == "esc" || key == "?" || key == "q" {
			m.screen = scMain
		}
		return m, nil
	case scQuit:
		switch key {
		case "enter":
			return m, tea.Quit
		case "esc":
			m.screen = scMain
		}
		return m, nil
	}
	return m.mainKey(k)
}

func (m Model) mainKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if m.filterOn {
		switch key {
		case "enter":
			m.filterOn = false
			m.filter.Blur()
			return m, nil
		case "esc":
			m.filterOn = false
			m.filter.Blur()
			m.filter.SetValue("")
			m.rebuildRows()
			return m, nil
		}
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(k)
		m.rebuildRows()
		return m, cmd
	}
	page := m.listHeight()
	switch key {
	case "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case "pgup":
		m.cursor = max(0, m.cursor-page)
	case "pgdown":
		m.cursor = max(0, min(len(m.rows)-1, m.cursor+page))
	case "home":
		m.cursor = 0
	case "end":
		m.cursor = max(0, len(m.rows)-1)
	case " ":
		if m.cursor < len(m.rows) {
			r := m.rows[m.cursor]
			if r.builtin {
				m.setStatus(fmt.Sprintf("%s is built into metaMPC.", r.slug))
				break
			}
			if m.excluded(r) {
				m.setStatus(fmt.Sprintf("%s cannot be built: %s.", r.slug, m.ov.For(r.slug).Notes))
				break
			}
			if r.inst != nil && !m.connected {
				break
			}
			if a := m.cycle(r); a == actNone {
				delete(m.marks, r.slug)
			} else {
				m.marks[r.slug] = a
			}
		}
	case "u":
		n := 0
		for _, r := range m.rows {
			if st, _ := m.rowState(r); strings.HasPrefix(st, "update") {
				m.marks[r.slug] = actUpdate
				n++
			}
		}
		if n == 0 {
			m.setStatus("All installed packs are up to date.")
		} else {
			m.setStatus(fmt.Sprintf("%d update(s) marked.", n))
		}
	case "/":
		m.filterOn = true
		m.filter.Focus()
		return m, nil
	case "esc":
		if m.filter.Value() != "" {
			m.filter.SetValue("")
			m.rebuildRows()
		}
	case "h":
		if m.cursor < len(m.rows) {
			s := m.rows[m.cursor].slug
			if m.hidden(s) {
				var keep []string
				for _, h := range m.cfg.Hidden {
					if !strings.EqualFold(h, s) {
						keep = append(keep, h)
					}
				}
				m.cfg.Hidden = keep
				m.setStatus(fmt.Sprintf("%s is not hidden now.", s))
			} else {
				m.cfg.Hidden = append(m.cfg.Hidden, s)
				m.setStatus(fmt.Sprintf("%s is hidden. Press H to show hidden brands.", s))
			}
			m.cfg.Save()
			m.rebuildRows()
		}
	case "H":
		m.showHid = !m.showHid
		m.rebuildRows()
	case "c":
		m.screen = scClean
		m.cleanCur = 0
		m.cleanSel = map[int]bool{}
		m.clean = nil
		return m, cleanSizesCmd()
	case "r":
		h := m.host
		if h == "" {
			h = m.cfg.MPC
		}
		if h == "" {
			h = localName
		}
		return m, connectCmd(h, false, nil)
	case "R":
		if !m.connected {
			m.setStatus("The MPC is not connected.")
			break
		}
		m.screen = scRestart
		m.restartKey = true
	case "?":
		m.screen = scHelp
	case "v":
		return m.startRack()
	case "enter":
		if len(m.markedSlugs()) == 0 {
			m.setStatus("Nothing is marked. Press space to mark a brand.")
			break
		}
		m.screen = scConfirm
	case "q":
		if n := len(m.markedSlugs()); n > 0 {
			m.screen = scQuit
		} else {
			return m, tea.Quit
		}
	}
	return m, nil
}

// ---------------------------------------------------------------- apply

type job struct {
	slug    string
	act     action
	state   string
	n, of   int
	file    string
	note    string
	from    string
	to      string
	removed bool
	done    bool
}

type jobMsg struct {
	i     int
	state string
	n, of int
	file  string
	note  string
}
type jobDoneMsg struct {
	i       int
	ok      bool
	onMPC   bool
	offline bool
	version string
	err     *buildErr
	text    string
	stopped bool
}
type applyDoneMsg struct {
	packs []mpc.Pack
}
type restartDoneMsg struct{ err error }

func waitCmd(ch chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-ch } }

func (m Model) startApply() (tea.Model, tea.Cmd) {
	if !m.haveKit {
		m.screen = scMain
		m.setStatus("no kit: connect to the MPC once")
		return m, nil
	}
	m.jobs = nil
	m.errQueue = nil
	m.changedMPC = false
	slugs := m.markedSlugs()
	// removals first
	for _, pass := range []bool{true, false} {
		for _, s := range slugs {
			a := m.marks[s]
			if (a == actRemove) != pass {
				continue
			}
			j := &job{slug: s, act: a, state: "waiting"}
			m.jobs = append(m.jobs, j)
		}
	}
	m.marks = map[string]action{}
	m.screen = scProgress
	m.working = true
	m.stopped, m.stopAsk, m.quitAfter = false, false, false
	m.jobCh = make(chan tea.Msg, 64)
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.stopAfter = &atomic.Bool{}
	env := pipeline.Env{Kit: m.kitDir, KitInfo: m.kitInfo, Overrides: m.ov, Jobs: m.opt.Jobs, Ctx: ctx}
	conn, host := m.connected, m.host
	jobs := make([]job, len(m.jobs))
	brands := make([]*catalog.Brand, len(m.jobs))
	for i, j := range m.jobs {
		jobs[i] = *j
		if b := m.brand(j.slug); b != nil {
			bb := *b
			brands[i] = &bb
		}
	}
	go worker(m.jobCh, env, conn, host, jobs, brands, m.stopAfter)
	return m, waitCmd(m.jobCh)
}

// runningJob is the index of the job in progress, or -1.
func (m *Model) runningJob() int {
	for i, j := range m.jobs {
		if !j.done && j.state != "waiting" {
			return i
		}
	}
	return -1
}

// worker runs the jobs one by one. stop: no new job starts; env.Ctx cancelled: the running build or copy stops
// (a removal finishes first).
func worker(ch chan tea.Msg, env pipeline.Env, conn bool, host string, jobs []job, brands []*catalog.Brand, stop *atomic.Bool) {
	dev := mpc.MPC{Host: host}
	stoppedMsg := func(i int) jobDoneMsg { return jobDoneMsg{i: i, stopped: true, text: "stopped"} }
	for i, j := range jobs {
		if stop.Load() {
			break
		}
		send := func(s string) { ch <- jobMsg{i: i, state: s} }
		if j.act == actRemove {
			send("removing from the MPC")
			if err := dev.Remove(j.slug); err != nil {
				ch <- jobDoneMsg{i: i, err: &buildErr{kind: "remove", slug: j.slug, lines: []string{err.Error()}}, text: "failed"}
			} else {
				ch <- jobDoneMsg{i: i, ok: true, onMPC: true, text: "removed"}
			}
			continue
		}
		b := brands[i]
		if b == nil {
			ch <- jobDoneMsg{i: i, err: &buildErr{kind: "build", slug: j.slug, lines: []string{j.slug + " is not in the catalogue."}}, text: "failed"}
			continue
		}
		dir := env.Cached(*b)
		if dir == "" {
			var err error
			dir, err = pipeline.Build(env, *b, func(e pipeline.Event) {
				switch {
				case e.Note != "":
					ch <- jobMsg{i: i, note: fmt.Sprintf("note: tag %s not found, built from the default branch", e.Note)}
				case e.Patch:
					ch <- jobMsg{i: i, state: "patching the source"}
				case e.NoPatch:
					ch <- jobMsg{i: i, note: "note: the patch does not fit this source, built without it"}
				case e.Stage == pipeline.StageZig && e.Message == "":
					ch <- jobMsg{i: i, state: fmt.Sprintf("getting Zig %s (about 54 MB)", e.ZigVer)}
				case e.Stage == pipeline.StageSource && e.Message == "":
					ch <- jobMsg{i: i, state: "getting the source"}
				case e.Stage == pipeline.StageBuild && e.Of > 0:
					ch <- jobMsg{i: i, state: "building", n: e.N, of: e.Of, file: e.File}
				case e.Stage == pipeline.StageBuild && e.Message != "":
					ch <- jobMsg{i: i, state: "building"}
				}
			})
			if err != nil && proc.Stopped(env.Ctx) {
				ch <- stoppedMsg(i)
				break
			}
			if err != nil {
				log := pipeline.LogPath(b.Slug)
				be := &buildErr{kind: "build", slug: b.Slug, log: log, lines: pipeline.ErrorLines(log)}
				if _, e := os.Stat(log); e != nil || !strings.Contains(err.Error(), "log:") {
					be.log = ""
					be.lines = []string{err.Error()}
				}
				ch <- jobDoneMsg{i: i, err: be, text: "failed"}
				continue
			}
		}
		if !conn {
			ch <- jobDoneMsg{i: i, ok: true, offline: true, version: b.Ver(), text: "built, not installed"}
			continue
		}
		if stop.Load() && proc.Stopped(env.Ctx) {
			ch <- stoppedMsg(i)
			break
		}
		send("copying to the MPC")
		if err := dev.InstallCtx(env.Ctx, dir, b.Slug); err != nil {
			if proc.Stopped(env.Ctx) {
				ch <- stoppedMsg(i)
				break
			}
			ch <- jobDoneMsg{i: i, err: &buildErr{kind: "install", slug: b.Slug, lines: []string{err.Error()}}, text: "failed"}
			continue
		}
		pipeline.Clean(b.Slug)
		ch <- jobDoneMsg{i: i, ok: true, onMPC: true, text: "installed"}
	}
	var packs []mpc.Pack
	if conn {
		packs, _ = dev.Packs()
	}
	ch <- applyDoneMsg{packs: packs}
}

func (m Model) onJobDone(d jobDoneMsg) (tea.Model, tea.Cmd) {
	j := m.jobs[d.i]
	j.state = d.text
	j.of = 0
	j.file = ""
	if d.stopped {
		return m, waitCmd(m.jobCh) // stays marked (applyDoneMsg)
	}
	j.done = true
	if d.err != nil {
		switch d.err.kind {
		case "build":
			m.failed[j.slug] = "build failed"
		case "install":
			m.failed[j.slug] = "install failed"
		}
		m.errQueue = append(m.errQueue, *d.err)
	} else {
		delete(m.failed, j.slug)
	}
	if d.ok && d.onMPC {
		m.changedMPC = true
		if m.cfg.Pending != nil {
			delete(m.cfg.Pending, j.slug)
		}
	}
	if d.ok && d.offline {
		if m.cfg.Pending == nil {
			m.cfg.Pending = map[string]string{}
		}
		m.cfg.Pending[j.slug] = d.version
	}
	m.cfg.Save()
	return m, waitCmd(m.jobCh)
}

func (m Model) afterApply() (tea.Model, tea.Cmd) {
	if m.working || len(m.errQueue) > 0 {
		return m, nil
	}
	if m.changedMPC && m.connected {
		m.screen = scRestart
		m.restartKey = false
		return m, nil
	}
	m.screen = scMain
	m.maybeAskRack()
	return m, nil
}

// ---------------------------------------------------------------- clean

type cleanPart struct {
	label string
	dir   string
	note  string
	size  int64
}
type cleanSizesMsg []cleanPart

func dirSize(p string) int64 {
	var n int64
	filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

func cleanSizesCmd() tea.Cmd {
	return func() tea.Msg {
		d, _ := cache.Dir()
		parts := []cleanPart{
			{label: "Sources", dir: "sources"},
			{label: "Build folders", dir: "builds"},
			{label: "Built packs", dir: "packs", note: "(installs from these need no new build)"},
			{label: "Zig", dir: "zig", note: "(metapack gets it again for the next build)"},
			{label: "Logs", dir: "logs"},
		}
		for i := range parts {
			parts[i].size = dirSize(filepath.Join(d, parts[i].dir))
		}
		return cleanSizesMsg(parts)
	}
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (m Model) cleanKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up":
		if m.cleanCur > 0 {
			m.cleanCur--
		}
	case "down":
		if m.cleanCur < len(m.clean)-1 {
			m.cleanCur++
		}
	case " ":
		m.cleanSel[m.cleanCur] = !m.cleanSel[m.cleanCur]
	case "esc":
		m.screen = scMain
	case "enter":
		d, _ := cache.Dir()
		var total int64
		for i, p := range m.clean {
			if !m.cleanSel[i] {
				continue
			}
			total += p.size
			os.RemoveAll(filepath.Join(d, p.dir))
			if p.dir == "packs" {
				m.cfg.Pending = nil
				m.cfg.Save()
			}
		}
		m.screen = scMain
		m.rebuildRows()
		m.setStatus(fmt.Sprintf("%s deleted.", human(total)))
	}
	return m, nil
}
