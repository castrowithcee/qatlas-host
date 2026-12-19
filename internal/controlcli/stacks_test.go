package controlcli

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func stacksHost(stacks ...control.StationStack) control.HostEntry {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	for i := range stacks {
		if stacks[i].LastRun == nil && stacks[i].LastResult != "" {
			stacks[i].LastRun = &at
		}
	}
	failing := 0
	for _, s := range stacks {
		if s.State == control.StationStackFailing {
			failing++
		}
	}
	return control.HostEntry{Name: coupledName, State: control.HostReachable, Stacks: control.HostReading[control.HostStacks]{Available: true,
		Value: control.HostStacks{Stacks: stacks, Failing: failing}}}
}

func hostsFake(hosts ...control.HostEntry) fakeBackend {
	return newFake(false, map[string]any{control.HostsCommand: control.HostsResult{AreaOn: true, Hosts: hosts}})
}

func TestHostsShowHowManyStacksAHostHasAndHowManyFail(t *testing.T) {
	h := stacksHost(control.StationStack{Name: "a", State: control.StationStackFailing}, control.StationStack{Name: "b", State: control.StationStackRunning})
	more := stacksHost()
	more.Stacks.Value.More, more.Stacks.Value.Unanswered = true, true
	rows := hostsCollection([]control.HostEntry{h, {Name: "old"}, more}).Rows
	for i, want := range []string{"2, 1 failing", "not available", "0+ (incomplete), 0 failing"} {
		if rows[i]["stacks"] != want {
			t.Errorf("row %d: %q, want %q", i, rows[i]["stacks"], want)
		}
	}
}

func TestStacksListsTheStacksOfAHostAndSaysWhenTheyAreNotAvailable(t *testing.T) {
	h := stacksHost(control.StationStack{Name: "web", Engine: "system", State: control.StationStackFailing, LastResult: "failed",
		Versions: []control.StationStackVersion{{Variable: "APP_VERSION", Version: "1.2.3", Update: "1.2.4"}}})
	code, out, _ := runControl(t, hostsFake(h), terminalOf(), "stacks", "--host", coupledName, "--output", "json")
	for _, want := range []string{`"name":"web"`, `"engine":"system"`, `"state":"failing"`, `APP_VERSION=1.2.3`, `APP_VERSION=1.2.4`, `2030-03-04T05:06:07Z failed`} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("code %d, missing %s in %s", code, want, out)
		}
	}
	old := control.HostEntry{Name: coupledName, State: control.HostReachable}
	code, out, errOut := runControl(t, hostsFake(old), terminalOf(), "stacks", "--host", coupledName)
	if code != 0 || strings.Contains(out, "web") || !strings.Contains(errOut, "not available") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
	if code, _, _ = runControl(t, hostsFake(h), terminalOf(), "stacks", "--host", "other.example"); code == 0 {
		t.Error("a host that is not coupled was listed")
	}
}

func TestTheEngineOfAStackIsTheSystemEngineUnlessItIsAmbiguous(t *testing.T) {
	web := func(engine string) control.StationStack {
		return control.StationStack{Name: "web", Engine: engine, State: control.StationStackRunning}
	}
	for name, tc := range map[string]struct {
		host   control.HostEntry
		engine string
		want   string
	}{
		"system only":   {stacksHost(web("system")), "", "system"},
		"nowhere":       {stacksHost(control.StationStack{Name: "db", Engine: "system", State: "running"}), "", "system"},
		"older host":    {control.HostEntry{Name: coupledName}, "", "system"},
		"given":         {stacksHost(web("system"), web("rootless:alice")), "rootless:alice", "rootless:alice"},
		"several":       {stacksHost(web("system"), web("rootless:alice")), "", ""},
		"rootless only": {stacksHost(web("rootless:alice")), "", ""},
		"not an engine": {stacksHost(web("system")), "alice", ""},
	} {
		b := hostsFake(tc.host)
		args := []string{"propose", "restart-stack", "web", "--host", coupledName}
		if tc.engine != "" {
			args = append(args, "--engine", tc.engine)
		}
		code, _, errOut := runControl(t, b, terminalOf(), args...)
		sent := ""
		for _, a := range *b.asked {
			if strings.HasPrefix(a, control.ControlProposeCommand+" ") {
				sent = a
			}
		}
		if tc.want == "" {
			if code == 0 || sent != "" || !strings.Contains(errOut, "--engine") {
				t.Errorf("%s: code %d, sent %q, %q", name, code, sent, errOut)
			}
			continue
		}
		want := `"stack":"web","engine":"` + tc.want + `","stack_action":"restart"`
		if code != 0 || !strings.Contains(sent, want) {
			t.Errorf("%s: code %d, sent %q, want %s", name, code, sent, want)
		}
	}
}

