package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
	"github.com/biomassa/metaMPC/tools/metapack/internal/rack"
)

// "Dark synth" theme: deep violet header bar, magenta accent and cursor, cyan borders and progress bar; states green
// (installed), amber (update and other notes), red (errors), blue (built in), dim grey (cannot build, hidden).
var (
	cViolet  = lipgloss.Color("#3a1d6e")
	cMagenta = lipgloss.Color("#ff3fd0")
	cCyan    = lipgloss.Color("#29d8f0")
	cGreen   = lipgloss.Color("#58e07a")
	cAmber   = lipgloss.Color("#ffb547")
	cRed     = lipgloss.Color("#ff5a5f")
	cBlue    = lipgloss.Color("#5c9dff")
	cGrey    = lipgloss.Color("#6c6a80")
	cWhite   = lipgloss.Color("#f2e9ff")
	cBlack   = lipgloss.Color("#12081f")

	stGreen  = lipgloss.NewStyle().Foreground(cGreen)
	stYellow = lipgloss.NewStyle().Foreground(cAmber)
	stRed    = lipgloss.NewStyle().Foreground(cRed)
	stBlue   = lipgloss.NewStyle().Foreground(cBlue)
	stGrey   = lipgloss.NewStyle().Foreground(cGrey)
	stCyan   = lipgloss.NewStyle().Foreground(cCyan)
	stAccent = lipgloss.NewStyle().Foreground(cMagenta).Bold(true)
	stBold   = lipgloss.NewStyle().Bold(true)
	stCursor = lipgloss.NewStyle().Background(cMagenta).Foreground(cBlack).Bold(true)
	stHead   = lipgloss.NewStyle().Background(cViolet).Foreground(cWhite).Bold(true)
	stBox    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cCyan).Padding(0, 1)
)

func style(name string) lipgloss.Style {
	switch name {
	case "green":
		return stGreen
	case "yellow":
		return stYellow
	case "red":
		return stRed
	case "grey":
		return stGrey
	case "blue":
		return stBlue
	case "bold":
		return stBold
	case "mark":
		return stAccent
	}
	return lipgloss.NewStyle()
}

const footer = "↑↓ move  space mark  enter apply  u updates  / filter  h hide  H hidden  v rack  c clean  r reconnect  R restart  ? help  q quit"

// keys renders a footer ("key text  key text  ..."): keys in cyan, texts in grey.
func keys(f string) string {
	var out []string
	for _, part := range strings.Split(f, "  ") {
		k, t, _ := strings.Cut(part, " ")
		out = append(out, stCyan.Render(k)+" "+stGrey.Render(t))
	}
	return strings.Join(out, stGrey.Render("  "))
}

func (m Model) listHeight() int {
	h := m.height - 6 // header, blank, column titles, filter, status, footer
	if h < 3 {
		h = 3
	}
	return h
}

func (m Model) header() string {
	bar := func(s string) string { return stHead.Width(m.width).MaxWidth(m.width).Render(" " + s) }
	if m.connected {
		h := fmt.Sprintf("metapack   MPC %s   metaMPC %s   pack ABI %d", m.host, m.mpcInfo.MetaMPCVersion, m.mpcInfo.PackABI)
		if nb := m.newerBuiltin(); len(nb) > 0 {
			h += "   " + stYellow.Background(cViolet).Bold(true).Render("Newer in the MetaModule: "+strings.Join(nb, ", ")+". metaMPC needs an update.")
		}
		return bar(h)
	}
	if m.haveKit || m.cfg.KitCommit != "" {
		return bar(fmt.Sprintf("metapack   OFFLINE   kit of metaMPC %s (last seen)", m.cfg.KitVersion))
	}
	return bar("metapack   OFFLINE   no kit: connect to the MPC once")
}

