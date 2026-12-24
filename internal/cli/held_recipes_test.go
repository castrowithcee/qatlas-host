package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestTheInstallOfAContainerRecipeNamesTheLimitItGoesOver(t *testing.T) {
	useCollectionActions(t, nil, recipe.NewState(), "")
	known := []control.StackStatus{{Name: "shop"}}
	f := startFakeService(t, fakeHandlers{
		control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{Stacks: known}}
		},
		control.StackLimitsShowCommand: func(raw json.RawMessage) any {
			var a control.StackLimitsShowArgs
			_ = json.Unmarshal(raw, &a)
			return control.StackLimitsResult{Over: []control.StackLimitOver{{Limit: control.StackLimitStacks, Max: 20, Count: 20 + a.Adding}}}
		},
	})
	const over = "This goes over the limit of stacks in total (21, at most 20)"
	for _, args := range []string{"software install caddy", "software install web-host proxy=caddy", "host apply recipe.install caddy"} {
		if code, _, stderr := run(t, strings.Fields(args)...); code != 2 || strings.Count(stderr, over) != 1 {
			t.Errorf("%s: %d %s", args, code, stderr)
		}
	}
	if code, _, stderr := run(t, "software", "install", "caddy", "--confirm"); code != 0 || !strings.Contains(stderr, over) {
		t.Errorf("confirmed: %d %s", code, stderr)
	}
	asked := f.count(control.StackLimitsShowCommand)
	known = append(known, control.StackStatus{Name: "caddy"})
	for _, args := range []string{"software install caddy", "software install fail2ban"} {
		if code, _, stderr := run(t, strings.Fields(args)...); code != 2 || strings.Contains(stderr, "limit") {
			t.Errorf("%s brings no new stack: %d %s", args, code, stderr)
		}
	}
	if n := f.count(control.StackLimitsShowCommand); n != asked {
		t.Errorf("the limits were asked %d times without a new stack", n-asked)
	}
}

func TestProfileApplyNamesTheLimitItsRecipeGoesOver(t *testing.T) {
	_, steps := useDrift(t, 0)
	(*steps)[0].Action, (*steps)[0].Args = hostchange.ActionRecipeInstall, []string{"caddy"}
	h := heldHandlers()
	h[control.StackLimitsShowCommand] = func(json.RawMessage) any {
		return control.StackLimitsResult{Over: []control.StackLimitOver{{Limit: control.StackLimitStacks, Max: 1, Count: 2}}}
	}
	startFakeService(t, h)
	if code, _, stderr := run(t, "profile", "apply"); code == 0 || !strings.Contains(stderr, "stacks in total (2, at most 1)") {
		t.Fatalf("profile apply: %d %s", code, stderr)
	}
}