func TestEveryActionOnAStackIsProposedOnce(t *testing.T) {
	for cmd, action := range map[string]string{"restart-stack": "restart", "update-stack": "update", "deploy-stack": "deploy"} {
		b := hostsFake(stacksHost())
		b.answers[control.ControlProposeCommand] = control.StationStackProposal{ID: "p-0123456789abcdef", State: control.ProposalOpen, Stack: "web", Engine: "system", Action: action}
		code, out, _ := runControl(t, b, terminalOf(), "propose", cmd, "web", "--host", coupledName, "--reason", "why", "--output", "json")
		n := 0
		for _, a := range *b.asked {
			if strings.HasPrefix(a, control.ControlProposeCommand+" ") {
				n++
			}
		}
		if code != 0 || n != 1 || !strings.Contains(out, "stack."+action) || !strings.Contains(b.last(), `"reason":"why"`) {
			t.Errorf("%s: code %d, %d sent, out %s", cmd, code, n, out)
		}
	}
}

func TestAnUnclearStackProposalIsNeverSentAgain(t *testing.T) {
	b := hostsFake(stacksHost())
	b.failures[control.ControlProposeCommand] = control.NewError(control.CodeCoupledUnclear, "was sent, but no valid answer came back")
	code, _, errOut := runControl(t, b, terminalOf(), "propose", "deploy-stack", "web", "--host", coupledName)
	n := 0
	for _, a := range *b.asked {
		if strings.HasPrefix(a, control.ControlProposeCommand+" ") {
			n++
		}
	}
	if code == 0 || n != 1 || !strings.Contains(errOut, "before you send it again") {
		t.Fatalf("code %d, %d sent, %q", code, n, errOut)
	}
}

func TestProposalsOfBothKindsAreListedTogetherAndAnOlderHostKeepsTheFirstList(t *testing.T) {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	list := control.ControlProposalsResult{
		StationProposalsResult: control.StationProposalsResult{Proposals: []control.StationProposal{{ID: "h-aaaa", State: "open", Action: "packages.upgrade", Submitted: at}}},
		StackProposals:         []control.StationStackProposal{{ID: "p-0123456789abcdef", State: "open", Stack: "web", Engine: "rootless:alice", Action: "restart", Submitted: at.Add(time.Hour)}},
	}
	b := newFake(false, map[string]any{control.ControlProposalsCommand: list})
	code, out, _ := runControl(t, b, terminalOf(), "proposals", "--host", coupledName, "--output", "json")
	if code != 0 || strings.Index(out, "p-0123456789abcdef") > strings.Index(out, "h-aaaa") || !strings.Contains(out, `"stack.restart"`) || !strings.Contains(out, "rootless:alice") {
		t.Fatalf("code %d: %s", code, out)
	}
	list.StackProposals, list.StacksUnavailable = nil, true
	b = newFake(false, map[string]any{control.ControlProposalsCommand: list})
	code, out, errOut := runControl(t, b, terminalOf(), "proposals", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, "h-aaaa") || !strings.Contains(errOut, "not available") {
		t.Fatalf("code %d: %s %s", code, out, errOut)
	}
}

func TestWithdrawTakesBothKindsOfIds(t *testing.T) {
	stack := control.StationStackProposal{ID: "p-0123456789abcdef", State: control.ProposalWithdrawn, Stack: "web", Engine: "rootless:alice", Action: "restart"}
	b := newFake(false, map[string]any{control.ControlWithdrawCommand: stack, control.ControlProposalsCommand: control.ControlProposalsResult{
		StackProposals: []control.StationStackProposal{stack}}})
	if code, _, _ := runControl(t, b, terminalOf(), "withdraw", "p-0123456789abcdef", "--host", coupledName); code != 0 ||
		b.last() != control.ControlWithdrawCommand+` {"host":"`+coupledName+`","id":"p-0123456789abcdef","engine":"rootless:alice"}` {
		t.Fatalf("code %d, last %s", code, b.last())
	}
	b = newFake(false, map[string]any{control.ControlWithdrawCommand: control.StationProposal{ID: "h-aaaa", State: control.ProposalWithdrawn}})
	if code, _, _ := runControl(t, b, terminalOf(), "withdraw", "h-aaaa", "--host", coupledName); code != 0 ||
		b.last() != control.ControlWithdrawCommand+` {"host":"`+coupledName+`","id":"h-aaaa"}` {
		t.Fatalf("code %d, last %s", code, b.last())
	}
	// A proposal the list does not show has no engine, so nothing is sent.
	b = newFake(false, map[string]any{control.ControlProposalsCommand: control.ControlProposalsResult{}})
	code, _, errOut := runControl(t, b, terminalOf(), "withdraw", "p-ffffffffffffffff", "--host", coupledName)
	if code == 0 || strings.Contains(strings.Join(*b.asked, "\n"), control.ControlWithdrawCommand) || !strings.Contains(errOut, "qhost control proposals") {
		t.Fatalf("code %d, asked %v, %q", code, *b.asked, errOut)
	}
}
