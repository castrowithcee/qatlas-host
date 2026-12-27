// Package tuiparts holds what the terminal interfaces of qhost share: the interface of a host and the one of the own
// control station of a person. It builds for every system and knows neither a host nor a control station.
package tuiparts

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// ProductName is the name of the product as a person reads it; commands keep the name of the binary.
const ProductName = "Qatlas Host"

const (
	// Margin is the indent of a text on a page, Indent the one of a line that a panel frames.
	Margin = 2
	Indent = 4
	// PanelChrome is what a panel takes of its width: a border and a cell of padding on each side.
	PanelChrome = 4
	// MinListRows is how many rows a list keeps before the notes around it go.
	MinListRows = 5
	// ShortTime is a time without its year, to keep a column narrow.
	ShortTime = "01-02 15:04"
	// LongTime is a time to the second.
	LongTime = "2006-01-02 15:04:05"
)

// Line is text in a style at an indent, cut to the width.
func Line(s kittui.Styles, indent int, style kittui.TextStyle, text string, width int) string {
	return strings.Repeat(" ", indent) + s.Render(style, s.Truncate(kittui.Escape(text), max(width-indent, 1)))
}

// Wrapped is escaped text broken into lines of the width at an indent; line breaks of the text stay.
func Wrapped(s kittui.Styles, indent int, style kittui.TextStyle, text string, width int) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		for _, piece := range kittui.Wrap(kittui.Escape(l), max(width-indent, 1)) {
			out = append(out, strings.Repeat(" ", indent)+s.Render(style, piece))
		}
	}
	return out
}

// Framed draws one section in a panel of width cells; the height follows the content, and rows above zero is
// the most it may take. build lays the content out for the width it is given: the builders indent their
// lines by Indent, so they get that much more than the inside of the panel and the indent is taken off
// again, which keeps nested indents relative to the inside.
func Framed(s kittui.Styles, title, note string, width, rows int, build func(width int) []string) []string {
	inner := max(width-PanelChrome, 1)
	body := build(inner + Indent)
	for i, l := range body {
		body[i] = strings.TrimPrefix(l, strings.Repeat(" ", Indent))
	}
	height := len(body) + 2
	if rows > 0 {
		height = min(height, rows)
	}
	return s.Panel(title, note, body, width, height, false)
}

// Field is a label and a value in its tone.
type Field struct {
	Label, Value string
	Tone         kittui.TextStyle
}

// FieldLines draws the fields with the labels aligned.
func FieldLines(s kittui.Styles, fields []Field, width int) []string {
	labelWidth := 0
	for _, f := range fields {
		labelWidth = max(labelWidth, lipgloss.Width(kittui.Escape(f.Label)))
	}
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = "  " + s.Render(kittui.StyleHint, kittui.Pad(kittui.Escape(f.Label), labelWidth)) + "  " +
			s.Render(f.Tone, s.Truncate(kittui.Escape(f.Value), max(width-labelWidth-4, 1)))
	}
	return out
}

// Scrolled is the first shown line after a scroll key, kept inside a text of total lines shown in rows lines.
func Scrolled(top, total, rows int, id kittui.ActionID) int {
	page := max(rows-1, 1)
	switch id {
	case ActUp:
		top--
	case ActDown:
		top++
	case ActPageUp:
		top -= page
	case ActPageDown:
		top += page
	case ActFirst:
		top = 0
	case ActLast:
		top = total
	default:
		return top
	}
	return max(min(top, total-rows), 0)
}

// Wheeled is the first shown line after steps notches of the wheel, kept inside the text like a key.
func Wheeled(top, total, rows, steps int) int {
	return max(min(top+steps*kittui.WheelTextLines, total-rows), 0)
}

// DialogLines are texts as the plain lines of a dialog.
func DialogLines(texts []string) []kittui.DialogLine {
	lines := make([]kittui.DialogLine, len(texts))
	for i, t := range texts {
		lines[i] = kittui.DialogLine{Text: t}
	}
	return lines
}

// UniqueIDs gives every name of a list an ID of its own, also where two names read the same once they are escaped.
func UniqueIDs(names []string) []kittui.ItemID {
	ids := make([]kittui.ItemID, len(names))
	used := map[kittui.ItemID]bool{}
	for i, name := range names {
		base := kittui.Escape(name)
		id := kittui.ItemID(base)
		for n := 2; used[id] || id == ""; n++ {
			id = kittui.ItemID(base + "#" + strconv.Itoa(n))
		}
		used[id] = true
		ids[i] = id
	}
	return ids
}

// ListMemory is the state of a list that outlives a rebuild.
type ListMemory struct {
	selected kittui.ItemID
	ticked   []kittui.ItemID
	query    string
}

// Remember reads the state of l.
func Remember(l *kittui.List) ListMemory {
	sel, _ := l.Selected()
	return ListMemory{selected: sel, ticked: l.Ticked(), query: l.Query()}
}

// Restore puts the state back once the rows are set again; what no longer exists is dropped.
func (mem ListMemory) Restore(l *kittui.List) {
	l.SetFilter(mem.query)
	_ = l.SetTicked(mem.ticked)
	if mem.selected != "" {
		l.Select(mem.selected)
	}
}

// RoomWithPosition is the workspace of spec with the footer line for the position of a text the room cannot show whole.
// probe draws the page into a room and returns its position "<last line>/<lines>", empty while it fits. The probe room is
// the smallest one, so that drawing it moves no text that is scrolled to its end.
func RoomWithPosition(frame *kittui.Frame, spec kittui.FrameSpec, probe func(kittui.Rect) string) kittui.Rect {
	room := frame.Workspace(spec)
	spec.Position = "0000/0000"
	_, total, _ := strings.Cut(probe(frame.Workspace(spec)), "/")
	if n, _ := strconv.Atoi(total); n <= room.Height {
		return room
	}
	// The widest counter keeps the footer height the same while scrolling.
	spec.Position = total + "/" + total
	return frame.Workspace(spec)
}
