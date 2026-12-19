package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const exampleProposalID = "p-0123456789abcdef"

// proposalSource is a deploy service that answers every question with answer, or with err.
func proposalSource(engine string, private bool, answer any, err error, asked *[]string) StackSource {
	return StackSource{Engine: engine, Private: private, Call: func(_ context.Context, command string, _ any) (json.RawMessage, error) {
		if asked != nil {
			*asked = append(*asked, engine+" "+command)
		}
		raw, _ := json.Marshal(answer)
		return raw, err
	}}
}

func exampleProposal(state string) control.StationStackProposal {
	now := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
	return control.StationStackProposal{ID: exampleProposalID, State: state, Stack: "web", Action: control.StackActionUpdate,
		Reason: "a\x1b[31m reason", Submitted: now, Expires: now.Add(time.Hour), Message: "/srv/example"}
}

func TestAProposalGoesToTheServiceOfItsEngineAlone(t *testing.T) {
	var asked []string
	sources := []StackSource{proposalSource("system", false, exampleProposal(control.ProposalOpen), nil, &asked),
		proposalSource("rootless:alice", false, exampleProposal(control.ProposalOpen), nil, &asked)}
	raw, err := StackProposals(context.Background(), control.StationStackProposeCommand,
		control.StationStackProposeArgs{Stack: "web", Engine: "rootless:alice", Action: control.StackActionUpdate}, sources)
	var p control.StationStackProposal
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Engine != "rootless:alice" || strings.ContainsRune(p.Reason, 0x1b) || p.Message != "" ||
		len(asked) != 1 || asked[0] != "rootless:alice "+control.StationStackProposeCommand {
		t.Fatalf("%s, %v, asked %v", raw, err, asked)
	}
}

