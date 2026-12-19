package service_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// proposeRestart submits a restart of the first stack of the service as the station id.
func (r *stationRig) proposeRestart(id string, role string, uid uint32) (control.StationStackProposal, error) {
	var st control.StatusResult
	if err := r.call(control.StatusCommand, nil, &st); err != nil {
		r.t.Fatal(err)
	}
	var p control.StationStackProposal
	raw, err := r.ask(uid, role, id, control.StationStackProposeCommand,
		control.StationStackProposeArgs{Stack: st.Engine.Stacks[0].Name, Engine: control.EngineSystem, Action: control.StackActionRestart, Reason: "new certificate"})
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	return p, err
}

func (r *stationRig) proposals(id string) control.StationStackProposalsResult {
	r.t.Helper()
	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, id, control.StationStackProposalsCommand, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	var res control.StationStackProposalsResult
	if err := json.Unmarshal(raw, &res); err != nil {
		r.t.Fatal(err)
	}
	return res
}

func TestOnlyTheRoleProposeAsksAboutProposalsForStacks(t *testing.T) {
	r := startStations(t, "")
	for _, command := range control.StationStackProposalQuestions() {
		_, err := r.ask(exampleStation, control.StationRoleRead, "office", command, nil)
		wantCode(t, err, control.CodeNotAllowed)
	}
	p, err := r.proposeRestart("office", control.StationRolePropose, exampleStationPropose)
	if err != nil || p.State != control.ProposalOpen || p.Action != control.StackActionRestart || p.Reason != "new certificate" {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationStackProposeCommand,
		control.StationStackProposeArgs{Stack: p.Stack, Engine: "", Action: control.StackActionStop}); err == nil {
		t.Error("the action stop was taken")
	}
}

func TestAControlStationSeesAndWithdrawsItsOwnProposalsOnly(t *testing.T) {
	r := startStations(t, "")
	r.writeKeys(control.StationRolePropose, stationLine("office"), stationLine("branch"))
	mine, err := r.proposeRestart("office", control.StationRolePropose, exampleStationPropose)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.proposals("office"); len(got.Proposals) != 1 || got.Proposals[0].ID != mine.ID {
		t.Fatalf("office sees %+v", got)
	}
	if got := r.proposals("branch"); len(got.Proposals) != 0 {
		t.Fatalf("branch sees %+v", got)
	}
	_, err = r.ask(exampleStationPropose, control.StationRolePropose, "branch", control.StationStackWithdrawCommand, control.StationStackWithdrawArgs{ID: mine.ID})
	wantCode(t, err, control.CodeNotFound)
	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationStackWithdrawCommand, control.StationStackWithdrawArgs{ID: mine.ID})
	var p control.StationStackProposal
	if err != nil || json.Unmarshal(raw, &p) != nil || p.State != control.ProposalWithdrawn {
		t.Fatalf("%s, %v", raw, err)
	}
}

func TestTheProposalsOfARemovedStationAreEndedAtTheNextConnection(t *testing.T) {
	r := startStations(t, "")
	if _, err := r.proposeRestart("office", control.StationRolePropose, exampleStationPropose); err != nil {
		t.Fatal(err)
	}
	keys := filepath.Join(r.homes[control.StationRolePropose], ".ssh", "authorized_keys")
	// A key file that cannot be read safely ends nothing.
	if err := os.Chmod(keys, 0o666); err != nil {
		t.Fatal(err)
	}
	_, _ = r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationStackProposalsCommand, nil)
	if err := os.Chmod(keys, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.proposals("office"); len(got.Proposals) != 1 {
		t.Fatalf("a key file in doubt ended the proposals: %+v", got)
	}
	r.writeKeys(control.StationRolePropose, stationLine("branch"))
	_, _ = r.ask(exampleStationPropose, control.StationRolePropose, "branch", control.StationStackProposalsCommand, nil)
	r.writeKeys(control.StationRolePropose, stationLine("office"))
	if got := r.proposals("office"); len(got.Proposals) != 0 {
		t.Fatalf("a station of the same id sees %+v", got)
	}
}
