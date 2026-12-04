package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A binary file or one over the limit of the editor is not edited as text. The edit offers instead to replace its
// content with another file of the host, chosen in the same browser: the root action file.replace reads the source
// itself, so no content passes through the interface.

// fileReplace is the replacement under way in a place: the target and its size, until a source is chosen.
type fileReplace struct {
	path string
	size int64
}

// askReplacePick offers to choose the source of a replacement; question names why the editor does not open the
// target. The edit is over either way.
func (m *Model) askReplacePick(e *fileEdit, size int64, question string) tea.Cmd {
	t, v, target := m.text, e.view, e.path
	m.endEdit()
	m.askQuestion(kittui.DialogSpec{Title: textTitleReplace, Question: question, Consequence: t.Lookup(textWhatReplacePick),
		Answers: []kittui.Answer{{Action: actYes, Label: textAnswerPickSource}, {Action: actNo, Label: textAnswerCancel}}},
		func() tea.Cmd {
			v.replace = &fileReplace{path: target, size: size}
			m.warn(t.Lookup(textReplacePicking, target))
			return nil
		}, func() {})
	return nil
}

// replaceKey takes an action of the browser while a source is chosen: enter on a file asks for the replacement, any
// other action does nothing.
func (m *Model) replaceKey(v *fileView, a kittui.FileAction) tea.Cmd {
	if a.Action != actEnter || !a.HasEntry {
		return nil
	}
	if a.Entry.Kind != kittui.FileRegular {
		m.warn(m.text.Lookup(textReplaceNotFile, v.path(append(a.Dir, a.Entry.Name)...)))
		return nil
	}
	r := v.replace
	v.replace = nil
	m.askFileReplace(v, *r, v.path(append(a.Dir, a.Entry.Name)...))
	return nil
}

// askFileReplace asks for file.replace of the target by source. Beyond what the journal keeps the command gets
// permanent, and the question says that it cannot be undone.
func (m *Model) askFileReplace(v *fileView, r fileReplace, source string) {
	t := m.text
	permanent := r.size > hostchange.MaxUndoBytes
	a := hostAsk{id: hostchange.ActionFileReplace, args: hostchange.TreeArgs(permanent, r.path, source),
		question: t.Lookup(textAskFileReplace, r.path, source), danger: permanent,
		final: t.Lookup(textReplaceFinal, hostchange.MaxUndoBytes>>20)}
	m.finishAsk(v, &a, r.path, source)
	m.askHost(a, nil)
}
