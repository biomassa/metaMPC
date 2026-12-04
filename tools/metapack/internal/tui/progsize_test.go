package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// The progress box keeps one size: waiting, getting the source, building with a long file name, copying, done,
// and the stop popup. (A note line adds one line, then stays.)
func TestProgressSize(t *testing.T) {
	m, _ := applying(t)
	m.width, m.height = 140, 40
	m.jobs[1].state = "waiting"
	box := func() (int, int) {
		v := m.View()
		lines := strings.Split(strings.TrimRight(v, "\n"), "\n")
		top, bottom, w := -1, -1, 0
		for i, l := range lines {
			if strings.Contains(l, "┌") {
				top = i
				w = lipgloss.Width(strings.TrimSpace(l))
			}
			if strings.Contains(l, "└") {
				bottom = i
			}
		}
		return w, bottom - top + 1
	}
	var sizes [][2]int
	snap := func(name string) {
		w, h := box()
		sizes = append(sizes, [2]int{w, h})
		if sizes[0] != sizes[len(sizes)-1] {
			t.Fatalf("%s: %dx%d, first %dx%d", name, w, h, sizes[0][0], sizes[0][1])
		}
	}
	snap("waiting")
	m.jobs[1].state = "getting the source"
	snap("source")
	m.jobs[1].state, m.jobs[1].n, m.jobs[1].of = "building", 12, 310
	m.jobs[1].file = strings.Repeat("very/long/path/", 10) + "file.cpp"
	snap("building")
	m.stopAsk = true
	snap("stop popup")
	m.stopAsk = false
	m.jobs[1].state, m.jobs[1].file = "copying to the MPC", ""
	snap("copying")
	m.jobs[1].state, m.jobs[1].done = "installed", true
	m.jobs[2].state, m.jobs[2].done = "installed", true
	m.working = false
	snap("done")
}
