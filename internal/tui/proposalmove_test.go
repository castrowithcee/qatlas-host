package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	moveProposalWebRow  = 3
	moveProposalDataRow = 4
)

// addMoveProposals adds two source-move proposals below those of kindsBackend: one whose project publishes
// port 443 and one that publishes only a port of its own.
func addMoveProposals(b *fakeBackend) {
	info := func(id string, hour int) control.ProposalInfo {
		s := at(30, hour, 0)
		return control.ProposalInfo{ID: id, Kind: control.ProposalKindSourceMove, State: control.ProposalOpen, Fingerprint: "fp-" + id,
			SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)}
	}
	b.proposals = append(b.proposals, info("p-0015", 15), info("p-0016", 14))
	content := func(c control.ProposalSourceMove) string {
		raw, _ := json.Marshal(c)
		return string(raw)
	}
	b.proposalContents["p-0015"] = content(control.ProposalSourceMove{Path: "/srv/example/web", Into: "/srv/stacks", Target: "/srv/stacks/web",
		Stack: "web", Ports: []int{80, 443}, Running: 2, Base: "base-one"})
	b.proposalContents["p-0016"] = content(control.ProposalSourceMove{Path: "/srv/example/data", Into: "/srv/stacks", Target: "/srv/stacks/data",
		Stack: "data", Ports: []int{9000}, Running: 1, Base: "base-two"})
}

func moveProposalBackend() *fakeBackend {
	b := kindsBackend()
	addMoveProposals(b)
	return b
}

func TestMoveViewNamesTheStackTheStopAndThePortHint(t *testing.T) {
	b := moveProposalBackend()
	m := proposalOpen(t, b, true, moveProposalWebRow)
	containsFlat(t, m, "move into a source", "stack: web", "/srv/example/web", "/srv/stacks/web",
		"The project web moves from /srv/example/web into the source /srv/stacks", "stopped for a short time",
		"publishes port 80 or 443", "Other stacks that are reached through it", "approve", "reject")
	if len(b.proposalActs) != 0 {
		t.Fatalf("something changed: %v", b.proposalActs)
	}

	m = proposalOpen(t, moveProposalBackend(), true, moveProposalDataRow)
	containsFlat(t, m, "stack: data", "stopped for a short time")
	if strings.Contains(flat(m.render()), "publishes port 80 or 443") {
		t.Fatalf("the hint on the web ports shows for a project without them:\n%s", m.render())
	}
}

func TestMoveViewWithoutRootOffersTheKeys(t *testing.T) {
	m := proposalOpen(t, moveProposalBackend(), false, moveProposalWebRow)
	containsFlat(t, m, "move into a source", "publishes port 80 or 443", "approve", "reject")
}

func TestMoveApproveRunsTheCommandWithTheFingerprintShown(t *testing.T) {
	for name, root := range map[string]bool{"root": true, "no root": false} {
		t.Run(name, func(t *testing.T) {
			b := moveProposalBackend()
			m, f := sudoProposalOpen(t, i18n.English, b, moveProposalWebRow, map[string]string{
				"proposal approve": `{"path":"/srv/example/web","into":"/srv/stacks","target":"/srv/stacks/web","project":"web","result":"moved","moved":true}`})
			if root {
				m.euid = func() int { return 0 }
			}
			send(m, "y")
			args := approveArgsOf("p-0015")
			says(t, m, "Approve proposal p-0015 and move the project web now?", "publishes port 80 or 443")
			showsCommand(t, m, args)
			if len(f.reqs) != 0 {
				t.Fatalf("sudo ran before the answer: %+v", f.reqs)
			}
			send(m, "y")
			wantCommands(t, m, f, args)
			if got := b.actions(); slices.ContainsFunc(got, func(a string) bool {
				return strings.HasPrefix(a, "proposalapprove") || strings.HasPrefix(a, "proposalresult")
			}) {
				t.Fatalf("the service was called directly: %v", got)
			}
			contains(t, m, "The project web is moved into the source")
		})
	}
}

func TestMoveApproveCancelRunsNothingAndAFailureIsShown(t *testing.T) {
	b := moveProposalBackend()
	m, f := sudoProposalOpen(t, i18n.English, b, moveProposalWebRow, nil)
	send(m, "y", "n")
	if len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("requests %+v", f.reqs)
	}
	f.stderr = "qhost: invalid-request: the folder or the source is not in the state the proposal was submitted with; nothing was applied\n"
	f.runErr = exitCode(t, "2")
	send(m, "y", "y")
	contains(t, m, "Qatlas Host reported: the folder or the source is not in the state")
}

func TestGoldenProposalsViewMove(t *testing.T) {
	goldenKindsWith(t, "proposals.view.move", moveProposalWebRow, addMoveProposals)
}
