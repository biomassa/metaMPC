package tui

import (
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	if s == "esc" {
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func applying(t *testing.T) (Model, *bool) {
	t.Setenv("METAPACK_CACHE", t.TempDir()) // never the real config.json
	m := New(Options{})
	m.screen = scProgress
	m.working = true
	cancelled := false
	m.cancel = func() { cancelled = true }
	m.stopAfter = &atomic.Bool{}
	m.jobCh = make(chan tea.Msg, 4)
	m.jobs = []*job{
		{slug: "Bogaudio", act: actInstall, state: "installed", done: true},
		{slug: "Befaco", act: actUpdate, state: "building"},
		{slug: "Cella", act: actInstall, state: "waiting"},
	}
	return m, &cancelled
}

func step(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	mm, _ := m.Update(msg)
	return mm.(Model)
}

func TestStopNow(t *testing.T) {
	m, cancelled := applying(t)
	m = step(t, m, key("esc"))
	if !m.stopAsk || !strings.Contains(m.stopText(), "Befaco is building now.") {
		t.Fatalf("no stop popup: %q", m.stopText())
	}
	m = step(t, m, key("s"))
	if !*cancelled || !m.stopAfter.Load() || m.stopAsk {
		t.Fatal("s did not stop")
	}
	m = step(t, m, jobDoneMsg{i: 1, stopped: true, text: "stopped"})
	m = step(t, m, applyDoneMsg{})
	if m.marks["Befaco"] != actUpdate || m.marks["Cella"] != actInstall || m.marks["Bogaudio"] != actNone {
		t.Fatalf("marks: %v", m.marks)
	}
	if m.status != "Stopped. 2 brand(s) are still marked." || len(m.errQueue) != 0 {
		t.Fatalf("status %q, errors %d", m.status, len(m.errQueue))
	}
}

func TestFinishThenStop(t *testing.T) {
	m, cancelled := applying(t)
	m = step(t, m, key("esc"))
	m = step(t, m, key("f"))
	if *cancelled || !m.stopAfter.Load() {
		t.Fatal("f must not cancel the running job")
	}
	m = step(t, m, jobDoneMsg{i: 1, ok: true, text: "built, not installed", offline: true, version: "1"})
	m = step(t, m, applyDoneMsg{})
	if m.marks["Befaco"] != actNone || m.marks["Cella"] != actInstall || m.jobs[2].state != "stopped" {
		t.Fatalf("marks: %v", m.marks)
	}
}

func TestEscGoesOn(t *testing.T) {
	m, cancelled := applying(t)
	m = step(t, m, key("esc"))
	m = step(t, m, key("esc"))
	if m.stopAsk || *cancelled || m.stopAfter.Load() {
		t.Fatal("esc in the popup must go on")
	}
}

// R opens the restart popup when connected; esc closes it without the "new packs" message.
func TestRestartKey(t *testing.T) {
	t.Setenv("METAPACK_CACHE", t.TempDir())
	m := New(Options{})
	m.screen = scMain
	m = step(t, m, key("R"))
	if m.screen != scMain || m.status != "The MPC is not connected." {
		t.Fatalf("offline: screen %v status %q", m.screen, m.status)
	}
	m.status = ""
	m.connected = true
	m = step(t, m, key("R"))
	if m.screen != scRestart || !strings.Contains(m.View(), "Restart the MPC app now?") {
		t.Fatal("R did not open the restart popup")
	}
	m = step(t, m, key("esc"))
	if m.screen != scMain || m.status != "" {
		t.Fatalf("esc: screen %v status %q", m.screen, m.status)
	}
}
