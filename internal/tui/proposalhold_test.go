package tui

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	stackHoldPauseRow  = 3
	stackHoldResumeRow = 4
)

// stackHoldBackend adds two stack-hold proposals below those of kindsBackend: pausing the stack demo and resuming it
// after a failed rollback. The stack is paused by a rollback and not paused by the operator.
func stackHoldBackend() *fakeBackend {
	b := kindsBackend()
	pause := &control.PauseInfo{Since: at(29, 3, 12), Run: "20261029T031000Z-0000000a", Reason: "rollback of demo failed"}
	st := control.StackStatus{Name: "demo", Paused: pause, Findings: []control.FindingInfo{}}
	b.status = control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{st}}}
	info := func(id string, hour int) control.ProposalInfo {
		s := at(30, hour, 0)
		return control.ProposalInfo{ID: id, Kind: control.ProposalKindStackHold, State: control.ProposalOpen, Fingerprint: "fp-" + id,
			SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)}
	}
	b.proposals = append(b.proposals, info("p-0020", 15), info("p-0021", 14))
	content := func(action string) string {
		raw, _ := json.Marshal(control.ProposalStackHold{Stack: "demo", Action: action, Reason: "freeze before the release",
			Base: control.HoldBase(action, st)})
		return string(raw)
	}
	b.proposalContents["p-0020"] = content(control.HoldActionPause)
	b.proposalContents["p-0021"] = content(control.HoldActionResume)
	return b
}

func TestHoldViewShowsTheEffectInPlainWords(t *testing.T) {
	b := stackHoldBackend()
	m := proposalOpen(t, b, true, stackHoldPauseRow)
	contains(t, m, "stack hold", "stack: demo", "action: pause", "freeze before the release",
		"Stack demo: the maintenance window starts no more runs of it until someone unpauses it", "approve", "reject")
	if len(b.proposalActs) != 0 || slices.Contains(b.actions(), "pause:demo") {
		t.Fatalf("something changed: %v %v", b.proposalActs, b.actions())
	}
	m = proposalOpen(t, stackHoldBackend(), true, stackHoldResumeRow)
	contains(t, m, "action: resume", "rollback of demo failed", "Nothing is started")
}

func TestHoldApproveRunsTheActionAndKeepsTheResult(t *testing.T) {
	b := stackHoldBackend()
	m := proposalOpen(t, b, true, stackHoldPauseRow)
	send(m, "A")
	contains(t, m, "Approve proposal p-0020 and run pause on the stack demo?")
	if slices.Contains(b.actions(), "pause:demo") || len(b.proposalApproves) != 0 {
		t.Fatal("something changed before the answer")
	}
	send(m, "y")
	want := []string{"proposalshow:p-0020", "proposalshow:p-0020", "proposalapprove:p-0020", "pause:demo", "proposalresult:p-0020", "proposalshow:p-0020"}
	if got := b.actions(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
		t.Fatalf("results %+v", b.proposalResults)
	}
	contains(t, m, "pause is done on the stack demo")
}

func TestHoldResumeCallsResume(t *testing.T) {
	b := stackHoldBackend()
	m := proposalOpen(t, b, true, stackHoldResumeRow)
	send(m, "A", "y")
	if !slices.Contains(b.actions(), "resume:demo") || len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
		t.Fatalf("calls %v results %+v", b.actions(), b.proposalResults)
	}
}

func TestHoldCannotBeApprovedWhenTheMarkChangedOrTheStackIsGone(t *testing.T) {
	b := stackHoldBackend()
	b.status.Engine.Stacks[0].OperatorPause = &control.HoldInfo{Since: at(30, 20, 0)}
	m := proposalOpen(t, b, true, stackHoldPauseRow)
	contains(t, m, "changed since the proposal was submitted")
	send(m, "A")
	if len(b.proposalApproves) != 0 || slices.Contains(b.actions(), "pause:demo") {
		t.Fatalf("an approval went through: %v", b.actions())
	}
	b = stackHoldBackend()
	b.status.Engine.Stacks = nil
	m = proposalOpen(t, b, true, stackHoldPauseRow)
	contains(t, m, "does not exist")
	send(m, "A")
	if len(b.proposalApproves) != 0 {
		t.Fatal("an approval went through")
	}
}

func TestHoldWithoutRootAsksToRunTheCommandThroughSudo(t *testing.T) {
	b := stackHoldBackend()
	m := proposalOpen(t, b, false, stackHoldPauseRow)
	send(m, "A")
	contains(t, m, "Approve proposal p-0020 and run pause on the stack demo?", "proposal approve p-0020 --fingerprint fp-p-0020 --confirm")
}

func TestGoldenProposalsViewStackHold(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := proposalModel(t, lang, stackHoldBackend(), true, dim[0], dim[1])
				send(m, "go:proposals")
				for range stackHoldResumeRow {
					send(m, "down")
				}
				send(m, "enter")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "proposals.view.hold."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
