package tui

import (
	"bytes"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// formBackupRestore asks which path of a snapshot comes back and where.
const formBackupRestore formKind = 935

// The actions on the snapshot under the cursor of the regular backup page. b is the first letter of browse and free
// on this page; r is rename and R is reload, so restore files takes the capital first letter of its next word.
const (
	actBackupBrowse  kittui.ActionID = "bkbrowse"
	actBackupRestore kittui.ActionID = "bkrestore"
)

func backupRestoreKeys() []kittui.Action {
	return []kittui.Action{act(actBackupBrowse, kittui.LevelLetter, textKeyBkBrowse, "b"),
		act(actBackupRestore, kittui.LevelLetter, textKeyBkRestore, "F"), act(actBackupRestoreStack, kittui.LevelLetter, textKeyBkRestoreStack, "s"), act(actBackupCompare, kittui.LevelLetter, textKeyBkCompare, "P")}
}

func backupRestoreKeysAll() []kittui.Action {
	return append(backupRestoreKeys(), backupArchiveKeys()...)
}

// selectedSnapshot is the snapshot under the cursor and the target it lies at; ok is false with a warning when there is
// none.
func (m *Model) selectedSnapshot() (target, snapshot string, ok bool) {
	target, _ = m.bk.reg.listed()
	if l := m.backupSnapshotList(); l != nil && target != "" {
		if id, found := l.Selected(); found {
			return target, string(id), true
		}
	}
	m.warn(m.text.Lookup(textChooseOne))
	return "", "", false
}

// askBackupBrowse asks to list the files of the snapshot as root. They show in the terminal while the command runs.
func (m *Model) askBackupBrowse() {
	target, snapshot, ok := m.selectedSnapshot()
	if !ok {
		return
	}
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionBackupBrowse, args: []string{target, snapshot}, live: true, output: new(bytes.Buffer),
		question: t.Lookup(textAskBkBrowse, snapshot, target), final: t.Lookup(textWhatBkBrowse)}, nil)
}

// openBackupRestore opens the form for the path and the place of a restore from the snapshot under the cursor.
func (m *Model) openBackupRestore() tea.Cmd {
	_, snapshot, ok := m.selectedSnapshot()
	if !ok {
		return nil
	}
	f := m.newSettingsForm(formBackupRestore, textTitleBkRestore, []kittui.FormField{
		textField("path", textFieldBkrPath, textHintBkrPath, ""), textField("to", textFieldBkrTo, textHintBkrTo, "/")})
	if f != nil {
		f.form.SetLead(textLeadBkRestore)
		f.titleArg = snapshot
	}
	return m.openForm(f)
}

// submitBackupRestore asks the change; the action checks the paths and the question names them. The form closes with
// the question.
func (m *Model) submitBackupRestore(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	target, snapshot, ok := m.selectedSnapshot()
	path, to := strings.TrimSpace(v["path"].Text), strings.TrimSpace(v["to"].Text)
	if !ok || snapshot != f.titleArg {
		f.problem(m.text.Lookup(textChooseOne), m.text.Lookup(textFormFix))
		return nil
	}
	if path == "" {
		f.problems(m.bad("path", textProblemRequired))
		return nil
	}
	if to == "" {
		to = "/"
	}
	place := m.text.Lookup(textBkrPlaceOld)
	if to != "/" {
		place = m.text.Lookup(textBkrPlaceBelow, kittui.Escape(to))
	}
	t := m.text
	a := hostAsk{id: hostchange.ActionBackupRestoreFiles, args: []string{target, snapshot, to, path}, live: true, output: new(bytes.Buffer),
		question: t.Lookup(textAskBkRestore, kittui.Escape(path), snapshot, target, place), final: t.Lookup(textWhatBkRestore), danger: true}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
