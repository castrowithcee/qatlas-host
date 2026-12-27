package tui

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// textScroll is the scroll position of a text: its first shown line, all its lines and the rows it was drawn in last.
type textScroll struct{ top, total, rows int }

// scrollKey reports whether the key moves in a scrolled text.
func scrollKey(id kittui.ActionID) bool {
	switch id {
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		return true
	}
	return false
}

// scrollText draws the lines from the scroll position of s on and registers them for the wheel. The frame shows the
// position while they do not fit.
func (m *Model) scrollText(s *textScroll, lines []string, width, height int) string {
	s.total, s.rows = len(lines), height
	s.top = max(min(s.top, s.total-s.rows), 0)
	if s.total > s.rows {
		m.scrollNote = fmt.Sprintf("%d/%d", s.top+s.rows, s.total)
	}
	m.textPart(func(steps int) { s.top = wheeled(s.top, s.total, s.rows, steps) }, width, height, 0)
	return strings.Join(lines[s.top:min(s.top+height, len(lines))], "\n")
}
