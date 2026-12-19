package hostservice

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// olderHost answers as a host of an earlier release: the questions about stacks are not allowed.
func olderHost(p proposing) func(string) []byte {
	host := asHost(p)
	return func(line string) []byte {
		if strings.Contains(line, `"station.stack.`) {
			return []byte(`{"v":1,"ok":false,"error":{"code":"not-allowed","message":"x"}}` + "\n")
		}
		return host(line)
	}
}

func TestAnOlderHostKeepsTheListOfItsProposalsAndTakesNoProposalForAStack(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, olderHost(startProposing(t, "office")), nil)
	f.propose(t, control.ControlProposeArgs{Host: f.name, Updates: true})
	var list control.ControlProposalsResult
	if err := f.env.do(control.ControlProposalsCommand, control.ControlProposalsArgs{Host: f.name}, &list); err != nil ||
		len(list.Proposals) != 1 || !list.StacksUnavailable || len(list.StackProposals) != 0 || len(list.Merged()) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	err := f.env.do(control.ControlProposeCommand, control.ControlProposeArgs{Host: f.name, Stack: "web", StackAction: control.StackActionRestart}, nil)
	wantCode(t, err, control.CodeCoupledUnsupported)
	if !strings.Contains(err.Error(), "stacks") {
		t.Errorf("text = %v", err)
	}
	err = f.env.do(control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: f.name, ID: "p-0123456789abcdef", Engine: "system"}, nil)
	wantCode(t, err, control.CodeCoupledUnsupported)
}

func TestAChangeOfAStackIsCheckedBeforeAnythingIsSent(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, olderHost(startProposing(t, "office")), nil)
	for _, a := range map[string]control.ControlProposeArgs{
		"action":  {Host: f.name, Stack: "web", StackAction: "stop"},
		"name":    {Host: f.name, Stack: "../web", StackAction: control.StackActionDeploy},
		"engine":  {Host: f.name, Stack: "web", Engine: "alice", StackAction: control.StackActionDeploy},
		"two":     {Host: f.name, Stack: "web", StackAction: control.StackActionDeploy, Updates: true},
		"no name": {Host: f.name, Engine: "system", StackAction: control.StackActionDeploy, Updates: true},
	} {
		wantCode(t, f.env.do(control.ControlProposeCommand, a, nil), control.CodeInvalid)
	}
	wantCode(t, f.env.do(control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: f.name, ID: "p-0123456789abcdef", Engine: "x"}, nil), control.CodeInvalid)
	if n := proposalLines(f.host); n != 0 {
		t.Errorf("%d questions about proposals were sent", n)
	}
}
