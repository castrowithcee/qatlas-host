package controlcli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// directFake is a coupled host that permits every group a station can order and answers an order with res.
func directFake(res control.StationOrderResult) fakeBackend {
	b := restartFake(false, control.StationPermissionsResult{Groups: []control.StationPermission{
		{Group: control.StationGroupUpdates, Actions: []string{upgradeAction}}, {Group: control.StationGroupRecipes, Actions: []string{installAction}}}}, "")
	b.answers[control.ControlOrderCommand] = control.StationOrderResult{State: control.StationOrderRunning}
	b.answers[control.ControlOrderStatusCommand] = res
	return b
}

func propose(t *testing.T, b fakeBackend, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runControl(t, b, terminalOf(), append([]string{"propose"}, append(args, "--host", coupledName, "--output", "json")...)...)
}

func TestUpdatesAndRecipesRunDirectlyWherePermitted(t *testing.T) {
	quicken(t)
	for _, c := range []struct {
		args        []string
		res         control.StationOrderResult
		order       string
		ok          bool
		out, stderr string
	}{
		{[]string{"updates"}, control.StationOrderResult{State: control.StationOrderDone, RestartNeeded: true}, `"updates":"all"`, true, `"restart_needed"`, "needs a restart"},
		{[]string{"recipe", "tmux"}, control.StationOrderResult{State: control.StationOrderDone}, `"recipe":"tmux"`, true, "tmux", "runs directly"},
		{[]string{"recipe", "caddy"}, control.StationOrderResult{State: control.StationOrderDone, Ports: []string{"80/tcp", "443/tcp"}}, `"recipe":"caddy"`, true, "443/tcp", "The order opened nothing"},
		{[]string{"recipe", "caddy"}, control.StationOrderResult{State: control.StationOrderFailed, Reason: control.OrderReasonChanged}, `"recipe":"caddy"`, false, control.OrderReasonChanged, "--as-proposal"},
		{[]string{"recipe", "caddy"}, control.StationOrderResult{State: control.StationOrderFailed, Reason: control.OrderReasonRefused}, `"recipe":"caddy"`, false, control.OrderReasonRefused, "nothing was changed"},
	} {
		b := directFake(c.res)
		code, out, stderr := propose(t, b, append(c.args, "--confirm")...)
		if (code == 0) != c.ok || !strings.Contains(out, c.out) || !strings.Contains(stderr, c.stderr) || !strings.Contains(stderr, "runs directly") ||
			sent(b, control.ControlOrderCommand) != 1 || sent(b, control.ControlProposeCommand) != 0 || !strings.Contains(strings.Join(*b.asked, "\n"), c.order) {
			t.Errorf("%q: %d\n%s\n%s\n%v", c.args, code, out, stderr, *b.asked)
		}
		b = directFake(c.res)
		if code, _, stderr := propose(t, b, c.args...); code == 0 || !strings.Contains(stderr, "--confirm") || sent(b, control.ControlOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
			t.Errorf("%q without --confirm: %d %s", c.args, code, stderr)
		}
	}
}

func TestThePortsOfARecipeAreNamedBeforeItIsSent(t *testing.T) {
	b := directFake(control.StationOrderResult{})
	if _, _, stderr := propose(t, b, "recipe", "caddy"); !strings.Contains(stderr, "caddy needs 80/tcp, 443/tcp open on "+coupledName) {
		t.Errorf("direct: %s", stderr)
	}
	if _, _, stderr := propose(t, b, "recipe", "caddy", "--as-proposal"); !strings.Contains(stderr, "caddy needs 80/tcp, 443/tcp open on "+coupledName) {
		t.Errorf("proposal: %s", stderr)
	}
}

func TestUpdatesAndRecipesStayProposalsWithoutTheirGroup(t *testing.T) {
	services := permitted()
	for _, c := range []struct {
		args       []string
		permission control.StationPermissionsResult
		want       string
	}{
		{[]string{"updates"}, services, "permission add <id> updates --key " + inventedKey},
		{[]string{"recipe", "tmux"}, services, "permission add <id> recipes --key " + inventedKey},
		{[]string{"recipe", "docker"}, control.StationPermissionsResult{Groups: []control.StationPermission{{Group: "recipes", Actions: []string{installAction}}}}, "always needs an approval"},
		{[]string{"recipe", "demo-unknown"}, control.StationPermissionsResult{Groups: []control.StationPermission{{Group: "recipes", Actions: []string{installAction}}}}, "always needs an approval"},
	} {
		b := restartFake(false, c.permission, "")
		code, _, stderr := propose(t, b, append(c.args, "--confirm")...)
		if code != 0 || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "as a proposal") || sent(b, control.ControlOrderCommand) != 0 || sent(b, control.ControlProposeCommand) != 1 {
			t.Errorf("%q: %d %s %v", c.args, code, stderr, *b.asked)
		}
	}
}

