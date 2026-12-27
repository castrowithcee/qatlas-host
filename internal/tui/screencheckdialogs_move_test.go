package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// moveDialogCases are the dialogs of moving a stack to another host and of removing one, and the list of the work
// under way. Export, import and removal run behind the recording sudo hook only.
func moveDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.stackexport", window: true, backend: moveCheckBackend(control.StackMoveCheckResult{}, nil), open: dialog("enter", "Q")},
		{id: "title:title.stackexportkey", window: true, backend: moveCheckBackend(control.StackMoveCheckResult{}, nil), open: dialog("enter", "Q", "ctrl+s")},
		{id: "title:title.stackimport", window: true, backend: importBackend(importPreviewOK(), nil), open: dialog("go:stacks", "Q")},
		{id: "title:title.stackimportplan", window: true, backend: importBackend(importPreviewOK(), nil), open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{report: appliedReport(hostchange.ActionStackImport)}).hook()
			send(m, "go:stacks", "Q")
			fillImportForm(m, "")
		}},
		{id: "title:title.stackremove", window: true, open: func(t *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{reports: removeReports(t, removePlan("demo-stack"), control.StackRemoveResult{Stack: "demo-stack", Complete: true})}).hook()
			send(m, "Z", "y")
		}},
		{id: "title:title.updatedone", window: true, open: func(t *testing.T, m *Model) {
			rootHost(m)
			held := startUpdate(t, m, m.backend.(*fakeBackend), "demo-stack", "mail-relay")
			send(m, "esc")
			answerHeld(t, m, &held)
			answerHeld(t, m, &held)
		}},
		{id: "title:title.work", window: true, open: dialog("f3")},
	}
}
