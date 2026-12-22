package controlcli

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stackFake permits every action on the stack web of the system engine and keeps its orders as done.
func stackFake(actions ...string) fakeBackend {
	return newFake(false, map[string]any{
		control.ControlStationKeyCommand: control.ControlStationKeyResult{KeyFingerprint: inventedKey},
		control.ControlStackAllowedCommand: control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{
			{Engine: control.EngineSystem, Stack: "web", Actions: actions, Containers: []string{"web-app-1", "web-db-1"}}}},
		control.ControlStackOrderCommand:       orderAnswer{control.StationOrderRunning},
		control.ControlStackOrderStatusCommand: orderAnswer{control.StationOrderDone},
		control.ControlProposeCommand:          control.StationStackProposal{ID: "p-0123456789abcdef", State: control.ProposalOpen},
	})
}

func allStackActions() fakeBackend { return stackFake(control.GrantActions...) }

func TestActionsOnStacksRunDirectlyWherePermitted(t *testing.T) {
	quicken(t)
	for _, c := range []struct {
		args          []string
		action, order string
	}{
		{[]string{"restart-stack", "web"}, control.GrantActionStackRestart, `"action":"stack.restart"`},
		{[]string{"update-stack", "web"}, control.GrantActionUpdateRun, `"action":"update.run"`},
		{[]string{"restart-container", "web", "web-db-1"}, control.GrantActionContainerRestart, `"container":"web-db-1"`},
		{[]string{"check-stack", "web"}, control.GrantActionUpdateCheck, `"action":"update.check"`},
	} {
		b := allStackActions()
		code, out, stderr := propose(t, b, append(c.args, "--confirm")...)
		if code != 0 || !strings.Contains(stderr, "runs directly") || !strings.Contains(out, c.action) || sent(b, control.ControlStackOrderCommand) != 1 ||
			sent(b, control.ControlProposeCommand) != 0 || !strings.Contains(strings.Join(*b.asked, "\n"), c.order) {
			t.Errorf("%q: %d\n%s\n%s\n%v", c.args, code, out, stderr, *b.asked)
		}
		b = allStackActions()
		if code, _, stderr := propose(t, b, c.args...); code == 0 || !strings.Contains(stderr, "--confirm") ||
			sent(b, control.ControlStackOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
			t.Errorf("%q without --confirm: %d %s", c.args, code, stderr)
		}
	}
}

func TestWithoutPermissionAStackActionIsProposedOrNotRun(t *testing.T) {
	for name, edit := range map[string]func(fakeBackend){
		"nothing permitted": func(b fakeBackend) {
			b.answers[control.ControlStackAllowedCommand] = control.StationStackAllowedResult{}
		},
		"earlier release": func(b fakeBackend) {
			b.failures[control.ControlStackAllowedCommand] = control.NewError(control.CodeCoupledUnsupported, "unsupported")
		},
	} {
		for _, cmd := range []string{"restart-stack", "update-stack"} {
			b := allStackActions()
			edit(b)
			code, _, stderr := propose(t, b, cmd, "web", "--confirm")
			if code != 0 || !strings.Contains(stderr, "is sent as a proposal") || sent(b, control.ControlStackOrderCommand) != 0 || sent(b, control.ControlProposeCommand) != 1 {
				t.Errorf("%s %s: %d %s", name, cmd, code, stderr)
			}
			b = allStackActions()
			edit(b)
			if code, _, stderr := propose(t, b, cmd, "web", "--confirm", "--direct-only"); code == 0 || !strings.Contains(stderr, "nothing was sent") ||
				sent(b, control.ControlStackOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
				t.Errorf("%s %s --direct-only: %d %s", name, cmd, code, stderr)
			}
		}
		for _, args := range [][]string{{"restart-container", "web", "web-db-1"}, {"check-stack", "web"}} {
			b := allStackActions()
			edit(b)
			code, _, stderr := propose(t, b, append(args, "--confirm")...)
			if code == 0 || !strings.Contains(stderr, "cannot be proposed") || !strings.Contains(stderr, "grant add --station <id> --key "+inventedKey) ||
				sent(b, control.ControlStackOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
				t.Errorf("%s %q: %d %s", name, args, code, stderr)
			}
		}
	}
}

func TestARefusedStackOrderIsNotTurnedIntoAProposal(t *testing.T) {
	b := allStackActions()
	b.failures[control.ControlStackOrderCommand] = control.NewError(control.CodeOrderNotPermitted, "not permitted")
	code, _, stderr := propose(t, b, "restart-stack", "web", "--confirm")
	if code == 0 || !strings.Contains(stderr, "nothing ran") || !strings.Contains(stderr, "--as-proposal") || sent(b, control.ControlProposeCommand) != 0 {
		t.Errorf("%d %s", code, stderr)
	}
}

