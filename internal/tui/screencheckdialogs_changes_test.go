package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// refusedCommit is the changes of a stack folder with a commit that the service refuses with code and message.
func refusedCommit(code, message string) func() *fakeBackend {
	return func() *fakeBackend {
		b := changesBackend()
		b.errs = map[string]error{"sourcecommit:" + stackDir: &control.Error{Code: code, Message: message}}
		return b
	}
}

// changeDialogCases are the dialogs of the changes of a stack folder, opened from its row.
func changeDialogCases() []screenCase {
	toChanges := []string{"up", "N"}
	over := func(keys ...string) []string { return append(append([]string(nil), toChanges...), keys...) }
	return []screenCase{
		{id: "title:stackchanges.titlediscard", window: true, backend: changesBackend, open: dialog(over("d")...)},
		{id: "title:title.abortconflict", window: true, backend: conflictBackend, open: dialog(over(abortKey)...)},
		{id: "title:title.commit", window: true, backend: changesBackend, open: dialog(over("+")...)},
		{id: "title:title.commitforce", window: true, backend: refusedCommit(control.CodeUnreadable, "a stack does not load"),
			open: dialogAsRoot(over("+", "y")...)},
		{id: "title:title.commitrefused", window: true, backend: refusedCommit(control.CodeSecrets, "invented reason"),
			open: dialogAsRoot(over("+", "y")...)},
		{id: "title:title.commitmerge", window: true, open: func(_ *testing.T, m *Model) {
			personHost(m)
			send(m, over(commitMergeKey)...)
		}, backend: func() *fakeBackend {
			b := mergeBackend()
			b.changes[stackDir][0].Kind, b.changes[stackDir][1].Kind = control.ChangeModified, control.ChangeModified
			return b
		}},
		{id: "title:title.diff", window: true, backend: changesBackend, open: dialog(over("enter")...)},
	}
}
