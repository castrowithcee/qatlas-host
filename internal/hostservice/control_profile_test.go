package hostservice

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

func profileFor(f coupledFixture, text string) control.ProfileProposeArgs {
	return control.ProfileProposeArgs{Hosts: []string{f.name}, Layer: "role", Profile: text, Reason: "web hosts", Confirm: true}
}

func TestAProfileOfTheHostServiceArrivesOnACoupledHostAndShowsItsState(t *testing.T) {
	host := startProposing(t, "office")
	f := startCoupled(t, true, control.StationRolePropose, asHost(host), nil)
	var res control.ProfileProposeResult
	if err := f.env.do(control.ControlProfileProposeCommand, profileFor(f, offeredProfile), &res); err != nil {
		t.Fatal(err)
	}
	if res.Format != 1 || len(res.Hosts) != 1 || res.Hosts[0].State != control.ProfileHostSubmitted {
		t.Fatalf("result = %+v", res)
	}
	var list control.ControlProposalsResult
	if err := f.env.do(control.ControlProposalsCommand, control.ControlProposalsArgs{Host: f.name}, &list); err != nil {
		t.Fatal(err)
	}
	if all := list.Merged(); len(all) != 1 || all[0].ID != res.Hosts[0].ID || all[0].State != control.ProposalOpen || all[0].Profile == nil || all[0].Profile.Layer != "role" {
		t.Fatalf("list = %+v", all)
	}
}

func TestTheOtherHostDecidesAboutARecipeAndTheLogNamesNoContent(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, asHost(startProposing(t, "office")), nil)
	var res control.ProfileProposeResult
	if err := f.env.do(control.ControlProfileProposeCommand, profileFor(f, "format: 1\nrecipes: [a-newer-recipe]\n"), &res); err != nil || res.Hosts[0].State != control.ProfileHostRefused {
		t.Fatalf("an unknown recipe: %+v, %v", res, err)
	}
	entry := f.env.entries(t)[0].Entry
	if entry.Action != auditlog.OperationControlProfile || entry.Station != "" || *entry.ClientUID != 4100 {
		t.Errorf("entry = %+v", entry)
	}
	noSecretInLog(t, f.env, "web hosts", "automatic", "a-newer-recipe", f.host.Address)
}

func TestTheHostServiceSendsNoProfileThatDoesNotFit(t *testing.T) {
	const marker = "zz-marker"
	f := startCoupled(t, true, control.StationRolePropose, always("x\n"), nil)
	for name, text := range map[string]string{
		"password":          "format: 1\nadmin:\n  user: demo\n  password: " + marker + "\n",
		"control character": offeredProfile + "#\x1b[2J\n",
		"unknown entry":     "format: 1\nother: " + marker + "\n",
	} {
		err := f.env.do(control.ControlProfileProposeCommand, profileFor(f, text), nil)
		wantCode(t, err, control.CodeInvalid)
		noSecretInLog(t, f.env, marker)
		if sent := proposalLines(f.host); sent != 0 {
			t.Errorf("%s: %d questions reached the host", name, sent)
		}
	}
	off := startCoupled(t, false, control.StationRolePropose, always("x\n"), nil)
	wantCode(t, off.env.do(control.ControlProfileProposeCommand, profileFor(off, offeredProfile), nil), control.CodeControlAreaOff)
}

// Who may only propose must not reach an order through the command that proposes.
func TestTheCommandThatProposesSendsNoOrder(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, always("broken\n"), nil)
	a := profileFor(f, offeredProfile)
	a.Direct = a.Hosts
	wantCode(t, f.env.do(control.ControlProfileProposeCommand, a, nil), control.CodeBadRequest)
	wantCode(t, f.env.do(control.ControlProfileAssignCommand, a, nil), control.CodeNotRoot)
}
