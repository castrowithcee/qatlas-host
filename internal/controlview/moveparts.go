package controlview

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// joinLines is the lines that fit into height.
func joinLines(lines []string, height int) string {
	return strings.Join(lines[:max(min(len(lines), height), 0)], "\n")
}

// drawText draws a page of a move that is a text, scrolled; build gives its lines in the width beside the scroll bar.
func (m *View) drawText(build func(width int) []string, width, height int) string {
	area := tuiparts.ScrollArea(&m.mv.scroll, m.keys)
	return m.ScrollPart(area, build(area.ContentWidth(width)), nil, width, height, 0)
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