func (m Model) View() string {
	if m.fatal != "" {
		return "\n " + m.fatal + "\n"
	}
	switch m.screen {
	case scStart:
		return "\n " + m.startAt + "\n"
	case scHelp:
		return m.helpView()
	}
	base := m.mainView()
	var pop string
	switch m.screen {
	case scAddress:
		last := m.cfg.MPC
		var b strings.Builder
		if last != "" && last != localName {
			fmt.Fprintf(&b, "The MPC does not answer at %s or at %s.\n", last, localName)
		} else {
			fmt.Fprintf(&b, "The MPC does not answer at %s.\n", localName)
		}
		b.WriteString("Type the MPC's address.\n\nAddress: " + m.addr.View() + "\n")
		if m.addrErr != "" {
			b.WriteString("\n" + stRed.Render(m.addrErr) + "\n")
		}
		b.WriteString("\nenter connect   esc work offline")
		pop = b.String()
	case scABI:
		pop = "These packs do not fit the metaMPC on the MPC:\n" + strings.Join(m.abiList, "\n") +
			"\nmetaMPC does not load them. Rebuild and install them again?\n\nenter rebuild all   esc not now"
	case scConfirm:
		pop = m.confirmText()
	case scProgress:
		pop = m.progressText()
		if m.stopAsk {
			pop = m.stopText()
		}
		if len(m.errQueue) == 0 {
			w, h := m.progressSize()
			pop = lipgloss.NewStyle().Width(w).Height(h).MaxWidth(w).MaxHeight(h).Render(pop)
		}
	case scRack:
		pop = m.rackText()
	case scRestart:
		if m.restarting {
			pop = "Restarting the MPC app ..."
		} else {
			pop = "Restart the MPC app now?\nmetaMPC sees the new packs after a restart.\nUnsaved work on the MPC is lost.\n\nenter restart   esc not now"
		}
	case scClean:
		pop = m.cleanText()
	case scQuit:
		pop = fmt.Sprintf("%d brand(s) are marked. Quit anyway?   enter quit   esc back", len(m.markedSlugs()))
	}
	if pop == "" {
		return base
	}
	box := stBox.Render(pop)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceChars(" "))
}

func pad(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		if w > 1 {
			return string(r[:w-1]) + "…"
		}
		return string(r[:w])
	}
	return s + strings.Repeat(" ", w-len(r))
}

func (m Model) mainView() string {
	// 2 cursor + 24 brand + 10 installed + 10 catalogue + 28 state (e.g. "installed, VCV 2.1.0-rev.0") + 3 spaces
	leftW := 77
	if m.width < 110 {
		leftW = m.width * 65 / 100
	}
	rightW := m.width - leftW - 3
	h := m.listHeight()
	top := m.top // kept by Update (keepTop)
	var left []string
	left = append(left, stAccent.Render("  "+pad("Brand", 24)+" "+pad("Installed", 10)+" "+pad("Catalogue", 10)+" State"))
	for i := top; i < len(m.rows) && i < top+h; i++ {
		r := m.rows[i]
		inst, cat := "-", "-"
		if r.inst != nil && r.inst.Version != "" {
			inst = r.inst.Version
		}
		if r.builtin {
			if v := m.mpcInfo.Builtin[r.slug].Version; m.connected && v != "" {
				inst = v
			}
		}
		if r.brand != nil {
			cat = r.brand.Ver()
		}
		st, sty := m.rowState(r)
		switch m.marks[r.slug] {
		case actInstall:
			st, sty = "→ install", "mark"
		case actUpdate:
			st, sty = "→ update", "mark"
		case actRemove:
			st, sty = "→ remove", "mark"
		}
		cur := "  "
		if i == m.cursor {
			cur = "> "
		}
		stW := leftW - 2 - 24 - 1 - 10 - 1 - 10 - 1
		stS := style(sty).Render(pad(st, stW))
		if sty == "vcv" { // "installed," in green, the VCV part in amber
			stS = stGreen.Render("installed,") + stYellow.Render(pad(strings.TrimPrefix(st, "installed,"), stW-len("installed,")))
		}
		line := cur + pad(r.slug, 24) + " " + pad(inst, 10) + " " + pad(cat, 10) + " " + stS
		if i == m.cursor {
			line = stCursor.Render(cur+pad(r.slug, 24)) + " " + pad(inst, 10) + " " + pad(cat, 10) + " " + stS
		}
		if m.marks[r.slug] != actNone {
			line = stBold.Render(line)
		}
		left = append(left, line)
	}
	if len(m.rows) == 0 && m.filter.Value() != "" {
		left = append(left, fmt.Sprintf("  No brand matches \"%s\".", m.filter.Value()))
	}
	for len(left) < h+1 {
		left = append(left, "")
	}
	leftS := lipgloss.NewStyle().Width(leftW).Render(strings.Join(left, "\n"))
	rightS := lipgloss.NewStyle().Width(rightW).Render(m.details())
	sep := stCyan.Render(strings.TrimRight(strings.Repeat(" │ \n", h+1), "\n"))
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftS, sep, rightS)

	var filterLine string
	if m.filterOn || m.filter.Value() != "" {
		filterLine = "Filter: " + m.filter.View()
	}
	statusLine := m.status
	if len(m.notices) > 0 {
		statusLine = strings.Join(m.notices, "  ")
	}
	return m.header() + "\n\n" + body + "\n" + filterLine + "\n" + stYellow.Render(statusLine) + "\n" + keys(footer)
}

