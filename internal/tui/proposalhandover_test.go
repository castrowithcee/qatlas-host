package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestTheProposalOfAHandoverPointsToTheCommandLine(t *testing.T) {
	b := kindsBackend()
	s := at(30, 15, 0)
	b.proposals = append(b.proposals, control.ProposalInfo{ID: "p-0030", Kind: control.ProposalKindStackHandoverImport, State: control.ProposalOpen, Fingerprint: "fp-p-0030",
		Station: "office", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
	b.proposalContents["p-0030"] = `{"stack":"shop"}`
	m := proposalOpen(t, b, true, stackHoldPauseRow)
	contains(t, m, "stack handover: import", "proposal approve p-0030", "reject")
	send(m, "y")
	if len(b.proposalApproves) != 0 {
		t.Fatalf("approved: %v", b.proposalApproves)
	}
}
