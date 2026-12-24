package profileoffer

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// decided says for every building block which actions the order of a control station may make without an approval, with
// arguments that pass. A new block needs a line here, after a look at what its steps do.
var decided = map[string]map[string][]string{
	"admin":    nil,
	"ssh":      nil,
	"firewall": nil,
	"updates":  {hostchange.ActionUpdatesAutoSetup: autoArgs(false)},
	"recipes":  {hostchange.ActionRecipeInstall: {"tmux"}},
	"areas":    {hostchange.ActionAreaOn: {"deploy"}},
}

func autoArgs(reboot bool) []string {
	return hostchange.AutoSetupArgs(hostchange.AutoSetupRequest{Select: pkgmgr.SelectSecurity, Reboot: reboot, Days: []string{"mon"}, Zone: "UTC", Install: true})
}

func TestEveryBlockAndActionThatIsNotDecidedNeedsAnApproval(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(decided)), slices.Sorted(slices.Values(profile.BlockNames())); !slices.Equal(got, want) {
		t.Fatalf("the blocks are %v, decided are %v", want, got)
	}
	ids := hostchange.Default().IDs()
	for block, actions := range decided {
		for id := range actions {
			if !slices.Contains(ids, id) {
				t.Errorf("%s: no action %s", block, id)
			}
		}
		for _, id := range ids {
			args, want := actions[id]
			c := Change{Block: block, Step: profile.Step{Action: id, Args: args}}
			if got := c.CheckDirect() == nil; got != want {
				t.Errorf("%s of %s: direct %v, want %v", id, block, got, want)
			}
			for name, c := range map[string]Change{
				"deadline": {Block: block, RevertAfter: "10m", Step: c.Step},
				"password": {Block: block, Step: profile.Step{Action: id, Args: args, Password: true}},
				"keys":     {Block: block, Step: profile.Step{Action: id, Args: args, Keys: []string{"demo"}}},
				"port":     {Block: block, Step: profile.Step{Action: id, Args: args, Port: &profile.PortUse{}}},
			} {
				if c.CheckDirect() == nil {
					t.Errorf("%s of %s with a %s runs without an approval", id, block, name)
				}
			}
		}
	}
	for _, id := range DirectActions() {
		if area, _, _ := strings.Cut(id, "."); slices.Contains([]string{"user", "group", "ssh", "firewall", "vpn", "control", "file", "host"}, area) {
			t.Errorf("%s runs without an approval", id)
		}
	}
}

func TestTheArgumentsDecideToo(t *testing.T) {
	for _, c := range []struct {
		block string
		step  profile.Step
	}{
		{"updates", profile.Step{Action: hostchange.ActionUpdatesAutoSetup, Args: autoArgs(true)}},
		{"recipes", profile.Step{Action: hostchange.ActionRecipeInstall, Args: []string{"docker"}}},
		{"recipes", profile.Step{Action: hostchange.ActionRecipeInstall, Args: []string{"tailscale"}}},
		{"recipes", profile.Step{Action: hostchange.ActionRecipeInstall, Args: []string{"crowdsec"}}},
		{"recipes", profile.Step{Action: hostchange.ActionRecipeInstall, Args: []string{"traefik", hostchange.OptionEnableDeploy}}},
		{"recipes", profile.Step{Action: hostchange.ActionRecipeTakeOver, Args: []string{"tmux"}}},
		{"areas", profile.Step{Action: hostchange.ActionAreaOn, Args: []string{"deploy", hostchange.OptionEnableDeploy}}},
	} {
		if (Change{Block: c.block, Step: c.step}).CheckDirect() == nil {
			t.Errorf("%s %v runs without an approval", c.step.Action, c.step.Args)
		}
	}
}
