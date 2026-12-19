package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func source(engine string, private bool, names []string, err error) StackSource {
	return StackSource{Engine: engine, Private: private, Ask: func(context.Context) (res control.StationStacksResult, _ error) {
		for _, n := range names {
			res.Stacks = append(res.Stacks, control.StationStack{Name: n, Engine: "system", State: control.StationStackRunning})
		}
		return res, err
	}}
}

func TestStacksOfAllDeployServicesAreJoinedAndAMissingOneIsTold(t *testing.T) {
	got, _ := Stacks(context.Background(), []StackSource{
		source("system", false, []string{"web", "db"}, nil),
		source("rootless:alice", false, []string{"web"}, nil),
		source("rootless:carol", false, nil, errors.New("not running")),
	})
	if len(got.Stacks) != 3 || !got.Unanswered || got.Stacks[1].Engine != "rootless:alice" || got.Stacks[2].Engine != "system" {
		t.Fatalf("%+v", got)
	}
}

func TestAnInstanceThatDoesNotAnswerStationsLeavesNoTrace(t *testing.T) {
	for name, s := range map[string]StackSource{
		"switched off":    source("rootless:bob", true, nil, control.ErrStationsOff()),
		"private is down": source("rootless:bob", true, nil, errors.New("not running")),
		"right just lost": source("rootless:bob", false, nil, control.ErrStationsOff()),
	} {
		if got, err := Stacks(context.Background(), []StackSource{s}); err != nil || len(got.Stacks) != 0 || got.Stacks == nil || got.Unanswered || got.More {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAHostWithoutDeployServicesHasNoStacks(t *testing.T) {
	if got, err := Stacks(context.Background(), nil); err != nil || got.Stacks == nil || len(got.Stacks) != 0 || got.Unanswered {
		t.Fatalf("%+v", got)
	}
}

func TestBothRolesMayAskForTheStacks(t *testing.T) {
	for _, role := range []string{control.StationRoleRead, control.StationRolePropose} {
		h := &fakeHost{}
		answers := serveRole(t, h, role, question(control.StationStacksCommand)+`{"v":1,"question":"station.stacks","args":{"engine":"system"}}`+"\n")
		if len(answers) != 2 || !answers[0].OK || answers[1].Error == nil || answers[1].Error.Code != control.CodeBadRequest || len(h.asked) != 1 {
			t.Fatalf("%s: %+v, asked %v", role, answers, h.asked)
		}
	}
}

func TestAStationThatIsNoLongerCoupledIsRefused(t *testing.T) {
	for _, private := range []bool{false, true} {
		s := source("rootless:alice", private, nil, control.ErrNotAllowed())
		s.Call = func(context.Context, string, any) (json.RawMessage, error) { return nil, control.ErrNotAllowed() }
		_, err := Stacks(context.Background(), []StackSource{source("system", true, nil, nil), s})
		_, listErr := StackProposals(context.Background(), control.StationStackProposalsCommand, nil, []StackSource{s})
		// What an instance of a user who is no administrator says about the station counts for nothing.
		if refused := !private; (err != nil) != refused || (listErr != nil) != refused {
			t.Errorf("private %v: %v, %v", private, err, listErr)
		}
	}
}
