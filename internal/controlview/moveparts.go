package controlview

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// joinLines is the lines that fit into height.
func joinLines(lines []string, height int) string {
	return strings.Join(lines[:max(min(len(lines), height), 0)], "\n")
}

// drawText draws a page of a move that is a text, scrolled to its first shown line.
func (m *View) drawText(lines []string, width, height int) string {
	u := m.mv
	u.total, u.rows = len(lines), height
	u.top = max(min(u.top, u.total-u.rows), 0)
	if u.total > u.rows {
		m.ScrollNote(fmt.Sprintf("%d/%d", u.top+u.rows, u.total))
	}
	m.TextPart(func(steps int) { u.top = tuiparts.Wheeled(u.top, u.total, u.rows, steps) }, width, height, 0)
	return strings.Join(lines[u.top:min(u.top+height, len(lines))], "\n")
}

// moveTitle is the head line of a page of a move and the empty line below it.
func (m *View) moveTitle(title string, width int) []string {
	return []string{"  " + m.Styles().TitleLine(title, "", max(width-2, 1)), ""}
}

// say is text wrapped in style, for the pages of a move.
func (m *View) say(out []string, indent int, style kittui.TextStyle, text string, width int) []string {
	return append(out, m.wrapped(indent, style, text, width)...)
}

// section is a heading of a page of a move after an empty line.
func (m *View) section(out []string, title kittui.TextID, width int) []string {
	if len(out) > 0 && out[len(out)-1] != "" {
		out = append(out, "")
	}
	return m.say(out, detailMargin, kittui.StyleTitle, m.Text().Lookup(title), width)
}
