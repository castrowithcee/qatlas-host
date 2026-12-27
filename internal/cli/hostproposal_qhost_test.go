package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

// qhostProposal starts a host service that holds one proposal of qhost itself, or of a user, to end a session that is over.
func qhostProposal(t *testing.T, own bool) (approved *int, result *control.ProposalResultArgs) {
	t.Helper()
	newChangeFixture(t, 0)
	useControllingTerminal(t, true)
	reg := hostchange.NewRegistry()
	h := hostchange.LoginHost{Proc: t.TempDir(), PID: 1, Sessions: func(context.Context) ([]loginsession.Session, error) { return nil, nil }}
	if err := hostchange.RegisterSessionActions(reg, h); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	info := hostProposalInfo(demoHostProposalID, control.ProposalOpen)
	info.Fingerprint, info.Reason = "fp-one", "Suspicion of a break-in: demo logged in."
	if own {
		info.SubmitterName, info.Origin, info.Suspicion = control.ProposalQhostName, control.ProposalOriginQhost, 3
	}
	approved, result = new(int), &control.ProposalResultArgs{}
	content, _ := json.Marshal(control.ProposalHostChange{Action: "session.end", Args: []string{"demo", "42", "2030-01-02T03:04:05Z"}})
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{
		control.ProposalShowCommand:    func(json.RawMessage) any { return control.ProposalShowResult{ProposalInfo: info, Content: content} },
		control.ProposalApproveCommand: func(json.RawMessage) any { *approved++; return info },
		control.ProposalResultCommand:  func(raw json.RawMessage) any { _ = json.Unmarshal(raw, result); return info },
	})
	return approved, result
}

var applyQhostProposal = []string{"host", "apply", "--proposal", demoHostProposalID, "--fingerprint", "fp-one", "--confirm", "--output", "json"}

func TestAProposalOfQhostWithNothingLeftToChangeIsNoFailure(t *testing.T) {
	approved, result := qhostProposal(t, true)
	code, stdout, stderr := run(t, applyQhostProposal...)
	if o := objectOf(t, stdout); code != 0 || o["result"] != hostchange.ResultUnchanged || !strings.Contains(o["warning"].(string), "has ended already") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if *approved != 1 || !result.Moot || result.Applied || !strings.Contains(result.Message, "nothing to change") {
		t.Fatalf("approved %d, result %+v", *approved, result)
	}
	if !strings.Contains(stderr, "from qhost itself") || !strings.Contains(stderr, "Reason: Suspicion of a break-in") {
		t.Fatalf("stderr %q", stderr)
	}
	// The same proposal of a user fails as before.
	_, result = qhostProposal(t, false)
	code, stdout, _ = run(t, applyQhostProposal...)
	if o := objectOf(t, stdout); code == 0 || o["result"] != hostchange.ResultRefused || result.Moot {
		t.Fatalf("code %d, stdout %q, result %+v", code, stdout, result)
	}
}

func TestProposalShowNamesTheOriginQhost(t *testing.T) {
	qhostProposal(t, true)
	_, stdout, _ := run(t, "proposal", "show", demoHostProposalID, "--output", "json")
	if o := objectOf(t, stdout); o["submitter"] != "qhost itself" || o["origin"] != "qhost" || o["suspicion"] != float64(3) {
		t.Fatalf("show = %q", stdout)
	}
	qhostProposal(t, false)
	_, stdout, _ = run(t, "proposal", "show", demoHostProposalID, "--output", "json")
	if o := objectOf(t, stdout); o["origin"] != nil || o["submitter"] == "qhost itself" {
		t.Fatalf("show = %q", stdout)
	}
}
