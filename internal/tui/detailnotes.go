package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The release notes of the stack detail fold per version. The page has no focus on single lines, so it keeps the
// title line the keys act on itself.

// The keys that fold and unfold every version of the detail.
const (
	actNotesCollapse kittui.ActionID = "notescollapse"
	actNotesExpand   kittui.ActionID = "notesexpand"
)

func noteKeys() []kittui.Action {
	return []kittui.Action{act(actNotesCollapse, kittui.LevelLetter, kittui.TextSectionsCollapseAll, "-"),
		act(actNotesExpand, kittui.LevelLetter, kittui.TextSectionsExpandAll, "*")}
}

const (
	// notePad is the indent of a version in the content of its panel, noteColumn its column on the screen: the
	// panel takes the indent of its content off and adds its own border and padding.
	notePad    = detailIndent
	noteColumn = tuiparts.PanelChrome/2 + notePad - detailIndent
)

// noteRef is the title line of one version as last drawn: its line in the page and the targets of its rows,
// counted from that line.
type noteRef struct {
	id      string
	line    int
	targets []kittui.Target
}

// releaseBlock draws one release of a component, index 0 being the newest. at is the line it starts at in the
// section, and body its text at an indent within a width.
type releaseBlock func(at int, component string, index int, rel control.ChangelogRelease, width int,
	body func(indent, width int) []string) []string

// flatRelease is a release with its whole text, as the preview of an update shows it.
func (m *Model) flatRelease(_ int, _ string, _ int, rel control.ChangelogRelease, width int,
	body func(indent, width int) []string) []string {
	head := m.line(detailIndent+2, kittui.StyleActive, m.releaseHead(rel), width)
	return append([]string{head}, body(detailIndent+4, width)...)
}

// foldRelease is a release of the section of the detail under a title line that folds it; the newest one of a
// component starts open.
func (m *Model) foldRelease(section string) releaseBlock {
	return func(at int, component string, index int, rel control.ChangelogRelease, width int,
		body func(indent, width int) []string) []string {
		d := &m.detail
		// %q leaves no control character in the ID, whatever the names of others hold.
		id := fmt.Sprintf("%q %q %s %q %q", d.engine, d.stack, section, component, rel.Version)
		inner := max(width-notePad, 1)
		sec := kittui.Section{ID: id, Title: m.releaseHead(rel), Lines: body(0, max(inner-detailIndent, 1)), Closed: index > 0}
		fold := d.folds[id]
		var err error
		if fold == nil {
			fold, err = kittui.NewCollapsible(sec)
		} else {
			err = fold.SetSection(sec)
		}
		if err != nil {
			return m.flatRelease(at, component, index, rel, width, body)
		}
		if d.folds == nil {
			d.folds = map[string]*kittui.Collapsible{}
		}
		d.folds[id] = fold
		rows, targets := fold.Rows(m.styles, inner, d.noteCursor == id && m.focus() == kittui.ZoneDetail)
		d.notes = append(d.notes, noteRef{id: id, line: at, targets: targets})
		for i := range rows {
			rows[i] = strings.Repeat(" ", notePad) + rows[i]
		}
		return rows
	}
}

// noteTargets are the targets of the versions, counted from the first line of the page.
func (m *Model) noteTargets() []kittui.Target {
	var out []kittui.Target
	for _, n := range m.detail.notes {
		out = append(out, kittui.OffsetTargets(n.targets, noteColumn, n.line)...)
	}
	return out
}

// noteClick folds the version whose title line was clicked and marks it.
func (m *Model) noteClick(res kittui.MouseResult) tea.Cmd {
	m.setZone(kittui.ZoneDetail)
	for _, n := range m.detail.notes {
		if m.detail.folds[n.id].Click(res) {
			m.detail.noteCursor = n.id
			break
		}
	}
	return nil
}

// noteShown reports whether the title line of the version i was in sight in the last drawing.
func (m *Model) noteShown(i int) bool {
	d := &m.detail
	top := m.scrollArea(&d.scroll).Offset()
	return i >= 0 && d.notes[i].line >= top && d.notes[i].line < top+d.height
}

