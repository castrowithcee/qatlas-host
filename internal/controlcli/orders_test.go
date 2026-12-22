package controlcli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const inventedKey = "SHA256:invented-station-key"

func permitted() control.StationPermissionsResult {
	return control.StationPermissionsResult{Groups: []control.StationPermission{{Group: control.StationGroupServices, Actions: []string{restartAction}}}}
}

func restartFake(own bool, permissions control.StationPermissionsResult, state string) fakeBackend {
	return newFake(own, map[string]any{
		control.ControlPermissionsCommand: permissions,
		control.ControlStationKeyCommand:  control.ControlStationKeyResult{KeyFingerprint: inventedKey},
		control.ControlOrderCommand:       orderAnswer{state},
		control.ControlOrderStatusCommand: orderAnswer{control.StationOrderDone},
		control.ControlProposeCommand:     control.StationProposal{ID: "h-0123456789abcdef", State: control.ProposalOpen, Action: restartAction},
	})
}

// orderAnswer is a StationOrderResult of whatever number was sent; the fake does not echo it.
type orderAnswer struct{ State string }

func (o orderAnswer) MarshalJSON() ([]byte, error) {
	return json.Marshal(control.StationOrderResult{State: o.State})
}

func quicken(t *testing.T) {
	t.Helper()
	poll, wait, long := orderPoll, orderWait, longOrderWait
	orderPoll, orderWait, longOrderWait = time.Millisecond, 100*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { orderPoll, orderWait, longOrderWait = poll, wait, long })
}

func restart(t *testing.T, b fakeBackend, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runControl(t, b, terminalOf(), append([]string{"propose", "restart-service", "nginx.service", "--host", coupledName}, args...)...)
}

func sent(b fakeBackend, command string) (n int) {
	for _, a := range *b.asked {
		if strings.HasPrefix(a, command+" ") {
			n++
		}
	}
	return n
}

func TestRestartRunsDirectlyOnlyWhenPermittedAndConfirmed(t *testing.T) {
	quicken(t)
	b := restartFake(false, permitted(), control.StationOrderRunning)
	code, out, stderr := restart(t, b, "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(stderr, "the group "+control.StationGroupServices) || !strings.Contains(stderr, "runs directly") ||
		!strings.Contains(out, `"run":"direct"`) && !strings.Contains(out, `"run": "direct"`) || !strings.Contains(out, control.StationOrderDone) {
		t.Fatalf("direct: %d\n%s\n%s", code, out, stderr)
	}
	if sent(b, control.ControlOrderCommand) != 1 || sent(b, control.ControlProposeCommand) != 0 || sent(b, control.ControlOrderStatusCommand) != 1 {
		t.Fatalf("asked %v", *b.asked)
	}
	b = restartFake(false, permitted(), control.StationOrderDone)
	code, _, stderr = restart(t, b)
	if code == 0 || !strings.Contains(stderr, "--confirm") || sent(b, control.ControlOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
		t.Fatalf("without --confirm: %d %s %v", code, stderr, *b.asked)
	}
}

func TestRestartAnnouncedAsProposalNeverRunsDirectly(t *testing.T) {
	for name, c := range map[string]struct {
		change func(fakeBackend)
		args   []string
		want   string
	}{
		"no permission": {func(b fakeBackend) { b.answers[control.ControlPermissionsCommand] = control.StationPermissionsResult{} }, nil, "does not permit"},
		"older host": {func(b fakeBackend) {
			b.failures[control.ControlPermissionsCommand] = control.NewError(control.CodeCoupledUnsupported, "older")
		}, nil, "permits no direct run"},
		"older service": {func(b fakeBackend) {
			b.failures[control.ControlPermissionsCommand] = control.NewError(control.CodeUnknownCommand, "unknown")
		}, nil, "permits no direct run"},
		"asked for": {func(fakeBackend) {}, []string{"--as-proposal"}, "--as-proposal"},
	} {
		b := restartFake(false, permitted(), control.StationOrderDone)
		c.change(b)
		code, out, stderr := restart(t, b, append([]string{"--confirm", "--output", "json"}, c.args...)...)
		if code != 0 || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "as a proposal") || !strings.Contains(out, "proposal") ||
			sent(b, control.ControlOrderCommand) != 0 || sent(b, control.ControlProposeCommand) != 1 {
			t.Errorf("%s: %d\n%s\n%s\n%v", name, code, out, stderr, *b.asked)
		}
		if lacking := name != "asked for"; !strings.Contains(out, inventedKey) || strings.Contains(stderr, "permission add <id> "+control.StationGroupServices+" --key "+inventedKey) != lacking {
			t.Errorf("%s: the key of the station: %s\n%s", name, out, stderr)
		}
	}
}

func TestAllowedShowsTheKeyOfAHostThatDoesNotAnswer(t *testing.T) {
	b := restartFake(false, control.StationPermissionsResult{}, "")
	code, out, _ := runControl(t, b, terminalOf(), "allowed", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, inventedKey) || !strings.Contains(out, "none") {
		t.Fatalf("nothing permitted: %d %s", code, out)
	}
	for _, failure := range []string{control.CodeCoupledUnreachable, control.CodeCoupledUnsupported} {
		b.failures[control.ControlPermissionsCommand] = control.NewError(failure, "no answer")
		code, out, stderr := runControl(t, b, terminalOf(), "allowed", "--host", coupledName, "--output", "json")
		if code == 0 || !strings.Contains(out, inventedKey) || !strings.Contains(out, "unknown") || !strings.Contains(stderr, "no answer") {
			t.Errorf("%s: %d %s %s", failure, code, out, stderr)
		}
	}
}