func TestAnUnknownOrSwitchedOffEngineAnswersLikeAnUnknownStack(t *testing.T) {
	propose := control.StationStackProposeArgs{Stack: "web", Engine: "rootless:bob", Action: control.StackActionRestart}
	withdraw := control.StationStackWithdrawArgs{Engine: "rootless:bob", ID: exampleProposalID}
	missing := control.NewError(control.CodeNoSuchStack, "this instance has no such stack /srv/x")
	noProposal := control.NewError(control.CodeNotFound, "/var/lib/x")
	for name, sources := range map[string][]StackSource{
		"unknown engine": nil,
		"switched off":   {proposalSource("rootless:bob", true, nil, control.ErrStationsOff(), nil)},
		"no such stack":  {proposalSource("rootless:bob", true, nil, missing, nil)},
	} {
		_, err := StackProposals(context.Background(), control.StationStackProposeCommand, propose, sources)
		var e *control.Error
		if !errors.As(err, &e) || e.Code != control.CodeNoSuchStack {
			t.Fatalf("%s: %v", name, err)
		}
		if got := refusal(control.StationStackProposeCommand, e); got.Error.Message != noSuchStackText {
			t.Errorf("%s: %q", name, got.Error.Message)
		}
	}
	for name, sources := range map[string][]StackSource{
		"unknown engine": nil,
		"switched off":   {proposalSource("rootless:bob", true, nil, control.ErrStationsOff(), nil)},
		"not found":      {proposalSource("rootless:bob", true, nil, noProposal, nil)},
	} {
		_, err := StackProposals(context.Background(), control.StationStackWithdrawCommand, withdraw, sources)
		var e *control.Error
		if !errors.As(err, &e) || e.Code != control.CodeNotFound || refusal(control.StationStackWithdrawCommand, e).Error.Message != noSuchProposal {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestWhatNoServiceAcceptsIsRefusedBeforeTheEngineIsLookedAt(t *testing.T) {
	for name, a := range map[string]control.StationStackProposeArgs{
		"action": {Stack: "web", Engine: "rootless:nobody", Action: control.StackActionStop},
		"stack":  {Stack: "../web", Engine: "rootless:nobody", Action: control.StackActionRestart},
		"reason": {Stack: "web", Engine: "rootless:nobody", Action: control.StackActionRestart, Reason: strings.Repeat("a", 501)},
	} {
		_, err := StackProposals(context.Background(), control.StationStackProposeCommand, a, nil)
		var e *control.Error
		if !errors.As(err, &e) || e.Code != control.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAnAnswerThatIsNoProposalLeavesTheOutcomeOpen(t *testing.T) {
	bad := exampleProposal(control.ProposalOpen)
	bad.ID = "/etc/passwd"
	for name, s := range map[string]StackSource{"not a proposal": proposalSource("system", false, bad, nil, nil),
		"no answer": proposalSource("system", false, nil, errors.New("closed"), nil)} {
		_, err := StackProposals(context.Background(), control.StationStackProposeCommand,
			control.StationStackProposeArgs{Stack: "web", Engine: "system", Action: control.StackActionRestart}, []StackSource{s})
		var e *control.Error
		if err == nil || errors.As(err, &e) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheListJoinsTheServicesAndHidesWhatDoesNotAnswerStations(t *testing.T) {
	old, young := exampleProposal(control.ProposalOpen), exampleProposal(control.ProposalRejected)
	young.ID, young.Submitted = "p-fedcba9876543210", old.Submitted.Add(time.Hour)
	sources := []StackSource{
		proposalSource("system", false, control.StationStackProposalsResult{Proposals: []control.StationStackProposal{old}}, nil, nil),
		proposalSource("rootless:alice", false, control.StationStackProposalsResult{Proposals: []control.StationStackProposal{young}}, nil, nil),
		proposalSource("rootless:bob", true, nil, control.ErrStationsOff(), nil),
		proposalSource("rootless:carol", false, nil, errors.New("not running"), nil),
	}
	raw, err := StackProposals(context.Background(), control.StationStackProposalsCommand, nil, sources)
	var res control.StationStackProposalsResult
	if err != nil || json.Unmarshal(raw, &res) != nil || len(res.Proposals) != 2 || res.Proposals[0].ID != young.ID || res.Proposals[0].Engine != "rootless:alice" ||
		res.Proposals[0].Message != "/srv/example" || res.Proposals[1].Message != "" || !res.Unanswered {
		t.Fatalf("%s, %v", raw, err)
	}
}

func TestTheQuestionsAboutProposalsForStacksAreDecodedStrictly(t *testing.T) {
	for name, line := range map[string]string{
		"station":  asked(control.StationStackProposeCommand, `{"stack":"web","engine":"system","action":"restart","station":"other"}`),
		"command":  asked(control.StationStackProposeCommand, `{"stack":"web","engine":"system","action":"restart","command":"id"}`),
		"withdraw": asked(control.StationStackWithdrawCommand, `{"engine":"system","id":"`+exampleProposalID+`","uid":0}`),
		"none":     question(control.StationStackProposeCommand),
		"list":     asked(control.StationStackProposalsCommand, `{}`),
	} {
		h := &fakeHost{}
		answers := serveRole(t, h, control.StationRolePropose, line)
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeBadRequest || len(h.asked) != 0 {
			t.Errorf("%s: answers %+v, asked %v", name, answers, h.asked)
		}
	}
}

func TestAPrivateServiceThatCannotBeReachedIsAnUnknownEngine(t *testing.T) {
	for _, private := range []bool{true, false} {
		_, err := StackProposals(context.Background(), control.StationStackProposeCommand,
			control.StationStackProposeArgs{Stack: "web", Engine: "rootless:alice", Action: control.StackActionRestart},
			[]StackSource{proposalSource("rootless:alice", private, nil, errors.Join(ErrNotConnected, errors.New("closed")), nil)})
		var e *control.Error
		if unknown := errors.As(err, &e) && e.Code == control.CodeNoSuchStack; unknown != private {
			t.Errorf("private %v: %v", private, err)
		}
	}
}

func TestTheRoleReadAsksNoDeployServiceAboutAProposal(t *testing.T) {
	h := &fakeHost{}
	for _, engine := range []string{"system", "rootless:alice"} {
		answers := serveRole(t, h, control.StationRoleRead, asked(control.StationStackProposeCommand, `{"stack":"web","engine":"`+engine+`","action":"restart"}`))
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeNotAllowed || len(h.asked) != 0 {
			t.Errorf("%s: %+v, asked %v", engine, answers, h.asked)
		}
	}
}
