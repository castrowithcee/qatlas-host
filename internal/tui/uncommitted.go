package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Uncommitted changes of a stack folder reach the rest of the interface here: the word on the row of a stack, the mark
// of the header, the keys on a row, and the answers that lead from a refusal or a save to the view Changes.

// findingLocalChanges is the finding of a stack the service skips for uncommitted changes; it has the name of the code
// of the refusal.
const findingLocalChanges = control.CodeLocalChanges

// commitKey is the key of actCommit, named in the hint after a save.
const commitKey = "+"

// actShowChanges is the answer of a result that leads to the view Changes.
const actShowChanges kittui.ActionID = "showchanges"

func uncommittedKeys() []kittui.Action {
	return []kittui.Action{act(actShowChanges, kittui.LevelConfirm, textAnswerChanges, "e")}
}

// addStatusFindings counts the findings of the status that the state column does not show: uncommitted changes are
// a word of their own, any other finding is an error.
func (r *stackRow) addStatusFindings(findings []control.FindingInfo) {
	for _, f := range findings {
		switch {
		case f.Kind == findingLocalChanges:
			r.uncommitted = true
		case !slices.Contains(stateFindings, f.Kind):
			r.errors++
		}
	}
}

// findingsCell is the cell of the findings of a row: errors and warnings counted, uncommitted changes as a word.
// The cell is toned as a warning, as an error when the row has one.
func findingsCell(r stackRow, t kittui.Translator, tones map[string]kittui.TextStyle) string {
	var parts []string
	if r.errors > 0 {
		parts = append(parts, plural(t, r.errors, textFindingsErrorsOne, textFindingsErrorsMany))
	}
	if r.warnings > 0 {
		parts = append(parts, plural(t, r.warnings, textFindingsWarningsOne, textFindingsWarningsMany))
	}
	if r.uncommitted {
		parts = append(parts, t.Lookup(textFolderUncommitted))
	}
	if r.window != nil && r.window.SkippedInRow >= skippedMark {
		parts = append(parts, t.Lookup(textFindingsSkipped, r.window.SkippedInRow))
	}
	counted := len(parts) > 0
	if r.notUpdated > 0 {
		parts = append(parts, t.Lookup(textFindingsNotUpdated, r.notUpdated))
	}
	if r.patches > 0 {
		parts = append(parts, t.Lookup(textFindingsPatches, r.patches))
	}
	if len(parts) == 0 {
		return t.Lookup(textFindingsNone)
	}
	findings := strings.Join(parts, ", ")
	if !counted {
		return findings // images left alone are no finding: the cell stays plain
	}
	tones[findings] = kittui.StyleWarn
	if r.errors > 0 {
		tones[findings] = kittui.StyleFail
	}
	return findings
}

// uncommittedMarks is the mark of the header while any stack folder has uncommitted changes.
func (m *Model) uncommittedMarks() []kittui.StatusMark {
	for _, n := range m.snap.changes {
		if n > 0 {
			return []kittui.StatusMark{{Kind: kittui.StatusWarn, Text: m.text.Lookup(textFolderUncommitted), Action: actMarkChanges}}
		}
	}
	return nil
}

// folderOfRow is the stack folder the row r comes from.
func (m *Model) folderOfRow(r stackRow) (control.SourceStatus, bool) {
	for _, f := range m.snap.status.Engine.Sources {
		if f.Path == r.folder && f.Engine == r.engine {
			return f, true
		}
	}
	return control.SourceStatus{}, false
}

// rowFolder is the stack folder of the marked stack row, with the name of its stack.
func (m *Model) rowFolder() (control.SourceStatus, string, bool) {
	id, ok := m.list.Selected()
	r, found := m.rows[id]
	if !ok || !found {
		return control.SourceStatus{}, "", false
	}
	f, ok := m.folderOfRow(r)
	return f, r.name, ok
}

