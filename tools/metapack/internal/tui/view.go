package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/biomassa/metaMPC/tools/metapack/internal/cache"
)

var (
	stGreen  = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(2))
	stYellow = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(3))
	stRed    = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(1))
	stGrey   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(8))
	stBold   = lipgloss.NewStyle().Bold(true)
	stRev    = lipgloss.NewStyle().Reverse(true)
	stBox    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)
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
	case "bold":
		return stBold
	}
	return lipgloss.NewStyle()
}

const footer = "↑↓ move  space mark  enter apply  u updates  / filter  h hide  H hidden  c clean  r reconnect  ? help  q quit"

func (m Model) listHeight() int {
	h := m.height - 6 // header, blank, column titles, filter, status, footer
	if h < 3 {
		h = 3
	}
	return h
}

func (m Model) header() string {
	if m.connected {
		h := fmt.Sprintf("metapack   MPC %s   metaMPC %s   pack ABI %d", m.host, m.mpcInfo.MetaMPCVersion, m.mpcInfo.PackABI)
		if nb := m.newerBuiltin(); len(nb) > 0 {
			h += "   " + stYellow.Render("Newer in the MetaModule: "+strings.Join(nb, ", ")+". metaMPC needs an update.")
		}
		return h
	}
	if m.haveKit || m.cfg.KitCommit != "" {
		return fmt.Sprintf("metapack   OFFLINE   kit of metaMPC %s (last seen)", m.cfg.KitVersion)
	}
	return "metapack   OFFLINE   no kit: connect to the MPC once"
}

func (m Model) View() string {
	if m.fatal != "" {
		return "\n " + m.fatal + "\n"
	}
	switch m.screen {
	case scStart:
		return "\n " + m.startAt + "\n"
	case scHelp:
		return helpText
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
	// 2 cursor + 24 brand + 10 installed + 10 catalogue + 22 state (the longest: "update 2.6.47 → 2.4.0") + 3 spaces
	leftW := 71
	if m.width < 110 {
		leftW = m.width * 65 / 100
	}
	rightW := m.width - leftW - 3
	h := m.listHeight()
	// scroll window
	top := m.top
	if m.cursor < top {
		top = m.cursor
	}
	if m.cursor >= top+h {
		top = m.cursor - h + 1
	}
	var left []string
	left = append(left, stBold.Render("  "+pad("Brand", 24)+" "+pad("Installed", 10)+" "+pad("Catalogue", 10)+" State"))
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
			st, sty = "→ install", "bold"
		case actUpdate:
			st, sty = "→ update", "bold"
		case actRemove:
			st, sty = "→ remove", "bold"
		}
		cur := "  "
		if i == m.cursor {
			cur = "> "
		}
		stW := leftW - 2 - 24 - 1 - 10 - 1 - 10 - 1
		line := cur + pad(r.slug, 24) + " " + pad(inst, 10) + " " + pad(cat, 10) + " " + style(sty).Render(pad(st, stW))
		if i == m.cursor {
			line = stRev.Render(cur+pad(r.slug, 24)) + " " + pad(inst, 10) + " " + pad(cat, 10) + " " + style(sty).Render(pad(st, stW))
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
	sep := strings.TrimRight(strings.Repeat(" │ \n", h+1), "\n")
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftS, sep, rightS)

	var filterLine string
	if m.filterOn || m.filter.Value() != "" {
		filterLine = "Filter: " + m.filter.View()
	}
	statusLine := m.status
	if len(m.notices) > 0 {
		statusLine = strings.Join(m.notices, "  ")
	}
	return m.header() + "\n\n" + body + "\n" + filterLine + "\n" + stYellow.Render(statusLine) + "\n" + stGrey.Render(footer)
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
	} else {
		fmt.Fprintf(&b, "%s\n\n", stBold.Render(r.slug))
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
		return strings.Repeat(".", w)
	}
	f := n * w / of
	return strings.Repeat("#", f) + strings.Repeat(".", w-f)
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
	for _, j := range m.jobs {
		st := j.state
		sty := ""
		switch st {
		case "installed", "removed":
			sty = "green"
		case "built, not installed":
			sty = "yellow"
		case "failed":
			sty = "red"
		}
		if st == "building" && j.of > 0 {
			st = fmt.Sprintf("building  [%s]  %d/%d", bar(j.n, j.of, 20), j.n, j.of)
		}
		fmt.Fprintf(&b, "%s   %s\n", pad(j.slug, 24), style(sty).Render(st))
		if j.state == "building" && j.file != "" {
			fmt.Fprintf(&b, "%s   %s\n", pad("", 24), stGrey.Render(pad(j.file, 60)))
		}
		if j.note != "" {
			fmt.Fprintf(&b, "%s   %s\n", pad(j.slug, 24), stYellow.Render(j.note))
		}
	}
	return strings.TrimRight(b.String(), "\n")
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
 c              clean the cache
 r              connect to the MPC again
 ?              this help
 q              quit

 esc back
`

func cacheDir() (string, error) { return cache.Dir() }
