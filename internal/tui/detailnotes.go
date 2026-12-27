package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The release notes of the stack detail fold per version. The page has no focus on single lines, so it keeps the
// title line the keys act on itself, in tuiparts.FoldMarks.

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
		rows, targets := fold.Rows(m.styles, inner, d.marks.Marked(id) && m.focus() == kittui.ZoneDetail)
		d.marks.Add(tuiparts.FoldMark{ID: id, Line: at, Targets: kittui.OffsetTargets(targets, noteColumn, 0), Fold: fold})
		for i := range rows {
			rows[i] = strings.Repeat(" ", notePad) + rows[i]
		}
		return rows
	}
}

// noteClick folds the version whose title line was clicked and marks it.
func (m *Model) noteClick(res kittui.MouseResult) tea.Cmd {
	m.setZone(kittui.ZoneDetail)
	if m.detail.marks.Click(res) {
		return nil
	}
	if id := m.cards.cards.Click(res); id != "" {
		return m.actionClick(id)
	}
	return nil
}

// scrollDetail runs a scroll key on the overview of the detail, where up and down also move between the versions.
func (m *Model) scrollDetail(id kittui.ActionID) {
	if m.formTab() {
		m.scrollText(&m.detail.scroll, id)
		return
	}
	m.scrollMarks(&m.detail.scroll, &m.detail.marks, id)
}

// noteOpener folds versions for a key of the overview; nil where the key has nothing to fold.
func (m *Model) noteOpener(id kittui.ActionID) func() tea.Cmd {
	if m.formTab() || m.detail.marks.Len() == 0 {
		return nil
	}
	return func() tea.Cmd {
		area := m.scrollArea(&m.detail.scroll)
		if id == actEnter {
			m.detail.marks.Toggle(area)
		} else {
			m.detail.marks.ToggleAll(id == actNotesExpand, area)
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
	if count > 0 || d.marks.Len() > 0 {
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
