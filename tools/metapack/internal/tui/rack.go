package tui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
	"github.com/biomassa/metaMPC/tools/metapack/internal/mpc"
	"github.com/biomassa/metaMPC/tools/metapack/internal/overrides"
	"github.com/biomassa/metaMPC/tools/metapack/internal/rack"
	"github.com/biomassa/metaMPC/tools/metapack/internal/vcvplugin"
)

// The metaMPC profile of VCV Rack: a Rack user folder with only the brands that metaMPC has (see package rack).

func packSlug(p mpc.Pack) string {
	if p.Slug != "" {
		return p.Slug
	}
	return p.Folder
}

// vcvSlug is a brand's slug in VCV Rack (the catalogue's VCVSlug; Airwindows: Airwin2Rack).
func (m *Model) vcvSlug(slug string) string {
	if v, ok := catalog.VCVSlugs(m.brands, m.builtin)[strings.ToLower(slug)]; ok {
		return v
	}
	return slug
}

// rackUser is VCV Rack's own user folder: the one the user typed, else where Rack puts it; "" if not found.
func (m *Model) rackUser() string {
	if m.cfg.RackUser != "" {
		return m.cfg.RackUser
	}
	return rack.DefaultUser()
}

func (m *Model) rackApp() string {
	if m.cfg.RackApp != "" {
		return m.cfg.RackApp
	}
	return rack.DefaultApp()
}

// rackWants lists the brands metaMPC has: the packs on the MPC and the built-in brands.
func (m *Model) rackWants() []rack.Want {
	packs := map[string][]string{}
	for _, p := range m.installed {
		if p.Err == "" {
			packs[m.vcvSlug(packSlug(p))] = p.Modules
		}
	}
	builtin := map[string][]string{}
	for s, b := range m.mpcInfo.Builtin {
		builtin[m.vcvSlug(s)] = b.Slugs // nil when the metaMPC on the MPC has no module list: all modules show
	}
	return rack.Wants(packs, builtin)
}

type rackIndexMsg map[string]rack.Plugin
type rackSyncMsg struct {
	idx     map[string]rack.Plugin
	res     rack.Result
	err     error
	vcvErr  error  // the metaMPC VCV plugin was not built
	vcvNote string // why the plugin was left out or an older one is used
	launch  bool
}
type rackStartMsg struct{ err error }

func rackIndexCmd(user string) tea.Cmd {
	if user == "" {
		return nil
	}
	return func() tea.Msg {
		idx, err := rack.Index(user)
		if err != nil {
			return rackIndexMsg(nil)
		}
		return rackIndexMsg(idx)
	}
}

// rackSyncCmd updates the profile (only when the MPC is connected: the brand list comes from it), then starts Rack
// if launch is set.
func (m *Model) rackSyncCmd(launch bool) tea.Cmd {
	profile, user, app := m.cfg.RackProfile, m.rackUser(), m.rackApp()
	if profile == "" || user == "" {
		return nil
	}
	conn := m.connected
	want := m.rackWants()
	commit := m.mpcInfo.MetaMPCCommit
	return func() tea.Msg {
		var d rackSyncMsg
		d.launch = launch
		if conn {
			var own []string
			dir, err := vcvplugin.ForMPC(commit, overrides.Token(), func(m string) { d.vcvNote = m })
			d.vcvErr = err
			if dir != "" { // after a failed build: the last plugin that was built
				own = append(own, dir)
			}
			d.res, d.err = rack.Sync(profile, user, want, own)
		}
		d.idx, _ = rack.Index(user)
		if launch && d.err == nil {
			if err := rack.Start(app, profile); err != nil {
				return rackStartMsg{err: err}
			}
		}
		return d
	}
}

func (m Model) onRackSync(d rackSyncMsg) (tea.Model, tea.Cmd) {
	if d.idx != nil {
		m.rackIdx = d.idx
	}
	switch {
	case d.err != nil:
		m.setStatus("The VCV profile was not updated: " + d.err.Error())
	case d.vcvErr != nil:
		m.setStatus("The metaMPC VCV plugin was not built: " + d.vcvErr.Error())
	case d.vcvNote != "":
		m.setStatus(d.vcvNote)
	case d.res.Added+d.res.Removed > 0:
		m.setStatus(fmt.Sprintf("VCV profile: %d added, %d removed.", d.res.Added, d.res.Removed))
	}
	return m, nil
}

// askRackNext opens the next folder question that is needed, or returns false.
func (m *Model) askRackNext() bool {
	ask := -1
	switch {
	case m.cfg.RackProfile == "":
		ask = int(askProfile)
	case m.rackUser() == "":
		ask = int(askUser)
	case m.rackLaunch && m.rackApp() == "":
		ask = int(askApp)
	}
	if ask < 0 {
		return false
	}
	m.rackAsk = rackAsk(ask)
	v := ""
	if m.rackAsk == askProfile {
		v = "~" + strings.TrimPrefix(rack.DefaultProfile(), homeDir())
	}
	m.rackField.SetValue(v)
	m.rackField.CursorEnd()
	m.rackField.Focus()
	m.screen = scRack
	return true
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// maybeAskRack asks the profile question once, at the first start, when the main screen shows.
func (m *Model) maybeAskRack() {
	if m.rackWant && m.screen == scMain && !m.working {
		m.rackWant = false
		m.cfg.RackAsked = true
		m.cfg.Save()
		m.askRackNext()
	}
}

// startRack is the v key, and what follows the folder questions it opened.
func (m Model) startRack() (tea.Model, tea.Cmd) {
	m.rackLaunch = true
	if m.askRackNext() {
		return m, nil
	}
	m.rackLaunch = false
	m.setStatus("Starting VCV Rack with the metaMPC profile ...")
	return m, m.rackSyncCmd(true)
}

func (m Model) rackKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "enter":
		v := rack.Expand(m.rackField.Value())
		if v == "" {
			return m, nil
		}
		switch m.rackAsk {
		case askProfile:
			m.cfg.RackProfile = v
		case askUser:
			m.cfg.RackUser = v
		case askApp:
			m.cfg.RackApp = v
		}
		m.cfg.Save()
		m.rackField.Blur()
		m.screen = scMain
		if m.askRackNext() {
			return m, nil
		}
		if m.rackLaunch {
			return m.startRack()
		}
		return m, m.rackSyncCmd(false)
	case "esc":
		m.rackField.Blur()
		m.rackLaunch = false
		m.screen = scMain
		return m, nil
	}
	var cmd tea.Cmd
	m.rackField, cmd = m.rackField.Update(k)
	return m, cmd
}

func (m Model) rackText() string {
	var b strings.Builder
	switch m.rackAsk {
	case askProfile:
		b.WriteString("Folder for the metaMPC profile of VCV Rack:\nmetapack puts in it only the brands that metaMPC has.\n")
	case askUser:
		b.WriteString("VCV Rack's user folder is not found. Type its path.\n")
	case askApp:
		b.WriteString("VCV Rack is not found. Type the path of the Rack app.\n")
	}
	b.WriteString("\nFolder: " + m.rackField.View() + "\n\nenter use this folder   esc not now")
	return b.String()
}
