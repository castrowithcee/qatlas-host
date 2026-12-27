package tui

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stackActionFirstRow is the row of the first of the proposals below those of kindsBackend, one per action, in the order of
// control.StackActions.
const stackActionFirstRow = 3

// stackActionBackend adds one open stack-action proposal per action below those of kindsBackend, for the stack demo.
func stackActionBackend() *fakeBackend {
	b := kindsBackend()
	b.status = control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "demo", Findings: []control.FindingInfo{}}}}}
	for i, action := range control.StackActions {
		id := "p-00" + string(rune('2'+i/10)) + string(rune('0'+i%10))
		s := at(30, 15-i, 0)
		b.proposals = append(b.proposals, control.ProposalInfo{ID: id, Kind: control.ProposalKindStackAction, State: control.ProposalOpen,
			Fingerprint: "fp-" + id, SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
		raw, _ := json.Marshal(control.ProposalStackAction{Stack: "demo", Action: action, Reason: "after the import"})
		b.proposalContents[id] = string(raw)
	}
	return b
}

func TestActionViewShowsTheEffectInPlainWords(t *testing.T) {
	want := map[string]string{
		control.StackActionStart:   "last rollout",
		control.StackActionStop:    "It is offline until",
		control.StackActionRestart: "briefly unavailable",
		control.StackActionDeploy:  "a run starts at the commit",
		control.StackActionCancel:  "ROLLED BACK",
	}
	for i, action := range control.StackActions {
		t.Run(action, func(t *testing.T) {
			b := stackActionBackend()
			m := proposalOpen(t, b, true, stackActionFirstRow+i)
			contains(t, m, "stack action", "stack: demo", "action: "+action, "after the import", want[action], "approve", "reject")
			if len(b.proposalActs) != 0 || slices.Contains(b.actions(), action+":demo") {
				t.Fatalf("something changed: %v %v", b.proposalActs, b.actions())
			}
		})
	}
}

func TestActionApproveRunsTheActionAndKeepsTheResult(t *testing.T) {
	for i, action := range control.StackActions {
		t.Run(action, func(t *testing.T) {
			call := action + ":demo"
			if action == control.StackActionStart {
				call = "recreate:demo" // the approval names that containers may be created anew
			}
			b := stackActionBackend()
			m := proposalOpen(t, b, true, stackActionFirstRow+i)
			send(m, "y")
			contains(t, m, "and run "+action+" on the stack demo?")
			if slices.Contains(b.actions(), call) || len(b.proposalApproves) != 0 {
				t.Fatal("something changed before the answer")
			}
			send(m, "y")
			acts := b.actions()
			if !slices.Contains(acts, call) || len(b.proposalApproves) != 1 ||
				len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
				t.Fatalf("calls %v results %+v", acts, b.proposalResults)
			}
			if slices.Index(acts, call) < slices.Index(acts, "proposalapprove:"+b.proposals[stackActionFirstRow+i].ID) {
				t.Fatalf("the action ran before the approval: %v", acts)
			}
			contains(t, m, "Ran "+action+" on the stack demo.")
		})
	}
}

func TestActionCannotBeApprovedWhenTheStackIsGone(t *testing.T) {
	b := stackActionBackend()
	b.status.Engine.Stacks = nil
	m := proposalOpen(t, b, true, stackActionFirstRow)
	contains(t, m, "does not exist")
	send(m, "y")
	if len(b.proposalApproves) != 0 {
		t.Fatal("an approval went through")
	}
}

func TestActionWithoutRootAsksToRunTheCommandThroughSudo(t *testing.T) {
	b := stackActionBackend()
	m := proposalOpen(t, b, false, stackActionFirstRow)
	send(m, "y")
	contains(t, m, "and run start on the stack demo?", "proposal approve p-0020 --fingerprint fp-p-0020 --confirm")
}

func TestGoldenProposalsViewStackAction(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := proposalModel(t, lang, stackActionBackend(), true, dim[0], dim[1])
				send(m, "go:proposals")
				for range stackActionFirstRow + len(control.StackActions) - 1 {
					send(m, "down")
				}
				send(m, "enter")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "proposals.view.action."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// updateActionBackend has one open update proposal of a control station for the stack demo, as its only one below those
// of kindsBackend, and a stored check that offers a version for it.
func updateActionBackend(offered bool) *fakeBackend {
	b := stackActionBackend()
	b.proposals = b.proposals[:stackActionFirstRow]
	s := at(30, 5, 0)
	b.proposals = append(b.proposals, control.ProposalInfo{ID: "p-0040", Kind: control.ProposalKindStackAction, State: control.ProposalOpen,
		Fingerprint: "fp-p-0040", SubmitterUID: 4301, SubmitterName: "qhost-control-propose", Station: "office", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
	b.proposalContents["p-0040"] = `{"stack":"demo","action":"update"}`
	status := "current"
	if offered {
		status = "update"
	}
	b.updates = control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "demo", Items: []control.UpdateInfo{
		{Variable: "APP_VERSION", Current: "1.4.2", Selected: "1.5.0", Status: status}}}}}
	return b
}

func TestUpdateActionShowsTheVersionsAndRunsTheUpdateOfTheStackAlone(t *testing.T) {
	b := updateActionBackend(true)
	m := proposalOpen(t, b, true, stackActionFirstRow)
	contains(t, m, "control station office", "within its update rule", "APP_VERSION: 1.4.2 -> 1.5.0")
	send(m, "y")
	send(m, "y")
	if len(b.updateArgs) != 1 || b.updateArgs[0].Version != "" || !slices.Equal(b.updateArgs[0].Stacks, []string{"demo"}) ||
		len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
		t.Fatalf("update %+v, results %+v", b.updateArgs, b.proposalResults)
	}
}

func TestUpdateActionCannotBeApprovedWithoutAnOfferedUpdate(t *testing.T) {
	b := updateActionBackend(false)
	m := proposalOpen(t, b, true, stackActionFirstRow)
	contains(t, m, "offers no update")
	send(m, "y")
	if len(b.proposalApproves) != 0 || len(b.updateArgs) != 0 {
		t.Fatal("an approval went through")
	}
}

func TestProposalListNamesTheControlStationOfAStackProposal(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "control station office", i18n.German: "Leitstelle office"} {
		m := proposalModel(t, lang, updateActionBackend(true), true, 120, 41)
		send(m, "go:proposals")
		contains(t, m, want)
	}
}
