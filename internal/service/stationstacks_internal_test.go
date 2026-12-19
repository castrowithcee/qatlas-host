package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

func TestTheStateOfAStackIsOneWord(t *testing.T) {
	hold := &control.HoldInfo{}
	ok := control.StackStatus{Deployed: "c0ffee", LastRun: engine.ResultSucceeded}
	with := func(f func(*control.StackStatus)) control.StackStatus { st := ok; f(&st); return st }
	for name, tc := range map[string]struct {
		st   control.StackStatus
		want string
	}{
		"deployed":       {ok, control.StationStackRunning},
		"never deployed": {control.StackStatus{}, control.StationStackNotDeployed},
		"run":            {with(func(s *control.StackStatus) { s.ActiveRun, s.Paused = "r", &control.PauseInfo{} }), control.StationStackBusy},
		"backup":         {with(func(s *control.StackStatus) { s.Busy = "backup" }), control.StationStackBusy},
		"rollback pause": {with(func(s *control.StackStatus) {
			s.Paused, s.LastRun = &control.PauseInfo{}, engine.ResultRollbackFailed
		}), control.StationStackBlocked},
		"removed":         {with(func(s *control.StackStatus) { s.Removed = true }), control.StationStackRemoved},
		"stopped":         {with(func(s *control.StackStatus) { s.Stopped, s.Failure = hold, &control.FailureInfo{} }), control.StationStackStopped},
		"container":       {with(func(s *control.StackStatus) { s.Failure, s.OperatorPause = &control.FailureInfo{}, hold }), control.StationStackFailing},
		"http check":      {with(func(s *control.StackStatus) { s.NotReady = hold }), control.StationStackFailing},
		"failed run":      {with(func(s *control.StackStatus) { s.LastRun = engine.ResultFailed }), control.StationStackFailing},
		"local changes":   {with(func(s *control.StackStatus) { s.Findings = []control.FindingInfo{{Kind: engine.FindingLocalChanges}} }), control.StationStackBlocked},
		"operator pause":  {with(func(s *control.StackStatus) { s.OperatorPause = hold }), control.StationStackPaused},
		"pinned":          {with(func(s *control.StackStatus) { s.Pinned = hold }), control.StationStackRunning},
		"waits to deploy": {with(func(s *control.StackStatus) { s.Pending = "beef" }), control.StationStackPending},
	} {
		if got := stationStackState(tc.st); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestAStackOfAControlStationHoldsVersionsAndNoTextOfTheHost(t *testing.T) {
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	state := engine.StackState{
		LastRun: &engine.RunRecord{Started: started, Result: engine.ResultFailed, Error: "example-error /srv/example"},
		Updates: &engine.UpdateCheck{Items: []engine.UpdateItem{
			{Variable: "APP_VERSION", Image: "registry.example.test/app", Current: "1.2.3", Selected: "1.3.0", MajorAvailable: "2.0.0", Status: engine.UpdateAvailable},
			{Variable: "DB_VERSION", Image: "registry.example.test/db", Current: "16", Selected: "16", Status: engine.UpdateCurrent, Error: "example-error"},
			{Variable: "WEB_VERSION", Image: "registry.example.test/web", Current: "registry.example.test/web:1.0.0", Status: "error"},
		}},
	}
	st := control.StackStatus{Name: "web", Deployed: "c0ffee", LastRun: engine.ResultFailed,
		Findings: []control.FindingInfo{{Kind: engine.FindingDiff, Detail: "example-error /srv/example"}}}
	got := control.StationStacksResult{Stacks: []control.StationStack{stationStack(st, state)}}.Checked(control.EngineSystem)
	raw, err := json.Marshal(got.Stacks[0])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"name":"web","engine":"system","state":"failing","versions":[{"variable":"APP_VERSION","version":"1.2.3","update":"1.3.0"},` +
		`{"variable":"DB_VERSION","version":"16"}],"last_result":"failed","last_run":"2026-01-02T03:04:05Z"}`
	if string(raw) != want {
		t.Errorf("got %s\nwant %s", raw, want)
	}
	for _, s := range []string{"registry.example.test", "example-error", "/srv", "c0ffee", "2.0.0"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("the answer holds %q", s)
		}
	}
}

func TestTheAnswerAboutAProposalHoldsNoTextOfAFailure(t *testing.T) {
	for state, wantMessage := range map[string]string{control.ProposalFailed: "", control.ProposalApplied: "", control.ProposalRejected: "not now"} {
		o := proposals.Owned{ProposalShowResult: control.ProposalShowResult{
			ProposalInfo: control.ProposalInfo{ID: "p-0123456789abcdef", State: state, Message: "not now"},
			Content:      json.RawMessage(`{"stack":"web","action":"restart"}`)}}
		if state == control.ProposalFailed {
			o.Message = "/srv/example/stacks/web: no such file"
		}
		p, err := stationStackProposal(o)
		if err != nil || p.Message != wantMessage {
			t.Errorf("%s: %+v, %v", state, p, err)
		}
	}
}

func TestOnlyAControlStationProposesAnUpdateAndOnlyWhenOneIsOffered(t *testing.T) {
	check := &engine.UpdateCheck{Items: []engine.UpdateItem{{Variable: "APP_VERSION", Current: "1.0.0", Selected: "1.1.0", Status: engine.UpdateAvailable}}}
	h := &proposalHooks{stackKnown: func(string) bool { return true }}
	h.updateBase = func(string) (*engine.UpdateCheck, string, error) { return check, "c0ffee", nil }
	content := json.RawMessage(`{"stack":"web","action":"update"}`)
	station := proposals.WithSubmitter(context.Background(), proposals.Submitter{UID: 4301, Station: "office"})
	user := proposals.WithSubmitter(context.Background(), proposals.Submitter{UID: 4100})
	if _, err := h.normalizeStackAction(station, content); err != nil {
		t.Errorf("station with an update offered: %v", err)
	}
	if _, err := h.normalizeStackAction(user, content); err == nil {
		t.Error("a user of the host proposed an update")
	}
	check.Items[0].Status = engine.UpdateCurrent
	if _, err := h.normalizeStackAction(station, content); err == nil {
		t.Error("an update was proposed with none offered")
	}
}