// markedNote is the index of the marked version, -1 where none is marked in sight.
func (m *Model) markedNote() int {
	i := slices.IndexFunc(m.detail.notes, func(n noteRef) bool { return n.id == m.detail.noteCursor })
	if !m.noteShown(i) {
		return -1
	}
	return i
}

// moveNote marks the next version in sight in the direction of id, else scrolls one line; it reports whether
// anything changed.
func (m *Model) moveNote(id kittui.ActionID) bool {
	d := &m.detail
	dir := 1
	if id == actUp {
		dir = -1
	}
	step := func() bool {
		next := m.markedNote()
		if next >= 0 {
			next += dir
		} else {
			// Nothing is marked in sight: the first one in sight in the direction of the move.
			for i := range d.notes {
				if dir < 0 {
					i = len(d.notes) - 1 - i
				}
				if m.noteShown(i) {
					next = i
					break
				}
			}
		}
		if next < 0 || next >= len(d.notes) || !m.noteShown(next) {
			return false
		}
		d.noteCursor = d.notes[next].id
		return true
	}
	// Up with nothing marked only scrolls, so that it still leads from the top to the line above.
	if (dir > 0 || m.markedNote() >= 0) && step() {
		return true
	}
	if !m.scrollArea(&d.scroll).Act(id) {
		return false
	}
	step()
	return true
}

// scrollDetail runs a scroll key on the overview of the detail, where up and down also move between the versions.
func (m *Model) scrollDetail(id kittui.ActionID) {
	if m.formTab() || len(m.detail.notes) == 0 || id != actUp && id != actDown {
		m.scrollText(&m.detail.scroll, id)
	} else if !m.moveNote(id) && id == actUp {
		m.setZone(m.above())
	}
}

// toggleNote folds the marked version; without one in sight the first from the top of the view, which comes into
// sight.
func (m *Model) toggleNote() {
	d := &m.detail
	i := m.markedNote()
	if i < 0 {
		top := m.scrollArea(&d.scroll).Offset()
		if i = slices.IndexFunc(d.notes, func(n noteRef) bool { return n.line >= top }); i < 0 {
			i = len(d.notes) - 1
		}
	}
	d.noteCursor, d.noteShow = d.notes[i].id, true
	d.folds[d.noteCursor].Toggle()
}

// foldNotes folds or unfolds every version of the detail; a marked one in sight stays in sight.
func (m *Model) foldNotes(open bool) {
	d := &m.detail
	d.noteShow = m.markedNote() >= 0
	for _, n := range d.notes {
		if f := d.folds[n.id]; f.Open() != open {
			f.Toggle()
		}
	}
}

// noteOpener folds versions for a key of the overview; nil where the key has nothing to fold.
func (m *Model) noteOpener(id kittui.ActionID) func() tea.Cmd {
	if m.formTab() || len(m.detail.notes) == 0 {
		return nil
	}
	return func() tea.Cmd {
		if id == actEnter {
			m.toggleNote()
		} else {
			m.foldNotes(id == actNotesExpand)
		}
		return nil
	}
}

// noteHints are the keys of the versions, as far as the detail has any.
func (m *Model) noteHints() []kittui.Hint {
	d := &m.detail
	count := 0
	if d.cl.loaded && !d.changelog.Checked.IsZero() {
		count += releaseCount(d.changelog)
	}
	if d.mj.loaded {
		count += releaseCount(d.major)
	}
	var out []kittui.Hint
	if count > 0 {
		out = append(out, kittui.Hint{Action: actEnter, Label: kittui.TextSectionsFold, Priority: 3})
	}
	if count > 1 {
		out = append(out, kittui.Hint{Action: actNotesCollapse, Label: kittui.TextSectionsCollapseAll, Priority: 4},
			kittui.Hint{Action: actNotesExpand, Label: kittui.TextSectionsExpandAll, Priority: 4})
	}
	return out
}

func releaseCount(res control.ChangelogResult) int {
	n := 0
	for _, it := range res.Items {
		n += len(it.Releases)
	}
	return n
}