func (m Model) details() string {
	if m.cursor >= len(m.rows) {
		return ""
	}
	r := m.rows[m.cursor]
	var b strings.Builder
	if r.brand != nil {
		br := r.brand
		fmt.Fprintf(&b, "%s  %s\n", stBold.Render(br.Name), br.Ver())
		if br.Desc != "" {
			b.WriteString(br.Desc + "\n")
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "Modules     %d\n", br.NumModules)
		fmt.Fprintf(&b, "Licence     %s\n", br.License)
		fmt.Fprintf(&b, "Author      %s\n", br.Author)
		b.WriteString(m.vcvLine(r))
		if r.builtin {
			bi, ok := m.mpcInfo.Builtin[r.slug]
			switch {
			case !m.connected || !ok:
				b.WriteString("Built into metaMPC\n")
			case bi.Version != "":
				fmt.Fprintf(&b, "Built into metaMPC: %s, %d modules\n", bi.Version, bi.Modules)
			default:
				fmt.Fprintf(&b, "Built into metaMPC: %d modules\n", bi.Modules)
			}
			return b.String()
		}
		tag := br.Tag()
		if tag == "" {
			tag = "the default branch"
		}
		fmt.Fprintf(&b, "Source      %s at %s\n", br.Repo, tag)
		if m.ov.For(r.slug).Patch != "" {
			b.WriteString("Patched     yes\n")
		}
	} else {
		fmt.Fprintf(&b, "%s\n\n", stBold.Render(r.slug))
		b.WriteString(m.vcvLine(r))
	}
	if r.inst != nil {
		built := r.inst.Built
		if len(built) >= 10 {
			built = built[:10]
		}
		fmt.Fprintf(&b, "Installed   %s, built %s\n", r.inst.Version, built)
		c := r.inst.Source.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		fmt.Fprintf(&b, "Built from  %s\n", c)
	} else if m.connected {
		b.WriteString("Not installed\n")
	}
	if m.excluded(r) {
		fmt.Fprintf(&b, "Cannot build: %s\n", m.ov.For(r.slug).Notes)
	}
	return b.String()
}

func (m Model) confirmText() string {
	var b strings.Builder
	if m.connected {
		b.WriteString("Apply these changes?\n")
	} else {
		b.WriteString("The MPC is not connected. metapack builds the packs now and installs them when the MPC is connected.\n")
	}
	for _, s := range m.markedSlugs() {
		br := m.brand(s)
		switch m.marks[s] {
		case actInstall:
			v := ""
			if br != nil {
				v = br.Ver()
			}
			fmt.Fprintf(&b, "  Install  %s %s\n", s, v)
		case actUpdate:
			old, nv := "", ""
			if p, ok := m.installed[strings.ToLower(s)]; ok {
				old = p.Version
			}
			if br != nil {
				nv = br.Ver()
			}
			fmt.Fprintf(&b, "  Update   %s %s → %s\n", s, old, nv)
		case actRemove:
			fmt.Fprintf(&b, "  Remove   %s\n", s)
		}
	}
	b.WriteString("\nenter apply   esc cancel")
	return b.String()
}

func bar(n, of, w int) string {
	if of <= 0 {
		return stGrey.Render(strings.Repeat("░", w))
	}
	f := n * w / of
	return stCyan.Render(strings.Repeat("█", f)) + stGrey.Render(strings.Repeat("░", w-f))
}

func (m Model) progressText() string {
	if len(m.errQueue) > 0 {
		e := m.errQueue[0]
		var b strings.Builder
		switch e.kind {
		case "install":
			fmt.Fprintf(&b, "%s was not installed.\n", e.slug)
		case "remove":
			fmt.Fprintf(&b, "%s was not removed.\n", e.slug)
		default:
			fmt.Fprintf(&b, "%s did not build.\n", e.slug)
		}
		if e.log != "" && len(e.lines) == 0 {
			fmt.Fprintf(&b, "The build stopped. See the full log: %s\n", e.log)
		} else {
			var lines []string
			for _, l := range e.lines {
				lines = append(lines, strings.Split(strings.TrimSpace(l), "\n")...)
			}
			if len(lines) > 15 {
				lines = lines[:15]
			}
			for _, l := range lines {
				b.WriteString(pad(l, max(20, m.width-10)) + "\n")
			}
			if e.log != "" {
				fmt.Fprintf(&b, "Full log: %s\n", e.log)
			}
		}
		b.WriteString("\nenter continue")
		return b.String()
	}
	var b strings.Builder
	run := m.runningJob()
	for i, j := range m.jobs {
		st := j.state
		sty := ""
		switch st {
		case "installed", "removed":
			sty = "green"
		case "built, not installed":
			sty = "yellow"
		case "failed":
			sty = "red"
		case "stopped":
			sty = "yellow"
		}
		if st == "building" && j.of > 0 {
			st = fmt.Sprintf("building  [%s]  %d/%d", bar(j.n, j.of, 20), j.n, j.of)
		}
		fmt.Fprintf(&b, "%s   %s\n", pad(j.slug, 24), style(sty).Render(st))
		if i == run { // the one line kept for the file name
			file := ""
			if j.state == "building" {
				file = j.file
			}
			fmt.Fprintf(&b, "%s   %s\n", pad("", 24), stGrey.Render(pad(file, progFileW)))
		}
		if j.note != "" {
			fmt.Fprintf(&b, "%s   %s\n", pad(j.slug, 24), stYellow.Render(pad(j.note, progFileW)))
		}
	}
	if run < 0 {
		b.WriteString("\n") // the file-name line, kept when no brand runs
	}
	b.WriteString("\n")
	if m.working && !m.stopped {
		b.WriteString(keys("esc stop"))
	}
	return b.String()
}