func TestRestartByAnAgentIsAProposal(t *testing.T) {
	b := restartFake(false, permitted(), control.StationOrderDone)
	root := &cobra.Command{Use: "qhost"}
	program, err := cobracli.New(root, cobracli.Options{Version: "test", Redactor: &redact.Redactor{}})
	if err != nil {
		t.Fatal(err)
	}
	group := &cobra.Command{Use: "control"}
	group.AddCommand(Commands(program, Env{Choose: func(*cobra.Command, string) (Backend, error) { return b, nil }, Terminal: terminalOf()})...)
	root.AddCommand(group)
	var out, errOut strings.Builder
	code := program.Execute([]string{"control", "propose", "restart-service", "nginx.service", "--host", coupledName, "--agent", "--confirm"}, &out, &errOut)
	if code != 0 || sent(b, control.ControlOrderCommand) != 0 || sent(b, control.ControlProposeCommand) != 1 || !strings.Contains(errOut.String(), "agent") {
		t.Fatalf("%d %s %v", code, errOut.String(), *b.asked)
	}
}

func TestRestartBecomesAProposalWhenTheHostChangedItsMind(t *testing.T) {
	for _, code := range []string{control.CodeOrderNotPermitted, control.CodeOrderNeedsApproval, control.CodeCoupledUnsupported} {
		b := restartFake(false, permitted(), "")
		b.failures[control.ControlOrderCommand] = control.NewError(code, "changed")
		exit, out, stderr := restart(t, b, "--confirm", "--output", "json")
		if exit != 0 || !strings.Contains(stderr, "as a proposal instead") || !strings.Contains(out, "proposal") || sent(b, control.ControlProposeCommand) != 1 {
			t.Errorf("%s: %d\n%s\n%s", code, exit, out, stderr)
		}
	}
}

func TestRestartRefusedOrderRunsNothingElse(t *testing.T) {
	for _, code := range []string{control.CodeOrderInvalid, control.CodeOrderExpired, control.CodeOrderRefused, control.CodeOrderBusy, control.CodeOrderUnavailable} {
		b := restartFake(false, permitted(), "")
		b.failures[control.ControlOrderCommand] = control.NewError(code, "why it was refused")
		exit, _, stderr := restart(t, b, "--confirm")
		if exit == 0 || !strings.Contains(stderr, "why it was refused") || sent(b, control.ControlProposeCommand)+sent(b, control.ControlOrderStatusCommand) != 0 {
			t.Errorf("%s: %d %s %v", code, exit, stderr, *b.asked)
		}
	}
}

func TestRestartUnclearAsksAndNeverSendsAgain(t *testing.T) {
	quicken(t)
	lost := func(b fakeBackend) {
		b.failures[control.ControlOrderCommand] = control.NewError(control.CodeOrderUnclear, "lost")
	}
	for name, c := range map[string]struct {
		change func(fakeBackend)
		want   string
		ok     bool
	}{
		"ends done": {lost, control.StationOrderDone, true},
		"number used": {func(b fakeBackend) {
			b.failures[control.ControlOrderCommand] = control.NewError(control.CodeOrderUsed, "used")
		}, control.StationOrderDone, true},
		"host never knows it": {func(b fakeBackend) {
			lost(b)
			b.failures[control.ControlOrderStatusCommand] = control.NewError(control.CodeOrderUnknown, "none")
		}, control.StationOrderUnclear, false},
		"still running": {func(b fakeBackend) {
			b.answers[control.ControlOrderStatusCommand] = orderAnswer{control.StationOrderRunning}
		}, control.StationOrderRunning, false},
		"failed": {func(b fakeBackend) {
			b.answers[control.ControlOrderStatusCommand] = orderAnswer{control.StationOrderFailed}
		}, control.StationOrderFailed, false},
	} {
		b := restartFake(false, permitted(), control.StationOrderRunning)
		c.change(b)
		code, out, stderr := restart(t, b, "--confirm", "--output", "json")
		if (code == 0) != c.ok || !strings.Contains(out, c.want) || sent(b, control.ControlOrderCommand) != 1 || sent(b, control.ControlProposeCommand) != 0 {
			t.Errorf("%s: %d\n%s\n%s\n%v", name, code, out, stderr, *b.asked)
		}
	}
}

func TestOwnStationRunsDirectlyWithoutSudo(t *testing.T) {
	quicken(t)
	b := restartFake(true, permitted(), control.StationOrderDone)
	code, out, stderr := restart(t, b, "--confirm", "--output", "json")
	if code != 0 || sent(b, control.ControlOrderCommand) != 1 || !strings.Contains(out, "direct") {
		t.Fatalf("%d\n%s\n%s", code, out, stderr)
	}
	code, out, _ = runControl(t, b, terminalOf(), "allowed", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, control.StationGroupServices) {
		t.Fatalf("allowed: %d %s", code, out)
	}
	code, out, _ = runControl(t, b, terminalOf(), "order", "0123456789abcdef0123456789abcdef", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, control.StationOrderDone) {
		t.Fatalf("order: %d %s", code, out)
	}
}