func TestUpdateVariantsAndRecipeSettingsAreSentAsAsked(t *testing.T) {
	quicken(t)
	groups := control.StationPermissionsResult{Groups: []control.StationPermission{
		{Group: control.StationGroupUpdates, Actions: []string{upgradeAction, securityAction, refreshAction}},
		{Group: control.StationGroupRecipes, Actions: []string{installAction, configureAction}}}}
	for _, c := range []struct {
		args            []string
		order, proposal string
	}{
		{[]string{"updates", "--refresh"}, `"updates":"refresh"`, `"refresh":true`},
		{[]string{"updates", "--security"}, `"updates":"security"`, ""},
		{[]string{"recipe", "caddy", "acme-email="}, `"settings":["acme-email="]`, `"settings":["acme-email="]`},
		{[]string{"recipe", "caddy", "acme-email=", "--configure"}, `"configure":true`, `"configure":true`},
	} {
		for _, direct := range []bool{true, false} {
			b := restartFake(false, groups, control.StationOrderRunning)
			args := append(c.args, "--confirm")
			command, want := control.ControlOrderCommand, c.order
			if !direct {
				args, command, want = append(args, "--as-proposal"), control.ControlProposeCommand, c.proposal
			}
			code, out, stderr := propose(t, b, args...)
			if want == "" {
				if code == 0 || !strings.Contains(stderr, "nothing was sent") || sent(b, control.ControlOrderCommand)+sent(b, control.ControlProposeCommand) != 0 {
					t.Errorf("%q: %d %s %v", args, code, stderr, *b.asked)
				}
				continue
			}
			if code != 0 || sent(b, command) != 1 || !strings.Contains(strings.Join(*b.asked, "\n"), want) {
				t.Errorf("%q: %d %s %s %v", args, code, out, stderr, *b.asked)
			}
		}
	}
}

func TestSecurityUpdatesNeverBecomeAProposal(t *testing.T) {
	quicken(t)
	for _, b := range []fakeBackend{restartFake(false, permitted(), ""), directFake(control.StationOrderResult{})} {
		b.failures[control.ControlOrderCommand] = control.NewError(control.CodeOrderNotPermitted, "not permitted")
		if code, _, stderr := propose(t, b, "updates", "--security", "--confirm"); code == 0 || !strings.Contains(stderr, "nothing was sent") || sent(b, control.ControlProposeCommand) != 0 {
			t.Errorf("%d %s %v", code, stderr, *b.asked)
		}
	}
}

func TestASettingThatCannotBeSentIsRefusedBeforeAnything(t *testing.T) {
	for _, args := range [][]string{
		{"recipe", "netbird", "setup-key=invented"}, {"recipe", "caddy", "colour=blue"}, {"recipe", "caddy", "--configure"},
	} {
		b := directFake(control.StationOrderResult{})
		code, _, stderr := propose(t, b, append(args, "--confirm")...)
		if code == 0 || !strings.Contains(stderr, "sudo qhost software") || strings.Contains(stderr, "invented") || len(*b.asked) != 0 {
			t.Errorf("%q: %d %s %v", args, code, stderr, *b.asked)
		}
	}
}

func TestAValueThatLooksLikeAnOptionOrHoldsASpaceStaysOneValue(t *testing.T) {
	quicken(t)
	mail := "-ops" + string('@') + "example.org"
	for _, c := range []struct {
		args []string
		sent string
	}{
		{[]string{"recipe", "caddy", "acme-email=" + mail, "--configure"}, `"settings":["acme-email=` + mail + `"]`},
		{[]string{"recipe", "fail2ban", "ignoreip=192.0.2.10 192.0.2.11"}, `"settings":["ignoreip=192.0.2.10 192.0.2.11"]`},
	} {
		b := directFake(control.StationOrderResult{})
		code, _, stderr := propose(t, b, append(c.args, "--confirm")...)
		if all := strings.Join(*b.asked, "\n"); code != 0 || !strings.Contains(all, c.sent) {
			t.Errorf("%q: %d %s %s", c.args, code, stderr, all)
		}
	}
}
