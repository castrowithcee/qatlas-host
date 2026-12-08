package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const rollbackRow = 0

// rollbackContent is the content of a rollback proposal for the stack demo as the service stores it: bound to the
// way back the fake backend answers.
func rollbackContent(head string) string {
	base := control.RollbackBase(control.ReturnCheckResult{Stack: "demo", Run: "r-0001", Head: head,
		Steps: []control.ReturnStepInfo{{Variable: "APP_VERSION", From: "2.0.0", To: "1.9.0"}, {Variable: "DB_VERSION", From: "16.2", To: "16.1"}}})
	raw, _ := json.Marshal(control.ProposalRollback{Stack: "demo", Run: "r-0001", Base: base})
	return string(raw)
}

const rollbackReason = "The update of the demo app broke the login."

// rollbackBackend holds one open rollback proposal of ana for the stack demo.
func rollbackBackend() *fakeBackend {
	b := proposalBackend()
	s := at(30, 18, 0)
	b.proposals = []control.ProposalInfo{{ID: "p-0030", Kind: control.ProposalKindRollback, State: control.ProposalOpen, Fingerprint: "fp-p-0030",
		SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime), Reason: rollbackReason}}
	b.proposalContents = map[string]string{"p-0030": rollbackContent("")}
	return b
}

func TestRollbackProposalShowsTargetAndConsequences(t *testing.T) {
	m := proposalOpen(t, rollbackBackend(), true, rollbackRow)
	contains(t, m, "rollback", "stack: demo", "update run: r-0001", rollbackReason,
		"The stack demo would go back to the state before the update run r-0001", "APP_VERSION: 2.0.0 -> 1.9.0", "DB_VERSION: 16.2 -> 16.1",
		"pinned", "You choose what happens to the data")
	if shows(m.render(), "base") || shows(m.render(), "Base") {
		t.Fatalf("the base is shown:\n%s", m.render())
	}
	de := proposalModel(t, i18n.German, rollbackBackend(), true, 120, 40)
	send(de, "go:proposals", "enter")
	contains(t, de, "Rückweg", "würde auf den Stand vor dem Update-Lauf r-0001 zurückgehen", "Du wählst bei der Freigabe")
}

func TestRollbackProposalMasksControlCharacters(t *testing.T) {
	b := rollbackBackend()
	b.proposals[0].Reason = "look\x1b]0;title\x07 here"
	m := proposalOpen(t, b, true, rollbackRow)
	if strings.ContainsAny(m.render(), "\x1b\x07") {
		t.Fatalf("control characters reach the screen:\n%q", m.render())
	}
}

func TestRollbackApproveWithoutAChoiceChangesNothing(t *testing.T) {
	b := rollbackBackend()
	m := proposalOpen(t, b, true, rollbackRow)
	send(m, "A")
	says(t, m, "Keep data", "Restore data", "Cancel")
	send(m, "enter") // the default is Cancel, restoring is never preselected
	if m.modal != nil || len(b.proposalApproves) != 0 || len(b.returns) != 0 {
		t.Fatalf("modal %v, approves %v, returns %v", m.modal, b.proposalApproves, b.returns)
	}
	send(m, "A", "esc")
	if len(b.proposalApproves) != 0 || len(b.returns) != 0 {
		t.Fatal("closing the dialog approved")
	}
	// The confirmation can be cancelled as well.
	send(m, "A", "d", "n")
	if len(b.proposalApproves) != 0 || len(b.returns) != 0 {
		t.Fatal("cancelling the confirmation approved")
	}
}

func TestRollbackApproveKeepRunsTheReturnWithTheChosenData(t *testing.T) {
	b := rollbackBackend()
	m := proposalOpen(t, b, true, rollbackRow)
	send(m, "A", "v")
	says(t, m, "Keep data: the data stays as it is")
	if len(b.returns) != 0 {
		t.Fatal("ran before the confirmation")
	}
	send(m, "y")
	if want := []control.ReturnArgs{{Stack: "demo", Run: "r-0001", Data: control.ReturnKeepData}}; !slices.Equal(b.returns, want) {
		t.Fatalf("returns %v, want %v", b.returns, want)
	}
	if len(b.proposalApproves) != 1 || b.proposalApproves[0].ID != "p-0030" || b.proposalApproves[0].Fingerprint != "fp-p-0030" {
		t.Fatalf("approves %+v", b.proposalApproves)
	}
	if len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
		t.Fatalf("results %+v", b.proposalResults)
	}
}