func TestALostAnswerToAStackOrderIsUnclearAndNeverRepeated(t *testing.T) {
	quicken(t)
	b := allStackActions()
	b.failures[control.ControlStackOrderCommand] = errors.New("connection lost")
	b.failures[control.ControlStackOrderStatusCommand] = errors.New("connection lost")
	code, out, stderr := propose(t, b, "restart-stack", "web", "--confirm")
	if code == 0 || !strings.Contains(out, control.StationOrderUnclear) || !strings.Contains(stderr, "do not send it again") || !strings.Contains(stderr, "--engine system") ||
		sent(b, control.ControlStackOrderCommand) != 1 || sent(b, control.ControlProposeCommand) != 0 {
		t.Errorf("%d\n%s\n%s", code, out, stderr)
	}
}

func TestAnAcceptedStackOrderWhosePermissionIsGoneFails(t *testing.T) {
	quicken(t)
	b := allStackActions()
	b.answers[control.ControlStackOrderStatusCommand] = control.StationOrderResult{State: control.StationOrderFailed, Reason: control.OrderReasonRefused}
	// The fake does not echo the number, so the state is taken from the answer to the status.
	code, _, stderr := propose(t, b, "check-stack", "web", "--confirm")
	if code == 0 || !strings.Contains(stderr, "permission is gone") {
		t.Errorf("%d %s", code, stderr)
	}
}

func TestAContainerIsOneTheHostNames(t *testing.T) {
	for _, args := range [][]string{{"restart-container", "web"}, {"restart-container", "web", "other-1"}} {
		b := allStackActions()
		code, _, stderr := propose(t, b, append(args, "--confirm")...)
		if code != 2 || !strings.Contains(stderr, "web-app-1, web-db-1") || sent(b, control.ControlStackOrderCommand) != 0 {
			t.Errorf("%q: %d %s", args, code, stderr)
		}
	}
}

func TestAnAgentNeverRunsAnActionOnAStack(t *testing.T) {
	for _, c := range []struct {
		args      []string
		proposals int
	}{{[]string{"restart-stack", "web"}, 1}, {[]string{"update-stack", "web"}, 1}, {[]string{"restart-container", "web", "web-db-1"}, 0}, {[]string{"check-stack", "web"}, 0}} {
		b := allStackActions()
		args := append([]string{"propose"}, append(c.args, "--host", coupledName, "--confirm", "--agent")...)
		_, _, stderr := runControl(t, b, terminalOf(), args...)
		if !strings.Contains(stderr, "agent") || sent(b, control.ControlStackOrderCommand) != 0 || sent(b, control.ControlProposeCommand) != c.proposals {
			t.Errorf("%q: %s %v", c.args, stderr, *b.asked)
		}
	}
}

func TestOrderListsBothKindsAndAsksTheEngineOfAStackOrder(t *testing.T) {
	number := strings.Repeat("b", 32)
	b := newFake(false, map[string]any{
		control.ControlOrdersCommand: control.StationOrdersResult{Orders: []control.StationOrder{
			{Number: strings.Repeat("a", 32), Action: restartAction, Args: []string{"nginx.service"}, State: control.StationOrderDone}}},
		control.ControlStackOrdersCommand: control.StationStackOrdersResult{More: true, Unanswered: true, Orders: []control.StationOrder{
			{Number: number, Action: control.GrantActionStackRestart, Args: []string{"rootless:alice", "web"}, State: control.StationOrderFailed}}},
		control.ControlStackOrderStatusCommand: control.StationOrderResult{Number: number, State: control.StationOrderDone},
	})
	code, out, stderr := runControl(t, b, terminalOf(), "order", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, "rootless:alice") || !strings.Contains(out, "nginx.service") ||
		!strings.Contains(stderr, "did not answer") || !strings.Contains(stderr, "left out") {
		t.Errorf("list: %d\n%s\n%s", code, out, stderr)
	}
	b.failures[control.ControlOrderStatusCommand] = control.NewError(control.CodeOrderUnknown, "unknown")
	code, out, stderr = runControl(t, b, terminalOf(), "order", number, "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, control.StationOrderDone) || !strings.Contains(strings.Join(*b.asked, "\n"), `"engine":"rootless:alice"`) {
		t.Errorf("status: %d\n%s\n%s", code, out, stderr)
	}
	b.failures[control.ControlStackOrdersCommand] = control.NewError(control.CodeCoupledUnsupported, "unsupported")
	if code, _, stderr := runControl(t, b, terminalOf(), "order", "--host", coupledName); code != 0 || strings.Contains(stderr, "unsupported") {
		t.Errorf("earlier release: %d %s", code, stderr)
	}
}

func TestAllowedNamesWhatRunsOnStacks(t *testing.T) {
	b := allStackActions()
	code, out, stderr := runControl(t, b, terminalOf(), "allowed", "--host", coupledName, "--output", "json")
	if code != 0 || !strings.Contains(out, "web (system): stack.restart") || !strings.Contains(out, `"some"`) {
		t.Errorf("%d\n%s\n%s", code, out, stderr)
	}
}
