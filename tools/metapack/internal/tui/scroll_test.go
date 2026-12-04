package tui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/biomassa/metaMPC/tools/metapack/internal/catalog"
)

// At the end of the list, up moves the cursor inside the window; the window scrolls only when the cursor leaves it.
func TestScroll(t *testing.T) {
	t.Setenv("METAPACK_CACHE", t.TempDir())
	m := New(Options{})
	m.width, m.height = 120, 16 // list height 10
	m.screen = scMain
	for i := 0; i < 30; i++ {
		m.brands = append(m.brands, catalog.Brand{Slug: fmt.Sprintf("B%02d", i)})
	}
	m.rebuildRows()
	up, down := tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}
	end := tea.KeyMsg{Type: tea.KeyEnd}
	m = step(t, m, end)
	if m.cursor != 29 || m.top != 20 {
		t.Fatalf("end: cursor %d top %d", m.cursor, m.top)
	}
	for i := 0; i < 3; i++ {
		m = step(t, m, up)
	}
	if m.cursor != 26 || m.top != 20 {
		t.Fatalf("up x3: cursor %d top %d (the window must stay)", m.cursor, m.top)
	}
	for i := 0; i < 7; i++ {
		m = step(t, m, up)
	}
	if m.cursor != 19 || m.top != 19 {
		t.Fatalf("up past the top of the window: cursor %d top %d", m.cursor, m.top)
	}
	m = step(t, m, down)
	if m.cursor != 20 || m.top != 19 {
		t.Fatalf("down: cursor %d top %d", m.cursor, m.top)
	}
}