// changedFolderOf is the folder with uncommitted changes that a refusal about stack is about. Without a stack the
// folder is the only one with changes, if there is just one.
func (m *Model) changedFolderOf(stack, engine string) (control.SourceStatus, bool) {
	for _, r := range m.rows {
		if r.name == stack && inEngine(r.engine, engine) {
			f, ok := m.folderOfRow(r)
			return f, ok && m.folderChanged(f)
		}
	}
	var found []control.SourceStatus
	for _, f := range m.snap.status.Engine.Sources {
		if m.folderChanged(f) {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return control.SourceStatus{}, false
	}
	return found[0], true
}

// commitFolder is the key to commit on a stack folder, a stack row or the browser over a folder: it opens the view,
// and the question of the commit follows once the list is read, so it names every file.
func (m *Model) commitFolder(v *fileView) (tea.Cmd, bool) {
	cmd, handled := m.openFolderChanges(v)
	if c := m.shownChanges(); c != nil {
		c.commitAsk = true
	}
	return cmd, handled
}

// afterChangesRead selects the file of the stack the view was opened for and asks the commit the key asked for.
func (m *Model) afterChangesRead(c *stackChanges) {
	want, ask := c.want, c.commitAsk
	c.want, c.commitAsk = "", false
	if !c.read.loaded {
		return
	}
	if i := slices.IndexFunc(c.res.Changes, func(ch control.SourceChange) bool { return ch.Stack == want }); want != "" && i >= 0 {
		c.list.Select(kittui.ItemID(c.res.Changes[i].Path))
	}
	if ask && c.open && len(c.res.Changes) > 0 {
		m.askCommit()
	}
}

// showChangesOf opens the view Changes of the folder f from anywhere, as the answer of a result does.
func (m *Model) showChangesOf(f control.SourceStatus, stack string) tea.Cmd {
	m.dropForm()
	cmd := m.enter(areaStacks)
	m.sf.progress.open, m.sf.history.open = false, false
	m.closeStackFiles()
	return tea.Batch(cmd, m.openChangesOf(f, stack))
}

// offerChanges adds to the answers of a summary the one that opens the changes of the folder of the first stack that
// was refused for them.
func (m *Model) offerChanges(md *modal, answers []kittui.Answer) []kittui.Answer {
	f, stack, ok := m.refusedFolder(md.outcomes)
	if !ok {
		return answers
	}
	if md.on == nil {
		md.on = map[kittui.ActionID]func() tea.Cmd{}
	}
	md.on[actShowChanges] = func() tea.Cmd { return m.showChangesOf(f, stack) }
	return append(answers, kittui.Answer{Action: actShowChanges, Label: textAnswerChanges})
}

// refusedFolder is the folder with uncommitted changes of the first stack of outcomes that was refused for them.
func (m *Model) refusedFolder(outcomes []outcome) (control.SourceStatus, string, bool) {
	for _, o := range outcomes {
		if f, ok := m.changedFolderOf(o.stack, o.engine); o.local && ok {
			return f, o.stack, true
		}
	}
	return control.SourceStatus{}, "", false
}

// askLocalChanges tells the refusal for uncommitted changes with the answer that opens them; false when no folder is
// known to have them, where the refusal stays a line.
func (m *Model) askLocalChanges(text, stack string) bool {
	f, ok := m.changedFolderOf(stack, "")
	if !ok {
		return false
	}
	dialog, err := newDialog(kittui.DialogSpec{Title: textTitleLocalChange, Question: m.text.Lookup(textRefusedLocal), Notice: true,
		Details: dialogLines([]string{text}),
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}, {Action: actShowChanges, Label: textAnswerChanges}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}}, m.pageKeys(), m.text)
	if err != nil {
		return false
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleLocalChange), dialog: dialog,
		on: map[kittui.ActionID]func() tea.Cmd{actShowChanges: func() tea.Cmd { return m.showChangesOf(f, stack) }}}
	return true
}

// hintCommit says after a save in a stack folder that nothing is committed yet; the hint stands once the result of
// the save is closed.
func (m *Model) hintCommit() {
	say := func() { m.result = m.text.Lookup(textSavedUncommitted, commitKey) }
	md := m.modal
	if md == nil {
		say()
		return
	}
	drop := md.drop
	md.drop = func() {
		if drop != nil {
			drop()
		}
		say()
	}
}

// codedError is a failure with the code qhost reported for it, as local-changes.
type codedError struct {
	error
	code string
}

func (e codedError) Unwrap() error { return e.error }

// sudoFailed is the failure of a run through sudo: its words, with the code qhost reported where there is one.
func sudoFailed(problem, code string) error {
	if code == "" {
		return sudoProblem(problem)
	}
	return codedError{sudoProblem(problem), code}
}

// errorCode is the code of the failure of the service or of a command run through sudo; empty where there is none.
func errorCode(err error) string {
	var remote *control.Error
	var coded codedError
	switch {
	case errors.As(err, &remote):
		return remote.Code
	case errors.As(err, &coded):
		return coded.code
	}
	return ""
}

// rowChangesHints are the keys of the changes of the folder of the marked stack, where it has any.
func (m *Model) rowChangesHints() []kittui.Hint {
	if f, _, ok := m.rowFolder(); ok {
		return m.changesHint(f)
	}
	return nil
}

// failedText is the words of the failure of a write: the service, the host or the kept changes of a failed run, with the
// folder of a failed fetch.
func (m *Model) failedText(msg settingMsg) string {
	text := m.serviceText(msg.err)
	var host hostError
	var kept keptChanges
	if errors.As(msg.err, &host) {
		text = m.text.Lookup(textErrHost, host.err.Error())
	}
	if errors.As(msg.err, &kept) {
		text = m.text.Lookup(textKeptChanges, text, kept.changed)
	}
	if msg.op == opFetch {
		text = m.text.Lookup(textFetchFailed, msg.name, text)
	}
	return text
}

// refusedForChanges tells a write refused for uncommitted changes with the answer that opens them, where the folder is
// known; an open form keeps the refusal under its field too.
func (m *Model) refusedForChanges(msg settingMsg, text string) bool {
	if errorCode(msg.err) != control.CodeLocalChanges || !m.askLocalChanges(text, msg.name) {
		return false
	}
	if f := m.set.form; f != nil && f.kind != formGeneral {
		f.problem(text, m.text.Lookup(textFormRetry))
	}
	return true
}
