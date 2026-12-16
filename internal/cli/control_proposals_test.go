package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const coupledName = "198.51.100.7:2222"

func exampleProposal(state string) control.StationProposal {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	return control.StationProposal{ID: "h-0123456789abcdef", State: state, Action: "service.restart", Args: []string{"nginx.service"},
		Reason: "new certificate", Submitted: at, Expires: at.Add(control.ProposalLifetime)}
}

func TestControlProposeSendsOneChange(t *testing.T) {
	for _, c := range []struct {
		line []string
		want string
	}{
		{[]string{"updates", "--reason", "monthly"}, `{"host":"` + coupledName + `","updates":true,"reason":"monthly"}`},
		{[]string{"recipe", "restic"}, `{"host":"` + coupledName + `","recipe":"restic"}`},
		{[]string{"recipe", "newer-recipe"}, `{"host":"` + coupledName + `","recipe":"newer-recipe"}`},
		{[]string{"restart-service", "nginx.service"}, `{"host":"` + coupledName + `","restart_service":"nginx.service"}`},
	} {
		useHostFixture(t, 1000)
		svc := startFakeHostService(t, fakeHandlers{control.ControlProposeCommand: func(json.RawMessage) any { return exampleProposal(control.ProposalOpen) }})
		code, stdout, stderr := run(t, append(append([]string{"control", "propose"}, c.line...), "--host", coupledName, "--output", "json")...)
		if code != 0 || !strings.Contains(stderr, "Nothing changes there until an administrator") {
			t.Fatalf("%v: code %d, stderr %q", c.line, code, stderr)
		}
		if got := string(lastRequest(t, svc, control.ControlProposeCommand).Args); got != c.want {
			t.Errorf("%v: args = %s", c.line, got)
		}
		var res struct {
			Host, ID, State string
			Args            []string
		}
		if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Host != coupledName || res.ID != "h-0123456789abcdef" || res.State != "open" || len(res.Args) != 1 {
			t.Errorf("%v: %v, stdout %s", c.line, err, stdout)
		}
	}
}

func TestControlProposeRefusesARecipeThatNeedsAPersonBeforeItIsSent(t *testing.T) {
	useHostFixture(t, 1000)
	svc := startFakeHostService(t, fakeHandlers{})
	code, _, stderr := run(t, "control", "propose", "recipe", "crowdsec", "--host", coupledName)
	if code != 2 || !strings.Contains(stderr, "key in the vault") || svc.count(control.ControlProposeCommand) != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestControlProposalsListsAndWithdraws(t *testing.T) {
	useHostFixture(t, 1000)
	rejected := exampleProposal(control.ProposalRejected)
	rejected.Message = "not now"
	svc := startFakeHostService(t, fakeHandlers{
		control.ControlProposalsCommand: func(json.RawMessage) any {
			return control.StationProposalsResult{Proposals: []control.StationProposal{exampleProposal(control.ProposalOpen), rejected}, More: true}
		},
		control.ControlWithdrawCommand: func(json.RawMessage) any { return exampleProposal(control.ProposalWithdrawn) },
	})
	code, stdout, stderr := run(t, "control", "proposals", "--host", coupledName)
	if code != 0 || !strings.Contains(stderr, "Older proposals") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"h-0123456789abcdef", "open", "rejected", "not now", "service.restart", "nginx.service", "2030-03-04T05:06:07Z"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q: %s", want, stdout)
		}
	}
	code, stdout, stderr = run(t, "control", "withdraw", "h-0123456789abcdef", "--host", coupledName)
	if code != 0 || !strings.Contains(stdout, "withdrawn") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := string(lastRequest(t, svc, control.ControlWithdrawCommand).Args); got != `{"host":"`+coupledName+`","id":"h-0123456789abcdef"}` {
		t.Fatalf("args = %s", got)
	}
}

func TestControlProposalsNeedAHostAndAnAdministrator(t *testing.T) {
	useHostFixture(t, 1000)
	for _, line := range [][]string{{"propose", "updates"}, {"proposals"}, {"withdraw", "h-0123456789abcdef"}} {
		code, _, stderr := run(t, append([]string{"control"}, line...)...)
		if code != 2 || !strings.Contains(stderr, "--host is required") {
			t.Errorf("%v: code %d, stderr %q", line, code, stderr)
		}
	}
	useHostFixture(t, 1001)
	if code, _, stderr := run(t, "control", "proposals", "--host", coupledName); code != 1 || !strings.Contains(stderr, "reserved for administrators") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestControlProposeFailuresNameTheNextStep(t *testing.T) {
	for code, want := range map[string]string{
		control.CodeControlAreaOff:     "sudo qhost area on control",
		control.CodeNotCoupled:         "qhost control hosts",
		control.CodeCoupledReadOnly:    "--role propose",
		control.CodeCoupledUnreachable: "SSH port",
		control.CodeCoupledTimeout:     "Nothing was proposed",
		control.CodeHostKeyMismatch:    "before you trust it",
		control.CodeCoupledRejected:    "was removed there",
		control.CodeCoupledInvalid:     "qhost doctor",
		control.CodeCoupledUnsupported: "Update qhost on that host",
		control.CodeCoupledRefused:     "qhost control proposals --host " + coupledName,
		control.CodeCoupledUnclear:     "before you send it again",
	} {
		var f *cli.Failure
		if err := coupledFailure(control.NewError(code, "what happened"), coupledName); !errors.As(err, &f) || f.Message != "what happened" || !strings.Contains(f.NextStep, want) {
			t.Errorf("%s: %v, next step %q", code, err, f.NextStep)
		}
	}
}