func TestRollbackApproveRestoreWarnsWhatIsLost(t *testing.T) {
	b := rollbackBackend()
	m := proposalOpen(t, b, true, rollbackRow)
	send(m, "A")
	says(t, m, "Restore data: the stack is stopped", "Restoring discards everything written to the data since that update")
	send(m, "d")
	says(t, m, "Restoring discards everything written to the data since that update", "cannot be undone")
	send(m, "y")
	if want := []control.ReturnArgs{{Stack: "demo", Run: "r-0001", Data: control.ReturnRestoreData}}; !slices.Equal(b.returns, want) {
		t.Fatalf("returns %v, want %v", b.returns, want)
	}
}

func TestRollbackWithoutBackupOffersOnlyKeepData(t *testing.T) {
	b := rollbackBackend()
	b.noRestore = true
	m := proposalOpen(t, b, true, rollbackRow)
	send(m, "A")
	says(t, m, "Only Keep data is possible", "Keep data")
	if shows(m.render(), "Restore data") {
		t.Fatalf("restoring is offered:\n%s", m.render())
	}
	send(m, "d")
	if len(b.returns) != 0 {
		t.Fatal("restore ran without a backup")
	}
}

func TestRollbackApproveRefusesWhenTheHeadMovedAfterItWasShown(t *testing.T) {
	b := rollbackBackend()
	m := proposalOpen(t, b, true, rollbackRow)
	send(m, "A", "v")
	b.returnHead = "0123abc"
	send(m, "y")
	if len(b.proposalApproves) != 0 || len(b.returns) != 0 {
		t.Fatalf("applied after a change: approves %v, returns %v", b.proposalApproves, b.returns)
	}
	contains(t, m, "changed since the proposal was submitted")
}

func TestRollbackOfAMovedHeadCannotBeApproved(t *testing.T) {
	b := rollbackBackend()
	b.returnHead = "0123abc" // the proposal was bound to another head
	m := proposalOpen(t, b, true, rollbackRow)
	contains(t, m, "The stack or the way back changed since the proposal was submitted")
	if m.canApprove() {
		t.Fatal("approving is offered")
	}
}

func TestRollbackOfAWayBackThatIsGoneCannotBeApproved(t *testing.T) {
	b := rollbackBackend()
	b.errs = map[string]error{"returncheck:demo/r-0001": control.NewError(control.CodeInternal, "the run is not returnable")}
	m := proposalOpen(t, b, true, rollbackRow)
	if m.canApprove() {
		t.Fatal("approving is offered")
	}
}

func TestRollbackApproveWithoutRootShowsTheCommandWithTheChosenData(t *testing.T) {
	for _, tc := range []struct{ key, flag string }{{"v", "--keep-data"}, {"d", "--restore-data"}} {
		b := rollbackBackend()
		m, f := sudoProposalOpen(t, i18n.English, b, rollbackRow, map[string]string{
			"proposal approve": `{"proposal":"p-0030","stack":"demo","update_run":"r-0001","data":"keep","versions":"APP_VERSION 2.0.0 -> 1.9.0","run":"r-9","result":"succeeded"}`})
		send(m, "A")
		if len(f.reqs) != 0 {
			t.Fatal("sudo ran before a choice")
		}
		send(m, tc.key)
		args := []string{"proposal", "approve", "p-0030", "--fingerprint", "fp-p-0030", tc.flag, "--confirm", "--output", "json"}
		showsCommand(t, m, args)
		if len(f.reqs) != 0 {
			t.Fatal("sudo ran before the answer")
		}
		send(m, "y")
		wantCommands(t, m, f, args)
		contains(t, m, "Stack demo is back on the versions before the update run")
		if len(b.proposalApproves) != 0 || len(b.returns) != 0 {
			t.Fatal("the service was called directly")
		}
	}
}

func TestGoldenProposalsViewRollback(t *testing.T) {
	goldenRollback(t, "proposals.view.rollback", true)
}

func TestGoldenProposalsRollbackChoice(t *testing.T) {
	goldenRollback(t, "proposals.approve.rollback", true, "A")
}

func TestGoldenProposalsRollbackRestore(t *testing.T) {
	goldenRollback(t, "proposals.approve.rollback.restore", false, "A", "d")
}

// goldenRollback draws the open rollback proposal after keys, as root or through sudo.
func goldenRollback(t *testing.T, prefix string, root bool, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := proposalModel(t, lang, rollbackBackend(), root, dim[0], dim[1])
				if !root {
					m.euid = func() int { return 1000 }
					m.root = (&fakeRoot{}).hook()
				}
				send(m, "go:proposals", "enter")
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
