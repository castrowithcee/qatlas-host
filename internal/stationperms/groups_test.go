package stationperms_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// grouped is what a control station may ever run without an approval. An action is added here and in the program on
// purpose only; every other action of the registry, a new one included, needs an approval.
var grouped = map[string]string{
	"service.restart":           stationperms.GroupServices,
	"packages.refresh":          stationperms.GroupUpdates,
	"packages.upgrade":          stationperms.GroupUpdates,
	"packages.upgrade-security": stationperms.GroupUpdates,
	"recipe.install":            stationperms.GroupRecipes,
	"recipe.configure":          stationperms.GroupRecipes,
	"profile.receive":           stationperms.GroupProfiles,
}

// The actions on stacks are those a person may grant a user at a deploy service, and no action of the host administration.
func TestTheGroupStacksHoldsTheGrantableActionsOnly(t *testing.T) {
	if got := stationperms.Actions(control.StationGroupStacks); !slices.Equal(got, control.GrantActions) {
		t.Errorf("the group holds %v, a grant can name %v", got, control.GrantActions)
	}
	for _, action := range stationperms.Actions(stationperms.GroupStacks) {
		if _, ok := hostchange.Default().Lookup(action); ok || stationperms.NeedsNetwork(action) {
			t.Errorf("a station runner could run %s", action)
		}
	}
}

// accessAreas are the areas of the actions that decide who reaches the host with which rights or that hold secrets,
// and host, whose action restarts it. None of them is ever in a group.
var accessAreas = []string{"user", "group", "ssh", "firewall", "vpn", "control", "file", "folder", "security", "backup", "host", "state"}

// A control station prints the command that permits it something with the name of the group.
func TestTheGroupAControlStationNamesIsOneOfAHost(t *testing.T) {
	for group, action := range map[string]string{control.StationGroupServices: hostchange.ActionServiceRestart, control.StationGroupProfiles: hostchange.ActionProfileReceive} {
		if !slices.Contains(stationperms.Actions(group), action) {
			t.Errorf("no host knows a group %q with %s", group, action)
		}
	}
}

func TestOnlyTheNamedActionsAreInAGroup(t *testing.T) {
	registry := hostchange.Default()
	groupOf := map[string]string{}
	hostGroups := slices.DeleteFunc(stationperms.Groups(), func(g string) bool { return g == stationperms.GroupStacks })
	for _, g := range hostGroups {
		for _, action := range stationperms.Actions(g) {
			groupOf[action] = g
			d, ok := registry.Lookup(action)
			// The input of a profile is its text, which stands beside the order, and it has a proposal of its own kind.
			isProfile := action == hostproposal.ProfileAction
			if !ok || d.WantsSecret != isProfile {
				t.Errorf("%s is no action of the host without a secret input", action)
			}
			if slices.Contains(hostproposal.NotProposable(), action) != isProfile {
				t.Errorf("%s may not even be proposed", action)
			}
			if area, _, _ := strings.Cut(action, "."); slices.Contains(accessAreas, area) {
				t.Errorf("%s belongs to the area %s, which is never in a group", action, area)
			}
			if grouped[action] != g {
				t.Errorf("%s is in the group %s, but not named in this test", action, g)
			}
		}
	}
	for action, g := range grouped {
		if groupOf[action] != g {
			t.Errorf("%s is not in the group %s", action, g)
		}
	}
	areas := map[string]bool{}
	for _, action := range registry.IDs() {
		area, _, _ := strings.Cut(action, ".")
		areas[area] = true
		if grouped[action] == "" && groupOf[action] != "" {
			t.Errorf("%s runs without an approval", action)
		}
	}
	for _, area := range accessAreas {
		if !areas[area] {
			t.Errorf("no action has the area %s any more; name the areas that took its place", area)
		}
	}
}