// The progress box (and the stop popup over it) has one size for the whole apply: as wide as its widest line (the
// file-name line) and as high as all its lines, so that it does not jump. Error popups keep their own size.
const (
	progFileW = 60
	progW     = 24 + 3 + progFileW
)

func (m Model) progressSize() (w, h int) {
	h = len(m.jobs) + 1 + 2 // brands, the file-name line, blank + footer
	for _, j := range m.jobs {
		if j.note != "" {
			h++
		}
	}
	return progW, h
}

// stopText is the popup of esc while applying.
func (m Model) stopText() string {
	i := m.runningJob()
	if i < 0 {
		return ""
	}
	j := m.jobs[i]
	doing := "building"
	switch j.state {
	case "copying to the MPC":
		doing = "copying to the MPC"
	case "removing from the MPC":
		doing = "being removed"
	}
	return fmt.Sprintf("Stop applying?\n%s is %s now.\n\n", j.slug, doing) +
		stCyan.Render("f") + fmt.Sprintf("    finish %s, then stop\n", j.slug) +
		stCyan.Render("s") + "    stop now\n" +
		stCyan.Render("esc") + "  go on"
}

// vcvLine is the details line about the brand in VCV Rack's own user folder.
func (m Model) vcvLine(r row) string {
	if m.rackIdx == nil || r.slug == "RackCore" {
		return ""
	}
	slug := r.slug
	if r.inst != nil {
		slug = packSlug(*r.inst)
	}
	if p, ok := m.rackIdx[strings.ToLower(m.vcvSlug(slug))]; ok {
		return fmt.Sprintf("VCV Rack    %s\n", p.Version)
	}
	return "VCV Rack    not installed\n"
}

func (m Model) cleanText() string {
	d := ""
	if len(m.clean) == 0 {
		return "..."
	}
	if c, err := cacheDir(); err == nil {
		d = c
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Clean the cache (%s)\n", d)
	for i, p := range m.clean {
		cur := "  "
		if i == m.cleanCur {
			cur = "> "
		}
		box := "[ ]"
		if m.cleanSel[i] {
			box = "[x]"
		}
		fmt.Fprintf(&b, "%s%s %s %8s   %s\n", cur, box, pad(p.label, 14), human(p.size), p.note)
	}
	b.WriteString("\nspace select   enter delete selected   esc back")
	return b.String()
}

const helpText = `
 metapack builds MetaModule brands as packs for metaMPC and installs them on the MPC.

 Mark brands with space, then press enter. metapack builds each pack from the brand's
 source code and copies it to /storage/metaMPC/packs on the MPC.

 ↑↓ PgUp PgDn   move
 space          mark or unmark (install, update or remove)
 enter          apply the marked changes
 u              mark all updates
 /              filter the list (esc clears)
 h              hide or unhide the brand
 H              show or hide the hidden brands
 v              start VCV Rack with the metaMPC profile
 c              clean the cache
 r              connect to the MPC again
 R              restart the MPC app
 ?              this help
 q              quit
`

func (m Model) helpView() string {
	s := helpText
	if p := m.cfg.RackProfile; p != "" {
		s += "\n The metaMPC profile has only the brands that metaMPC has: " + p + "\n"
		if app := m.rackApp(); app != "" {
			s += " Start it yourself:  " + rack.Command(app, p) + "\n"
		}
	}
	return s + "\n " + keys("esc back") + "\n"
}

func cacheDir() (string, error) { return cache.Dir() }
