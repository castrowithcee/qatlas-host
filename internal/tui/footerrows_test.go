package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// lastLine is the last line of lines that shows text.
func lastLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(ansi.Strip(lines[i])); s != "" {
			return s
		}
	}
	return ""
}

// A scrolling view sizes its content beside the scroll bar and with the footer that is drawn, wrapped or not: at the
// end the last line is visible.
func TestScrolledToTheEndShowsTheLastLine(t *testing.T) {
	cases := []struct {
		name  string
		keys  []string
		lines func(m *Model, width int) []string
	}{
		{"detail", []string{"enter", "end"},
			func(m *Model, w int) []string { return m.detailLines(m.rows[m.chosen], w) }},
		{"preview", []string{"u", "end"},
			func(m *Model, w int) []string { return m.previewLines(w) }},
	}
	for _, c := range cases {
		for name, lang := range goldenLangs {
			for width := 56; width <= 140; width++ {
				for _, height := range []int{16, 20, 24} {
					m := newTestModel(t, lang, demoBackend(), width, height)
					send(m, c.keys...)
					screen := m.render()
					want := lastLine(c.lines(m, m.frame().Workspace(m.styles, m.frameSpec()).Width-1))
					if !strings.Contains(ansi.Strip(screen), want) {
						t.Errorf("%s %s %dx%d: last line %q is hidden", c.name, name, width, height, want)
					}
				}
			}
		}
	}
}
