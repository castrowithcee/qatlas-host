package tuiparts

import (
	"math"
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// FoldMark is something that folds as last drawn: the line of the page it starts at and the targets of its rows,
// counted from that line. *kittui.Collapsible is a Fold. Without a Fold it only has targets and is never marked.
type FoldMark struct {
	ID      string
	Line    int
	Targets []kittui.Target
	Fold    interface {
		Open() bool
		Toggle()
		Click(kittui.MouseResult) bool
	}
}

// FoldMarks are the title lines of what folds in the page drawn last, and the one the keys act on. The kit gives a
// card or a section set into a page no focus, so the page keeps it here. The scroll area of the methods is the one
// the page scrolls in; nil says that all its marks are in sight.
type FoldMarks struct {
	marks []FoldMark
	// fixed are the targets of what does not fold.
	fixed  []kittui.Target
	height int
	cursor string
	// CardsStay has ToggleAll leave the cards as they are, where they share the marks with sections.
	CardsStay bool
	// show brings the marked title line into sight with the next drawing.
	show bool
}

// Reset forgets the last drawing, for the next one in height rows; the marked title line stays.
func (f *FoldMarks) Reset(height int) { f.marks, f.fixed, f.height = nil, nil, height }

// Add registers what was drawn, in the order of the page.
func (f *FoldMarks) Add(m FoldMark) {
	if m.Fold == nil {
		f.fixed = append(f.fixed, kittui.OffsetTargets(m.Targets, 0, m.Line)...)
		return
	}
	f.marks = append(f.marks, m)
}

// Len is the number of what folds.
func (f *FoldMarks) Len() int { return len(f.marks) }

// Shift moves the marks from the index first on by lines, once the page set them below others.
func (f *FoldMarks) Shift(first, lines int) {
	for i := first; i < len(f.marks); i++ {
		f.marks[i].Line += lines
	}
}

// Targets are the targets of the marks, counted from the first line of the page.
func (f *FoldMarks) Targets() []kittui.Target {
	out := slices.Clone(f.fixed)
	for _, m := range f.marks {
		out = append(out, kittui.OffsetTargets(m.Targets, 0, m.Line)...)
	}
	return out
}

// Marked says whether the keys act on the title line of id.
func (f *FoldMarks) Marked(id string) bool { return f.cursor == id }

// Mark has the keys act on the title line of id; empty is none.
func (f *FoldMarks) Mark(id string) { f.cursor = id }

// Click folds the one whose title line was clicked and marks it.
func (f *FoldMarks) Click(res kittui.MouseResult) bool {
	for _, m := range f.marks {
		if m.Fold.Click(res) {
			f.cursor = m.ID
			return true
		}
	}
	return false
}

// Scroll brings the marked title line into sight where a key asked for it.
func (f *FoldMarks) Scroll(area *kittui.ScrollArea) {
	if !f.show {
		return
	}
	f.show = false
	if i := f.index(); i >= 0 {
		area.Show(f.marks[i].Line)
	}
}

func (f *FoldMarks) index() int {
	return slices.IndexFunc(f.marks, func(m FoldMark) bool { return m.ID == f.cursor })
}

func (f *FoldMarks) inSight(i int, area *kittui.ScrollArea) bool {
	top, height := 0, math.MaxInt
	if area != nil {
		top, height = area.Offset(), f.height
	}
	return i >= 0 && f.marks[i].Line >= top && f.marks[i].Line-top < height
}

// Current is the index of the marked title line, -1 where none is marked in sight.
func (f *FoldMarks) Current(area *kittui.ScrollArea) int {
	if i := f.index(); f.inSight(i, area) {
		return i
	}
	return -1
}

// Last marks the last title line and reports whether there is one.
func (f *FoldMarks) Last() bool {
	if len(f.marks) == 0 {
		return false
	}
	f.cursor = f.marks[len(f.marks)-1].ID
	return true
}

// Move marks the next title line in sight in the direction of the key ActUp or ActDown, else scrolls one line. It
// reports whether anything changed.
func (f *FoldMarks) Move(id kittui.ActionID, area *kittui.ScrollArea) bool {
	dir := 1
	if id == ActUp {
		dir = -1
	}
	step := func() bool {
		next := f.Current(area)
		if next >= 0 {
			next += dir
		} else {
			// Nothing is marked in sight: the first one in sight in the direction of the move.
			for i := range f.marks {
				if dir < 0 {
					i = len(f.marks) - 1 - i
				}
				if f.inSight(i, area) {
					next = i
					break
				}
			}
		}
		if next < 0 || next >= len(f.marks) || !f.inSight(next, area) {
			return false
		}
		f.cursor = f.marks[next].ID
		return true
	}
	// Up with nothing marked only scrolls, so that it still leads from the top to the line above.
	if (dir > 0 || f.Current(area) >= 0) && step() {
		return true
	}
	if area == nil || !area.Act(id) {
		return false
	}
	step()
	return true
}

// Toggle folds the marked one; without one in sight the first from the top of the view, which comes into sight.
func (f *FoldMarks) Toggle(area *kittui.ScrollArea) {
	i := f.Current(area)
	if i < 0 {
		top := area.Offset()
		if i = slices.IndexFunc(f.marks, func(m FoldMark) bool { return m.Line >= top }); i < 0 {
			i = len(f.marks) - 1
		}
	}
	f.cursor, f.show = f.marks[i].ID, true
	f.marks[i].Fold.Toggle()
}

// ToggleAll folds or unfolds every one; a marked one in sight stays in sight.
func (f *FoldMarks) ToggleAll(open bool, area *kittui.ScrollArea) {
	f.show = f.Current(area) >= 0
	for _, m := range f.marks {
		if _, card := m.Fold.(cardFold); card && f.CardsStay {
			continue
		}
		if m.Fold.Open() != open {
			m.Fold.Toggle()
		}
	}
}
