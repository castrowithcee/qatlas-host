package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// scrollKey reports whether the key moves in a scrolled text.
func scrollKey(id kittui.ActionID) bool {
	switch id {
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		return true
	}
	return false
}

// scrollArea is the area of a text that keeps its position in at.
func (m *Model) scrollArea(at **kittui.ScrollArea) *kittui.ScrollArea {
	return tuiparts.ScrollArea(at, m.keys)
}

// scrollPart draws lines in area at row y of the workspace and registers the wheel, the scroll bar and targets, which
// count from the first cell of the first line. It is the one way a text of the interface scrolls.
func (m *Model) scrollPart(area *kittui.ScrollArea, lines []string, targets []kittui.Target, width, height, y int) string {
	view, shown := area.View(m.styles, lines, targets, width, height)
	// The first target is the whole area, whose clicks the frame beneath already takes.
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: height}, scroll: area.Wheel, targets: shown[min(1, len(shown)):]})
	return view
}

// scrollText runs a scroll key on the text that keeps its position in at; up at its first line leads to the line above.
func (m *Model) scrollText(at **kittui.ScrollArea, id kittui.ActionID) {
	if !m.scrollArea(at).Act(id) && id == actUp {
		m.setZone(m.above())
	}
}

// scrollMarks is scrollText for a text with title lines that fold, between which up and down also move.
func (m *Model) scrollMarks(at **kittui.ScrollArea, marks *tuiparts.FoldMarks, id kittui.ActionID) {
	if marks.Len() == 0 || id != actUp && id != actDown {
		m.scrollText(at, id)
	} else if !marks.Move(id, m.scrollArea(at)) && id == actUp {
		m.setZone(m.above())
	}
}
